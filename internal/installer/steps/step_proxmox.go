package steps

import (
	"context"
	"errors"
	"fmt"
)

func proxmoxStep() Step {
	return Step{
		ID:     StepProxmox,
		Title:  "Proxmox API token",
		Weight: 1,
		Describe: func(c *Context) string {
			switch {
			case !c.ProxmoxWanted():
				return "Proxmox integration disabled"
			case !c.ProxmoxNeedsToken():
				return "Keep the existing Proxmox API token and re-pin the node certificate"
			default:
				return "Create the read-only Proxmox API token " + ProxmoxTokenID + " (" + ProxmoxRole + ") and pin the node certificate"
			}
		},
		Skip: func(c *Context) bool { return !c.ProxmoxWanted() },
		SkipMessage: func(c *Context) string {
			switch {
			case c.Options.Proxmox == ChoiceNo:
				return "disabled"
			case c.Env.Proxmox.Detected:
				return "disabled earlier (use --proxmox yes to enable it)"
			}
			return "not a Proxmox node"
		},
		Run: runProxmox,
	}
}

// runProxmox runs after the enrollment step, so a failed --reenroll never
// reaches the token removal below while the running agent still uses that
// token. It (re)creates the token when the configuration has none to keep,
// and pins the certificate pveproxy serves now, so a re-run also re-pins a
// renewed certificate. The settings step writes the result to agent.yaml.
func runProxmox(ctx context.Context, c *Context) error {
	if !c.Env.Proxmox.Detected {
		return Hintf("Use --proxmox auto (default) on hosts that are not Proxmox nodes.",
			"--proxmox yes but Proxmox VE was not detected (/etc/pve, pveversion)")
	}
	cur := c.Env.Existing.Settings
	if !c.ProxmoxNeedsToken() && !cur.LocalProxmoxURL() {
		c.ProxmoxToken = &ProxmoxToken{ID: cur.ProxmoxTokenID, Custom: true}
		c.Result.Proxmox = true
		c.Note("custom endpoint %s kept", cur.ProxmoxURL)
		return nil
	}
	token := &ProxmoxToken{ID: cur.ProxmoxTokenID}
	// A kept token must still exist: an admin may have deleted it in Proxmox.
	if c.ProxmoxNeedsToken() || (cur.ProxmoxTokenID == ProxmoxTokenID && !tokenExists(ctx, c)) {
		secret, err := createToken(ctx, c)
		if err != nil {
			return err
		}
		token = &ProxmoxToken{ID: ProxmoxTokenID, Secret: Secret(secret)}
	}

	c.Progress(0.85, "Pinning node certificate")
	certPath := servedPVECert(c)
	pem, err := c.Sys.FS.ReadFile(certPath)
	if err != nil {
		return WithHint(fmt.Errorf("read %s: %w", certPath, err), "Check that the pve-cluster service is running (/etc/pve is mounted).")
	}
	token.Fingerprint, err = CertFingerprintPEM(pem)
	if err != nil {
		return fmt.Errorf("%s: %w", certPath, err)
	}
	c.ProxmoxToken = token
	c.Result.Proxmox = true
	if token.Secret != "" {
		c.Logf("token %s created, certificate %s (%s)", token.ID, token.Fingerprint, certPath)
		c.Note("%s", token.ID)
	} else {
		c.Logf("token %s kept, certificate %s (%s)", token.ID, token.Fingerprint, certPath)
		c.Note("%s kept", token.ID)
	}
	return nil
}

// createToken creates the user, its ACL and a fresh token, replacing a
// previous one, and returns the secret. The secret is read from pveum's JSON
// output, which is never logged, and only travels to the agent through
// INFRADASH_PROXMOX_TOKEN_SECRET.
func createToken(ctx context.Context, c *Context) (string, error) {
	c.Progress(0.1, "Creating user "+ProxmoxUser)
	_, err := c.Exec(ctx, Command{Path: "pveum", Args: []string{"user", "add", ProxmoxUser, "--comment", "InfraDash agent (read-only)"}})
	if err != nil && !alreadyExists(err) {
		return "", pveError("create Proxmox user", err)
	}

	c.Progress(0.35, "Granting "+ProxmoxRole+" on /")
	if _, err := c.Exec(ctx, Command{Path: "pveum", Args: []string{"aclmod", "/", "-user", ProxmoxUser, "-role", ProxmoxRole}}); err != nil {
		return "", pveError("grant "+ProxmoxRole, err)
	}

	c.Progress(0.55, "Creating API token")
	if tokenExists(ctx, c) {
		if _, err := c.Exec(ctx, Command{Path: "pveum", Args: []string{"user", "token", "remove", ProxmoxUser, ProxmoxTokenName}}); err != nil && !notFound(err) {
			return "", pveError("remove previous token", err)
		}
	}
	res, err := c.ExecQuiet(ctx, Command{Path: "pveum", Args: []string{
		"user", "token", "add", ProxmoxUser, ProxmoxTokenName, "--privsep", "0", "--output-format", "json",
	}})
	if err != nil {
		return "", pveError("create API token", err)
	}
	secret, err := ParseTokenSecret(res.Stdout)
	if err != nil {
		return "", err
	}
	c.AddSecret(secret)
	return secret, nil
}

// servedPVECert returns the certificate pveproxy serves on port 8006: the
// custom or ACME one (pveproxy-ssl.pem) when present, else the node's
// default certificate (pve-ssl.pem).
func servedPVECert(c *Context) string {
	if _, err := c.Sys.FS.Stat(c.Paths.PVEProxyCert); err == nil {
		return c.Paths.PVEProxyCert
	}
	return c.Paths.PVECert
}

func tokenExists(ctx context.Context, c *Context) bool {
	res, err := c.ExecQuiet(ctx, Command{Path: "pveum", Args: []string{"user", "token", "list", ProxmoxUser, "--output-format", "json"}})
	return err == nil && TokenListed(res.Stdout, ProxmoxTokenName)
}

func pveError(what string, err error) error {
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return WithHint(fmt.Errorf("%s: %w", what, err),
			"Run the installer on the Proxmox node itself, as root, with the cluster quorate (pvecm status).")
	}
	return fmt.Errorf("%s: %w", what, err)
}

func purgeTokenStep(standalone bool) Step {
	return Step{
		ID:     StepPurgeToken,
		Title:  "Remove Proxmox token",
		Weight: 1,
		Describe: func(*Context) string {
			return "Delete the Proxmox API token " + ProxmoxTokenID
		},
		Skip:        func(c *Context) bool { return !standalone && !c.Options.PurgeProxmoxToken },
		SkipMessage: func(*Context) string { return "kept (use --purge-proxmox-token to remove it)" },
		Run: func(ctx context.Context, c *Context) error {
			if !c.Env.Proxmox.Detected {
				if standalone {
					return Hintf("Run this on the Proxmox node where the agent was installed.", "Proxmox VE was not detected on this host")
				}
				c.Note("not a Proxmox node")
				return nil
			}
			_, err := c.Exec(ctx, Command{Path: "pveum", Args: []string{"user", "token", "remove", ProxmoxUser, ProxmoxTokenName}})
			if notFound(err) {
				c.Note("no token to remove")
				return nil
			}
			if err != nil {
				return pveError("remove API token", err)
			}
			c.Note("removed")
			return nil
		},
	}
}
