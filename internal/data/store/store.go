// Package store implements persistence interfaces for Far Horizons.
package store

import (
	"context"

	"github.com/mdhender/fhdb/internal/model"
)

// Store is the persistence interface for Far Horizons game state. It is
// deliberately small: the whole game World is loaded and saved as a unit.
// Stores are constructed through Open / Create (see factory.go), which open a
// game directory's SQLite database.
//
// Backend-specific operations (SQLite schema versioning, turn/snapshot/order
// tables, etc.) are NOT part of this interface; they remain concrete methods on
// the implementations that support them.
type Store interface {
	// DefaultGame returns the sole game stored in this database, or an error if
	// zero or multiple games exist.
	DefaultGame(ctx context.Context) (*Game, error)
	// GetGame retrieves game metadata by ID, returning cerrs.ErrNotExist if not found.
	GetGame(ctx context.Context, id string) (*Game, error)
	// IngestWorld persists a complete game World, replacing any prior state.
	IngestWorld(ctx context.Context, gameID string, w *model.World) error
	// LoadWorld reads the complete game World back into memory.
	LoadWorld(ctx context.Context, gameID string) (*model.World, error)
	// SaveReports persists rendered turn reports, keyed by 1-based species number,
	// atomically in a single transaction.
	SaveReports(ctx context.Context, gameID string, turn int, reports map[int]string) error
	// LoadReport reads a single species' stored report for a turn, returning
	// cerrs.ErrNotExist if none exists.
	LoadReport(ctx context.Context, gameID string, turn, spNo int) (string, error)
	// CreateApplication inserts a player's application to join a game and
	// returns its auto-incremented ID.
	CreateApplication(ctx context.Context, app *GameApplication) (int64, error)
	// GetApplication retrieves a single application by game and ID, returning
	// cerrs.ErrNotExist if not found.
	GetApplication(ctx context.Context, gameID string, id int64) (*GameApplication, error)
	// NextApplication retrieves the pending application with the lowest ID for
	// gameID, returning cerrs.ErrNotExist if none exist.
	NextApplication(ctx context.Context, gameID string) (*GameApplication, error)
	// DeleteApplication removes the application with the given game and ID.
	DeleteApplication(ctx context.Context, gameID string, id int64) error
	// Close releases any resources held by the store.
	Close() error
}

// GameApplication represents a player's application to join a game.
type GameApplication struct {
	ID            int64
	GameID        string
	SpeciesName   string
	HomeworldName string
	GovtName      string
	GovtType      string
	ML            int
	GV            int
	LS            int
	BI            int
}

// DefaultMasterSeed is the default master RNG seed for a new game when none is
// supplied.
const DefaultMasterSeed uint64 = 0x19191111

// Game represents a game instance.
type Game struct {
	ID         string
	Name       string
	MasterSeed uint64
	CreatedAt  string // ISO 8601
}

// Turn represents a game turn.
type Turn struct {
	GameID    string
	Num       int
	Phase     string
	StartedAt string
	EndedAt   string
}

// Entity represents a world entity (serialized).
type Entity struct {
	ID   string
	Kind string
	Data []byte // JSON or msgpack
}

// Order represents a player order (serialized).
type Order struct {
	Seq        int
	Raw        string
	Normalized string // JSON
	Status     string
	Error      string
}
