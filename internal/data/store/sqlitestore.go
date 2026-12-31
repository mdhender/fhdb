package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/mdhender/fhdb/internal/cerrs"
	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitemigration"
	"zombiezen.com/go/sqlite/sqlitex"
)

// SQLiteStore implements Store using SQLite database.
type SQLiteStore struct {
	pool *sqlitemigration.Pool
}

// prepareConn applies per-connection pragmas. WAL journal mode is set via the
// OpenWAL flag; foreign keys, busy timeout, and synchronous mode are not
// persisted and must be set on every connection.
func prepareConn(conn *sqlite.Conn) error {
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, pragma := range pragmas {
		if err := sqlitex.ExecuteTransient(conn, pragma, nil); err != nil {
			return err
		}
	}
	return nil
}

// appSchema defines the ordered list of schema migrations applied by
// sqlitemigration. The index of each script (1-based once applied) is tracked
// in the database via PRAGMA user_version, so scripts must only ever be
// appended, never reordered or edited once released. Statements use
// "IF NOT EXISTS" so databases created by earlier schema-management code
// migrate cleanly.
var appSchema = sqlitemigration.Schema{
	Migrations: []string{
		`
-- games & turns (master_seed defaults to 0x19191111 = 421073169)
CREATE TABLE IF NOT EXISTS games (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at TEXT NOT NULL,
  master_seed INTEGER NOT NULL DEFAULT 421073169
);

CREATE TABLE IF NOT EXISTS turn (
  game_id TEXT NOT NULL,
  num INTEGER NOT NULL,
  phase TEXT NOT NULL,
  started_at TEXT NOT NULL,
  ended_at TEXT,
  PRIMARY KEY (game_id, num),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

-- world snapshots
CREATE TABLE IF NOT EXISTS entity (
  game_id TEXT NOT NULL,
  turn_num INTEGER NOT NULL,
  id TEXT NOT NULL,
  kind TEXT NOT NULL,
  data BLOB NOT NULL,
  PRIMARY KEY (game_id, turn_num, id),
  FOREIGN KEY (game_id, turn_num) REFERENCES turn(game_id, num) ON DELETE CASCADE
);

-- orders
CREATE TABLE IF NOT EXISTS orders (
  game_id TEXT NOT NULL,
  turn_num INTEGER NOT NULL,
  actor TEXT NOT NULL,
  seq INTEGER NOT NULL,
  raw TEXT NOT NULL,
  normalized TEXT,
  status TEXT NOT NULL,
  error TEXT,
  PRIMARY KEY (game_id, turn_num, actor, seq),
  FOREIGN KEY (game_id, turn_num) REFERENCES turn(game_id, num) ON DELETE CASCADE
);

-- per-species turn reports
CREATE TABLE IF NOT EXISTS report (
  game_id     TEXT NOT NULL,
  turn_number INTEGER NOT NULL,
  sp_no       INTEGER NOT NULL,
  body        TEXT NOT NULL,
  created_at  TEXT NOT NULL,
  PRIMARY KEY (game_id, turn_number, sp_no),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

-- indexes
CREATE INDEX IF NOT EXISTS idx_turn_game_started ON turn(game_id, started_at);

-- fh domain model: stars, planets, species, namplas, ships, locations,
-- transactions, messages, and home system templates. Array-valued columns
-- (gas mixes, tech vectors, item inventories, contact bitfields) are JSON text.
-- Every table is scoped to a game and cascades on game deletion.
CREATE TABLE IF NOT EXISTS fh_galaxy (
  game_id       TEXT PRIMARY KEY,
  turn_number   INTEGER NOT NULL,
  num_species   INTEGER NOT NULL,
  d_num_species INTEGER NOT NULL,
  radius        INTEGER NOT NULL,
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_system (
  game_id     TEXT NOT NULL,
  x           INTEGER NOT NULL,
  y           INTEGER NOT NULL,
  z           INTEGER NOT NULL,
  star_type   INTEGER NOT NULL,
  color       INTEGER NOT NULL,
  size        INTEGER NOT NULL,
  home_system INTEGER NOT NULL,
  worm_here   INTEGER NOT NULL,
  worm_x      INTEGER NOT NULL,
  worm_y      INTEGER NOT NULL,
  worm_z      INTEGER NOT NULL,
  message     INTEGER NOT NULL,
  visited_by  TEXT NOT NULL,
  PRIMARY KEY (game_id, x, y, z),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_planet (
  game_id           TEXT NOT NULL,
  sys_x             INTEGER NOT NULL,
  sys_y             INTEGER NOT NULL,
  sys_z             INTEGER NOT NULL,
  orbit             INTEGER NOT NULL,
  temperature_class INTEGER NOT NULL,
  pressure_class    INTEGER NOT NULL,
  special           INTEGER NOT NULL,
  gas               TEXT NOT NULL,
  gas_percent       TEXT NOT NULL,
  diameter          INTEGER NOT NULL,
  gravity           INTEGER NOT NULL,
  mining_difficulty INTEGER NOT NULL,
  md_increase       INTEGER NOT NULL,
  econ_efficiency   INTEGER NOT NULL,
  message           INTEGER NOT NULL,
  PRIMARY KEY (game_id, sys_x, sys_y, sys_z, orbit),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_species (
  game_id            TEXT NOT NULL,
  sp_no              INTEGER NOT NULL,
  name               TEXT NOT NULL,
  govt_name          TEXT NOT NULL,
  govt_type          TEXT NOT NULL,
  x                  INTEGER NOT NULL,
  y                  INTEGER NOT NULL,
  z                  INTEGER NOT NULL,
  pn                 INTEGER NOT NULL,
  required_gas       INTEGER NOT NULL,
  required_gas_min   INTEGER NOT NULL,
  required_gas_max   INTEGER NOT NULL,
  neutral_gas        TEXT NOT NULL,
  poison_gas         TEXT NOT NULL,
  auto_orders        INTEGER NOT NULL,
  tech_level         TEXT NOT NULL,
  init_tech_level    TEXT NOT NULL,
  tech_knowledge     TEXT NOT NULL,
  tech_eps           TEXT NOT NULL,
  hp_original_base   INTEGER NOT NULL,
  econ_units         INTEGER NOT NULL,
  fleet_cost         INTEGER NOT NULL,
  fleet_percent_cost INTEGER NOT NULL,
  contact            TEXT NOT NULL,
  ally               TEXT NOT NULL,
  enemy              TEXT NOT NULL,
  num_namplas        INTEGER NOT NULL,
  num_ships          INTEGER NOT NULL,
  log                BLOB,
  PRIMARY KEY (game_id, sp_no),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_nampla (
  game_id         TEXT NOT NULL,
  sp_no           INTEGER NOT NULL,
  idx             INTEGER NOT NULL,
  name            TEXT NOT NULL,
  x               INTEGER NOT NULL,
  y               INTEGER NOT NULL,
  z               INTEGER NOT NULL,
  pn              INTEGER NOT NULL,
  status          INTEGER NOT NULL,
  hiding          INTEGER NOT NULL,
  hidden          INTEGER NOT NULL,
  siege_eff       INTEGER NOT NULL,
  shipyards       INTEGER NOT NULL,
  ius_needed      INTEGER NOT NULL,
  aus_needed      INTEGER NOT NULL,
  auto_ius        INTEGER NOT NULL,
  auto_aus        INTEGER NOT NULL,
  ius_to_install  INTEGER NOT NULL,
  aus_to_install  INTEGER NOT NULL,
  mi_base         INTEGER NOT NULL,
  ma_base         INTEGER NOT NULL,
  pop_units       INTEGER NOT NULL,
  items           TEXT NOT NULL,
  use_on_ambush   INTEGER NOT NULL,
  message         INTEGER NOT NULL,
  special         INTEGER NOT NULL,
  PRIMARY KEY (game_id, sp_no, idx),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_ship (
  game_id              TEXT NOT NULL,
  sp_no                INTEGER NOT NULL,
  idx                  INTEGER NOT NULL,
  name                 TEXT NOT NULL,
  x                    INTEGER NOT NULL,
  y                    INTEGER NOT NULL,
  z                    INTEGER NOT NULL,
  pn                   INTEGER NOT NULL,
  status               INTEGER NOT NULL,
  ship_type            INTEGER NOT NULL,
  dest_x               INTEGER NOT NULL,
  dest_y               INTEGER NOT NULL,
  dest_z               INTEGER NOT NULL,
  just_jumped          INTEGER NOT NULL,
  arrived_via_wormhole INTEGER NOT NULL,
  class                INTEGER NOT NULL,
  tonnage              INTEGER NOT NULL,
  items                TEXT NOT NULL,
  age                  INTEGER NOT NULL,
  remaining_cost       INTEGER NOT NULL,
  loading_point        INTEGER NOT NULL,
  unloading_point      INTEGER NOT NULL,
  special              INTEGER NOT NULL,
  PRIMARY KEY (game_id, sp_no, idx),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_location (
  game_id TEXT NOT NULL,
  seq     INTEGER NOT NULL,
  s       INTEGER NOT NULL,
  x       INTEGER NOT NULL,
  y       INTEGER NOT NULL,
  z       INTEGER NOT NULL,
  PRIMARY KEY (game_id, seq),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

-- interspecies transactions and message texts (#75)
CREATE TABLE IF NOT EXISTS fh_transaction (
  game_id   TEXT NOT NULL,
  seq       INTEGER NOT NULL,
  type      INTEGER NOT NULL,
  donor     INTEGER NOT NULL,
  recipient INTEGER NOT NULL,
  value     INTEGER NOT NULL,
  x         INTEGER NOT NULL,
  y         INTEGER NOT NULL,
  z         INTEGER NOT NULL,
  pn        INTEGER NOT NULL,
  number1   INTEGER NOT NULL,
  name1     TEXT NOT NULL,
  number2   INTEGER NOT NULL,
  name2     TEXT NOT NULL,
  number3   INTEGER NOT NULL,
  name3     TEXT NOT NULL,
  PRIMARY KEY (game_id, seq),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS fh_message (
  game_id TEXT NOT NULL,
  number  INTEGER NOT NULL,
  text    TEXT NOT NULL,
  PRIMARY KEY (game_id, number),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

-- home system templates, keyed by their number of planets (#77)
CREATE TABLE IF NOT EXISTS fh_template_planet (
  game_id           TEXT NOT NULL,
  num_planets       INTEGER NOT NULL,
  orbit             INTEGER NOT NULL,
  temperature_class INTEGER NOT NULL,
  pressure_class    INTEGER NOT NULL,
  special           INTEGER NOT NULL,
  gas               TEXT NOT NULL,
  gas_percent       TEXT NOT NULL,
  diameter          INTEGER NOT NULL,
  gravity           INTEGER NOT NULL,
  mining_difficulty INTEGER NOT NULL,
  md_increase       INTEGER NOT NULL,
  econ_efficiency   INTEGER NOT NULL,
  message           INTEGER NOT NULL,
  PRIMARY KEY (game_id, num_planets, orbit),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);

-- player applications to join a game
CREATE TABLE IF NOT EXISTS game_applications (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  game_id        TEXT NOT NULL,
  species_name   TEXT NOT NULL,
  homeworld_name TEXT NOT NULL,
  govt_name      TEXT NOT NULL,
  govt_type      TEXT NOT NULL,
  ml             INTEGER NOT NULL CHECK (ml BETWEEN 1 AND 15),
  gv             INTEGER NOT NULL CHECK (gv BETWEEN 1 AND 15),
  ls             INTEGER NOT NULL CHECK (ls BETWEEN 1 AND 15),
  bi             INTEGER NOT NULL CHECK (bi BETWEEN 1 AND 15),
  CHECK (ml + gv + ls + bi BETWEEN 4 AND 15),
  FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);
`,
	},
}

// openPool opens a migration-managed connection pool and blocks until all
// migrations have been applied, surfacing any migration error.
func openPool(dbPath string, flags sqlite.OpenFlags) (*sqlitemigration.Pool, error) {
	pool := sqlitemigration.NewPool(dbPath, appSchema, sqlitemigration.Options{
		Flags:       flags,
		PrepareConn: prepareConn,
	})

	// Take a connection to force migrations to complete and surface any error.
	conn, err := pool.Take(context.Background())
	if err != nil {
		pool.Close()
		return nil, err
	}
	pool.Put(conn)

	return pool, nil
}

// OpenSQLiteStore opens an existing SQLite store.
func OpenSQLiteStore(dbPath string) (*SQLiteStore, error) {
	_, err := os.Stat(dbPath)
	if os.IsNotExist(err) {
		return nil, cerrs.ErrNotExist
	}
	if err != nil {
		return nil, err
	}

	pool, err := openPool(dbPath, sqlite.OpenReadWrite|sqlite.OpenWAL|sqlite.OpenURI)
	if err != nil {
		return nil, errors.Join(cerrs.ErrSchemaUpgradeFailed, err)
	}

	return &SQLiteStore{pool: pool}, nil
}

// NewSQLiteStore creates a new SQLite store.
func NewSQLiteStore(dbPath string, force bool) (*SQLiteStore, error) {
	_, err := os.Stat(dbPath)
	exists := !os.IsNotExist(err)
	if exists {
		if !force {
			return nil, cerrs.ErrExists
		}
		if err := os.Remove(dbPath); err != nil {
			return nil, errors.Join(cerrs.ErrExists, err)
		}
	}

	pool, err := openPool(dbPath, sqlite.OpenReadWrite|sqlite.OpenCreate|sqlite.OpenWAL|sqlite.OpenURI)
	if err != nil {
		return nil, errors.Join(cerrs.ErrSchemaSetupFailed, err)
	}

	return &SQLiteStore{pool: pool}, nil
}

// CreateGame inserts a new game. If masterSeed is 0, DefaultMasterSeed is used.
func (s *SQLiteStore) CreateGame(ctx context.Context, id, name string, masterSeed uint64) error {
	if masterSeed == 0 {
		masterSeed = DefaultMasterSeed
	}
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)

	return sqlitex.Execute(conn, `
		INSERT INTO games (id, name, master_seed, created_at) VALUES (?, ?, ?, datetime('now'))
	`, &sqlitex.ExecOptions{Args: []any{id, name, int64(masterSeed)}})
}

// GetGame retrieves game metadata by ID.
func (s *SQLiteStore) GetGame(ctx context.Context, id string) (*Game, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var game *Game
	err = sqlitex.Execute(conn, `
		SELECT id, name, master_seed, created_at FROM games WHERE id = ?
	`, &sqlitex.ExecOptions{
		Args: []any{id},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			game = &Game{
				ID:         stmt.ColumnText(0),
				Name:       stmt.ColumnText(1),
				MasterSeed: uint64(stmt.ColumnInt64(2)),
				CreatedAt:  stmt.ColumnText(3),
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if game == nil {
		return nil, cerrs.ErrNotExist
	}
	return game, nil
}

// DefaultGame returns the sole game in the database, or an error if zero or
// multiple games exist.
func (s *SQLiteStore) DefaultGame(ctx context.Context) (*Game, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var games []*Game
	err = sqlitex.Execute(conn, `
		SELECT id, name, master_seed, created_at FROM games ORDER BY created_at, id
	`, &sqlitex.ExecOptions{
		ResultFunc: func(stmt *sqlite.Stmt) error {
			games = append(games, &Game{
				ID:         stmt.ColumnText(0),
				Name:       stmt.ColumnText(1),
				MasterSeed: uint64(stmt.ColumnInt64(2)),
				CreatedAt:  stmt.ColumnText(3),
			})
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	switch len(games) {
	case 0:
		return nil, cerrs.ErrNotExist
	case 1:
		return games[0], nil
	default:
		return nil, fmt.Errorf("database contains %d games; specify a game ID", len(games))
	}
}

// CreateTurn inserts a new turn.
func (s *SQLiteStore) CreateTurn(ctx context.Context, gameID string, turnNum int, phase string) error {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)

	return sqlitex.Execute(conn, `
		INSERT INTO turn (game_id, num, phase, started_at) VALUES (?, ?, ?, datetime('now'))
	`, &sqlitex.ExecOptions{Args: []any{gameID, turnNum, phase}})
}

// GetCurrentTurn finds the latest turn.
func (s *SQLiteStore) GetCurrentTurn(ctx context.Context, gameID string) (*Turn, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var turn *Turn
	err = sqlitex.Execute(conn, `
		SELECT game_id, num, phase, started_at, ended_at
		FROM turn
		WHERE game_id = ?
		ORDER BY num DESC, started_at DESC
		LIMIT 1
	`, &sqlitex.ExecOptions{
		Args: []any{gameID},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			turn = &Turn{
				GameID:    stmt.ColumnText(0),
				Num:       stmt.ColumnInt(1),
				Phase:     stmt.ColumnText(2),
				StartedAt: stmt.ColumnText(3),
				EndedAt:   stmt.ColumnText(4),
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if turn == nil {
		return nil, cerrs.ErrNotImplemented
	}
	return turn, nil
}

// SaveSnapshot saves entities.
func (s *SQLiteStore) SaveSnapshot(ctx context.Context, gameID string, turnNum int, entities []Entity) (err error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)

	defer sqlitex.Transaction(conn)(&err)

	// Delete existing entities for this turn
	if err = sqlitex.Execute(conn, `
		DELETE FROM entity WHERE game_id = ? AND turn_num = ?
	`, &sqlitex.ExecOptions{Args: []any{gameID, turnNum}}); err != nil {
		return err
	}

	// Insert new entities
	for _, entity := range entities {
		if err = sqlitex.Execute(conn, `
			INSERT INTO entity (game_id, turn_num, id, kind, data) VALUES (?, ?, ?, ?, ?)
		`, &sqlitex.ExecOptions{Args: []any{gameID, turnNum, entity.ID, entity.Kind, entity.Data}}); err != nil {
			return err
		}
	}

	return err
}

// LoadSnapshot loads entities.
func (s *SQLiteStore) LoadSnapshot(ctx context.Context, gameID string, turnNum int) ([]Entity, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var entities []Entity
	err = sqlitex.Execute(conn, `
		SELECT id, kind, data FROM entity WHERE game_id = ? AND turn_num = ?
	`, &sqlitex.ExecOptions{
		Args: []any{gameID, turnNum},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			data := make([]byte, stmt.ColumnLen(2))
			stmt.ColumnBytes(2, data)
			entities = append(entities, Entity{
				ID:   stmt.ColumnText(0),
				Kind: stmt.ColumnText(1),
				Data: data,
			})
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return entities, nil
}

// SaveOrders saves orders.
func (s *SQLiteStore) SaveOrders(ctx context.Context, gameID string, turnNum int, actor string, orders []Order) (err error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)

	defer sqlitex.Transaction(conn)(&err)

	// Delete existing orders
	if err = sqlitex.Execute(conn, `
		DELETE FROM orders WHERE game_id = ? AND turn_num = ? AND actor = ?
	`, &sqlitex.ExecOptions{Args: []any{gameID, turnNum, actor}}); err != nil {
		return err
	}

	// Insert new orders
	for _, order := range orders {
		if err = sqlitex.Execute(conn, `
			INSERT INTO orders (game_id, turn_num, actor, seq, raw, normalized, status, error)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, &sqlitex.ExecOptions{Args: []any{gameID, turnNum, actor, order.Seq, order.Raw, order.Normalized, order.Status, order.Error}}); err != nil {
			return err
		}
	}

	return err
}

// GetOrders retrieves orders.
func (s *SQLiteStore) GetOrders(ctx context.Context, gameID string, turnNum int, actor string) ([]Order, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var orders []Order
	err = sqlitex.Execute(conn, `
		SELECT seq, raw, normalized, status, error FROM orders
		WHERE game_id = ? AND turn_num = ? AND actor = ?
		ORDER BY seq
	`, &sqlitex.ExecOptions{
		Args: []any{gameID, turnNum, actor},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			orders = append(orders, Order{
				Seq:        stmt.ColumnInt(0),
				Raw:        stmt.ColumnText(1),
				Normalized: stmt.ColumnText(2),
				Status:     stmt.ColumnText(3),
				Error:      stmt.ColumnText(4),
			})
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return orders, nil
}

// GetSchemaVersion returns the current schema version, which is the number of
// applied migrations as tracked by PRAGMA user_version.
func (s *SQLiteStore) GetSchemaVersion(ctx context.Context) (string, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return "", err
	}
	defer s.pool.Put(conn)

	var version int
	err = sqlitex.Execute(conn, "PRAGMA user_version;", &sqlitex.ExecOptions{
		ResultFunc: func(stmt *sqlite.Stmt) error {
			version = stmt.ColumnInt(0)
			return nil
		},
	})
	if err != nil {
		return "", err
	}
	return strconv.Itoa(version), nil
}

// UpgradeSchema ensures all pending migrations have been applied. Migrations
// are applied automatically by sqlitemigration when the pool is opened, so this
// simply forces a connection acquisition to surface any migration error.
func (s *SQLiteStore) UpgradeSchema(ctx context.Context) error {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return errors.Join(cerrs.ErrSchemaUpgradeFailed, err)
	}
	s.pool.Put(conn)
	return nil
}

// CreateApplication inserts a player's application to join a game and returns
// its auto-incremented ID.
func (s *SQLiteStore) CreateApplication(ctx context.Context, app *GameApplication) (int64, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return 0, err
	}
	defer s.pool.Put(conn)

	err = sqlitex.Execute(conn, `
		INSERT INTO game_applications (game_id, species_name, homeworld_name, govt_name, govt_type, ml, gv, ls, bi)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, &sqlitex.ExecOptions{
		Args: []any{
			app.GameID,
			app.SpeciesName,
			app.HomeworldName,
			app.GovtName,
			app.GovtType,
			app.ML,
			app.GV,
			app.LS,
			app.BI,
		},
	})
	if err != nil {
		return 0, err
	}
	id := conn.LastInsertRowID()
	app.ID = id
	return id, nil
}

// GetApplication retrieves a single application by game and ID.
func (s *SQLiteStore) GetApplication(ctx context.Context, gameID string, id int64) (*GameApplication, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var app *GameApplication
	err = sqlitex.Execute(conn, `
		SELECT id, game_id, species_name, homeworld_name, govt_name, govt_type, ml, gv, ls, bi
		FROM game_applications
		WHERE game_id = ? AND id = ?
	`, &sqlitex.ExecOptions{
		Args: []any{gameID, id},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			app = &GameApplication{
				ID:            stmt.ColumnInt64(0),
				GameID:        stmt.ColumnText(1),
				SpeciesName:   stmt.ColumnText(2),
				HomeworldName: stmt.ColumnText(3),
				GovtName:      stmt.ColumnText(4),
				GovtType:      stmt.ColumnText(5),
				ML:            stmt.ColumnInt(6),
				GV:            stmt.ColumnInt(7),
				LS:            stmt.ColumnInt(8),
				BI:            stmt.ColumnInt(9),
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, cerrs.ErrNotExist
	}
	return app, nil
}

// NextApplication retrieves the pending application with the lowest ID for gameID.
func (s *SQLiteStore) NextApplication(ctx context.Context, gameID string) (*GameApplication, error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return nil, err
	}
	defer s.pool.Put(conn)

	var app *GameApplication
	err = sqlitex.Execute(conn, `
		SELECT id, game_id, species_name, homeworld_name, govt_name, govt_type, ml, gv, ls, bi
		FROM game_applications
		WHERE game_id = ?
		ORDER BY id ASC
		LIMIT 1
	`, &sqlitex.ExecOptions{
		Args: []any{gameID},
		ResultFunc: func(stmt *sqlite.Stmt) error {
			app = &GameApplication{
				ID:            stmt.ColumnInt64(0),
				GameID:        stmt.ColumnText(1),
				SpeciesName:   stmt.ColumnText(2),
				HomeworldName: stmt.ColumnText(3),
				GovtName:      stmt.ColumnText(4),
				GovtType:      stmt.ColumnText(5),
				ML:            stmt.ColumnInt(6),
				GV:            stmt.ColumnInt(7),
				LS:            stmt.ColumnInt(8),
				BI:            stmt.ColumnInt(9),
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, cerrs.ErrNotExist
	}
	return app, nil
}

// DeleteApplication removes the application with the given game and ID.
func (s *SQLiteStore) DeleteApplication(ctx context.Context, gameID string, id int64) error {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)

	return sqlitex.Execute(conn, `
		DELETE FROM game_applications
		WHERE game_id = ? AND id = ?
	`, &sqlitex.ExecOptions{Args: []any{gameID, id}})
}

// Close closes the database.
func (s *SQLiteStore) Close() error {
	return s.pool.Close()
}
