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
