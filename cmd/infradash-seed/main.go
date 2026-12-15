// Command infradash-seed fills an InfraDash instance with a large, coherent
// demo dataset through the public API (so it doubles as an API exercise),
// writes the history no API accepts straight into the database, and can keep
// the instance moving with fake agents (--live). See docs/demo.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/infradash/infradash/internal/seed"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	o, err := parseOptions(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "infradash-seed: %v\n", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logf := func(format string, args ...any) {
		fmt.Fprintf(stdout, time.Now().Format("15:04:05")+" "+format+"\n", args...)
	}
	if err := execute(ctx, o, logf); err != nil {
		fmt.Fprintf(stderr, "infradash-seed: %v\n", err)
		return 1
	}
	return 0
}

func execute(ctx context.Context, o *options, logf func(string, ...any)) error {
	c, err := seed.NewClient(o.server, o.insecureHTTP, logf)
	if err != nil {
		return err
	}
	setup, err := c.Authenticate(ctx, seed.Credentials{Login: o.login, Password: o.password, SetupToken: o.setupToken})
	if err != nil {
		return err
	}
	if setup {
		logf("first-run setup done: administrator %q created", o.login)
	}
	st, err := seed.LoadState(o.statePath)
	if err != nil {
		return err
	}
	if st.Server != "" && st.Server != c.BaseURL() {
		return fmt.Errorf("state file %s belongs to %s: pick another one with --state", o.statePath, st.Server)
	}
	if o.reset {
		if err := seed.Reset(ctx, c, first64(st.Seed, o.seed), logf); err != nil {
			return err
		}
		st = &seed.State{Agents: map[string]seed.AgentCred{}}
		if err := os.Remove(o.statePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if o.noSeed {
			return nil
		}
	}
	if o.usersPassword != "" {
		st.UsersPassword = o.usersPassword
	}
	save := func() error { return st.Save(o.statePath) }

	sdr := seed.NewSeeder(c, nil, st, logf)
	seeded, err := sdr.Seeded(ctx)
	if err != nil {
		return err
	}
	size, sd := o.size, o.seed
	if seeded && st.Size != "" && (st.Size != size || st.Seed != sd) {
		logf("note: the instance holds the %s dataset of seed %d (from %s): using it", st.Size, st.Seed, o.statePath)
		size, sd = st.Size, st.Seed
	}
	if sdr.P, err = seed.Build(sd, size); err != nil {
		return err
	}

	switch {
	case !seeded && o.noSeed:
		return errors.New("the instance holds no demo data yet: run without --no-seed first")
	case !seeded:
		if err := seedAll(ctx, o, sdr, save, logf); err != nil {
			return err
		}
	case o.backfill:
		if st.SeededAt.IsZero() {
			return fmt.Errorf("%s does not say when the instance was seeded: cannot place the history", o.statePath)
		}
		if err := backfill(ctx, o, sdr, st.SeededAt, time.Time{}, logf); err != nil {
			return err
		}
	case !o.live && !o.noSeed:
		return errors.New("the instance already holds the demo dataset: use --live to animate it, " +
			"--backfill to rewrite its history, or --reset --yes to recreate it")
	}
	if !o.live {
		if seeded || o.noSeed {
			return nil
		}
		logf("tip: without --live the agents go offline within a minute and the simulated services stop answering")
		return nil
	}
	return sdr.Live(ctx, seed.LiveOptions{Interval: o.interval, Duration: o.duration, Simulate: !o.noSimulators, SaveState: save})
}

// seedAll seeds through the API, saves the state (agent tokens) even when
// a step failed, then writes the history.
func seedAll(ctx context.Context, o *options, sdr *seed.Seeder, save func() error, logf func(string, ...any)) error {
	logf("seeding the %s dataset (seed %d) into %s", sdr.P.Size, sdr.P.Seed, sdr.C.BaseURL())
	start := time.Now()
	stopHeartbeat := sdr.StartHeartbeat(ctx)
	defer stopHeartbeat()
	err := sdr.Seed(ctx)
	if serr := save(); serr != nil && err == nil {
		err = serr
	}
	if err != nil {
		return err
	}
	if o.databaseURL != "" {
		if err := backfill(ctx, o, sdr, sdr.St.SeededAt, time.Now(), logf); err != nil {
			return err
		}
	} else {
		logf("no --database-url: history skipped (metric curves, monitor results, past statuses)")
	}
	summary(o, sdr, time.Since(start), logf)
	return nil
}

// backfill writes the history ending at anchor; settled is the end of the
// seeding run it follows (zero for an instance seeded earlier).
func backfill(ctx context.Context, o *options, sdr *seed.Seeder, anchor, settled time.Time, logf func(string, ...any)) error {
	if err := sdr.ResolveIDs(ctx); err != nil {
		return err
	}
	conn, err := seed.ConnectDB(ctx, o.databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	b := &seed.Backfill{DB: conn, P: sdr.P, Anchor: anchor, Settled: settled, IDs: sdr.IDs(), Log: logf}
	return b.Run(ctx)
}

// summary tells where to look. Secrets (demo users' password, kiosk URL)
// stay in the state file instead of the terminal scrollback.
func summary(o *options, sdr *seed.Seeder, took time.Duration, logf func(string, ...any)) {
	p := sdr.P
	logf("done in %s: %d locations, %d servers, %d VMs, %d containers, %d subnets, %d addresses, %d pools, "+
		"%d backup targets, %d jobs, %d monitors, %d attacks", took.Round(time.Second), len(p.Locations), len(p.Servers),
		len(p.VMs), len(p.Containers), len(p.Subnets), len(p.Addresses), len(p.Pools), len(p.Targets), len(p.Jobs),
		len(p.Monitors), len(p.Attacks))
	for _, u := range p.Users {
		logf("  user %s (%s)", u.Username, u.Role)
	}
	pw := "users_password in " + o.statePath
	if o.usersPassword != "" {
		pw = "the one given with --users-password"
	}
	logf("  demo users' password: %s; kiosk URL: kiosk_url in %s", pw, o.statePath)
}

func first64(v ...uint64) uint64 {
	for _, x := range v {
		if x != 0 {
			return x
		}
	}
	return 0
}
