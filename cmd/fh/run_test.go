package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mdhender/fhdb/internal/config"
	"github.com/mdhender/fhdb/internal/data/store"
	"github.com/mdhender/fhdb/internal/engine"
	"github.com/peterbourgon/ff/v4"
)

// homeScan heads the scan of its home system that setup writes to a species'
// log.
const homeScan = "Scan of home star system"

// runFH runs one fh command line in-process.
func runFH(t *testing.T, args ...string) {
	t.Helper()
	rootFlags := ff.NewFlagSet("fh")
	root := &ff.Command{Name: "fh", Flags: rootFlags, Subcommands: buildSubcommands(rootFlags)}
	if err := root.ParseAndRun(t.Context(), args); err != nil {
		t.Fatalf("fh %v: %v", args, err)
	}
}

// acceptSpeciesFromConfig inserts each species in cfgPath into
// game_applications and accepts them one by one via `fh accept species`.
func acceptSpeciesFromConfig(t *testing.T, game, cfgPath string, minDistance int) {
	t.Helper()
	cfgs, err := config.ReadSpecies(cfgPath)
	if err != nil {
		t.Fatalf("read species config: %v", err)
	}
	st, g, err := openGame(t.Context(), game)
	if err != nil {
		t.Fatalf("open game: %v", err)
	}
	for _, c := range cfgs {
		if _, err := st.CreateApplication(t.Context(), &store.GameApplication{
			GameID:        g.ID,
			SpeciesName:   c.Name,
			HomeworldName: c.Homeworld,
			GovtName:      c.GovtName,
			GovtType:      c.GovtType,
			ML:            c.ML,
			GV:            c.GV,
			LS:            c.LS,
			BI:            c.BI,
		}); err != nil {
			st.Close()
			t.Fatalf("create application %q: %v", c.Name, err)
		}
	}
	st.Close()
	for range cfgs {
		runFH(t, "accept", "species", "--path", game, "--min-distance", strconv.Itoa(minDistance))
	}
}

// TestGameWithFhAlone plays the default-orders game the way a gamemaster
// would: setup, then four turns of default orders, one `fh run` per phase,
// closing the turn with `fh close turn` after setup and after every turn
// (#78), so that each report holds only its own turn's events.
// Each turn is also replayed with `fh replay` from the game as it stood before
// the turn's phases, and the reports of the two must be identical.
func TestGameWithFhAlone(t *testing.T) {
	game := filepath.Join(t.TempDir(), "game")
	runFH(t, "create", "game", "--path", game, "--id", "default")
	runFH(t, "create", "galaxy", "--path", game, "--num-species", "9")
	runFH(t, "create", "home-system-templates", "--path", game)
	acceptSpeciesFromConfig(t, game, "../../testdata/behaviour/species.cfg", 6)

	// Closing turn 0 saves the setup reports, which hold the home system
	// scans, and empties the logs they came from.
	runFH(t, "close", "turn", "--path", game)
	for sp := 1; sp <= 4; sp++ {
		name := fmt.Sprintf("sp%02d.rpt.t0", sp)
		out, err := tryFH(t, "show", "report", "--path", game, "--species", strconv.Itoa(sp))
		if err != nil {
			t.Fatalf("show report %s: %v", name, err)
		}
		setup := []byte(out)
		if !bytes.Contains(setup, []byte(homeScan)) {
			t.Errorf("%s: no home system scan", name)
		}
		// Turn 0 is setup, not a turn (#108).
		if !bytes.Contains(setup, []byte("\t\t\tSTART OF SETUP\n")) || bytes.Contains(setup, []byte("START OF TURN")) {
			t.Errorf("%s: want the status headed START OF SETUP and not START OF TURN", name)
		}
		if bytes.Contains(setup, []byte("EVENT LOG")) {
			t.Errorf("%s: the setup scan is headed as an event log", name)
		}
	}

	phases := [][]string{
		{"combat"}, {"pre-departure"}, {"jump"}, {"production"},
		{"post-arrival"}, {"locations"}, {"combat", "--strike"}, {"finish"},
	}
	createOrders := []string{"create", "orders", "--path", game}
	for turn := 1; turn <= 4; turn++ {
		// Turn 1 makes its orders after locations, later turns before.
		if turn == 1 {
			runFH(t, "run", "locations", "--path", game)
			runFH(t, createOrders...)
		} else {
			for sp := 1; sp <= 4; sp++ {
				if err := os.Remove(filepath.Join(game, fmt.Sprintf("sp%02d.ord", sp))); err != nil {
					t.Fatal(err)
				}
			}
			runFH(t, createOrders...)
		}
		replayed := t.TempDir()
		runFH(t, "replay", "--state", game, "--out", replayed)
		if turn > 1 {
			runFH(t, "run", "locations", "--path", game)
		}
		for _, phase := range phases {
			runFH(t, append(append([]string{"run"}, phase...), "--path", game)...)
		}
		runFH(t, "create", "reports", "--path", game)
		created := map[int][]byte{}
		for sp := 1; sp <= 4; sp++ {
			name := fmt.Sprintf("sp%02d.rpt.t%d", sp, turn)
			out, err := tryFH(t, "show", "report", "--path", game, "--species", strconv.Itoa(sp))
			if err != nil {
				t.Fatalf("show report %s: %v", name, err)
			}
			got := []byte(out)
			created[sp] = got
			want, err := os.ReadFile(filepath.Join(replayed, name))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) == 0 || !bytes.Equal(got, want) {
				t.Errorf("%s: fh run's report (%d bytes) differs from fh replay's (%d bytes)", name, len(got), len(want))
			}
			if !bytes.Contains(got, fmt.Appendf(nil, "\t\t\tSTART OF TURN %d\n", turn)) || bytes.Contains(got, []byte("START OF SETUP")) {
				t.Errorf("%s: want the status headed START OF TURN %d", name, turn)
			}
			// The event log is headed with the same turn as the status (#109).
			if !bytes.Contains(got, fmt.Appendf(nil, "\t\t\tEVENT LOG FOR TURN %d\n", turn)) || bytes.Count(got, []byte("EVENT LOG FOR TURN")) != 1 {
				t.Errorf("%s: want one event log, headed EVENT LOG FOR TURN %d", name, turn)
			}
			// The report holds this turn's events once and no earlier turn's.
			if bytes.Contains(got, []byte(homeScan)) {
				t.Errorf("%s: holds the home system scan of setup", name)
			}
			for _, section := range []string{engine.NoOrdersMessage, "Production orders:"} {
				if n := bytes.Count(got, []byte(section)); n != 1 {
					t.Errorf("%s: %q appears %d times; want 1", name, section, n)
				}
			}
		}
		// Closing the turn saves the same reports and leaves nothing of the
		// turn in the logs: a report rendered afterwards has no event log.
		runFH(t, "close", "turn", "--path", game)
		for sp := 1; sp <= 4; sp++ {
			name := fmt.Sprintf("sp%02d.rpt.t%d", sp, turn)
			out, err := tryFH(t, "show", "report", "--path", game, "--species", strconv.Itoa(sp))
			if err != nil {
				t.Fatalf("show report after close %s: %v", name, err)
			}
			got := []byte(out)
			if !bytes.Equal(got, created[sp]) {
				t.Errorf("%s: fh close turn's report differs from fh create reports'", name)
			}
		}
		// Re-creating reports after closing the turn produces reports with no events.
		runFH(t, "create", "reports", "--path", game)
		for sp := 1; sp <= 4; sp++ {
			name := fmt.Sprintf("sp%02d.rpt.t%d", sp, turn)
			out, err := tryFH(t, "show", "report", "--path", game, "--species", strconv.Itoa(sp))
			if err != nil {
				t.Fatalf("show report after re-create %s: %v", name, err)
			}
			after := []byte(out)
			if bytes.Contains(after, []byte("orders:")) || len(after) >= len(created[sp]) {
				t.Errorf("%s: the report made after fh close turn still has events", name)
			}
		}
	}
	// Earlier turns' reports remain readable by --turn.
	out, err := tryFH(t, "show", "report", "--path", game, "--species", "1", "--turn", "0")
	if err != nil {
		t.Fatalf("show report turn 0: %v", err)
	}
	if !strings.Contains(out, homeScan) {
		t.Error("turn 0 report lost after later turns")
	}
}

// TestRunReadsDotEnv checks that fh takes a flag from an FH_-prefixed variable
// in the working directory's .env file, and that the command line wins over it.
func TestRunReadsDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	// Unset FH_ENV, FH_PATH and FH_ID for the test, restoring them afterwards.
	for _, key := range []string{"FH_ENV", "FH_PATH", "FH_ID"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	for _, dir := range []string{"from-dotenv", "from-flag"} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(".env.development", []byte("FH_PATH=from-dotenv\nFH_ID=dotenv\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	newRoot := func() *ff.Command {
		rootFlags := ff.NewFlagSet("fh")
		return &ff.Command{Name: "fh", Flags: rootFlags, Subcommands: buildSubcommands(rootFlags)}
	}
	if err := run(t.Context(), newRoot(), []string{"create", "game"}); err != nil {
		t.Fatalf("fh create game: %v", err)
	}
	if err := run(t.Context(), newRoot(), []string{"create", "game", "--path", "from-flag"}); err != nil {
		t.Fatalf("fh create game --path from-flag: %v", err)
	}
	for _, dir := range []string{"from-dotenv", "from-flag"} {
		if _, err := os.Stat(filepath.Join(dir, "game.db")); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "far-horizons.json")); !os.IsNotExist(err) {
			t.Errorf("%s: far-horizons.json should not be created", dir)
		}
	}
}

// TestFlagNamesHaveOneMeaning checks that a flag name means the same thing on
// every command, so that one FH_ environment variable, such as FH_PATH, never
// sets two different things. Two flags with the same long name must have the
// same help text, ignoring a trailing note in parentheses such as a default.
func TestFlagNamesHaveOneMeaning(t *testing.T) {
	rootFlags := ff.NewFlagSet("fh")
	root := &ff.Command{Name: "fh", Flags: rootFlags, Subcommands: buildSubcommands(rootFlags)}
	type use struct{ command, help string }
	first := map[string]use{}
	var walk func(cmd *ff.Command, path string)
	walk = func(cmd *ff.Command, path string) {
		path = strings.TrimSpace(path + " " + cmd.Name)
		_ = cmd.Flags.WalkFlags(func(f ff.Flag) error {
			name, ok := f.GetLongName()
			if !ok {
				return nil
			}
			help := f.GetUsage()
			if i := strings.LastIndex(help, " ("); i >= 0 && strings.HasSuffix(help, ")") {
				help = help[:i]
			}
			if prev, ok := first[name]; !ok {
				first[name] = use{path, help}
			} else if prev.help != help {
				t.Errorf("--%s means %q in %q but %q in %q", name, prev.help, prev.command, help, path)
			}
			return nil
		})
		for _, sub := range cmd.Subcommands {
			walk(sub, path)
		}
	}
	walk(root, "")
}

type failSaveReportsStore struct {
	store.Store
}

func (f failSaveReportsStore) SaveReports(_ context.Context, _ string, _ int, _ map[int]string) error {
	return errors.New("injected SaveReports failure")
}

// TestCloseTurnLeavesGameWhenReportsFail checks that `fh close turn` empties
// nothing when it cannot save the reports (#78): the logs are still there
// for a second try.
func TestCloseTurnLeavesGameWhenReportsFail(t *testing.T) {
	game := filepath.Join(t.TempDir(), "game")
	runFH(t, "create", "game", "--path", game, "--id", "default")
	runFH(t, "create", "galaxy", "--path", game, "--num-species", "9")
	runFH(t, "create", "home-system-templates", "--path", game)
	acceptSpeciesFromConfig(t, game, "../../testdata/behaviour/species.cfg", 6)

	st, g, err := openGame(t.Context(), game)
	if err != nil {
		t.Fatal(err)
	}
	err = closeTurn(t.Context(), engine.New(failSaveReportsStore{st}, g.ID))
	st.Close()
	if err == nil {
		t.Fatal("closeTurn succeeded despite SaveReports failure")
	}

	runFH(t, "close", "turn", "--path", game)
	report, err := tryFH(t, "show", "report", "--path", game, "--species", "1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, homeScan) {
		t.Error("the failed fh close turn emptied the log")
	}
}

func TestDeleteAndRegenerateTemplatesCLI(t *testing.T) {
	game := filepath.Join(t.TempDir(), "game")
	runFH(t, "create", "game", "--path", game, "--id", "default")
	runFH(t, "create", "galaxy", "--path", game, "--num-species", "4")
	runFH(t, "create", "home-system-templates", "--path", game)

	out, err := tryFH(t, "delete", "home-system-templates", "--path", game, "4", "7", "99")
	if err != nil {
		t.Fatalf("delete home-system-templates: %v", err)
	}
	if !strings.Contains(out, "deleted templates for 4, 7 planets") {
		t.Errorf("unexpected delete output: %q", out)
	}

	out, err = tryFH(t, "delete", "home-system-templates", "--path", game, "4", "2")
	if err != nil {
		t.Fatalf("delete missing templates: %v", err)
	}
	if !strings.Contains(out, "no templates deleted") {
		t.Errorf("unexpected noop delete output: %q", out)
	}

	out, err = tryFH(t, "create", "home-system-templates", "--path", game, "--seed", "12345")
	if err != nil {
		t.Fatalf("regen home-system-templates: %v", err)
	}
	if !strings.Contains(out, "created templates for 4, 7 planets") {
		t.Errorf("unexpected regen output: %q", out)
	}

	if _, err := tryFH(t, "delete", "home-system-templates", "--path", game, "abc"); err == nil {
		t.Fatal("expected error for non-integer planet count")
	}
}

func TestAcceptSpeciesCLI(t *testing.T) {
	game := filepath.Join(t.TempDir(), "game")
	runFH(t, "create", "game", "--path", game, "--id", "default")
	runFH(t, "create", "galaxy", "--path", game, "--num-species", "4")
	runFH(t, "create", "home-system-templates", "--path", game)

	// Error when no applications exist.
	if _, err := tryFH(t, "accept", "species", "--path", game); err == nil {
		t.Fatal("expected error with no applications")
	}

	st, g, err := openGame(t.Context(), game)
	if err != nil {
		t.Fatal(err)
	}
	id1, err := st.CreateApplication(t.Context(), &store.GameApplication{
		GameID: g.ID, SpeciesName: "Alderaan", HomeworldName: "Optimus",
		GovtName: "His Majesty", GovtType: "Monarchy", ML: 10, GV: 1, LS: 1, BI: 3,
	})
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	id2, err := st.CreateApplication(t.Context(), &store.GameApplication{
		GameID: g.ID, SpeciesName: "Bantustan", HomeworldName: "The Nest",
		GovtName: "Greater One", GovtType: "Matriarchy", ML: 4, GV: 4, LS: 4, BI: 3,
	})
	if err != nil {
		st.Close()
		t.Fatal(err)
	}
	st.Close()

	// Invalid explicit IDs.
	for _, bad := range []string{"0", "-1", "999"} {
		if _, err := tryFH(t, "accept", "species", "--path", game, "--application-id", bad); err == nil {
			t.Errorf("expected error for --application-id %s", bad)
		}
	}

	// Accept explicit id2 first.
	out, err := tryFH(t, "accept", "species", "--path", game, "--min-distance", "4", "--application-id", strconv.FormatInt(id2, 10))
	if err != nil {
		t.Fatalf("accept id2: %v", err)
	}
	if !strings.Contains(out, "#1 Bantustan") {
		t.Errorf("unexpected output: %q", out)
	}

	// Re-accepting deleted id2 fails.
	if _, err := tryFH(t, "accept", "species", "--path", game, "--application-id", strconv.FormatInt(id2, 10)); err == nil {
		t.Fatal("expected error re-accepting deleted application")
	}

	// Omitting --id accepts the remaining lowest ID (id1).
	out, err = tryFH(t, "accept", "species", "--path", game, "--min-distance", "4")
	if err != nil {
		t.Fatalf("accept default: %v", err)
	}
	if !strings.Contains(out, "#2 Alderaan") {
		t.Errorf("unexpected output: %q", out)
	}
	_ = id1

	// No applications left.
	if _, err := tryFH(t, "accept", "species", "--path", game); err == nil {
		t.Fatal("expected error after all applications accepted")
	}
}
