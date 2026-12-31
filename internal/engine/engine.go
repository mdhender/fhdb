// Package engine implements the idiomatic Far Horizons game engine (fh).
//
// The engine holds no package-level mutable game state: all state hangs off the Engine struct and
// is threaded explicitly. State is persisted in a SQLite store (see
// internal/data/store) rather than the original binary .dat files.
package engine

import (
	"context"

	"github.com/mdhender/fhdb/internal/data/store"
	"github.com/mdhender/fhdb/internal/engine/rng"
	"github.com/mdhender/fhdb/internal/model"
)

// Engine coordinates game execution for a single game.
type Engine struct {
	store  store.Store
	rng    rng.Factory
	gameID string
	phases PhaseRegistry
	seed   uint64
}

// DefaultSeed is the seed phases draw random numbers from unless WithSeed
// sets another: the C engine's historical default, which fhc uses when
// FH_SEED is not set.
const DefaultSeed uint64 = 1924085713

// New creates a new engine bound to a store and game id.
func New(st store.Store, gameID string) *Engine {
	return &Engine{store: st, gameID: gameID, phases: DefaultPhases(), seed: DefaultSeed}
}

// WithSeed sets the seed of the random numbers phases draw. Every phase
// starts from it again, as every fhc command reseeds from FH_SEED, so a
// phase draws the same numbers as fhc run with FH_SEED set to seed.
func (e *Engine) WithSeed(seed uint64) *Engine {
	e.seed = seed
	return e
}

// WithRNG attaches a deterministic RNG factory (used when the engine generates
// state rather than ingesting it).
func (e *Engine) WithRNG(f rng.Factory) *Engine {
	e.rng = f
	return e
}

// GameID returns the engine's game identifier.
func (e *Engine) GameID() string { return e.gameID }

// IngestWorld persists a fully-built World as this engine's game state.
func (e *Engine) IngestWorld(ctx context.Context, w *model.World) error {
	return e.store.IngestWorld(ctx, e.gameID, w)
}

// LoadWorld reads this engine's game state back from the store into memory.
func (e *Engine) LoadWorld(ctx context.Context) (*model.World, error) {
	return e.store.LoadWorld(ctx, e.gameID)
}

// RenderReport loads game state from the store and renders the turn report for
// the given 1-based species number, byte-identical to fhc's sp%02d.rpt.t%d.
func (e *Engine) RenderReport(ctx context.Context, speciesNumber int, opts ReportOptions) ([]byte, error) {
	w, err := e.LoadWorld(ctx)
	if err != nil {
		return nil, err
	}
	sp := w.SpeciesByNumber(speciesNumber)
	if sp == nil {
		return nil, &SpeciesNotFoundError{Number: speciesNumber}
	}
	return RenderReport(w, sp, opts), nil
}

// SaveReports renders the turn report of every species in this engine's game
// (or only of speciesNumber when it is not 0) and persists them to the store
// atomically. It returns the turn number and the saved species numbers.
func (e *Engine) SaveReports(ctx context.Context, speciesNumber int, opts ReportOptions) (int, []int, error) {
	w, err := e.LoadWorld(ctx)
	if err != nil {
		return 0, nil, err
	}
	if speciesNumber != 0 && w.SpeciesByNumber(speciesNumber) == nil {
		return 0, nil, &SpeciesNotFoundError{Number: speciesNumber}
	}
	reports := make(map[int]string, len(w.Species))
	var saved []int
	for _, sp := range w.Species {
		if speciesNumber != 0 && sp.ID != speciesNumber {
			continue
		}
		reports[sp.ID] = string(RenderReport(w, sp, opts))
		saved = append(saved, sp.ID)
	}
	if err := e.store.SaveReports(ctx, e.gameID, w.Galaxy.TurnNumber, reports); err != nil {
		return 0, nil, err
	}
	return w.Galaxy.TurnNumber, saved, nil
}

// LoadReport reads a stored turn report for speciesNumber from the store. When
// turn is negative, the game's current turn number is used.
func (e *Engine) LoadReport(ctx context.Context, turn, speciesNumber int) (string, error) {
	if turn < 0 {
		w, err := e.LoadWorld(ctx)
		if err != nil {
			return "", err
		}
		turn = w.Galaxy.TurnNumber
	}
	return e.store.LoadReport(ctx, e.gameID, turn, speciesNumber)
}

// SpeciesNotFoundError reports a request for a species not present in the game.
type SpeciesNotFoundError struct{ Number int }

func (e *SpeciesNotFoundError) Error() string {
	return "engine: species not found: " + itoa(e.Number)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
