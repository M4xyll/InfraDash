package seed

// roleSpec is the typical behaviour of a workload: its daily load curve and
// the Docker containers it runs (when its host has the Docker collector).
type roleSpec struct {
	cpuBase, cpuPeak float64 // percent
	memBase, memPeak float64 // used fraction
	rxMbps, txMbps   float64 // traffic at the daily peak
	trough           float64 // traffic at the trough, fraction of the peak
	peakHour         float64 // UTC
	weekend          float64
	bursty           float64
	containers       []containerSpec
}

// containerSpec is a container of a role.
type containerSpec struct {
	name, image string
	ports       []string
	cpu         float64 // typical percent of one core
	memMiB      int
	mbps        float64
	state       string // "" = running
}

// roles indexes the workload catalog by name.
var roles = map[string]roleSpec{
	"hypervisor": {cpuBase: 14, cpuPeak: 46, memBase: 0.55, memPeak: 0.68, trough: 0.3, peakHour: 19, weekend: 1},
	"vps-host":   {cpuBase: 18, cpuPeak: 52, memBase: 0.62, memPeak: 0.74, rxMbps: 60, txMbps: 80, trough: 0.35, peakHour: 19, weekend: 1},
	"web": {cpuBase: 6, cpuPeak: 42, memBase: 0.42, memPeak: 0.61, rxMbps: 110, txMbps: 620, trough: 0.12, peakHour: 19.5, weekend: 1.15,
		containers: []containerSpec{
			{name: "nginx", image: "nginx:1.27-alpine", ports: []string{"0.0.0.0:443->443/tcp", "0.0.0.0:80->80/tcp"}, cpu: 9, memMiB: 48, mbps: 300},
			{name: "php-fpm", image: "php:8.3-fpm-alpine", cpu: 38, memMiB: 640, mbps: 40},
			{name: "shop-worker", image: "ghcr.io/acme/shop-worker:2.14.1", cpu: 12, memMiB: 380, mbps: 8},
			{name: "node-exporter", image: "prom/node-exporter:v1.8.2", ports: []string{"0.0.0.0:9100->9100/tcp"}, cpu: 0.4, memMiB: 18, mbps: 0.2},
		}},
	"db":         {cpuBase: 12, cpuPeak: 58, memBase: 0.80, memPeak: 0.86, rxMbps: 180, txMbps: 260, trough: 0.2, peakHour: 14, weekend: 0.85},
	"cache":      {cpuBase: 4, cpuPeak: 22, memBase: 0.58, memPeak: 0.66, rxMbps: 140, txMbps: 230, trough: 0.15, peakHour: 19.5, weekend: 1.1},
	"k8s-master": {cpuBase: 9, cpuPeak: 24, memBase: 0.48, memPeak: 0.57, rxMbps: 18, txMbps: 22, trough: 0.6, peakHour: 14, weekend: 0.9},
	"k8s-worker": {cpuBase: 18, cpuPeak: 71, memBase: 0.58, memPeak: 0.79, rxMbps: 160, txMbps: 240, trough: 0.2, peakHour: 15, weekend: 0.8},
	"vpn":        {cpuBase: 1, cpuPeak: 9, memBase: 0.30, memPeak: 0.36, rxMbps: 30, txMbps: 45, trough: 0.05, peakHour: 9, weekend: 0.25},
	"dns":        {cpuBase: 1, cpuPeak: 4, memBase: 0.25, memPeak: 0.28, rxMbps: 4, txMbps: 7, trough: 0.3, peakHour: 18, weekend: 1},
	"app":        {cpuBase: 4, cpuPeak: 33, memBase: 0.50, memPeak: 0.66, rxMbps: 18, txMbps: 46, trough: 0.04, peakHour: 9.5, weekend: 0.3},
	"storage": {cpuBase: 4, cpuPeak: 19, memBase: 0.40, memPeak: 0.52, rxMbps: 420, txMbps: 280, trough: 0.15, peakHour: 2, weekend: 1,
		containers: []containerSpec{
			{name: "minio", image: "quay.io/minio/minio:RELEASE.2024-09-13T20-26-02Z", ports: []string{"0.0.0.0:9000->9000/tcp", "0.0.0.0:9001->9001/tcp"}, cpu: 22, memMiB: 2400, mbps: 380},
			{name: "mc-mirror", image: "quay.io/minio/mc:RELEASE.2024-09-16T17-43-14Z", cpu: 4, memMiB: 96, mbps: 90},
		}},
	"mon": {cpuBase: 14, cpuPeak: 28, memBase: 0.62, memPeak: 0.70, rxMbps: 38, txMbps: 9, trough: 0.8, peakHour: 14, weekend: 1,
		containers: []containerSpec{
			{name: "prometheus", image: "prom/prometheus:v2.54.1", ports: []string{"127.0.0.1:9090->9090/tcp"}, cpu: 35, memMiB: 5200, mbps: 30},
			{name: "grafana", image: "grafana/grafana:11.2.0", ports: []string{"0.0.0.0:3000->3000/tcp"}, cpu: 3, memMiB: 210, mbps: 2},
			{name: "alertmanager", image: "prom/alertmanager:v0.27.0", cpu: 0.5, memMiB: 40, mbps: 0.1},
			{name: "loki", image: "grafana/loki:3.1.1", ports: []string{"127.0.0.1:3100->3100/tcp"}, cpu: 12, memMiB: 1800, mbps: 6},
			{name: "promtail", image: "grafana/promtail:3.1.1", cpu: 2, memMiB: 90, mbps: 1},
			{name: "blackbox-exporter", image: "prom/blackbox-exporter:v0.25.0", cpu: 0.6, memMiB: 24, mbps: 0.4},
		}},
	"mail": {cpuBase: 5, cpuPeak: 21, memBase: 0.66, memPeak: 0.74, rxMbps: 28, txMbps: 19, trough: 0.2, peakHour: 9, weekend: 0.5,
		containers: []containerSpec{
			{name: "postfix-mailcow", image: "ghcr.io/mailcow/postfix:1.80", ports: []string{"0.0.0.0:25->25/tcp", "0.0.0.0:587->587/tcp"}, cpu: 3, memMiB: 160, mbps: 8, state: "restarting"},
			{name: "dovecot-mailcow", image: "ghcr.io/mailcow/dovecot:2.2", ports: []string{"0.0.0.0:993->993/tcp"}, cpu: 4, memMiB: 420, mbps: 6},
			{name: "rspamd-mailcow", image: "ghcr.io/mailcow/rspamd:1.98", cpu: 9, memMiB: 610, mbps: 2},
			{name: "sogo-mailcow", image: "ghcr.io/mailcow/sogo:1.127", cpu: 2, memMiB: 380, mbps: 2},
			{name: "nginx-mailcow", image: "ghcr.io/mailcow/nginx:1.03", ports: []string{"0.0.0.0:443->443/tcp"}, cpu: 1, memMiB: 40, mbps: 3},
			{name: "mysql-mailcow", image: "mariadb:10.11", cpu: 3, memMiB: 720, mbps: 1},
			{name: "redis-mailcow", image: "redis:7.4-alpine", cpu: 1, memMiB: 60, mbps: 1},
			{name: "clamd-mailcow", image: "ghcr.io/mailcow/clamd:1.66", cpu: 2, memMiB: 1300, mbps: 0.5},
			{name: "unbound-mailcow", image: "ghcr.io/mailcow/unbound:1.23", cpu: 0.5, memMiB: 50, mbps: 0.5},
			{name: "acme-mailcow", image: "ghcr.io/mailcow/acme:1.90", cpu: 0.1, memMiB: 20, mbps: 0.1},
		}},
	"git": {cpuBase: 4, cpuPeak: 29, memBase: 0.52, memPeak: 0.63, rxMbps: 22, txMbps: 85, trough: 0.05, peakHour: 10.5, weekend: 0.4,
		containers: []containerSpec{
			{name: "gitea", image: "gitea/gitea:1.22.2", ports: []string{"0.0.0.0:3000->3000/tcp", "0.0.0.0:2222->22/tcp"}, cpu: 14, memMiB: 520, mbps: 60},
			{name: "gitea-db", image: "postgres:16.4-alpine", cpu: 6, memMiB: 900, mbps: 5},
			{name: "act-runner", image: "gitea/act_runner:0.2.11", cpu: 8, memMiB: 150, mbps: 10},
		}},
	"ci": {cpuBase: 3, cpuPeak: 14, memBase: 0.25, memPeak: 0.45, rxMbps: 280, txMbps: 45, trough: 0.03, peakHour: 11, weekend: 0.2, bursty: 0.9,
		containers: []containerSpec{
			{name: "act-runner", image: "gitea/act_runner:0.2.11", cpu: 6, memMiB: 140, mbps: 20},
			{name: "docker-dind", image: "docker:27.2-dind", cpu: 60, memMiB: 3100, mbps: 180},
			{name: "buildkitd", image: "moby/buildkit:v0.16.0", cpu: 25, memMiB: 1200, mbps: 60},
		}},
	"edge": {cpuBase: 9, cpuPeak: 54, memBase: 0.30, memPeak: 0.42, rxMbps: 780, txMbps: 2350, trough: 0.12, peakHour: 19.5, weekend: 1.1,
		containers: []containerSpec{
			{name: "traefik", image: "traefik:v3.1.4", ports: []string{"0.0.0.0:443->443/tcp", "0.0.0.0:80->80/tcp"}, cpu: 85, memMiB: 410, mbps: 1800},
			{name: "crowdsec", image: "crowdsecurity/crowdsec:v1.6.3", cpu: 12, memMiB: 260, mbps: 3},
			{name: "crowdsec-bouncer", image: "fbonalair/traefik-crowdsec-bouncer:0.5.0", cpu: 2, memMiB: 30, mbps: 1},
			{name: "haproxy", image: "haproxy:3.0-alpine", ports: []string{"0.0.0.0:8404->8404/tcp"}, cpu: 18, memMiB: 120, mbps: 400},
			{name: "node-exporter", image: "prom/node-exporter:v1.8.2", cpu: 0.3, memMiB: 18, mbps: 0.2},
		}},
	"backup":  {cpuBase: 3, cpuPeak: 38, memBase: 0.35, memPeak: 0.62, rxMbps: 1150, txMbps: 90, trough: 0.03, peakHour: 2, weekend: 1},
	"search":  {cpuBase: 18, cpuPeak: 49, memBase: 0.78, memPeak: 0.84, rxMbps: 95, txMbps: 62, trough: 0.3, peakHour: 14, weekend: 0.7},
	"queue":   {cpuBase: 9, cpuPeak: 34, memBase: 0.64, memPeak: 0.71, rxMbps: 240, txMbps: 255, trough: 0.25, peakHour: 15, weekend: 0.8},
	"chat":    {cpuBase: 3, cpuPeak: 18, memBase: 0.55, memPeak: 0.62, rxMbps: 25, txMbps: 40, trough: 0.1, peakHour: 10, weekend: 0.4},
	"video":   {cpuBase: 2, cpuPeak: 41, memBase: 0.30, memPeak: 0.48, rxMbps: 70, txMbps: 140, trough: 0.02, peakHour: 10, weekend: 0.15},
	"home":    {cpuBase: 2, cpuPeak: 7, memBase: 0.45, memPeak: 0.5, rxMbps: 3, txMbps: 2, trough: 0.4, peakHour: 18, weekend: 1.2},
	"media":   {cpuBase: 2, cpuPeak: 36, memBase: 0.30, memPeak: 0.42, rxMbps: 8, txMbps: 95, trough: 0.03, peakHour: 20.5, weekend: 1.4},
	"homelab": {cpuBase: 4, cpuPeak: 18, memBase: 0.52, memPeak: 0.6, rxMbps: 12, txMbps: 9, trough: 0.3, peakHour: 19, weekend: 1.2},
	"nas": {cpuBase: 3, cpuPeak: 16, memBase: 0.70, memPeak: 0.78, rxMbps: 60, txMbps: 30, trough: 0.1, peakHour: 3, weekend: 1.2,
		containers: []containerSpec{
			{name: "immich-server", image: "ghcr.io/immich-app/immich-server:v1.115.0", ports: []string{"0.0.0.0:2283->2283/tcp"}, cpu: 6, memMiB: 780, mbps: 6},
			{name: "immich-machine-learning", image: "ghcr.io/immich-app/immich-machine-learning:v1.115.0", cpu: 14, memMiB: 1900, mbps: 0.5},
			{name: "immich-postgres", image: "tensorchord/pgvecto-rs:pg16-v0.2.0", cpu: 2, memMiB: 310, mbps: 1},
			{name: "immich-redis", image: "redis:7.4-alpine", cpu: 0.4, memMiB: 12, mbps: 0.2},
			{name: "syncthing", image: "syncthing/syncthing:1.27", ports: []string{"0.0.0.0:8384->8384/tcp"}, cpu: 3, memMiB: 140, mbps: 9},
		}},
	"iot": {cpuBase: 3, cpuPeak: 8, memBase: 0.48, memPeak: 0.55, rxMbps: 1, txMbps: 1, trough: 0.5, peakHour: 18, weekend: 1,
		containers: []containerSpec{
			{name: "mosquitto", image: "eclipse-mosquitto:2.0.18", ports: []string{"0.0.0.0:1883->1883/tcp"}, cpu: 0.5, memMiB: 9, mbps: 0.1},
			{name: "zigbee2mqtt", image: "koenkk/zigbee2mqtt:1.40.1", cpu: 2, memMiB: 140, mbps: 0.1},
			{name: "node-red", image: "nodered/node-red:4.0.3", ports: []string{"0.0.0.0:1880->1880/tcp"}, cpu: 1, memMiB: 120, mbps: 0.1},
			{name: "uptime-kuma", image: "louislam/uptime-kuma:1.23.14", ports: []string{"0.0.0.0:3001->3001/tcp"}, cpu: 2, memMiB: 110, mbps: 0.3},
			{name: "esphome", image: "ghcr.io/esphome/esphome:2024.9.1", cpu: 0.2, memMiB: 90, mbps: 0, state: "exited"},
		}},
	"dbtools": {cpuBase: 15, cpuPeak: 55, memBase: 0.82, memPeak: 0.88, rxMbps: 210, txMbps: 330, trough: 0.2, peakHour: 14, weekend: 0.85,
		containers: []containerSpec{
			{name: "pgbouncer", image: "bitnami/pgbouncer:1.23.1", ports: []string{"0.0.0.0:6432->6432/tcp"}, cpu: 8, memMiB: 40, mbps: 120},
			{name: "postgres-exporter", image: "quay.io/prometheuscommunity/postgres-exporter:v0.15.0", cpu: 1, memMiB: 30, mbps: 0.3},
		}},
	"shop": {cpuBase: 5, cpuPeak: 46, memBase: 0.55, memPeak: 0.72, rxMbps: 14, txMbps: 70, trough: 0.08, peakHour: 19.5, weekend: 1.3,
		containers: []containerSpec{
			{name: "wordpress", image: "wordpress:6.6-php8.2-apache", ports: []string{"0.0.0.0:443->443/tcp"}, cpu: 35, memMiB: 520, mbps: 60},
			{name: "mariadb", image: "mariadb:11.4", cpu: 9, memMiB: 610, mbps: 4},
			{name: "redis", image: "redis:7.4-alpine", cpu: 1, memMiB: 35, mbps: 2},
		}},
	"generic": {cpuBase: 4, cpuPeak: 30, memBase: 0.45, memPeak: 0.6, rxMbps: 25, txMbps: 60, trough: 0.15, peakHour: 18, weekend: 0.9},
	"dev":     {cpuBase: 2, cpuPeak: 25, memBase: 0.3, memPeak: 0.5, rxMbps: 5, txMbps: 3, trough: 0.02, peakHour: 15, weekend: 0.2},
}

// role returns a role by name (generic when unknown).
func role(name string) roleSpec {
	if r, ok := roles[name]; ok {
		return r
	}
	return roles["generic"]
}
