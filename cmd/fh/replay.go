package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mdhender/fhdb/internal/cerrs"
	"github.com/mdhender/fhdb/internal/data/store"
	"github.com/mdhender/fhdb/internal/engine"
	"github.com/peterbourgon/ff/v4"
)

// newReplayCmd builds "replay": re-run a whole turn from its inputs (the game
// state at the start of the turn, the species' orders, and the seed) and write
// the turn's reports. The same inputs always produce the same reports.
func newReplayCmd(rootFlags *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("replay").SetParent(rootFlags)
	state := fs.StringLong("state", "", "Game directory or JSON state directory at the start of the turn")
	ordersDir := fs.StringLong("orders", "", "Directory holding the sp0X.ord order files (default: the state directory)")
	seed := fs.Uint64Long("seed", engine.DefaultSeed, "Seed for the random numbers")
	out := fs.StringLong("out", ".", "Output directory for reports")

	return &ff.Command{
		Name:      "replay",
		Usage:     "fh replay --state DIR [--orders DIR] [--seed N] [--out DIR]",
		ShortHelp: "Re-run a turn from its starting state, orders and seed",
		LongHelp: "Replay loads the state into a scratch game, runs every phase of the turn " +
			"(locations, combat, pre-departure, jump, production, post-arrival, locations, " +
			"strike, finish) and writes each species' report. It does not change any game directory.",
		Flags: fs,
		Exec: func(ctx context.Context, args []string) error {
			if err := requireFlags(fs, "state"); err != nil {
				return err
			}
			dir := *ordersDir
			if dir == "" {
				dir = *state
			}
			return replayTurn(ctx, *state, dir, *out, *seed)
		},
	}
}

// replayTurn runs every phase of a turn, starting from the state in stateDir
// with the order files in ordersDir, in a scratch SQLite game, and writes the
// reports to outDir.
func replayTurn(ctx context.Context, stateDir, ordersDir, outDir string, seed uint64) error {
	tmp, err := os.MkdirTemp("", "fh-replay-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	const gameID = "replay"
	st, err := store.Create(ctx, tmp, store.CreateOptions{ID: gameID, Type: store.StoreSQLite})
	if err != nil {
		return fmt.Errorf("create scratch game: %w", err)
	}
	defer st.Close()

	eng := engine.New(st, gameID).WithSeed(seed)
	if src, srcID, err := openGame(ctx, stateDir); err == nil {
		w, loadErr := src.LoadWorld(ctx, srcID)
		src.Close()
		if loadErr != nil {
			return fmt.Errorf("load state: %w", loadErr)
		}
		if err := eng.IngestWorld(ctx, w); err != nil {
			return fmt.Errorf("ingest state: %w", err)
		}
	} else if errors.Is(err, cerrs.ErrNotExist) {
		if err := eng.IngestDir(ctx, stateDir); err != nil {
			return fmt.Errorf("load state: %w", err)
		}
	} else {
		return fmt.Errorf("load state: %w", err)
	}
	w, err := eng.LoadWorld(ctx)
	if err != nil {
		return fmt.Errorf("load world: %w", err)
	}
	orders, err := readOrders(ordersDir, w)
	if err != nil {
		return err
	}
	for _, phase := range engine.PhaseNames() {
		if err := eng.RunPhase(ctx, phase, orders); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	return writeReports(ctx, eng, outDir, 0, engine.ReportOptions{})
}
