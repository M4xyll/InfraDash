package steps

import (
	"context"
	"fmt"
	"strings"
)

func enrollStep() Step {
	return Step{
		ID:     StepEnroll,
		Title:  "Enroll with server",
		Weight: 2,
		Describe: func(c *Context) string {
			if !c.NeedsEnrollment() {
				return "Keep the existing enrollment (use --reenroll to replace it)"
			}
			name := c.Options.Name
			if name == "" {
				name = c.Env.Hostname
			}
			return fmt.Sprintf("Enroll this host as “%s” with your one-time token", name)
		},
		Skip:        func(c *Context) bool { return !c.NeedsEnrollment() },
		SkipMessage: func(*Context) string { return "existing enrollment kept" },
		Run:         runEnroll,
	}
}

// EnrollArgs builds the agent's "enroll" argv. It never contains secrets:
// the enrollment token travels through the environment (see EnrollEnv).
// The Proxmox token is not part of the enrollment: it is created after it
// succeeded and written by the settings step.
func EnrollArgs(c *Context) []string {
	o := c.Options
	args := []string{"enroll", "--server", o.ServerURL, "--config", c.Paths.Config}
	if o.Name != "" {
		args = append(args, "--name", o.Name)
	}
	args = append(args, fmt.Sprintf("--docker=%t", c.DockerGranted))
	if o.Proxmox == ChoiceNo {
		args = append(args, "--proxmox=false")
	} else {
		args = append(args, "--proxmox=auto")
	}
	if o.InsecureHTTP {
		args = append(args, "--insecure-http")
	}
	if o.TLSFingerprint != "" {
		args = append(args, "--tls-fingerprint", o.TLSFingerprint)
	}
	// --force: explicit re-enrollment, or a leftover config without credentials.
	if o.Reenroll || (c.Env.Existing.Config && !c.Env.Existing.Enrolled) {
		args = append(args, "--force")
	}
	return args
}

// EnrollEnv returns the secret-bearing environment for "enroll".
func EnrollEnv(c *Context) []string {
	return []string{EnvEnrollToken + "=" + c.Options.Token.Reveal()}
}

func runEnroll(ctx context.Context, c *Context) error {
	if err := prepareConfigDir(ctx, c); err != nil {
		return err
	}
	c.Progress(-1, "Exchanging the enrollment token for an agent secret")
	var output strings.Builder
	_, err := c.Exec(ctx, Command{
		Path: c.Paths.Binary,
		Args: EnrollArgs(c),
		Env:  EnrollEnv(c),
		OnLine: func(line string) {
			if output.Len() < 64<<10 {
				output.WriteString(line)
				output.WriteByte('\n')
			}
		},
	})
	if err != nil {
		return enrollError(err, output.String())
	}
	c.EnrolledNow = true
	c.Result.Enrolled = true
	c.Note("enrolled")
	return nil
}

// prepareConfigDir creates the configuration directory (root:group 0750)
// before the agent writes its config file into it.
func prepareConfigDir(ctx context.Context, c *Context) error {
	grp, ok, err := c.accounts().Group(ctx, ServiceGroup)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("group %s not found", ServiceGroup)
	}
	dir := c.Paths.ConfigDir
	if err := c.Sys.FS.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := c.Sys.FS.Chown(dir, 0, grp.ID); err != nil {
		return fmt.Errorf("chown %s: %w", dir, err)
	}
	if err := c.Sys.FS.Chmod(dir, 0o750); err != nil {
		return fmt.Errorf("chmod %s: %w", dir, err)
	}
	return nil
}

// enrollError maps the agent's failure output to a remediation hint.
func enrollError(err error, output string) error {
	s := strings.ToLower(output + " " + err.Error())
	switch {
	case strings.Contains(s, "invalid_token") || strings.Contains(s, "401"):
		return WithHint(fmt.Errorf("the server rejected the enrollment token"),
			"Tokens are single-use and expire (24 h by default). Create a new one in the dashboard: Agents → Add agent.")
	case strings.Contains(s, "conflict") || strings.Contains(s, "409"):
		return WithHint(fmt.Errorf("this asset already has an active agent"),
			"Revoke the existing agent in the dashboard (Agents) or use a token bound to another asset.")
	case strings.Contains(s, "rate_limited") || strings.Contains(s, "429"):
		return WithHint(fmt.Errorf("too many enrollment attempts"), "Wait a minute and retry.")
	case strings.Contains(s, "unsupported_protocol") || strings.Contains(s, "426"):
		return WithHint(fmt.Errorf("agent and server versions are incompatible"), "Upgrade the InfraDash server, then retry.")
	case strings.Contains(s, "already enrolled"):
		return WithHint(fmt.Errorf("the agent is already enrolled"), "Re-run with --reenroll to replace the existing enrollment.")
	}
	return WithHint(fmt.Errorf("enrollment failed: %w", err), "See the log for the agent's output.")
}
