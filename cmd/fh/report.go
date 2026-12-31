package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mdhender/fhdb/internal/engine"
	"github.com/peterbourgon/ff/v4"
)

// newCreateReportsCmd builds "create reports": render per-species turn reports
// from a game's store and save them in the database.
func newCreateReportsCmd(createFlags *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("reports").SetParent(createFlags)
	path := fs.StringLong("path", "", "Path to the game directory")
	species := fs.IntLong("species", 0, "Species number (0 = all)")
	skipLog := fs.BoolLong("skip-log", "Omit the prepended event log of the turn")

	return &ff.Command{
		Name:      "reports",
		Usage:     "fh create reports --path GAMEDIR [--species N]",
		ShortHelp: "Create turn reports and save them in the game's store",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			if err := requireFlags(fs, "path"); err != nil {
				return err
			}
			st, gameID, err := openGame(ctx, *path)
			if err != nil {
				return err
			}
			defer st.Close()

			turn, saved, err := engine.New(st, gameID).SaveReports(ctx, *species, engine.ReportOptions{SkipLog: *skipLog})
			if err != nil {
				return fmt.Errorf("create reports: %w", err)
			}
			for _, spID := range saved {
				fmt.Printf("fh: saved report for sp%02d turn %d\n", spID, turn)
			}
			return nil
		},
	}
}

// writeReports renders the turn report of every species in eng's game, or
// only of species when it is not 0, to sp%02d.rpt.t%d files in out. It
// renders every report before it writes the first file.
func writeReports(ctx context.Context, eng *engine.Engine, out string, species int, opts engine.ReportOptions) error {
	w, err := eng.LoadWorld(ctx)
	if err != nil {
		return fmt.Errorf("load world: %w", err)
	}
	turn := w.Galaxy.TurnNumber
	type report struct {
		name string
		body []byte
	}
	var reports []report
	for _, sp := range w.Species {
		if species != 0 && sp.ID != species {
			continue
		}
		body, err := eng.RenderReport(ctx, sp.ID, opts)
		if err != nil {
			return fmt.Errorf("render sp%02d: %w", sp.ID, err)
		}
		reports = append(reports, report{filepath.Join(out, fmt.Sprintf("sp%02d.rpt.t%d", sp.ID, turn)), body})
	}
	for _, r := range reports {
		if err := os.WriteFile(r.name, r.body, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", r.name, err)
		}
		fmt.Printf("fh: wrote %s\n", r.name)
	}
	return nil
}
