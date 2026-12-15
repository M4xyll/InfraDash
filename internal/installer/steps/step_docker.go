package steps

import (
	"context"
	"fmt"
)

// DockerWarning explains why Docker access is opt-in.
const DockerWarning = "Members of the docker group are root-equivalent: the agent could control every container on this host."

func dockerStep() Step {
	return Step{
		ID:     StepDocker,
		Title:  "Docker access",
		Weight: 1,
		Describe: func(c *Context) string {
			switch {
			case c.DockerWanted():
				return "Add " + ServiceUser + " to the " + c.DockerGroup() + " group to inventory containers (root-equivalent)"
			case c.Env.Docker.Socket:
				return "Do not grant Docker access (container inventory disabled)"
			default:
				return "Docker not detected: nothing to do"
			}
		},
		Skip:        func(c *Context) bool { return !c.Env.Docker.Socket },
		SkipMessage: func(*Context) string { return "Docker not detected" },
		Run:         runDocker,
	}
}

// runDocker converges group membership to the user's choice. Membership is
// also revoked when access is declined on a re-run, because systemd grants
// every group the user belongs to, not only SupplementaryGroups=.
func runDocker(ctx context.Context, c *Context) error {
	group := c.DockerGroup()
	g, found, err := c.accounts().Group(ctx, group)
	if err != nil {
		return err
	}
	member := found && g.HasMember(ServiceUser)

	if !c.DockerWanted() {
		if member {
			if _, err := c.Exec(ctx, Command{Path: "gpasswd", Args: []string{"-d", ServiceUser, group}}); err != nil {
				return fmt.Errorf("revoke Docker access: %w", err)
			}
			c.Note("access revoked")
			return nil
		}
		c.Note("not granted")
		return nil
	}

	if !found {
		return Hintf("Check that Docker is installed and its socket is owned by a group, or re-run with --docker no.",
			"group %q owning the Docker socket does not exist", group)
	}
	if !member {
		if _, err := c.Exec(ctx, Command{Path: "usermod", Args: []string{"-aG", group, ServiceUser}}); err != nil {
			return fmt.Errorf("grant Docker access: %w", err)
		}
	}
	c.DockerGranted = true
	c.Result.DockerAccess = true
	c.Warnf("Docker access granted. %s Revoke it anytime by re-running with --docker no.", DockerWarning)
	c.Note("granted (%s group)", group)
	return nil
}
