package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mdhender/fhdb/internal/cerrs"
	"zombiezen.com/go/sqlite/sqlitex"
)

func TestSaveLoadSnapshot(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	st, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()

	if err := st.CreateGame(ctx, "game1", "Test Game", DefaultMasterSeed); err != nil {
		t.Fatalf("failed to create game: %v", err)
	}

	if err := st.CreateTurn(ctx, "game1", 1, "production"); err != nil {
		t.Fatalf("failed to create turn: %v", err)
	}

	testData := []Entity{
		{ID: "planet-1", Kind: "planet", Data: []byte(`{"name":"Earth","population":1000}`)},
		{ID: "ship-1", Kind: "ship", Data: []byte(`{"name":"Enterprise","tonnage":5000}`)},
		{ID: "species-1", Kind: "species", Data: []byte(`{"name":"Humans","tech_level":10}`)},
	}

	if err := st.SaveSnapshot(ctx, "game1", 1, testData); err != nil {
		t.Fatalf("failed to save snapshot: %v", err)
	}

	loaded, err := st.LoadSnapshot(ctx, "game1", 1)
	if err != nil {
		t.Fatalf("failed to load snapshot: %v", err)
	}

	if len(loaded) != len(testData) {
		t.Fatalf("expected %d entities, got %d", len(testData), len(loaded))
	}

	for i, entity := range loaded {
		if entity.ID != testData[i].ID {
			t.Errorf("entity %d: expected ID %q, got %q", i, testData[i].ID, entity.ID)
		}
		if entity.Kind != testData[i].Kind {
			t.Errorf("entity %d: expected Kind %q, got %q", i, testData[i].Kind, entity.Kind)
		}
		if string(entity.Data) != string(testData[i].Data) {
			t.Errorf("entity %d: expected Data %q, got %q", i, string(testData[i].Data), string(entity.Data))
		}
	}
}

func TestForeignKeyCascade(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	st, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()

	if err := st.CreateGame(ctx, "game1", "Test Game", DefaultMasterSeed); err != nil {
		t.Fatalf("failed to create game: %v", err)
	}

	if err := st.CreateTurn(ctx, "game1", 1, "production"); err != nil {
		t.Fatalf("failed to create turn: %v", err)
	}

	testData := []Entity{
		{ID: "planet-1", Kind: "planet", Data: []byte(`{"name":"Earth"}`)},
	}

	if err := st.SaveSnapshot(ctx, "game1", 1, testData); err != nil {
		t.Fatalf("failed to save snapshot: %v", err)
	}

	conn, err := st.pool.Take(ctx)
	if err != nil {
		t.Fatalf("failed to take conn: %v", err)
	}
	err = sqlitex.Execute(conn, "DELETE FROM games WHERE id = ?", &sqlitex.ExecOptions{Args: []any{"game1"}})
	st.pool.Put(conn)
	if err != nil {
		t.Fatalf("failed to delete game: %v", err)
	}

	loaded, err := st.LoadSnapshot(ctx, "game1", 1)
	if err != nil {
		t.Fatalf("failed to load snapshot: %v", err)
	}

	if len(loaded) != 0 {
		t.Errorf("expected cascade delete to remove entities, but got %d entities", len(loaded))
	}
}

func TestSchemaUpgrade(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	st, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	st.Close()

	st2, err := OpenSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to open existing store: %v", err)
	}
	defer st2.Close()

	version, err := st2.GetSchemaVersion(context.Background())
	if err != nil {
		t.Fatalf("failed to get schema version: %v", err)
	}

	// sqlitemigration tracks the number of applied migrations in user_version.
	want := strconv.Itoa(len(appSchema.Migrations))
	if version != want {
		t.Errorf("expected version %q, got %q", want, version)
	}
}

func TestNewSQLiteStoreWithForce(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	st1, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	st1.Close()

	_, err = NewSQLiteStore(dbPath, false)
	if err == nil {
		t.Fatal("expected error when creating store without force flag")
	}

	st2, err := NewSQLiteStore(dbPath, true)
	if err != nil {
		t.Fatalf("failed to create store with force flag: %v", err)
	}
	defer st2.Close()

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Error("database file should exist after force create")
	}
}

func TestSaveLoadReport(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	st, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer st.Close()

	if err := st.CreateGame(ctx, "g1", "Test Game", DefaultMasterSeed); err != nil {
		t.Fatalf("create game: %v", err)
	}

	// Missing report returns ErrNotExist.
	if _, err := st.LoadReport(ctx, "g1", 0, 1); !errors.Is(err, cerrs.ErrNotExist) {
		t.Fatalf("LoadReport missing: got %v, want ErrNotExist", err)
	}

	// Save turn 0 reports for two species.
	want := map[int]string{
		1: "\t\t\tSTART OF SETUP\nScan of home star system\n",
		2: "\t\t\tSTART OF SETUP\nSpecies 2 report\n",
	}
	if err := st.SaveReports(ctx, "g1", 0, want); err != nil {
		t.Fatalf("SaveReports: %v", err)
	}
	for sp, body := range want {
		got, err := st.LoadReport(ctx, "g1", 0, sp)
		if err != nil {
			t.Fatalf("LoadReport sp%02d: %v", sp, err)
		}
		if got != body {
			t.Errorf("sp%02d: got %q, want %q", sp, got, body)
		}
	}

	// Overwrite species 1 turn 0 report without touching species 2.
	if err := st.SaveReports(ctx, "g1", 0, map[int]string{1: "updated\n"}); err != nil {
		t.Fatalf("SaveReports overwrite: %v", err)
	}
	if got, err := st.LoadReport(ctx, "g1", 0, 1); err != nil || got != "updated\n" {
		t.Errorf("after overwrite sp01: got (%q, %v), want (%q, nil)", got, err, "updated\n")
	}
	if got, err := st.LoadReport(ctx, "g1", 0, 2); err != nil || got != want[2] {
		t.Errorf("after overwrite sp02: got (%q, %v), want (%q, nil)", got, err, want[2])
	}

	// Deleting the game cascades to reports.
	conn, err := st.pool.Take(ctx)
	if err != nil {
		t.Fatalf("take conn: %v", err)
	}
	err = sqlitex.Execute(conn, "DELETE FROM games WHERE id = ?", &sqlitex.ExecOptions{Args: []any{"g1"}})
	st.pool.Put(conn)
	if err != nil {
		t.Fatalf("delete game: %v", err)
	}
	if _, err := st.LoadReport(ctx, "g1", 0, 1); !errors.Is(err, cerrs.ErrNotExist) {
		t.Errorf("after cascade delete: got %v, want ErrNotExist", err)
	}
}

func TestGameApplications(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	st, err := NewSQLiteStore(dbPath, false)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer st.Close()

	if err := st.CreateGame(ctx, "g1", "Test Game", DefaultMasterSeed); err != nil {
		t.Fatalf("create game: %v", err)
	}

	// Empty queue returns ErrNotExist.
	if _, err := st.NextApplication(ctx, "g1"); !errors.Is(err, cerrs.ErrNotExist) {
		t.Fatalf("NextApplication empty: got %v, want ErrNotExist", err)
	}

	// Invalid tech levels are rejected by CHECK constraints.
	badApps := []*GameApplication{
		{GameID: "g1", SpeciesName: "BadOne", HomeworldName: "World1", GovtName: "King1", GovtType: "Monarchy", ML: 0, GV: 5, LS: 5, BI: 5},
		{GameID: "g1", SpeciesName: "BadTwo", HomeworldName: "World2", GovtName: "King2", GovtType: "Monarchy", ML: 16, GV: 1, LS: 1, BI: 1},
		{GameID: "g1", SpeciesName: "BadThree", HomeworldName: "World3", GovtName: "King3", GovtType: "Monarchy", ML: 5, GV: 5, LS: 5, BI: 1},
	}
	for i, bad := range badApps {
		if _, err := st.CreateApplication(ctx, bad); err == nil {
			t.Errorf("badApps[%d]: expected CHECK constraint error, got nil", i)
		}
	}

	// Insert two valid applications.
	id1, err := st.CreateApplication(ctx, &GameApplication{
		GameID: "g1", SpeciesName: "Alderaan", HomeworldName: "Optimus",
		GovtName: "His Majesty", GovtType: "Monarchy", ML: 10, GV: 1, LS: 1, BI: 3,
	})
	if err != nil {
		t.Fatalf("CreateApplication 1: %v", err)
	}
	id2, err := st.CreateApplication(ctx, &GameApplication{
		GameID: "g1", SpeciesName: "Bantustan", HomeworldName: "The Nest",
		GovtName: "Greater One", GovtType: "Matriarchy", ML: 4, GV: 4, LS: 4, BI: 3,
	})
	if err != nil {
		t.Fatalf("CreateApplication 2: %v", err)
	}
	if id2 <= id1 {
		t.Fatalf("expected id2 (%d) > id1 (%d)", id2, id1)
	}

	// NextApplication returns the lowest ID.
	next, err := st.NextApplication(ctx, "g1")
	if err != nil {
		t.Fatalf("NextApplication: %v", err)
	}
	if next.ID != id1 || next.SpeciesName != "Alderaan" || next.ML != 10 || next.BI != 3 {
		t.Fatalf("NextApplication got %+v, want id %d Alderaan", next, id1)
	}

	// Delete the highest ID and insert another; AUTOINCREMENT must not reuse id2.
	if err := st.DeleteApplication(ctx, "g1", id2); err != nil {
		t.Fatalf("DeleteApplication id2: %v", err)
	}
	if _, err := st.GetApplication(ctx, "g1", id2); !errors.Is(err, cerrs.ErrNotExist) {
		t.Fatalf("GetApplication deleted: got %v, want ErrNotExist", err)
	}
	id3, err := st.CreateApplication(ctx, &GameApplication{
		GameID: "g1", SpeciesName: "Charabon", HomeworldName: "Nexus Eleven",
		GovtName: "High Council", GovtType: "Republic", ML: 1, GV: 12, LS: 1, BI: 1,
	})
	if err != nil {
		t.Fatalf("CreateApplication 3: %v", err)
	}
	if id3 <= id2 {
		t.Fatalf("AUTOINCREMENT reused or did not advance: id2=%d, id3=%d", id2, id3)
	}

	// Deleting the game cascades to game_applications.
	conn, err := st.pool.Take(ctx)
	if err != nil {
		t.Fatalf("take conn: %v", err)
	}
	err = sqlitex.Execute(conn, "DELETE FROM games WHERE id = ?", &sqlitex.ExecOptions{Args: []any{"g1"}})
	st.pool.Put(conn)
	if err != nil {
		t.Fatalf("delete game: %v", err)
	}
	if _, err := st.NextApplication(ctx, "g1"); !errors.Is(err, cerrs.ErrNotExist) {
		t.Errorf("after cascade delete: got %v, want ErrNotExist", err)
	}
}
