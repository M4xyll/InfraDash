package steps

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
)

func configStep() Step {
	return Step{
		ID:     StepConfig,
		Title:  "Secure configuration",
		Weight: 0.5,
		Describe: func(c *Context) string {
			return "Restrict " + c.Paths.Config + " to root:" + ServiceGroup + " 0640 (the agent can read it, never modify it)"
		},
		Run: runConfig,
	}
}

// runConfig applies ownership and modes to the config and state paths.
// It runs on every install so a re-run also repairs drifted permissions.
func runConfig(ctx context.Context, c *Context) error {
	if _, err := c.Sys.FS.Stat(c.Paths.Config); errors.Is(err, fs.ErrNotExist) {
		return Hintf("Re-run with --reenroll and a new token to recreate it.", "config file %s is missing", c.Paths.Config)
	}
	acc := c.accounts()
	grp, ok, err := acc.Group(ctx, ServiceGroup)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("group %s not found", ServiceGroup)
	}
	usr, ok, err := acc.User(ctx, ServiceUser)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("user %s not found", ServiceUser)
	}

	type target struct {
		path     string
		uid, gid int
		mode     fs.FileMode
	}
	targets := []target{
		{c.Paths.ConfigDir, 0, grp.ID, 0o750},
		{c.Paths.Config, 0, grp.ID, 0o640},
	}
	if err := c.Sys.FS.MkdirAll(c.Paths.StateDir, 0o750); err != nil {
		return err
	}
	targets = append(targets, target{c.Paths.StateDir, usr.ID, grp.ID, 0o750})
	for _, t := range targets {
		if err := c.Sys.FS.Chown(t.path, t.uid, t.gid); err != nil {
			return fmt.Errorf("chown %s: %w", t.path, err)
		}
		if err := c.Sys.FS.Chmod(t.path, t.mode); err != nil {
			return fmt.Errorf("chmod %s: %w", t.path, err)
		}
		c.Logf("%s → %d:%d %04o", t.path, t.uid, t.gid, t.mode)
	}
	c.Note("root:%s 0640", ServiceGroup)
	return nil
}
