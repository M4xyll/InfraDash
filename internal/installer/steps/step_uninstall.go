package steps

import (
	"context"
	"fmt"
)

func stopServiceStep() Step {
	return Step{
		ID:          StepStopService,
		Title:       "Stop service",
		Weight:      1,
		Describe:    func(*Context) string { return "Stop and disable " + UnitName },
		Skip:        func(c *Context) bool { return !c.Env.Systemd || !c.Env.Existing.Unit },
		SkipMessage: func(*Context) string { return "no service installed" },
		Run: func(ctx context.Context, c *Context) error {
			if _, err := c.Exec(ctx, Command{Path: "systemctl", Args: []string{"disable", "--now", UnitName}}); err != nil && !notFound(err) {
				return systemdError(err)
			}
			c.Note("stopped & disabled")
			return nil
		},
	}
}

func removeFilesStep() Step {
	return Step{
		ID:     StepRemoveFiles,
		Title:  "Remove files",
		Weight: 1,
		Describe: func(c *Context) string {
			return "Delete the binary, unit, configuration (" + c.Paths.ConfigDir + ") and state (" + c.Paths.StateDir + ")"
		},
		Run: runRemoveFiles,
	}
}

func runRemoveFiles(ctx context.Context, c *Context) error {
	removed := 0
	for _, p := range []string{c.Paths.Unit, c.Paths.Binary} {
		if _, err := c.Sys.FS.Stat(p); err == nil {
			if err := c.Sys.FS.Remove(p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
			c.Logf("removed %s", p)
			removed++
		}
	}
	for _, d := range []string{c.Paths.ConfigDir, c.Paths.StateDir} {
		if _, err := c.Sys.FS.Stat(d); err == nil {
			if err := c.Sys.FS.RemoveAll(d); err != nil {
				return fmt.Errorf("remove %s: %w", d, err)
			}
			c.Logf("removed %s", d)
			removed++
		}
	}
	if c.Env.Systemd && c.Env.Existing.Unit {
		if _, err := c.Exec(ctx, Command{Path: "systemctl", Args: []string{"daemon-reload"}}); err != nil {
			c.Logf("daemon-reload: %v", err)
		}
	}
	if removed == 0 {
		c.Note("nothing to remove")
	} else {
		c.Note("%d item(s) removed", removed)
	}
	return nil
}

func removeUserStep() Step {
	return Step{
		ID:       StepRemoveUser,
		Title:    "Remove system user",
		Weight:   1,
		Describe: func(*Context) string { return "Delete the system user and group " + ServiceUser },
		Run: func(ctx context.Context, c *Context) error {
			acc := c.accounts()
			did := false
			if _, ok, _ := acc.User(ctx, ServiceUser); ok {
				if _, err := c.Exec(ctx, Command{Path: "userdel", Args: []string{ServiceUser}}); err != nil && !notFound(err) {
					return fmt.Errorf("remove user: %w", err)
				}
				did = true
			}
			// userdel usually removes the user's private group; clean up if not.
			if _, ok, _ := acc.Group(ctx, ServiceGroup); ok {
				if _, err := c.Exec(ctx, Command{Path: "groupdel", Args: []string{ServiceGroup}}); err != nil && !notFound(err) {
					return fmt.Errorf("remove group: %w", err)
				}
				did = true
			}
			if did {
				c.Note("removed")
			} else {
				c.Note("not present")
			}
			return nil
		},
	}
}

func uninstallSummaryStep() Step {
	return Step{
		ID:       StepUninstallSummary,
		Title:    "Summary",
		Weight:   0.5,
		Describe: func(*Context) string { return "Remind you to revoke the agent in the dashboard" },
		Run: func(_ context.Context, c *Context) error {
			c.Result.AgentID = c.Env.Existing.AgentID
			c.Result.AssetID = c.Env.Existing.AssetID
			c.Result.ServerURL = c.Env.Existing.ServerURL
			c.Result.DashboardURL = DashboardURL(c.Env.Existing.ServerURL, c.Env.Existing.AssetID)
			return nil
		},
	}
}
