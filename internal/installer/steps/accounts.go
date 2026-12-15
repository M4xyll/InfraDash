package steps

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strconv"
	"strings"
)

// Account is a user (from passwd) or a group (from group).
type Account struct {
	Name    string
	ID      int
	GID     int      // primary group (users only)
	Members []string // supplementary members (groups only)
}

// HasMember reports whether user is a supplementary member of the group.
func (a Account) HasMember(user string) bool {
	for _, m := range a.Members {
		if m == user {
			return true
		}
	}
	return false
}

// parseColonDB parses /etc/passwd or /etc/group style content. Malformed
// lines are skipped.
func parseColonDB(data []byte, isGroup bool) []Account {
	var out []Account
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, ":")
		if (isGroup && len(f) < 3) || (!isGroup && len(f) < 4) {
			continue
		}
		id, err := strconv.Atoi(f[2])
		if err != nil {
			continue
		}
		a := Account{Name: f[0], ID: id}
		if isGroup {
			if len(f) >= 4 && f[3] != "" {
				a.Members = strings.Split(f[3], ",")
			}
		} else if gid, err := strconv.Atoi(f[3]); err == nil {
			a.GID = gid
		}
		out = append(out, a)
	}
	return out
}

// accounts resolves users and groups from the FS (passwd/group files) and
// falls back to getent for NSS-provided entries.
type accounts struct {
	sys   *System
	paths Paths
}

func (a accounts) load(file string, isGroup bool) ([]Account, error) {
	data, err := a.sys.FS.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseColonDB(data, isGroup), nil
}

func (a accounts) find(ctx context.Context, isGroup bool, match func(Account) bool, getentKey string) (Account, bool, error) {
	file, db := a.paths.Passwd, "passwd"
	if isGroup {
		file, db = a.paths.Group, "group"
	}
	list, err := a.load(file, isGroup)
	if err != nil {
		return Account{}, false, err
	}
	for _, acc := range list {
		if match(acc) {
			return acc, true, nil
		}
	}
	// getent exits 2 when the key is unknown; any failure means "not found".
	res, err := a.sys.Runner.Run(ctx, Command{Path: "getent", Args: []string{db, getentKey}})
	if err != nil {
		return Account{}, false, nil
	}
	for _, acc := range parseColonDB(res.Stdout, isGroup) {
		if match(acc) {
			return acc, true, nil
		}
	}
	return Account{}, false, nil
}

// User looks up a user by name.
func (a accounts) User(ctx context.Context, name string) (Account, bool, error) {
	return a.find(ctx, false, func(x Account) bool { return x.Name == name }, name)
}

// Group looks up a group by name.
func (a accounts) Group(ctx context.Context, name string) (Account, bool, error) {
	return a.find(ctx, true, func(x Account) bool { return x.Name == name }, name)
}

// GroupByID looks up a group by numeric id.
func (a accounts) GroupByID(ctx context.Context, gid int) (Account, bool, error) {
	return a.find(ctx, true, func(x Account) bool { return x.ID == gid }, strconv.Itoa(gid))
}
