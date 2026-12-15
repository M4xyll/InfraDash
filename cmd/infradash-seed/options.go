package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/infradash/infradash/internal/seed"
)

// options are the command-line flags. Secrets are better passed through
// the environment: flags show up in the process list.
type options struct {
	server        string
	login         string
	password      string
	setupToken    string
	databaseURL   string
	size          seed.Size
	seed          uint64
	statePath     string
	usersPassword string
	insecureHTTP  bool

	reset, yes, noSeed, backfill bool

	live         bool
	interval     time.Duration
	duration     time.Duration
	noSimulators bool
}

const usage = `infradash-seed fills an InfraDash instance with a realistic demo dataset
through its public API, then optionally keeps it moving (--live).

Usage:
  infradash-seed --server URL [--size medium] [--database-url URL] [--live]
  infradash-seed --server URL --reset --yes      delete the demo data and seed again
  infradash-seed --server URL --live --no-seed   only animate an already seeded instance

Environment: INFRADASH_SEED_SERVER, INFRADASH_SEED_LOGIN, INFRADASH_SEED_PASSWORD,
INFRADASH_SETUP_TOKEN, INFRADASH_SEED_DATABASE_URL, INFRADASH_SEED_USERS_PASSWORD.

Flags:
`

func parseOptions(args []string, stderr io.Writer) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("infradash-seed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage); fs.PrintDefaults() }
	fs.StringVar(&o.server, "server", env("INFRADASH_SEED_SERVER", "http://127.0.0.1:8080"), "server base URL")
	fs.StringVar(&o.login, "login", env("INFRADASH_SEED_LOGIN", "admin"), "administrator login (username or email); created by the first-run setup on a fresh instance")
	fs.StringVar(&o.password, "password", "", "administrator password (default $INFRADASH_SEED_PASSWORD)")
	fs.StringVar(&o.setupToken, "setup-token", "", "first-run setup token of a fresh instance (default $INFRADASH_SETUP_TOKEN)")
	fs.StringVar(&o.databaseURL, "database-url", "", "PostgreSQL URL of the instance, for the history backfill (default $INFRADASH_SEED_DATABASE_URL; empty = no history)")
	size := fs.String("size", "medium", "dataset size: small, medium or large")
	fs.Uint64Var(&o.seed, "seed", 42, "random seed: the same seed gives the same dataset")
	fs.StringVar(&o.statePath, "state", "infradash-seed-state.json", "state file (agent tokens, webhook secret: keep it private)")
	fs.StringVar(&o.usersPassword, "users-password", "", "password of the demo operator/viewer accounts (default $INFRADASH_SEED_USERS_PASSWORD, else random)")
	fs.BoolVar(&o.insecureHTTP, "insecure-http", false, "allow plain http to a non-loopback server")
	fs.BoolVar(&o.reset, "reset", false, "delete the demo data first (requires --yes)")
	fs.BoolVar(&o.yes, "yes", false, "confirm --reset")
	fs.BoolVar(&o.noSeed, "no-seed", false, "do not seed (with --reset: only delete; with --live: only animate)")
	fs.BoolVar(&o.backfill, "backfill", false, "write the history again on an already seeded instance (needs --database-url)")
	fs.BoolVar(&o.live, "live", false, "keep pushing agent reports, serving monitored services and DDoS notifications")
	fs.DurationVar(&o.interval, "interval", 10*time.Second, "live report interval")
	fs.DurationVar(&o.duration, "duration", 0, "stop live mode after this long (0 = until interrupted)")
	fs.BoolVar(&o.noSimulators, "no-simulators", false, "live mode without the simulated TCP/HTTP services")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	var err error
	if o.size, err = seed.ParseSize(*size); err != nil {
		return nil, err
	}
	o.password = first(o.password, os.Getenv("INFRADASH_SEED_PASSWORD"))
	o.setupToken = first(o.setupToken, os.Getenv("INFRADASH_SETUP_TOKEN"))
	o.databaseURL = first(o.databaseURL, os.Getenv("INFRADASH_SEED_DATABASE_URL"))
	o.usersPassword = first(o.usersPassword, os.Getenv("INFRADASH_SEED_USERS_PASSWORD"))
	switch {
	case o.password == "":
		return nil, errors.New("the administrator password is required: set INFRADASH_SEED_PASSWORD (or --password)")
	case o.reset && !o.yes:
		return nil, errors.New("--reset deletes the demo data (servers, VMs, subnets, users...): add --yes to confirm")
	case o.backfill && o.databaseURL == "":
		return nil, errors.New("--backfill needs --database-url")
	case o.interval < 5*time.Second:
		return nil, errors.New("--interval must be at least 5s (the server's minimum report interval)")
	case o.usersPassword != "" && len(o.usersPassword) < 12:
		return nil, errors.New("--users-password must be at least 12 characters")
	}
	return o, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func first(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
