package auth

import (
	"errors"
	"net/http"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/settings"
)

// handleSetupStatus serves GET /setup/status.
func (s *Service) handleSetupStatus(w http.ResponseWriter, r *http.Request) error {
	needs, err := s.NeedsSetup(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, SetupStatus{NeedsSetup: needs, Version: s.cfg.Version})
	return nil
}

// handleSetup serves POST /setup: creates the first admin, names the
// instance and signs the admin in.
func (s *Service) handleSetup(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in setupRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return err
	}
	if !needs {
		return errSetupDone()
	}
	// The token is checked before validating anything else so that callers
	// without it learn nothing about the expected input.
	if !s.checkSetupToken(in.SetupToken) {
		s.audit.Log(ctx, audit.Entry{
			Action: actionSetup, Failed: true, Actor: anonymousActor,
			Metadata: map[string]any{"reason": reasonInvalidSetupToken},
		})
		return httpx.NewError(http.StatusUnauthorized, httpx.CodeInvalidToken, "Invalid setup token")
	}
	in.normalize()
	if err := in.validate(); err != nil {
		return err
	}
	hash, err := s.passwords.Hash(ctx, in.Password)
	if err != nil {
		return err
	}
	userID, sess, err := s.createInitialAdmin(ctx, r, &in, hash)
	if errors.Is(err, errSetupCompleted) {
		s.setupDone.Store(true)
		return errSetupDone()
	}
	if err != nil {
		return err
	}
	s.setupDone.Store(true)
	s.SetSetupToken("") // one-time

	// The admin exists now; a failure to store the name must not fail setup
	// (it can be changed later in the settings).
	if err := s.settings.Set(ctx, settings.InstanceName, in.InstanceName); err != nil {
		s.log.ErrorContext(ctx, "auth: setup could not store the instance name", "err", err)
	}
	u, err := userByID(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	s.setSessionCookie(w, sess)
	s.audit.Log(ctx, audit.Entry{
		Action:     actionSetup,
		TargetType: "user",
		TargetID:   userID,
		Actor:      userActor(userID, u.Username),
		Metadata:   map[string]any{"username": u.Username, "instance_name": in.InstanceName},
	})
	httpx.Created(w, s.meForSession(u, sess))
	return nil
}
