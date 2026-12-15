package seed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Credentials of the account the seeder signs in with.
type Credentials struct {
	Login, Password string
	// SetupToken completes the first-run setup of a fresh instance, creating
	// the Login account as administrator.
	SetupToken string
}

// Authenticate signs in (running the first-run setup when the instance has
// no user yet) and keeps the CSRF token for later requests.
func (c *Client) Authenticate(ctx context.Context, cred Credentials) (setupDone bool, err error) {
	var status struct {
		NeedsSetup bool `json:"needs_setup"`
	}
	if err := c.Do(ctx, http.MethodGet, "/setup/status", nil, &status); err != nil {
		return false, err
	}
	var me apiMe
	if status.NeedsSetup {
		if cred.SetupToken == "" {
			return false, errors.New("the instance needs its first-run setup: pass --setup-token (printed in the server logs)")
		}
		username, email := cred.Login, cred.Login
		if i := strings.IndexByte(cred.Login, '@'); i > 0 {
			username = cred.Login[:i]
		} else {
			email = cred.Login + "@" + demoDomain
		}
		err = c.Do(ctx, http.MethodPost, "/setup", map[string]string{
			"setup_token": cred.SetupToken, "email": email, "username": username, "display_name": "Demo Admin",
			"password": cred.Password, "instance_name": "InfraDash Demo", "locale": "en",
		}, &me)
		setupDone = true
	} else {
		var res struct {
			MFARequired bool   `json:"mfa_required"`
			Me          *apiMe `json:"me"`
		}
		err = c.Do(ctx, http.MethodPost, "/auth/login", map[string]string{"login": cred.Login, "password": cred.Password}, &res)
		if err == nil && (res.MFARequired || res.Me == nil) {
			return false, errors.New("this account has two-factor authentication: use an admin account without 2FA")
		}
		if err == nil {
			me = *res.Me
		}
	}
	if err != nil {
		return false, err
	}
	c.csrf = me.CSRFToken
	if !slices.Contains(me.Permissions, "*") {
		return setupDone, fmt.Errorf("account %q is not an administrator (the seeder creates users and tokens)", me.User.Username)
	}
	return setupDone, nil
}

// seedAccess creates the operator and viewer accounts and the kiosk token.
func (s *Seeder) seedAccess(ctx context.Context) error {
	roles, err := Items[apiNamed](ctx, s.C, "/roles")
	if err != nil {
		return err
	}
	for _, r := range roles {
		s.roles[r.Name] = r.ID
	}
	if s.St.UsersPassword == "" {
		s.St.UsersPassword = RandomSecret(20)
	}
	users, err := ListAll[apiUser](ctx, s.C, "/users")
	if err != nil {
		return err
	}
	for _, u := range s.P.Users {
		if slices.ContainsFunc(users, func(x apiUser) bool { return strings.EqualFold(x.Username, u.Username) }) {
			continue
		}
		if err := s.post(ctx, "/users", map[string]any{
			"email": u.Email, "username": u.Username, "display_name": u.DisplayName,
			"password": s.St.UsersPassword, "role_id": s.roles[u.Role],
		}, nil); err != nil {
			return err
		}
	}
	return s.ensureKioskToken(ctx)
}

const kioskTokenName = "Lobby TV (demo)"

func (s *Seeder) ensureKioskToken(ctx context.Context) error {
	tokens, err := Items[apiToken](ctx, s.C, "/tokens")
	if err != nil {
		return err
	}
	for _, t := range tokens {
		if t.Name == kioskTokenName && t.RevokedAt == nil && s.St.KioskURL != "" {
			return nil
		}
	}
	var out struct {
		KioskURL *string `json:"kiosk_url"`
	}
	if err := s.post(ctx, "/tokens", map[string]any{
		"name": kioskTokenName, "kind": "kiosk", "permissions": []string{"overview:read"}, "expires_in_days": 365,
	}, &out); err != nil {
		return err
	}
	if out.KioskURL != nil {
		s.St.KioskURL = s.C.BaseURL() + *out.KioskURL
	}
	return nil
}
