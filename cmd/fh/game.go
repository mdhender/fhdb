package main

import (
	"context"
	"fmt"

	"github.com/mdhender/fhdb/internal/data/store"
	"github.com/peterbourgon/ff/v4"
)

// newCreateGameCmd builds "create game": create a new game directory and
// initialize its SQLite database with the game row in the games table.
func newCreateGameCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("game").SetParent(parent)
	path := fs.StringLong("path", "", "Path to the game directory")
	id := fs.StringLong("id", "", "Game ID")
	name := fs.StringLong("name", "", "Human-readable game name (defaults to ID)")
	masterSeed := fs.Uint64Long("master-seed", store.DefaultMasterSeed, "Master seed for the game")
	force := fs.BoolLong("force", "Overwrite an existing game in the directory")

	return &ff.Command{
		Name:      "game",
		Usage:     "fh create game --path DIR --id ID [--name NAME] [--master-seed N] [--force]",
		ShortHelp: "Create a new game directory and data store",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			if err := requireFlags(fs, "path", "id"); err != nil {
				return err
			}
			st, err := store.Create(ctx, *path, store.CreateOptions{
				ID:         *id,
				Name:       *name,
				MasterSeed: *masterSeed,
				Force:      *force,
			})
			if err != nil {
				return fmt.Errorf("create game: %w", err)
			}
			defer st.Close()
			fmt.Printf("fh: create game: initialized sqlite store for game %q in %s\n", *id, *path)
			return nil
		},
	}
}

// openGame opens the SQLite store in dir and loads its game row from the games
// table.
func openGame(ctx context.Context, dir string) (store.Store, *store.Game, error) {
	st, err := store.Open(ctx, dir)
	if err != nil {
		return nil, nil, fmt.Errorf("open store: %w", err)
	}
	g, err := st.DefaultGame(ctx)
	if err != nil {
		st.Close()
		return nil, nil, fmt.Errorf("load game: %w", err)
	}
	return st, g, nil
}
