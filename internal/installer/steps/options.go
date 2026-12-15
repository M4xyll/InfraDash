package steps

import (
	"errors"
	"fmt"
	"strings"
)

// Choice is the answer to an optional feature question (Docker access,
// Proxmox integration). Docker accepts yes|no|ask, Proxmox yes|no|auto.
type Choice string

// Accepted choices.
const (
	ChoiceYes  Choice = "yes"
	ChoiceNo   Choice = "no"
	ChoiceAsk  Choice = "ask"
	ChoiceAuto Choice = "auto"
)

// ParseDockerChoice parses the --docker flag (yes|no|ask, true/false accepted).
func ParseDockerChoice(s string) (Choice, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "ask":
		return ChoiceAsk, nil
	case "yes", "y", "true", "1":
		return ChoiceYes, nil
	case "no", "n", "false", "0":
		return ChoiceNo, nil
	}
	return "", fmt.Errorf("invalid --docker value %q (expected yes, no or ask)", s)
}

// ParseProxmoxChoice parses the --proxmox flag (yes|no|auto, true/false accepted).
func ParseProxmoxChoice(s string) (Choice, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return ChoiceAuto, nil
	case "yes", "y", "true", "1":
		return ChoiceYes, nil
	case "no", "n", "false", "0":
		return ChoiceNo, nil
	}
	return "", fmt.Errorf("invalid --proxmox value %q (expected yes, no or auto)", s)
}

// Mode is the flow the engine runs.
type Mode int

// Engine flows.
const (
	// ModeInstall installs or upgrades the agent (idempotent).
	ModeInstall Mode = iota
	// ModeUninstall removes the agent (and the Proxmox token when requested).
	ModeUninstall
	// ModePurgeToken only removes the Proxmox API token created for the agent.
	ModePurgeToken
)

// String returns a human label for the mode.
func (m Mode) String() string {
	switch m {
	case ModeUninstall:
		return "uninstall"
	case ModePurgeToken:
		return "purge-proxmox-token"
	default:
		return "install"
	}
}

// Options are the user-facing settings of an installation, one field per
// command-line flag shared by install.sh and infradash-installer.
type Options struct {
	ServerURL         string
	Token             Secret // enrollment token (ide_…); never logged
	Name              string // optional asset display name
	Docker            Choice // yes|no|ask; UIs resolve "ask" before running
	Proxmox           Choice // yes|no|auto
	InsecureHTTP      bool
	TLSFingerprint    string
	Uninstall         bool
	PurgeProxmoxToken bool
	Reenroll          bool
	Yes               bool // non-interactive: accept defaults, never prompt
}

// Mode derives the engine flow from the flags.
func (o Options) Mode() Mode {
	switch {
	case o.Uninstall:
		return ModeUninstall
	case o.PurgeProxmoxToken:
		return ModePurgeToken
	default:
		return ModeInstall
	}
}

// Normalized returns a copy with defaults applied and free-form values
// trimmed. It never fails: validation is done by [Options.Validate].
func (o Options) Normalized() Options {
	o.ServerURL = strings.TrimRight(strings.TrimSpace(o.ServerURL), "/")
	o.Token = Secret(strings.TrimSpace(string(o.Token)))
	o.Name = strings.TrimSpace(o.Name)
	o.TLSFingerprint = strings.TrimSpace(o.TLSFingerprint)
	if o.Docker == "" {
		o.Docker = ChoiceAsk
	}
	if o.Proxmox == "" {
		o.Proxmox = ChoiceAuto
	}
	return o
}

// FieldError reports an invalid option, keyed by flag name so both UIs can
// attach the message to the right input.
type FieldError struct {
	Field   string // flag name without dashes: server, token, name, tls-fingerprint
	Message string
}

// Error implements error.
func (e *FieldError) Error() string { return "--" + e.Field + ": " + e.Message }

// Validate checks the options for the given flow. needToken is false when an
// existing enrollment is kept (re-run without --reenroll): the server URL is
// still required to download the binary but no token is.
func (o Options) Validate(needToken bool) error {
	if o.Mode() != ModeInstall {
		return nil
	}
	var errs []error
	if err := ValidateServerURL(o.ServerURL, o.InsecureHTTP); err != nil {
		errs = append(errs, &FieldError{Field: "server", Message: err.Error()})
	}
	if needToken {
		if err := ValidateEnrollToken(o.Token.Reveal()); err != nil {
			errs = append(errs, &FieldError{Field: "token", Message: err.Error()})
		}
	}
	if err := ValidateName(o.Name); err != nil {
		errs = append(errs, &FieldError{Field: "name", Message: err.Error()})
	}
	if o.TLSFingerprint != "" {
		if _, err := NormalizeFingerprint(o.TLSFingerprint); err != nil {
			errs = append(errs, &FieldError{Field: "tls-fingerprint", Message: err.Error()})
		}
	}
	if o.Docker != ChoiceYes && o.Docker != ChoiceNo && o.Docker != ChoiceAsk {
		errs = append(errs, &FieldError{Field: "docker", Message: "expected yes, no or ask"})
	}
	if o.Proxmox != ChoiceYes && o.Proxmox != ChoiceNo && o.Proxmox != ChoiceAuto {
		errs = append(errs, &FieldError{Field: "proxmox", Message: "expected yes, no or auto"})
	}
	return errors.Join(errs...)
}

// FieldErrors flattens an error returned by [Options.Validate].
func FieldErrors(err error) []*FieldError {
	var out []*FieldError
	var walk func(error)
	walk = func(e error) {
		if e == nil {
			return
		}
		if fe, ok := e.(*FieldError); ok {
			out = append(out, fe)
			return
		}
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, inner := range j.Unwrap() {
				walk(inner)
			}
			return
		}
		var fe *FieldError
		if errors.As(e, &fe) {
			out = append(out, fe)
		}
	}
	walk(err)
	return out
}
