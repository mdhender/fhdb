package engine_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mdhender/fhdb/internal/data/store"
	"github.com/mdhender/fhdb/internal/engine"
	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

func TestCreateHomeSystemTemplatesOnlyGeneratesMissing(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()

	st, err := store.Create(ctx, dir, store.CreateOptions{ID: "test"})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer st.Close()

	eng := engine.New(st, "test").WithSeed(100)
	if _, err := eng.CreateGalaxy(ctx, engine.GalaxyOptions{Species: 4}); err != nil {
		t.Fatalf("create galaxy: %v", err)
	}

	// First run creates all templates 3..9.
	created, err := eng.CreateHomeSystemTemplates(ctx)
	if err != nil {
		t.Fatalf("first CreateHomeSystemTemplates: %v", err)
	}
	wantAll := []int{3, 4, 5, 6, 7, 8, 9}
	if !reflect.DeepEqual(created, wantAll) {
		t.Fatalf("first created = %v, want %v", created, wantAll)
	}

	before, err := eng.LoadWorld(ctx)
	if err != nil {
		t.Fatalf("load world: %v", err)
	}

	// Second run with a different seed creates nothing and leaves existing
	// templates unchanged.
	created, err = engine.New(st, "test").WithSeed(200).CreateHomeSystemTemplates(ctx)
	if err != nil {
		t.Fatalf("second CreateHomeSystemTemplates: %v", err)
	}
	if len(created) != 0 {
		t.Fatalf("second created = %v, want none", created)
	}
	afterNoop, err := eng.LoadWorld(ctx)
	if err != nil {
		t.Fatalf("load world after noop: %v", err)
	}
	if !reflect.DeepEqual(afterNoop.HomeSystemTemplates, before.HomeSystemTemplates) {
		t.Fatal("existing templates changed when none were missing")
	}

	// Delete templates 4 and 7 (whole templates) and one orbit from template 6
	// directly in fh_template_planet, simulating GM edits.
	conn, err := sqlite.OpenConn(filepath.Join(dir, "game.db"), sqlite.OpenReadWrite)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := sqlitex.ExecuteScript(conn, `
		DELETE FROM fh_template_planet WHERE num_planets IN (4, 7);
		DELETE FROM fh_template_planet WHERE num_planets = 6 AND orbit = 2;
	`, nil); err != nil {
		conn.Close()
		t.Fatalf("delete templates: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close sqlite: %v", err)
	}

	// Regenerating with a new seed should create only 4, 6, and 7 and leave
	// 3, 5, 8, and 9 untouched.
	created, err = engine.New(st, "test").WithSeed(300).CreateHomeSystemTemplates(ctx)
	if err != nil {
		t.Fatalf("regen CreateHomeSystemTemplates: %v", err)
	}
	wantRegen := []int{4, 6, 7}
	if !reflect.DeepEqual(created, wantRegen) {
		t.Fatalf("regen created = %v, want %v", created, wantRegen)
	}

	afterRegen, err := eng.LoadWorld(ctx)
	if err != nil {
		t.Fatalf("load world after regen: %v", err)
	}
	for _, n := range []int{3, 5, 8, 9} {
		if !reflect.DeepEqual(afterRegen.HomeSystemTemplates[n], before.HomeSystemTemplates[n]) {
			t.Errorf("template %d was modified despite already existing", n)
		}
	}
	for _, n := range wantRegen {
		if len(afterRegen.HomeSystemTemplates[n]) != n {
			t.Errorf("regenerated template %d has %d planets, want %d", n, len(afterRegen.HomeSystemTemplates[n]), n)
		}
	}
}

func TestDeleteHomeSystemTemplates(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()

	st, err := store.Create(ctx, dir, store.CreateOptions{ID: "test"})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer st.Close()

	eng := engine.New(st, "test").WithSeed(100)
	if _, err := eng.CreateGalaxy(ctx, engine.GalaxyOptions{Species: 4}); err != nil {
		t.Fatalf("create galaxy: %v", err)
	}
	if _, err := eng.CreateHomeSystemTemplates(ctx); err != nil {
		t.Fatalf("CreateHomeSystemTemplates: %v", err)
	}

	before, err := eng.LoadWorld(ctx)
	if err != nil {
		t.Fatalf("load world: %v", err)
	}

	// Deleting existing counts plus nonexistent/duplicate counts succeeds with no error.
	deleted, err := eng.DeleteHomeSystemTemplates(ctx, []int{7, 99, 4, 4, 2})
	if err != nil {
		t.Fatalf("DeleteHomeSystemTemplates: %v", err)
	}
	wantDeleted := []int{4, 7}
	if !reflect.DeepEqual(deleted, wantDeleted) {
		t.Fatalf("deleted = %v, want %v", deleted, wantDeleted)
	}

	afterDel, err := eng.LoadWorld(ctx)
	if err != nil {
		t.Fatalf("load world after delete: %v", err)
	}
	for _, n := range wantDeleted {
		if _, ok := afterDel.HomeSystemTemplates[n]; ok {
			t.Errorf("template %d still present after delete", n)
		}
	}
	for _, n := range []int{3, 5, 6, 8, 9} {
		if !reflect.DeepEqual(afterDel.HomeSystemTemplates[n], before.HomeSystemTemplates[n]) {
			t.Errorf("template %d changed unexpectedly", n)
		}
	}

	// Deleting already-missing counts is a no-op with no error.
	deleted, err = eng.DeleteHomeSystemTemplates(ctx, []int{4, 7, 10})
	if err != nil {
		t.Fatalf("second DeleteHomeSystemTemplates: %v", err)
	}
	if len(deleted) != 0 {
		t.Fatalf("second deleted = %v, want none", deleted)
	}

	// Regenerating with a different seed recreates only 4 and 7.
	created, err := engine.New(st, "test").WithSeed(999).CreateHomeSystemTemplates(ctx)
	if err != nil {
		t.Fatalf("regen CreateHomeSystemTemplates: %v", err)
	}
	if !reflect.DeepEqual(created, wantDeleted) {
		t.Fatalf("regen created = %v, want %v", created, wantDeleted)
	}
}

func TestAcceptSpecies(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()

	st, err := store.Create(ctx, dir, store.CreateOptions{ID: "test"})
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	defer st.Close()

	eng := engine.New(st, "test").WithSeed(100)
	if _, err := eng.CreateGalaxy(ctx, engine.GalaxyOptions{Species: 4}); err != nil {
		t.Fatalf("create galaxy: %v", err)
	}
	if _, err := eng.CreateHomeSystemTemplates(ctx); err != nil {
		t.Fatalf("CreateHomeSystemTemplates: %v", err)
	}

	// No applications yet.
	if _, err := eng.AcceptSpecies(ctx, 0, 4); err == nil {
		t.Fatal("expected error when no applications exist")
	}

	id1, err := st.CreateApplication(ctx, &store.GameApplication{
		GameID: "test", SpeciesName: "Alderaan", HomeworldName: "Optimus",
		GovtName: "His Majesty", GovtType: "Monarchy", ML: 10, GV: 1, LS: 1, BI: 3,
	})
	if err != nil {
		t.Fatalf("CreateApplication 1: %v", err)
	}
	id2, err := st.CreateApplication(ctx, &store.GameApplication{
		GameID: "test", SpeciesName: "Bantustan", HomeworldName: "The Nest",
		GovtName: "Greater One", GovtType: "Matriarchy", ML: 4, GV: 4, LS: 4, BI: 3,
	})
	if err != nil {
		t.Fatalf("CreateApplication 2: %v", err)
	}
	id3, err := st.CreateApplication(ctx, &store.GameApplication{
		GameID: "test", SpeciesName: "Charabon", HomeworldName: "Nexus Eleven",
		GovtName: "High Council", GovtType: "Republic", ML: 1, GV: 12, LS: 1, BI: 1,
	})
	if err != nil {
		t.Fatalf("CreateApplication 3: %v", err)
	}

	// Explicit ID skips lowest ID and deletes only the accepted row.
	sp1, err := eng.AcceptSpecies(ctx, id2, 4)
	if err != nil {
		t.Fatalf("AcceptSpecies id2: %v", err)
	}
	if sp1.ID != 1 || sp1.Name != "Bantustan" {
		t.Fatalf("got species #%d %q, want #1 Bantustan", sp1.ID, sp1.Name)
	}
	if _, err := eng.AcceptSpecies(ctx, id2, 4); err == nil {
		t.Fatal("expected error re-accepting deleted application id2")
	}

	// Default (id == 0) picks lowest remaining ID (id1), then id3.
	sp2, err := eng.AcceptSpecies(ctx, 0, 4)
	if err != nil {
		t.Fatalf("AcceptSpecies default 1: %v", err)
	}
	if sp2.ID != 2 || sp2.Name != "Alderaan" {
		t.Fatalf("got species #%d %q, want #2 Alderaan", sp2.ID, sp2.Name)
	}
	sp3, err := eng.AcceptSpecies(ctx, 0, 4)
	if err != nil {
		t.Fatalf("AcceptSpecies default 2: %v", err)
	}
	if sp3.ID != 3 || sp3.Name != "Charabon" {
		t.Fatalf("got species #%d %q, want #3 Charabon", sp3.ID, sp3.Name)
	}
	_ = id1
	_ = id3

	// Queue is now empty.
	if _, err := eng.AcceptSpecies(ctx, 0, 4); err == nil {
		t.Fatal("expected error when queue is empty")
	}
}
