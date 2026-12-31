package main

import (
	"context"
	"fmt"

	"github.com/mdhender/fhdb/internal/engine"
	"github.com/peterbourgon/ff/v4"
)

// newCloseCmd builds the "close" command and its subcommands.
func newCloseCmd(rootFlags *ff.FlagSet) *ff.Command {
	closeFlags := ff.NewFlagSet("close").SetParent(rootFlags)
	return &ff.Command{
		Name:        "close",
		Usage:       "fh close <subcommand>",
		ShortHelp:   "Close a turn",
		Flags:       closeFlags,
		Subcommands: []*ff.Command{newCloseTurnCmd(closeFlags)},
	}
}

// newCloseTurnCmd builds "close turn": the close-the-turn step (#78). It
// saves every species' report for the turn in the store and then empties the
// event logs and the interspecies transactions, which belong to that turn. The
// C engine left this to the gamemaster's cleanup script (bash/fhclean).
func newCloseTurnCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("turn").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	return &ff.Command{
		Name:      "turn",
		Usage:     "fh close turn [--path GAMEDIR]",
		ShortHelp: "Save the turn's reports, then empty the event logs and transactions for the next turn",
		LongHelp: "Close turn saves every species' report in the game's store, as 'fh create reports' does, " +
			"and then empties the species' event logs and the interspecies transactions. Run it once after " +
			"setup and once after each turn's finish phase, before the next turn's 'fh create orders'. " +
			"If saving the reports fails, the game is left as it was.",
		Flags: fs,
		Exec: func(ctx context.Context, args []string) error {
			eng, closeStore, err := openEngine(ctx, *path, engine.DefaultSeed)
			if err != nil {
				return err
			}
			defer closeStore()
			return closeTurn(ctx, eng)
		},
	}
}

// closeTurn saves the turn's reports to the store and then closes the turn in
// eng's game. The game state changes only after every report is persisted.
func closeTurn(ctx context.Context, eng *engine.Engine) error {
	turn, saved, err := eng.SaveReports(ctx, 0, engine.ReportOptions{})
	if err != nil {
		return fmt.Errorf("close turn: %w", err)
	}
	for _, spID := range saved {
		fmt.Printf("fh: saved report for sp%02d turn %d\n", spID, turn)
	}
	if err := eng.CloseTurn(ctx); err != nil {
		return fmt.Errorf("close turn: %w", err)
	}
	fmt.Printf("fh: close turn: closed turn %d\n", turn)
	return nil
}
