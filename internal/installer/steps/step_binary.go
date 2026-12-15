package steps

import (
	"context"
	"errors"
)

func installBinaryStep() Step {
	return Step{
		ID:     StepInstallBinary,
		Title:  "Install binary",
		Weight: 1,
		Describe: func(c *Context) string {
			return "Install it atomically to " + c.Paths.Binary + " (root-owned, 0755)"
		},
		Skip:        func(c *Context) bool { return c.UpToDate },
		SkipMessage: func(*Context) string { return "already up to date" },
		Run:         runInstallBinary,
	}
}

// runInstallBinary sets ownership/mode on the verified temporary file, then
// renames it over the target: readers see either the old or the new binary,
// never a partial one, and a running agent keeps its old inode.
func runInstallBinary(_ context.Context, c *Context) error {
	tmp := c.DownloadPath
	if tmp == "" {
		return errors.New("no verified download to install")
	}
	if err := c.Sys.FS.Chown(tmp, 0, 0); err != nil {
		return err
	}
	if err := c.Sys.FS.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := c.Sys.FS.Rename(tmp, c.Paths.Binary); err != nil {
		return err
	}
	c.DownloadPath = ""
	c.BinaryChanged = true
	c.Result.Upgraded = c.Env.Existing.Binary
	c.Logf("installed %s", c.Paths.Binary)
	if c.Env.Existing.Binary {
		c.Note("upgraded")
	}
	return nil
}
