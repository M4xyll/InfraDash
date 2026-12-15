#!/usr/bin/env bash
# InfraDash agent installer (simple edition).
#
#   (echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s
#
# Installs, upgrades or removes the InfraDash agent on a Linux host with
# systemd. Re-running it is safe: it upgrades the binary, keeps the existing
# enrollment (unless --reenroll) and applies the --docker/--proxmox choices.
# Pass --premium (after "-s --") for the animated full-screen installer, which
# performs exactly the same steps.
#
# Security notes: the enrollment token reaches this script as a shell
# assignment prepended to the script on stdin (echo is a builtin), as
# INFRADASH_ENROLL_TOKEN, or from a prompt: never through the argv of sudo or
# bash, which every local user can read and sudo logs. It and the Proxmox
# token secret are only handed to the agent through environment variables,
# and are never written to the log (/var/log/infradash-installer.log, mode
# 0600). Every download is verified against the server's SHA-256 checksums.
set -euo pipefail

# The server replaces this placeholder with its public URL when serving the
# script. Anything that is not an http(s) URL means "not configured".
DEFAULT_SERVER='__INFRADASH_SERVER_URL__'

readonly BIN_PATH=/usr/local/bin/infradash-agent
readonly CONFIG_DIR=/etc/infradash-agent
readonly CONFIG_FILE=/etc/infradash-agent/agent.yaml
readonly STATE_DIR=/var/lib/infradash-agent
readonly STATE_FILE=/var/lib/infradash-agent/state.json
readonly UNIT_NAME=infradash-agent.service
readonly UNIT_FILE=/etc/systemd/system/infradash-agent.service
readonly SERVICE_USER=infradash-agent
readonly LOG_FILE=/var/log/infradash-installer.log
readonly DOCKER_SOCKET=/var/run/docker.sock
readonly PVE_PROXY_CERT=/etc/pve/local/pveproxy-ssl.pem # custom/ACME, served when present
readonly PVE_CERT=/etc/pve/local/pve-ssl.pem             # the node's default certificate
readonly PVE_USER='infradash@pve'
readonly PVE_TOKEN_NAME=agent
readonly PVE_TOKEN_ID='infradash@pve!agent'
readonly PVE_LOCAL_URL='https://127.0.0.1:8006'
readonly API=/api/agent/v1
readonly PROTOCOL_VERSION=1
readonly VERIFY_TIMEOUT=30
readonly MAX_CLOCK_SKEW=120

# ---------------------------------------------------------------- options --

SERVER=""
TOKEN="${INFRADASH_ENROLL_TOKEN:-}"
NAME=""
DOCKER=ask
PROXMOX=auto
INSECURE_HTTP=0
TLS_FINGERPRINT=""
UNINSTALL=0
PURGE_TOKEN=0
REENROLL=0
ASSUME_YES=0
PREMIUM=0
PLAIN=0
NO_ANIMATIONS=0
TOKEN_IN_ARGV=0
unset INFRADASH_ENROLL_TOKEN # handed to the agent explicitly, only when needed

# ------------------------------------------------------------------ state --

ARCH=""
TMP_DIR=""
EXEC_DIR="" # where the premium installer runs from (TMP_DIR unless /tmp is noexec)
SPIN_PID=""
PROMPT_IN=""
CURL_OPTS=()
WGET_OPTS=()
DOCKER_GROUP=""
PVE_DETECTED=0
EXISTING_ENROLLED=0
EXISTING_SERVER=""
DOCKER_GRANTED=0
PVE_SECRET=""
PVE_FINGERPRINT=""
PVE_READY=0    # the Proxmox step set up (or kept) a token
PVE_CUSTOM=0   # the kept token targets another endpoint: left untouched
SETTINGS_JSON="" # "infradash-agent configure --json" output (collector settings)
STEP_TITLE=""
FETCH_RC=0

# --------------------------------------------------------------------- ui --

C_RESET="" C_BOLD="" C_DIM="" C_RED="" C_GREEN="" C_YELLOW="" C_BLUE=""
SPINNER=0

setup_ui() {
	if [[ -t 1 && -z ${NO_COLOR:-} && ${TERM:-dumb} != dumb && $PLAIN -eq 0 ]]; then
		C_RESET=$'\033[0m' C_BOLD=$'\033[1m' C_DIM=$'\033[2m'
		C_RED=$'\033[31m' C_GREEN=$'\033[32m' C_YELLOW=$'\033[33m' C_BLUE=$'\033[34m'
		if [[ $NO_ANIMATIONS -eq 0 ]]; then
			SPINNER=1
		fi
	fi
	if [[ -t 0 ]]; then
		PROMPT_IN=/dev/stdin
	elif { : </dev/tty; } 2>/dev/null; then
		PROMPT_IN=/dev/tty # piped from curl: ask the terminal directly
	fi
}

say() { printf '%s\n' "$*"; }
info() { printf '  %s·%s %s\n' "$C_DIM" "$C_RESET" "$*"; }
warn() {
	spinner_stop
	printf '  %s!%s %s\n' "$C_YELLOW" "$C_RESET" "$*"
	log "WARNING: $*"
}

# step_begin announces a step and starts the spinner.
step_begin() {
	STEP_TITLE=$1
	log "== $1"
	if [[ $SPINNER -eq 1 ]]; then
		spinner_start "$1"
	else
		printf '%s→%s %s\n' "$C_BLUE" "$C_RESET" "$1"
	fi
}

# step_ok closes the current step with an optional detail.
step_ok() {
	spinner_stop
	local detail=${1:-}
	printf '%s✔%s %s%s%s\n' "$C_GREEN" "$C_RESET" "$C_BOLD" "$STEP_TITLE" "$C_RESET${detail:+ $C_DIM· $detail$C_RESET}"
	log "ok: $STEP_TITLE${detail:+ ($detail)}"
	STEP_TITLE=""
FETCH_RC=0
}

# die prints an error with an optional hint and exits.
die() {
	spinner_stop
	local msg=$1 hint=${2:-}
	printf '%s✖%s %s%s%s\n' "$C_RED" "$C_RESET" "$C_BOLD" "${STEP_TITLE:-InfraDash installer}" "$C_RESET $C_RED· $msg$C_RESET" >&2
	[[ -n $hint ]] && printf '  %shint:%s %s\n' "$C_YELLOW" "$C_RESET" "$hint" >&2
	if [[ -f $LOG_FILE && -w $LOG_FILE ]]; then
		printf '  %slog:  %s%s\n' "$C_DIM" "$LOG_FILE" "$C_RESET" >&2
	fi
	log "FAILED: $msg${hint:+ (hint: $hint)}"
	exit 1
}

usage_error() {
	printf '%s✖%s %s\n  Run with --help for usage.\n' "$C_RED" "$C_RESET" "$1" >&2
	exit 2
}

spinner_start() {
	local title=$1
	(
		trap 'exit 0' TERM
		local frames=(⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏) i=0
		while :; do
			printf '\r\033[2K%s%s%s %s' "$C_BLUE" "${frames[i]}" "$C_RESET" "$title"
			i=$(((i + 1) % ${#frames[@]}))
			sleep 0.08
		done
	) &
	SPIN_PID=$!
}

spinner_stop() {
	if [[ -n $SPIN_PID ]]; then
		kill "$SPIN_PID" 2>/dev/null || true
		wait "$SPIN_PID" 2>/dev/null || true
		SPIN_PID=""
		printf '\r\033[2K'
	fi
}

# ask VAR "question" [default] reads one line from the terminal.
ask() {
	local __var=$1 question=$2 default=${3:-} answer=""
	spinner_stop
	printf '%s?%s %s%s: ' "$C_BLUE" "$C_RESET" "$question" "${default:+ [$default]}" >&2
	IFS= read -r answer <"$PROMPT_IN" || answer=""
	printf -v "$__var" '%s' "${answer:-$default}"
}

# ask_secret VAR "question" reads without echo.
ask_secret() {
	local __var=$1 question=$2 answer=""
	spinner_stop
	printf '%s?%s %s: ' "$C_BLUE" "$C_RESET" "$question" >&2
	IFS= read -rs answer <"$PROMPT_IN" || answer=""
	printf '\n' >&2
	printf -v "$__var" '%s' "$answer"
}

# confirm "question" default(y|n) → exit status.
confirm() {
	local answer=""
	ask answer "$1 (y/n)" "$2"
	[[ $answer =~ ^[Yy]([Ee][Ss])?$ ]]
}

can_prompt() { [[ $ASSUME_YES -eq 0 && -n $PROMPT_IN ]]; }

# ------------------------------------------------------------------- logs --

log_ready=0

open_log() {
	[[ $EUID -eq 0 ]] || return 0
	if [[ -L $LOG_FILE ]]; then
		die "$LOG_FILE is a symlink, refusing to write to it"
	fi
	(umask 077 && : >>"$LOG_FILE") && chmod 600 "$LOG_FILE" && log_ready=1
	log "---- install.sh started (pid $$) ----"
}

# redact masks anything that looks like an InfraDash token.
redact() { sed -E 's/\bid[aet]_[A-Za-z0-9]{8,}/[redacted]/g'; }

log() {
	[[ $log_ready -eq 1 ]] || return 0
	printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" | redact >>"$LOG_FILE"
}

# run logs a command line and its output; secrets never appear in argv.
run() {
	log "\$ $*"
	if [[ $log_ready -eq 1 ]]; then
		"$@" 2>&1 | redact >>"$LOG_FILE" # pipefail keeps the command's status
	else
		"$@" >/dev/null 2>&1
	fi
}

# ------------------------------------------------------------------ utils --

have() { command -v "$1" >/dev/null 2>&1; }

cleanup() {
	spinner_stop
	local d
	for d in "$TMP_DIR" "$EXEC_DIR"; do
		if [[ -n $d && -d $d ]]; then
			rm -rf -- "$d"
		fi
	done
}

on_signal() {
	cleanup
	printf '\n%s✖%s cancelled\n' "$C_RED" "$C_RESET" >&2
	log "cancelled by signal"
	exit 130
}

# json_get KEY reads a string, number, boolean or null value from JSON on stdin.
json_get() {
	tr -d '\n' | sed -nE 's/.*"'"$1"'"[[:space:]]*:[[:space:]]*("([^"]*)"|([A-Za-z0-9.+-]+)).*/\2\3/p' | head -n 1
}

lower() { tr '[:upper:]' '[:lower:]'; }

# ------------------------------------------------------------- validation --

normalize_server() {
	local url=$1
	while [[ $url == */ ]]; do url=${url%/}; done
	printf '%s' "$url"
}

validate_server() {
	local url=$1
	[[ -n $url ]] || return 1
	if [[ $url =~ ^https://[^[:space:]/?#@]+(/[^[:space:]?#]*)?$ ]]; then
		return 0
	fi
	if [[ $INSECURE_HTTP -eq 1 && $url =~ ^http://[^[:space:]/?#@]+(/[^[:space:]?#]*)?$ ]]; then
		return 0
	fi
	return 1
}

validate_token() { [[ $1 =~ ^ide_[A-Za-z0-9]{40}$ ]]; }

validate_name() {
	local name=$1
	[[ ${#name} -le 128 ]] && ! [[ $name =~ [[:cntrl:]] ]]
}

normalize_fingerprint() {
	local fp
	fp=$(printf '%s' "$1" | tr -d ': ' | lower)
	[[ $fp =~ ^[0-9a-f]{64}$ ]] || return 1
	printf '%s' "$fp"
}

# ------------------------------------------------------------------- args --

usage() {
	cat <<'EOF'
InfraDash agent installer

Usage:
  (echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL <server>/install.sh) | sudo bash -s [-- options]
  curl -fsSL <server>/install.sh | sudo bash -s -- [options]    asks for the token
  sudo bash install.sh --uninstall [--purge-proxmox-token]

The enrollment token is read from INFRADASH_ENROLL_TOKEN (set by the first
form, or in the environment of a root shell) or from a prompt. --token also
works, but other local users can read it in the process list and sudo logs it.

Options:
  --token TOKEN            enrollment token (prefer INFRADASH_ENROLL_TOKEN or the prompt)
  --server URL             InfraDash server URL (default: the server this script came from)
  --name NAME              asset display name (default: hostname)
  --docker yes|no|ask      grant Docker access (root-equivalent), default ask
  --proxmox yes|no|auto    Proxmox VE integration, default auto (detected)
  --insecure-http          allow a plain http:// server URL
  --tls-fingerprint HEX    pin the server certificate (SHA-256; needs curl + openssl)
  --reenroll               replace an existing enrollment
  --uninstall              remove the agent, its configuration and user
  --purge-proxmox-token    delete the Proxmox API token (alone or with --uninstall)
  --yes, -y                non-interactive: accept defaults, never prompt
  --premium                use the animated full-screen installer (same steps)
  --plain                  no colours, no spinner
  --no-animations          no spinner
  --help, -h               show this help

Re-running the installer is safe: it upgrades the agent and keeps the enrollment.
Log file: /var/log/infradash-installer.log
EOF
}

need_value() {
	[[ $# -ge 2 && -n $2 && $2 != --* ]] || usage_error "$1 needs a value"
}

parse_args() {
	while [[ $# -gt 0 ]]; do
		local arg=$1
		if [[ $arg == --*=* ]]; then
			set -- "${arg%%=*}" "${arg#*=}" "${@:2}"
			arg=$1
		fi
		case $arg in
		--token) need_value "$@"; TOKEN=$2; TOKEN_IN_ARGV=1; shift ;;
		--server) need_value "$@"; SERVER=$2; shift ;;
		--name) need_value "$@"; NAME=$2; shift ;;
		--docker) need_value "$@"; DOCKER=$(lower <<<"$2"); shift ;;
		--proxmox) need_value "$@"; PROXMOX=$(lower <<<"$2"); shift ;;
		--tls-fingerprint) need_value "$@"; TLS_FINGERPRINT=$2; shift ;;
		--insecure-http) INSECURE_HTTP=1 ;;
		--uninstall) UNINSTALL=1 ;;
		--purge-proxmox-token) PURGE_TOKEN=1 ;;
		--reenroll) REENROLL=1 ;;
		--yes | -y) ASSUME_YES=1 ;;
		--premium) PREMIUM=1 ;;
		--plain) PLAIN=1 ;;
		--no-animations) NO_ANIMATIONS=1 ;;
		--help | -h) usage; exit 0 ;;
		*) usage_error "unknown option: $arg" ;;
		esac
		shift
	done

	case $DOCKER in yes | no | ask) ;; *) usage_error "invalid --docker value \"$DOCKER\" (expected yes, no or ask)" ;; esac
	case $PROXMOX in yes | no | auto) ;; *) usage_error "invalid --proxmox value \"$PROXMOX\" (expected yes, no or auto)" ;; esac
	if [[ -n $TLS_FINGERPRINT ]]; then
		TLS_FINGERPRINT=$(normalize_fingerprint "$TLS_FINGERPRINT") ||
			usage_error "--tls-fingerprint must be a SHA-256 fingerprint (64 hex digits, colons optional)"
	fi
	validate_name "$NAME" || usage_error "--name must be at most 128 characters without control characters"
	TOKEN=${TOKEN//[[:space:]]/}
	case $DEFAULT_SERVER in http://* | https://*) ;; *) DEFAULT_SERVER="" ;; esac
}

# --------------------------------------------------------------- download --

setup_http() {
	if have curl; then
		CURL_OPTS=(-fsSL --connect-timeout 10 --retry 2 --tlsv1.2)
		if [[ $INSECURE_HTTP -eq 1 ]]; then
			CURL_OPTS+=(--proto '=http,https' --proto-redir '=http,https')
		else
			CURL_OPTS+=(--proto '=https' --proto-redir '=https')
		fi
	elif have wget; then
		[[ -z $TLS_FINGERPRINT ]] || die "--tls-fingerprint needs curl" "Install curl, then re-run."
		WGET_OPTS=(-q --tries=3 --timeout=20 --max-redirect=5)
		[[ $INSECURE_HTTP -eq 1 ]] || WGET_OPTS+=(--https-only)
	else
		die "neither curl nor wget is installed" "Install curl (e.g. apt-get install curl), then re-run."
	fi
}

# fetch URL DEST [HEADERS_FILE]
fetch() {
	local url=$1 dest=$2 headers=${3:-$TMP_DIR/headers} err=$TMP_DIR/fetch.err rc=0
	log "GET $url"
	if [[ ${#CURL_OPTS[@]} -gt 0 ]]; then
		curl "${CURL_OPTS[@]}" -D "$headers" -o "$dest" "$url" 2>"$err" || rc=$?
	else
		wget "${WGET_OPTS[@]}" -S -O "$dest" "$url" 2>"$headers" || rc=$?
		cp -f -- "$headers" "$err"
	fi
	FETCH_RC=$rc
	if [[ $rc -ne 0 ]]; then
		log "download failed (exit $rc): $(tail -n 3 "$err" 2>/dev/null | tr '\n' ' ')"
		return 1
	fi
}

# pin_certificate checks the server certificate against --tls-fingerprint and
# pins its public key for every following request.
pin_certificate() {
	have openssl || die "--tls-fingerprint needs openssl" "Install openssl, then re-run."
	local rest hostport host port connect pem fp pin
	rest=${SERVER#*://}
	hostport=${rest%%/*}
	if [[ $hostport =~ ^\[([0-9A-Fa-f:.]+)\](:([0-9]+))?$ ]]; then
		host=${BASH_REMATCH[1]} port=${BASH_REMATCH[3]:-443}
		connect="[$host]:$port"
	elif [[ $hostport =~ ^([^:]+)(:([0-9]+))?$ ]]; then
		host=${BASH_REMATCH[1]} port=${BASH_REMATCH[3]:-443}
		connect="$host:$port"
	else
		die "cannot parse the host of $SERVER"
	fi
	local sni=(-servername "$host")
	if [[ $host =~ ^[0-9.]+$ || $host == *:* ]]; then
		sni=() # no SNI for IP literals
	fi
	pem=$(openssl s_client -connect "$connect" ${sni[@]+"${sni[@]}"} </dev/null 2>/dev/null | openssl x509 -outform PEM 2>/dev/null) ||
		die "cannot read the TLS certificate of $SERVER" "Check the URL and that port $port is reachable."
	fp=$(openssl x509 -noout -fingerprint -sha256 <<<"$pem" | cut -d= -f2 | tr -d ':' | lower)
	[[ $fp == "$TLS_FINGERPRINT" ]] ||
		die "the server certificate does not match --tls-fingerprint (got $fp)" \
			"Someone may be intercepting the connection, or the certificate changed: check it in the dashboard."
	pin=$(openssl x509 -noout -pubkey <<<"$pem" | openssl pkey -pubin -outform der 2>/dev/null | openssl dgst -sha256 -binary | base64)
	CURL_OPTS+=(--insecure --pinnedpubkey "sha256//$pin")
	log "certificate pinned (sha256 $fp)"
}

# expected_sum NAME prints the SHA-256 of NAME from checksums.txt.
expected_sum() {
	local name=$1 sums
	sums=$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$TMP_DIR/checksums.txt")
	[[ $(wc -l <<<"$sums") -eq 1 && $sums =~ ^[0-9a-fA-F]{64}$ ]] || return 1
	lower <<<"$sums"
}

# download_verified BINARY DEST: download linux/$ARCH/BINARY and verify it.
download_verified() {
	local binary=$1 dest=$2 want got
	want=$(expected_sum "linux-$ARCH-$binary") ||
		die "no valid checksum for linux-$ARCH-$binary on the server" "The server may not ship $binary for $ARCH yet."
	fetch "$SERVER$API/download/linux/$ARCH/$binary" "$dest" ||
		die "download of $binary failed" "Check the connectivity to $SERVER and re-run."
	got=$(sha256sum "$dest" | cut -d' ' -f1)
	if [[ $got != "$want" ]]; then
		rm -f -- "$dest"
		die "checksum mismatch for $binary (expected ${want:0:12}…, got ${got:0:12}…)" \
			"The download was corrupted or tampered with. Nothing was installed; re-run to try again."
	fi
	log "sha256 $got verified for $binary"
}

fetch_checksums() {
	fetch "$SERVER$API/download/checksums.txt" "$TMP_DIR/checksums.txt" ||
		die "cannot download checksums.txt" "Check the connectivity to $SERVER and re-run."
}

# ------------------------------------------------------------- detection --

detect_arch() {
	case $(uname -m) in
	x86_64 | amd64) ARCH=amd64 ;;
	aarch64 | arm64) ARCH=arm64 ;;
	*) ARCH="" ;;
	esac
}

detect_environment() {
	if [[ -S $DOCKER_SOCKET ]]; then
		DOCKER_GROUP=$(stat -c %G "$DOCKER_SOCKET" 2>/dev/null || true)
		if [[ -z $DOCKER_GROUP || $DOCKER_GROUP == UNKNOWN || $DOCKER_GROUP == root ]]; then
			DOCKER_GROUP=""
			getent group docker >/dev/null 2>&1 && DOCKER_GROUP=docker
		fi
	fi
	if [[ -d /etc/pve ]] && have pveversion; then
		PVE_DETECTED=1
	fi
	if [[ -x $BIN_PATH && -f $CONFIG_FILE ]]; then
		local status
		status=$("$BIN_PATH" status --json --config "$CONFIG_FILE" 2>/dev/null || true)
		[[ $(json_get enrolled <<<"$status") == true ]] && EXISTING_ENROLLED=1
		EXISTING_SERVER=$(json_get server_url <<<"$status")
	fi
	load_settings # empty with an agent older than this installer: reloaded after the upgrade
	return 0
}

needs_enrollment() { [[ $REENROLL -eq 1 || $EXISTING_ENROLLED -eq 0 ]]; }

# load_settings reads the collector settings of the existing config through
# the agent (configure --json without flags changes nothing). Empty when
# unknown (no config, or an agent older than this installer).
load_settings() {
	SETTINGS_JSON=""
	[[ -x $BIN_PATH && -f $CONFIG_FILE ]] || return 0
	SETTINGS_JSON=$("$BIN_PATH" configure --config "$CONFIG_FILE" --json 2>/dev/null) || SETTINGS_JSON=""
}

setting() { json_get "$1" <<<"$SETTINGS_JSON"; }

# proxmox_wanted: "auto" on a re-run keeps an earlier explicit "no", so an
# upgrade with default flags never enables the integration behind the
# user's back.
proxmox_wanted() {
	case $PROXMOX in
	yes) return 0 ;;
	no) return 1 ;;
	esac
	[[ $PVE_DETECTED -eq 1 ]] || return 1
	! { ! needs_enrollment && [[ $(setting proxmox) == false ]]; }
}

# same_fingerprint A B compares SHA-256 fingerprints ignoring case and colons.
same_fingerprint() {
	[[ $(tr -d ':' <<<"$1" | lower) == "$(tr -d ':' <<<"$2" | lower)" ]]
}

# -------------------------------------------------------------- questions --

resolve_options() {
	SERVER=${SERVER:-${DEFAULT_SERVER:-$EXISTING_SERVER}}
	if [[ -z $SERVER ]] && can_prompt; then
		ask SERVER "InfraDash server URL (e.g. https://dash.example.com)"
	fi
	SERVER=$(normalize_server "$SERVER")
	[[ -n $SERVER ]] || usage_error "--server is required"
	validate_server "$SERVER" ||
		usage_error "invalid server URL \"$SERVER\" (https:// required; http:// only with --insecure-http)"

	if [[ $UNINSTALL -eq 1 || $PURGE_TOKEN -eq 1 ]]; then
		return 0
	fi
	if needs_enrollment; then
		if [[ -z $TOKEN ]] && can_prompt; then
			ask_secret TOKEN "Enrollment token (Agents → Add agent in the dashboard)"
			TOKEN=${TOKEN//[[:space:]]/}
		fi
		[[ -n $TOKEN ]] || usage_error "an enrollment token is required: use the command shown by the dashboard, set INFRADASH_ENROLL_TOKEN or run interactively"
		validate_token "$TOKEN" || usage_error "the enrollment token must look like ide_ followed by 40 letters or digits"
	fi
	if [[ $DOCKER == ask ]]; then
		if [[ -n $DOCKER_GROUP ]] && can_prompt; then
			warn "Docker access is root-equivalent: the agent could control every container."
			if confirm "Grant the agent read access to Docker to inventory containers?" n; then
				DOCKER=yes
			else
				DOCKER=no
			fi
		else
			DOCKER=no
		fi
	fi
}

# ----------------------------------------------------------------- steps --

# check_host enforces the local requirements before asking anything.
check_host() {
	STEP_TITLE="Pre-flight checks"
	[[ $(uname -s) == Linux ]] || die "only Linux is supported"
	[[ $EUID -eq 0 ]] || die "the installer must run as root" "Re-run with sudo: … | sudo bash -s"
	[[ -n $ARCH ]] || die "unsupported CPU architecture $(uname -m)" "Supported: amd64 (x86_64) and arm64 (aarch64)."
	if [[ ! -d /run/systemd/system ]] || ! have systemctl; then
		die "systemd is required" "The agent runs as a systemd service; this host does not use systemd."
	fi
	have sha256sum || die "sha256sum is missing" "Install coreutils, then re-run."
	STEP_TITLE=""
FETCH_RC=0
}

step_preflight() {
	step_begin "Pre-flight checks"
	[[ -z $TLS_FINGERPRINT ]] || pin_certificate
	local body=$TMP_DIR/version.json headers=$TMP_DIR/version.headers
	if ! fetch "$SERVER$API/version" "$body" "$headers"; then
		# curl 60 / wget 5: the certificate could not be verified.
		if [[ ($FETCH_RC -eq 60 && ${#CURL_OPTS[@]} -gt 0) || ($FETCH_RC -eq 5 && ${#WGET_OPTS[@]} -gt 0) ]]; then
			die "the TLS certificate of $SERVER is not trusted" \
				"For a self-signed certificate, pass --tls-fingerprint with its SHA-256 (shown in the dashboard)."
		fi
		die "cannot reach $SERVER" "Check the URL, DNS and firewall (outbound HTTPS), then re-run."
	fi
	local server_version proto
	server_version=$(json_get version <"$body")
	proto=$(json_get protocol_version <"$body")
	[[ $proto == "$PROTOCOL_VERSION" ]] ||
		die "the server speaks agent protocol ${proto:-?}, this installer speaks $PROTOCOL_VERSION" \
			"Use the install command shown by your dashboard."
	check_clock_skew "$headers"
	step_ok "server v${server_version:-?}, $ARCH"
}

check_clock_skew() {
	local date_hdr server_ts now skew
	date_hdr=$(tr -d '\r' <"$1" | sed -nE 's/^[[:space:]]*[Dd]ate:[[:space:]]*//p' | tail -n 1)
	[[ -n $date_hdr ]] || return 0
	server_ts=$(date -d "$date_hdr" +%s 2>/dev/null) || return 0
	now=$(date +%s)
	skew=$((now - server_ts))
	if [[ ${skew#-} -gt $MAX_CLOCK_SKEW ]]; then
		warn "this host's clock is ${skew#-}s off the server's: enable NTP (timedatectl set-ntp true)"
	fi
}

step_download() {
	step_begin "Download & verify agent"
	fetch_checksums
	local want
	want=$(expected_sum "linux-$ARCH-infradash-agent") ||
		die "no valid checksum for linux-$ARCH-infradash-agent" "The server may not ship the agent for $ARCH."
	if [[ -x $BIN_PATH && $(sha256sum "$BIN_PATH" | cut -d' ' -f1) == "$want" ]]; then
		step_ok "already up to date"
		return 0
	fi
	download_verified infradash-agent "$TMP_DIR/infradash-agent"
	step_ok "sha256 ${want:0:12}… verified"

	step_begin "Install binary"
	mkdir -p "$(dirname "$BIN_PATH")"
	install -m 0755 -o root -g root "$TMP_DIR/infradash-agent" "$BIN_PATH.new"
	mv -f "$BIN_PATH.new" "$BIN_PATH"
	local version
	version=$("$BIN_PATH" version --json 2>/dev/null | json_get version || true)
	step_ok "${version:+v$version → }$BIN_PATH"
}

nologin_shell() {
	local s
	for s in /usr/sbin/nologin /sbin/nologin /bin/false; do
		[[ -x $s ]] && { printf '%s' "$s"; return; }
	done
	printf '/bin/false'
}

step_user() {
	step_begin "System user"
	local created=""
	if ! getent group "$SERVICE_USER" >/dev/null; then
		run groupadd --system "$SERVICE_USER" || die "groupadd failed"
		created=1
	fi
	if ! getent passwd "$SERVICE_USER" >/dev/null; then
		run useradd --system --no-create-home --home-dir /nonexistent --shell "$(nologin_shell)" \
			--gid "$SERVICE_USER" --comment "InfraDash agent" "$SERVICE_USER" || die "useradd failed"
		created=1
	fi
	if [[ -n $created ]]; then step_ok "created"; else step_ok "already present"; fi
}

step_docker() {
	step_begin "Docker access"
	local member=0 groups
	groups=$(id -nG "$SERVICE_USER" 2>/dev/null || true)
	if [[ -n $DOCKER_GROUP && " $groups " == *" $DOCKER_GROUP "* ]]; then
		member=1
	fi
	if [[ $DOCKER == yes && -n $DOCKER_GROUP ]]; then
		[[ $member -eq 1 ]] || run usermod -aG "$DOCKER_GROUP" "$SERVICE_USER" || die "usermod failed"
		DOCKER_GRANTED=1
		step_ok "granted (group $DOCKER_GROUP)"
		return 0
	fi
	if [[ $member -eq 1 ]]; then
		run gpasswd -d "$SERVICE_USER" "$DOCKER_GROUP" || die "gpasswd failed"
		step_ok "access revoked"
		return 0
	fi
	if [[ $DOCKER == yes ]]; then
		warn "Docker requested but no Docker socket/group was found: skipped"
	fi
	step_ok "not granted"
}

# step_enroll runs before the Proxmox token step: a failed --reenroll must
# leave the token the running agent still uses untouched.
step_enroll() {
	step_begin "Enroll with server"
	if ! needs_enrollment; then
		step_ok "already enrolled (kept; use --reenroll to replace)"
		return 0
	fi
	install -d -m 0750 -o root -g "$SERVICE_USER" "$CONFIG_DIR"
	local args=(enroll --server "$SERVER" --config "$CONFIG_FILE")
	[[ -n $NAME ]] && args+=(--name "$NAME")
	if [[ $DOCKER_GRANTED -eq 1 ]]; then args+=(--docker=true); else args+=(--docker=false); fi
	if [[ $PROXMOX == no ]]; then args+=(--proxmox=false); else args+=(--proxmox=auto); fi
	[[ $INSECURE_HTTP -eq 1 ]] && args+=(--insecure-http)
	[[ -n $TLS_FINGERPRINT ]] && args+=(--tls-fingerprint "$TLS_FINGERPRINT")
	[[ $REENROLL -eq 1 || -f $CONFIG_FILE ]] && args+=(--force)

	log "\$ $BIN_PATH ${args[*]}"
	local out rc=0
	out=$(INFRADASH_ENROLL_TOKEN=$TOKEN "$BIN_PATH" "${args[@]}" 2>&1) || rc=$?
	out=$(redact <<<"$out")
	log "$out"
	if [[ $rc -ne 0 ]]; then
		local hint="See $LOG_FILE for the agent's output."
		case $out in
		*invalid_token* | *401* | *nauthorized*)
			hint="The token is invalid, expired or already used: create a new one in the dashboard (Agents → Add agent)." ;;
		*rate_limited* | *429*) hint="Too many enrollment attempts: wait a minute and re-run." ;;
		*unsupported_protocol* | *426*) hint="The agent and server versions are incompatible: upgrade the server." ;;
		*conflict* | *409* | *"already enrolled"*) hint="This host is already enrolled: re-run with --reenroll and a new token." ;;
		esac
		die "enrollment failed: $(tail -n 1 <<<"$out")" "$hint"
	fi
	step_ok "enrolled"
}

pve_token_exists() {
	local tokens
	tokens=$(pveum user token list "$PVE_USER" --output-format json 2>/dev/null || true)
	[[ $tokens =~ \"tokenid\"[[:space:]]*:[[:space:]]*\"$PVE_TOKEN_NAME\" ]]
}

# create_pve_token creates the user, its ACL and a fresh token (replacing a
# previous one) and keeps the secret in PVE_SECRET, never in the log.
create_pve_token() {
	local out
	if ! out=$(pveum user add "$PVE_USER" --comment "InfraDash agent (read-only)" 2>&1); then
		grep -qi "already exists" <<<"$out" || die "pveum user add failed: $out"
	fi
	run pveum aclmod / -user "$PVE_USER" -role PVEAuditor || die "pveum aclmod failed"
	if pve_token_exists; then
		run pveum user token remove "$PVE_USER" "$PVE_TOKEN_NAME" || die "cannot remove the previous token"
	fi
	out=$(pveum user token add "$PVE_USER" "$PVE_TOKEN_NAME" --privsep 0 --output-format json 2>>"$LOG_FILE") ||
		die "pveum user token add failed"
	PVE_SECRET=$(json_get value <<<"$out")
	[[ $PVE_SECRET =~ ^[A-Za-z0-9-]{8,}$ ]] || die "unexpected output from pveum user token add"
}

# step_proxmox (re)creates the token when the configuration has none to keep
# and pins the certificate pveproxy serves now (pveproxy-ssl.pem when an
# ACME/custom certificate is installed, else pve-ssl.pem), so a re-run also
# re-pins a renewed certificate. step_settings writes the result.
step_proxmox() {
	load_settings
	proxmox_wanted || return 0
	step_begin "Proxmox API token"
	[[ $PVE_DETECTED -eq 1 ]] ||
		die "--proxmox yes but Proxmox VE was not detected (/etc/pve, pveversion)" "Use --proxmox auto (default) on hosts that are not Proxmox nodes."
	local cur_url kept=""
	cur_url=$(setting proxmox_url)
	if needs_enrollment || [[ $(setting proxmox_token) != true ]]; then
		create_pve_token
	elif [[ ${cur_url%/} != "$PVE_LOCAL_URL" ]]; then
		PVE_READY=1 PVE_CUSTOM=1
		step_ok "custom endpoint $cur_url kept"
		return 0
	elif [[ $(setting proxmox_token_id) == "$PVE_TOKEN_ID" ]] && ! pve_token_exists; then
		create_pve_token # deleted in Proxmox meanwhile
	else
		kept=1
	fi
	local cert=$PVE_CERT
	[[ -f $PVE_PROXY_CERT ]] && cert=$PVE_PROXY_CERT
	PVE_FINGERPRINT=$(openssl x509 -noout -fingerprint -sha256 -in "$cert" 2>/dev/null | cut -d= -f2) || PVE_FINGERPRINT=""
	[[ -n $PVE_FINGERPRINT ]] ||
		die "cannot read the node certificate $cert" "Check that the pve-cluster service is running (/etc/pve is mounted) and openssl is installed."
	log "certificate $cert pinned (sha256 $PVE_FINGERPRINT)"
	PVE_READY=1
	if [[ -n $kept ]]; then step_ok "$PVE_TOKEN_ID kept"; else step_ok "$PVE_TOKEN_ID"; fi
}

# step_settings converges agent.yaml to this run's --docker/--proxmox choices
# with "infradash-agent configure" (it keeps the file's owner and mode and
# writes nothing when nothing changes).
step_settings() {
	step_begin "Agent settings"
	load_settings
	[[ -n $SETTINGS_JSON ]] ||
		die "cannot read the agent settings from $CONFIG_FILE" "Run: $BIN_PATH configure --config $CONFIG_FILE"
	local args=() want_docker=false cur_mode
	[[ $DOCKER_GRANTED -eq 1 ]] && want_docker=true
	[[ $(setting docker) == "$want_docker" ]] || args+=(--docker="$want_docker")
	cur_mode=$(setting proxmox)
	if [[ $PVE_READY -eq 1 && $PVE_CUSTOM -eq 0 ]]; then
		[[ $cur_mode == true ]] || args+=(--proxmox=true)
		local cur_url
		cur_url=$(setting proxmox_url)
		[[ ${cur_url%/} == "$PVE_LOCAL_URL" ]] || args+=(--proxmox-url "$PVE_LOCAL_URL")
		[[ -z $PVE_SECRET ]] || args+=(--proxmox-token-id "$PVE_TOKEN_ID")
		same_fingerprint "$(setting proxmox_fingerprint_sha256)" "$PVE_FINGERPRINT" ||
			args+=(--proxmox-fingerprint "$PVE_FINGERPRINT")
	elif [[ $PVE_READY -eq 0 && $PROXMOX == no && $cur_mode != false ]]; then
		args+=(--proxmox=false)
	fi
	if [[ ${#args[@]} -eq 0 ]]; then
		step_ok "unchanged"
		return 0
	fi
	log "\$ $BIN_PATH configure --config $CONFIG_FILE ${args[*]}"
	local out rc=0
	if [[ -n $PVE_SECRET ]]; then
		out=$(INFRADASH_PROXMOX_TOKEN_SECRET=$PVE_SECRET "$BIN_PATH" configure --config "$CONFIG_FILE" "${args[@]}" 2>&1) || rc=$?
	else
		out=$("$BIN_PATH" configure --config "$CONFIG_FILE" "${args[@]}" 2>&1) || rc=$?
	fi
	out=$(redact <<<"$out")
	log "$out"
	[[ $rc -eq 0 ]] || die "cannot update $CONFIG_FILE: $(tail -n 1 <<<"$out")" "See $LOG_FILE for the agent's output."
	step_ok "updated"
}

step_config() {
	step_begin "Secure configuration"
	[[ -f $CONFIG_FILE ]] || die "$CONFIG_FILE is missing" "Re-run with --reenroll and a new token to recreate it."
	chown root:"$SERVICE_USER" "$CONFIG_DIR" "$CONFIG_FILE"
	chmod 0750 "$CONFIG_DIR"
	chmod 0640 "$CONFIG_FILE"
	install -d -m 0750 -o "$SERVICE_USER" -g "$SERVICE_USER" "$STATE_DIR"
	chown "$SERVICE_USER:$SERVICE_USER" "$STATE_DIR"
	chmod 0750 "$STATE_DIR"
	step_ok "root:$SERVICE_USER 0640"
}

render_unit() {
	local groups=""
	[[ $DOCKER_GRANTED -eq 1 ]] && groups=$DOCKER_GROUP
	cat <<EOF
[Unit]
Description=InfraDash agent
Documentation=https://github.com/infradash/infradash
After=network-online.target
Wants=network-online.target

[Service]
User=infradash-agent
Group=infradash-agent
SupplementaryGroups=$groups
ExecStart=/usr/local/bin/infradash-agent run --config /etc/infradash-agent/agent.yaml
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
# read-only, not true: statfs must see the real /home filesystem (disk sizes)
ProtectHome=read-only
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
RestrictSUIDSGID=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictRealtime=true
SystemCallArchitectures=native
CapabilityBoundingSet=
AmbientCapabilities=
ReadWritePaths=/var/lib/infradash-agent
StateDirectory=infradash-agent
UMask=0077

[Install]
WantedBy=multi-user.target
EOF
}

step_service() {
	step_begin "Start service"
	mkdir -p "$(dirname "$UNIT_FILE")"
	render_unit >"$TMP_DIR/unit"
	if ! cmp -s "$TMP_DIR/unit" "$UNIT_FILE" 2>/dev/null; then
		install -m 0644 -o root -g root "$TMP_DIR/unit" "$UNIT_FILE.new"
		mv -f "$UNIT_FILE.new" "$UNIT_FILE"
		log "wrote $UNIT_FILE"
	fi
	run systemctl daemon-reload || die "systemctl daemon-reload failed"
	if systemctl is-active --quiet "$UNIT_NAME"; then
		run systemctl stop "$UNIT_NAME" || die "cannot stop the running agent"
	fi
	# A fresh state file proves that the next successful report is ours.
	rm -f -- "$STATE_FILE"
	run systemctl enable --now "$UNIT_NAME" ||
		die "systemctl enable --now failed" "Inspect: journalctl -u $UNIT_NAME -n 50"
	step_ok "enabled & started"
}

step_verify() {
	step_begin "Verify first report"
	local start status inactive=0 elapsed last_error=""
	start=$(date +%s)
	while :; do
		status=$("$BIN_PATH" status --json --config "$CONFIG_FILE" 2>/dev/null || true)
		if [[ $(json_get last_success <<<"$status") == true && $(json_get last_report_at <<<"$status") != null &&
			-n $(json_get last_report_at <<<"$status") ]]; then
			step_ok "first report after $(($(date +%s) - start))s"
			return 0
		fi
		last_error=$(json_get last_error <<<"$status")
		elapsed=$(($(date +%s) - start))
		if [[ $elapsed -ge 3 ]]; then
			if systemctl is-active --quiet "$UNIT_NAME"; then
				inactive=0
			else
				inactive=$((inactive + 1))
				[[ $inactive -lt 2 ]] || die "the agent service keeps stopping${last_error:+: $last_error}" \
					"Inspect: journalctl -u $UNIT_NAME -n 50"
			fi
		fi
		[[ $elapsed -lt $VERIFY_TIMEOUT ]] || break
		sleep 1
	done
	die "no successful report within ${VERIFY_TIMEOUT}s${last_error:+ (last error: $last_error)}" \
		"The service is running and will keep retrying. Inspect: journalctl -u $UNIT_NAME -n 50"
}

step_summary() {
	local status asset name version
	status=$("$BIN_PATH" status --json --config "$CONFIG_FILE" 2>/dev/null || true)
	asset=$(json_get asset_id <<<"$status")
	name=$(json_get asset_name <<<"$status")
	version=$(json_get version <<<"$status")
	say ""
	say "${C_GREEN}✔${C_RESET} ${C_BOLD}InfraDash agent installed and reporting${C_RESET}"
	say "  Asset      ${name:-${NAME:-$(hostname)}}"
	say "  Server     $SERVER"
	[[ -n $version ]] && say "  Agent      v${version#v}"
	[[ -n $asset ]] && say "  Dashboard  $SERVER/assets/$asset"
	[[ $DOCKER_GRANTED -eq 1 ]] && say "  Docker     access granted (group $DOCKER_GROUP)"
	[[ $PVE_READY -eq 1 ]] && say "  Proxmox    read-only token $(if [[ $PVE_CUSTOM -eq 1 ]]; then setting proxmox_token_id; else printf '%s' "$PVE_TOKEN_ID"; fi)"
	log "install finished (asset ${asset:-?})"
	return 0
}

# ------------------------------------------------------------- uninstall --

purge_proxmox_token() {
	step_begin "Remove Proxmox token"
	if ! have pveum; then
		step_ok "Proxmox VE not detected"
		return 0
	fi
	local out
	if ! out=$(pveum user token remove "$PVE_USER" "$PVE_TOKEN_NAME" 2>&1); then
		case $out in
		*"no such"* | *"does not exist"* | *"not exist"*) step_ok "not present"; return 0 ;;
		*) die "pveum user token remove failed: $out" ;;
		esac
	fi
	log "removed token $PVE_TOKEN_ID"
	# The infradash@pve user is kept: an agentless integration may use it.
	step_ok "$PVE_TOKEN_ID removed"
}

do_uninstall() {
	[[ $EUID -eq 0 ]] || die "the uninstaller must run as root" "Re-run with sudo."
	if can_prompt && ! confirm "Remove the InfraDash agent, its configuration and its user from this host?" n; then
		say "Aborted: nothing was changed."
		exit 130
	fi
	step_begin "Stop service"
	if [[ -f $UNIT_FILE ]] && have systemctl; then
		run systemctl disable --now "$UNIT_NAME" || true
		step_ok "stopped & disabled"
	else
		step_ok "no service installed"
	fi

	step_begin "Remove files"
	local p removed=0
	for p in "$UNIT_FILE" "$BIN_PATH"; do
		if [[ -e $p ]]; then rm -f -- "$p" && removed=$((removed + 1)) && log "removed $p"; fi
	done
	for p in "$CONFIG_DIR" "$STATE_DIR"; do
		if [[ -e $p ]]; then rm -rf -- "$p" && removed=$((removed + 1)) && log "removed $p"; fi
	done
	have systemctl && run systemctl daemon-reload || true
	step_ok "$removed item(s) removed"

	step_begin "Remove system user"
	local did=""
	if getent passwd "$SERVICE_USER" >/dev/null; then run userdel "$SERVICE_USER" || die "userdel failed"; did=1; fi
	if getent group "$SERVICE_USER" >/dev/null; then run groupdel "$SERVICE_USER" || die "groupdel failed"; did=1; fi
	if [[ -n $did ]]; then step_ok "removed"; else step_ok "not present"; fi

	[[ $PURGE_TOKEN -eq 0 ]] || purge_proxmox_token
	say ""
	say "${C_GREEN}✔${C_RESET} ${C_BOLD}InfraDash agent removed${C_RESET}"
	say "  Revoke the agent in the dashboard (Agents) to finish the cleanup."
}

# ---------------------------------------------------------------- premium --

# can_exec_in DIR tells whether programs can run from DIR (CIS/STIG
# hardening mounts /tmp, and sometimes /var/tmp, noexec).
can_exec_in() {
	local probe=$1/.exec-probe rc=0
	printf '#!/bin/sh\nexit 0\n' >"$probe" && chmod 0700 "$probe" || return 1
	"$probe" 2>/dev/null || rc=$?
	rm -f -- "$probe"
	return "$rc"
}

# pick_exec_dir sets EXEC_DIR to a new root-only (0700) directory on a
# filesystem that allows execution: TMP_DIR when it does, else a fresh one
# under /var/tmp, /var/lib or /root. The EXIT trap removes it.
pick_exec_dir() {
	if can_exec_in "$TMP_DIR"; then
		EXEC_DIR=$TMP_DIR
		return 0
	fi
	local base
	for base in /var/tmp /var/lib /root; do
		[[ -d $base && -w $base ]] || continue
		EXEC_DIR=$(mktemp -d "$base/infradash-install.XXXXXXXX" 2>/dev/null) || continue
		if can_exec_in "$EXEC_DIR"; then
			return 0
		fi
		rm -rf -- "$EXEC_DIR"
		EXEC_DIR=""
	done
	die "no directory allows running the premium installer (${TMPDIR:-/tmp} is mounted noexec)" \
		"Run the simple installer (without --premium), or set TMPDIR to a root-only directory that allows execution."
}

# run_premium downloads the full-screen installer, verifies it and runs it
# with the same options (the token travels in the environment, not argv).
run_premium() {
	SERVER=$(normalize_server "${SERVER:-$DEFAULT_SERVER}")
	[[ -n $SERVER ]] || usage_error "--server is required"
	validate_server "$SERVER" || usage_error "invalid server URL \"$SERVER\""
	[[ -n $ARCH ]] || die "unsupported CPU architecture $(uname -m)"
	setup_http
	[[ -z $TLS_FINGERPRINT ]] || pin_certificate

	pick_exec_dir
	step_begin "Download premium installer"
	fetch_checksums
	download_verified infradash-installer "$EXEC_DIR/infradash-installer"
	chmod 0700 "$EXEC_DIR/infradash-installer"
	step_ok "verified"

	local args=(--server "$SERVER" --docker "$DOCKER" --proxmox "$PROXMOX")
	[[ -n $NAME ]] && args+=(--name "$NAME")
	[[ $INSECURE_HTTP -eq 1 ]] && args+=(--insecure-http)
	[[ -n $TLS_FINGERPRINT ]] && args+=(--tls-fingerprint "$TLS_FINGERPRINT")
	[[ $UNINSTALL -eq 1 ]] && args+=(--uninstall)
	[[ $PURGE_TOKEN -eq 1 ]] && args+=(--purge-proxmox-token)
	[[ $REENROLL -eq 1 ]] && args+=(--reenroll)
	[[ $ASSUME_YES -eq 1 ]] && args+=(--yes)
	[[ $PLAIN -eq 1 ]] && args+=(--plain)
	[[ $NO_ANIMATIONS -eq 1 ]] && args+=(--no-animations)

	# Not exec'd: the temporary copy is removed afterwards by the EXIT trap.
	local rc=0
	if [[ -n $TOKEN ]]; then export INFRADASH_ENROLL_TOKEN=$TOKEN; fi
	if [[ ! -t 0 && $PROMPT_IN == /dev/tty ]]; then
		"$EXEC_DIR/infradash-installer" "${args[@]}" </dev/tty || rc=$?
	else
		"$EXEC_DIR/infradash-installer" "${args[@]}" || rc=$?
	fi
	unset INFRADASH_ENROLL_TOKEN
	return "$rc"
}

# ------------------------------------------------------------------- main --

main() {
	parse_args "$@"
	setup_ui
	trap cleanup EXIT
	trap on_signal INT TERM
	umask 022
	TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/infradash-install.XXXXXXXX")
	detect_arch

	if [[ $PREMIUM -eq 1 ]]; then
		local rc=0
		run_premium || rc=$?
		exit "$rc"
	fi

	open_log
	say "${C_BOLD}◆ InfraDash agent installer${C_RESET}"
	say ""

	if [[ $UNINSTALL -eq 1 ]]; then
		do_uninstall
		return 0
	fi
	if [[ $PURGE_TOKEN -eq 1 ]]; then
		[[ $EUID -eq 0 ]] || die "must run as root" "Re-run with sudo."
		purge_proxmox_token
		return 0
	fi

	check_host
	detect_environment
	resolve_options
	setup_http
	if [[ $EXISTING_ENROLLED -eq 1 && $REENROLL -eq 0 ]]; then
		info "Existing enrollment found: upgrading in place."
	fi
	if [[ $TOKEN_IN_ARGV -eq 1 ]]; then
		warn "--token is visible to other local users in the process list (and in sudo's log): prefer the dashboard's command or INFRADASH_ENROLL_TOKEN"
	fi
	if [[ $PVE_DETECTED -eq 1 ]] && proxmox_wanted; then
		info "Proxmox VE detected: the agent will use a read-only API token."
	fi

	step_preflight
	step_download
	step_user
	step_docker
	step_enroll
	step_proxmox
	step_settings
	step_config
	step_service
	step_verify
	step_summary
}

main "$@"
