package steps

import (
	"context"
	"fmt"
)

func userStep() Step {
	return Step{
		ID:     StepUser,
		Title:  "System user",
		Weight: 1,
		Describe: func(*Context) string {
			return "Create the unprivileged system user " + ServiceUser + " (no shell, no home)"
		},
		Run: runUser,
	}
}

func runUser(ctx context.Context, c *Context) error {
	acc := c.accounts()
	_, groupOK, err := acc.Group(ctx, ServiceGroup)
	if err != nil {
		return err
	}
	_, userOK, err := acc.User(ctx, ServiceUser)
	if err != nil {
		return err
	}
	if userOK && groupOK {
		c.Note("already exists")
		return nil
	}
	if !groupOK {
		if _, err := c.Exec(ctx, Command{Path: "groupadd", Args: []string{"--system", ServiceGroup}}); err != nil {
			return WithHint(fmt.Errorf("create group %s: %w", ServiceGroup, err),
				"groupadd is part of the 'passwd' (Debian/Ubuntu) or 'shadow-utils' (RHEL) package.")
		}
	}
	if !userOK {
		args := []string{
			"--system", "--no-create-home",
			"--home-dir", "/nonexistent",
			"--shell", nologinShell(c),
			"--gid", ServiceGroup,
			"--comment", "InfraDash agent",
			ServiceUser,
		}
		if _, err := c.Exec(ctx, Command{Path: "useradd", Args: args}); err != nil {
			return WithHint(fmt.Errorf("create user %s: %w", ServiceUser, err),
				"useradd is part of the 'passwd' (Debian/Ubuntu) or 'shadow-utils' (RHEL) package.")
		}
	}
	c.Note("created")
	return nil
}

// nologinShell returns the first nologin-style shell present on the host.
func nologinShell(c *Context) string {
	for _, sh := range c.Paths.NologinShells {
		if _, err := c.Sys.FS.Stat(sh); err == nil {
			return sh
		}
	}
	return "/usr/sbin/nologin"
}
