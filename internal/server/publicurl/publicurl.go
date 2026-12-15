// Package publicurl resolves the externally reachable base URL of the server,
// used to build agent install commands and inbound webhook URLs.
package publicurl

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/settings"
)

// safeURL restricts URLs embedded in shell scripts and commands to characters
// that cannot break out of a quoted shell string.
var safeURL = regexp.MustCompile(`^https?://[A-Za-z0-9.\-:\[\]]+(/[A-Za-z0-9._~\-/]*)?$`)

// Resolve returns the base URL (no trailing slash), by priority: the
// "instance.public_url" setting, INFRADASH_PUBLIC_URL, then the request's
// effective scheme and Host. Configured reports whether it came from
// configuration rather than the request (the UI warns when it did not).
func Resolve(r *http.Request, cfg *config.Config, st *settings.Store) (url string, configured bool) {
	if v := strings.TrimRight(st.String(settings.InstancePublicURL), "/"); v != "" && safeURL.MatchString(v) {
		return v, true
	}
	if v := strings.TrimRight(cfg.PublicURL, "/"); v != "" && safeURL.MatchString(v) {
		return v, true
	}
	u := httpx.Scheme(r) + "://" + r.Host
	if !safeURL.MatchString(u) {
		return "", false
	}
	return u, false
}

// IsShellSafe reports whether u can be embedded verbatim in a shell command.
func IsShellSafe(u string) bool { return safeURL.MatchString(u) }
