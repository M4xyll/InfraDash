package steps

import (
	"encoding/json"
	"errors"
	"strings"
)

// pveTokenAdd is the JSON printed by
// "pveum user token add <user> <name> --output-format json".
type pveTokenAdd struct {
	FullTokenID string `json:"full-tokenid"`
	Value       string `json:"value"`
}

// ParseTokenSecret extracts the token secret ("value") from pveum output.
func ParseTokenSecret(out []byte) (string, error) {
	var t pveTokenAdd
	if err := decodeLastJSON(out, &t); err != nil {
		return "", errors.New("unexpected output from pveum user token add")
	}
	v := strings.TrimSpace(t.Value)
	if v == "" {
		return "", errors.New("pveum did not return a token secret")
	}
	return v, nil
}

// pveTokenListEntry is one element of "pveum user token list --output-format json".
type pveTokenListEntry struct {
	TokenID string `json:"tokenid"`
}

// TokenListed reports whether the token name appears in pveum's list output.
func TokenListed(out []byte, name string) bool {
	s := strings.TrimSpace(string(out))
	if i := strings.Index(s, "["); i > 0 {
		s = s[i:]
	}
	var list []pveTokenListEntry
	if err := json.Unmarshal([]byte(s), &list); err != nil {
		return false
	}
	for _, t := range list {
		if t.TokenID == name {
			return true
		}
	}
	return false
}

// alreadyExists recognises pveum's "already exists" failures, which are
// expected on re-runs.
func alreadyExists(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "already exists")
}

// notFound recognises "does not exist" style failures of pveum/userdel.
func notFound(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "does not exist") || strings.Contains(s, "no such") || strings.Contains(s, "not found")
}
