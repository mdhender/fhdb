package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mdhender/fhdb/internal/cerrs"
)

// sqliteDBName is the SQLite backing file inside a game directory.
const sqliteDBName = "game.db"

// CreateOptions configures a new game directory.
type CreateOptions struct {
	ID         string // game identifier (required)
	Name       string // human-readable name (defaults to ID)
	MasterSeed uint64 // master RNG seed (defaults to DefaultMasterSeed)
	Force      bool   // overwrite an existing game in the directory
}

// Create initializes a new game in dir: it creates game.db, runs migrations,
// and inserts the game row in the games table. The directory is created if it
// does not exist.
func Create(ctx context.Context, dir string, opts CreateOptions) (Store, error) {
	if opts.ID == "" {
		return nil, fmt.Errorf("game id is required")
	}

	switch info, err := os.Stat(dir); {
	case err == nil:
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", dir)
		}
		if _, err := os.Stat(filepath.Join(dir, sqliteDBName)); err == nil && !opts.Force {
			return nil, cerrs.ErrExists
		}
	case os.IsNotExist(err):
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}

	name := opts.Name
	if name == "" {
		name = opts.ID
	}
	seed := opts.MasterSeed
	if seed == 0 {
		seed = DefaultMasterSeed
	}

	st, err := NewSQLiteStore(filepath.Join(dir, sqliteDBName), opts.Force)
	if err != nil {
		return nil, err
	}
	if err := st.CreateGame(ctx, opts.ID, name, seed); err != nil {
		st.Close()
		return nil, fmt.Errorf("create game row: %w", err)
	}
	return st, nil
}

// Open opens the SQLite database in dir.
func Open(_ context.Context, dir string) (Store, error) {
	return OpenSQLiteStore(filepath.Join(dir, sqliteDBName))
}
