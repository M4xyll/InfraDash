package auth

import (
	"net/http"
	"time"
)

// setSessionCookie sends the session token. The cookie is HttpOnly (no script
// access), SameSite=Lax (not sent on cross-site subrequests) and Secure unless
// INFRADASH_INSECURE_COOKIES is set for plain-HTTP LAN installs.
func (s *Service) setSessionCookie(w http.ResponseWriter, sess issuedSession) {
	maxAge := int(sess.ExpiresAt.Sub(s.now()).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sess.Token,
		Path:     "/",
		Expires:  sess.ExpiresAt,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSessionCookie instructs the browser to drop the session cookie.
func (s *Service) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}
