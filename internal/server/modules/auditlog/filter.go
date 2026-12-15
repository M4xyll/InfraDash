package auditlog

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

// ActorTypes are the values of audit_logs.actor_type.
var ActorTypes = []string{"user", "api_token", "agent", "system", "anonymous"}

// maxFilterLen bounds free-text filter values.
const maxFilterLen = 200

// Filter holds the GET /audit query. Empty strings and nil pointers mean
// "no filter". Action supports a trailing "*" for prefix matching
// ("auth.*"); From and To are inclusive bounds on occurred_at.
type Filter struct {
	ActorType  string
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	Success    *bool
	From       *time.Time
	To         *time.Time
}

// parseFilter reads and validates the query parameters.
func parseFilter(r *http.Request) (Filter, error) {
	var f Filter
	var err error
	if f.ActorType, err = httpx.QueryEnum(r, "actor_type", ActorTypes...); err != nil {
		return f, err
	}
	q := r.URL.Query()
	v := httpx.NewValidator()
	text := func(name string) string {
		s := strings.TrimSpace(q.Get(name))
		v.MaxLen(name, s, maxFilterLen)
		v.NoControlChars(name, s, false)
		return s
	}
	f.ActorID = text("actor_id")
	f.Action = text("action")
	f.TargetType = text("target_type")
	f.TargetID = text("target_id")
	if err := v.Err(); err != nil {
		return f, err
	}
	if f.Success, err = httpx.QueryBool(r, "success"); err != nil {
		return f, err
	}
	if f.From, err = httpx.QueryTime(r, "from"); err != nil {
		return f, err
	}
	if f.To, err = httpx.QueryTime(r, "to"); err != nil {
		return f, err
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return f, httpx.FieldError("to", "must not be before from")
	}
	return f, nil
}

// where builds the WHERE clause (positional parameters only) and its args.
func (f Filter) where() (string, []any) {
	var conds []string
	var args []any
	add := func(format string, arg any) {
		args = append(args, arg)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	if f.ActorType != "" {
		add("actor_type = $%d", f.ActorType)
	}
	if f.ActorID != "" {
		add("actor_id = $%d", f.ActorID)
	}
	if f.Action != "" {
		if prefix, ok := strings.CutSuffix(f.Action, "*"); ok {
			add(`action LIKE $%d ESCAPE '\'`, escapeLike(prefix)+"%")
		} else {
			add("action = $%d", f.Action)
		}
	}
	if f.TargetType != "" {
		add("target_type = $%d", f.TargetType)
	}
	if f.TargetID != "" {
		add("target_id = $%d", f.TargetID)
	}
	if f.Success != nil {
		add("success = $%d", *f.Success)
	}
	if f.From != nil {
		add("occurred_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("occurred_at <= $%d", *f.To)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// escapeLike escapes LIKE metacharacters so user input matches literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
