package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mdhender/fhdb/internal/config"
	"github.com/mdhender/fhdb/internal/engine"
	"github.com/mdhender/fhdb/internal/model"
	"github.com/peterbourgon/ff/v4"
)

// openEngine opens the game in dir and returns an engine on it with the
// given seed (or the game's master seed when seed is 0), and a function that
// closes the store.
func openEngine(ctx context.Context, dir string, seed uint64) (*engine.Engine, func(), error) {
	st, g, err := openGame(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	if seed == 0 {
		seed = g.MasterSeed
	}
	return engine.New(st, g.ID).WithSeed(seed), func() { st.Close() }, nil
}

// newCreateGalaxyCmd builds "create galaxy": generate the stars and planets
// of a game created with "create game".
func newCreateGalaxyCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("galaxy").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	species := fs.IntLong("num-species", 0, "Number of species")
	stars := fs.IntLong("stars", 0, "Number of stars (default: suggested from --num-species)")
	radius := fs.IntLong("radius", 0, "Galactic radius in parsecs (default: suggested from --stars)")
	suggest := fs.BoolLong("suggest-values", "Print the suggested number of stars and radius, and create nothing")
	lessCrowded := fs.BoolLong("less-crowded", "Suggest 50% more stars")
	seed := fs.Uint64Long("seed", 0, "Seed for the random numbers (default: game master seed)")
	return &ff.Command{
		Name:      "galaxy",
		Usage:     "fh create galaxy --num-species N [--stars N] [--radius N] [--path GAMEDIR] [--seed N]",
		ShortHelp: "Create a new galaxy",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			if err := requireFlags(fs, "num-species"); err != nil {
				return err
			}
			o := engine.GalaxyOptions{Species: *species, Stars: *stars, Radius: *radius, LessCrowded: *lessCrowded}
			if *suggest {
				o, err := engine.SuggestGalaxy(o, true)
				if err != nil {
					return err
				}
				crowded := ""
				if o.LessCrowded {
					crowded = "less crowded "
				}
				fmt.Printf("fh: for %d species, a %sgalaxy needs about %d star systems.\n", o.Species, crowded, o.Stars)
				fmt.Printf("fh: for %d stars, the galaxy should have a radius of about %d parsecs.\n", o.Stars, o.Radius)
				return nil
			}
			eng, closeStore, err := openEngine(ctx, *path, *seed)
			if err != nil {
				return err
			}
			defer closeStore()
			w, err := eng.CreateGalaxy(ctx, o)
			if err != nil {
				return fmt.Errorf("create galaxy: %w", err)
			}
			planets, wormholes := 0, 0
			for _, s := range w.Systems {
				planets += len(s.Planets)
				if s.WormHere {
					wormholes++
				}
			}
			fmt.Printf("fh: create galaxy: radius %d, %d stars, %d planets, %d natural wormholes, room for %d species\n",
				w.Galaxy.Radius, len(w.Systems), planets, wormholes/2, w.Galaxy.DNumSpecies)
			return nil
		},
	}
}

// newCreateTemplatesCmd builds "create home-system-templates".
func newCreateTemplatesCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("home-system-templates").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	seed := fs.Uint64Long("seed", 0, "Seed for the random numbers (default: game master seed)")
	return &ff.Command{
		Name:      "home-system-templates",
		Usage:     "fh create home-system-templates [--path GAMEDIR] [--seed N]",
		ShortHelp: "Create home system templates",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			eng, closeStore, err := openEngine(ctx, *path, *seed)
			if err != nil {
				return err
			}
			defer closeStore()
			created, err := eng.CreateHomeSystemTemplates(ctx)
			if err != nil {
				return fmt.Errorf("create home-system-templates: %w", err)
			}
			switch len(created) {
			case 0:
				fmt.Println("fh: create home-system-templates: all templates already exist")
			case 1:
				fmt.Printf("fh: create home-system-templates: created template for %d planets\n", created[0])
			default:
				parts := make([]string, len(created))
				for i, n := range created {
					parts[i] = strconv.Itoa(n)
				}
				fmt.Printf("fh: create home-system-templates: created templates for %s planets\n", strings.Join(parts, ", "))
			}
			return nil
		},
	}
}

// newDeleteTemplatesCmd builds "delete home-system-templates".
func newDeleteTemplatesCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("home-system-templates").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	return &ff.Command{
		Name:      "home-system-templates",
		Usage:     "fh delete home-system-templates [--path GAMEDIR] [N...]",
		ShortHelp: "Delete home system templates",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			counts := make([]int, 0, len(args))
			for _, arg := range args {
				n, err := strconv.Atoi(arg)
				if err != nil {
					return fmt.Errorf("delete home-system-templates: invalid planet count %q: %w", arg, err)
				}
				counts = append(counts, n)
			}
			eng, closeStore, err := openEngine(ctx, *path, 0)
			if err != nil {
				return err
			}
			defer closeStore()
			deleted, err := eng.DeleteHomeSystemTemplates(ctx, counts)
			if err != nil {
				return fmt.Errorf("delete home-system-templates: %w", err)
			}
			switch len(deleted) {
			case 0:
				fmt.Println("fh: delete home-system-templates: no templates deleted")
			case 1:
				fmt.Printf("fh: delete home-system-templates: deleted template for %d planets\n", deleted[0])
			default:
				parts := make([]string, len(deleted))
				for i, n := range deleted {
					parts[i] = strconv.Itoa(n)
				}
				fmt.Printf("fh: delete home-system-templates: deleted templates for %s planets\n", strings.Join(parts, ", "))
			}
			return nil
		},
	}
}

// newCreateSpeciesCmd builds "create species".
func newCreateSpeciesCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("species").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	cfg := fs.StringLong("config", "", "Species configuration file (.cfg text, or .json)")
	radius := fs.IntLong("min-distance", 10, "Minimum distance in parsecs between home systems")
	seed := fs.Uint64Long("seed", 0, "Seed for the random numbers (default: game master seed)")
	return &ff.Command{
		Name:      "species",
		Usage:     "fh create species --config FILE [--min-distance N] [--path GAMEDIR] [--seed N]",
		ShortHelp: "Create species",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			if err := requireFlags(fs, "config"); err != nil {
				return err
			}
			cfgs, err := config.ReadSpecies(*cfg)
			if err != nil {
				return err
			}
			eng, closeStore, err := openEngine(ctx, *path, *seed)
			if err != nil {
				return err
			}
			defer closeStore()
			created, err := eng.CreateSpecies(ctx, cfgs, *radius)
			if err != nil {
				return fmt.Errorf("create species: %w", err)
			}
			for _, sp := range created {
				fmt.Printf("fh: create species: #%d %s, home planet %s at %d %d %d #%d\n",
					sp.ID, sp.Name, sp.Namplas[0].Name, sp.X, sp.Y, sp.Z, sp.PN)
			}
			return nil
		},
	}
}

// newCreateOrdersCmd builds "create orders": write default orders for every
// species that has no order file.
func newCreateOrdersCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("orders").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	ordersDir := fs.StringLong("orders", "", "Directory holding the sp0X.ord order files (default: the game directory)")
	return &ff.Command{
		Name:      "orders",
		Usage:     "fh create orders [--path GAMEDIR] [--orders DIR]",
		ShortHelp: "Create default orders for species that have not sent theirs",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			dir := *ordersDir
			if dir == "" {
				dir = *path
			}
			eng, closeStore, err := openEngine(ctx, *path, 0)
			if err != nil {
				return err
			}
			defer closeStore()
			ordersFile := func(n int) string { return filepath.Join(dir, fmt.Sprintf("sp%02d.ord", n)) }
			orders, err := eng.CreateOrders(ctx, func(n int) bool {
				_, err := os.Stat(ordersFile(n))
				return os.IsNotExist(err)
			})
			if err != nil {
				return fmt.Errorf("create orders: %w", err)
			}
			for n := 1; n <= model.MaxSpecies; n++ {
				if o, ok := orders[n]; ok {
					if err := os.WriteFile(ordersFile(n), o, 0o644); err != nil {
						return err
					}
					fmt.Printf("fh: create orders: wrote %s\n", ordersFile(n))
				}
			}
			return nil
		},
	}
}

// newStatsCmd builds "stats".
func newStatsCmd(rootFlags *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("stats").SetParent(rootFlags)
	path := fs.StringLong("path", ".", "Path to the game directory")
	return &ff.Command{
		Name:      "stats",
		Usage:     "fh stats [--path GAMEDIR]",
		ShortHelp: "Show statistics",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			eng, closeStore, err := openEngine(ctx, *path, 0)
			if err != nil {
				return err
			}
			defer closeStore()
			w, err := eng.LoadWorld(ctx)
			if err != nil {
				return err
			}
			fmt.Print(engine.Stats(w))
			return nil
		},
	}
}

// newTurnCmd builds "turn".
func newTurnCmd(rootFlags *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("turn").SetParent(rootFlags)
	path := fs.StringLong("path", ".", "Path to the game directory")
	return &ff.Command{
		Name:      "turn",
		Usage:     "fh turn [--path GAMEDIR]",
		ShortHelp: "Show the current turn number",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			eng, closeStore, err := openEngine(ctx, *path, 0)
			if err != nil {
				return err
			}
			defer closeStore()
			w, err := eng.LoadWorld(ctx)
			if err != nil {
				return err
			}
			fmt.Println(w.Galaxy.TurnNumber)
			return nil
		},
	}
}

// newUpdateSpeciesCmd builds "update species".
func newUpdateSpeciesCmd(parent *ff.FlagSet) *ff.Command {
	fs := ff.NewFlagSet("species").SetParent(parent)
	path := fs.StringLong("path", ".", "Path to the game directory")
	return &ff.Command{
		Name:      "species",
		Usage:     "fh update species [--path GAMEDIR] N (mi|ma|ml|gv|ls|bi|eu|hp|govt-type) VALUE ...",
		ShortHelp: "Change a species' tech levels, economic units, home planet base or government type",
		Flags:     fs,
		Exec: func(ctx context.Context, args []string) error {
			eng, closeStore, err := openEngine(ctx, *path, 0)
			if err != nil {
				return err
			}
			defer closeStore()
			changes, err := eng.UpdateSpecies(ctx, args)
			if err != nil {
				return fmt.Errorf("update species: %w", err)
			}
			if len(changes) == 0 {
				fmt.Println("fh: update species: no changes to save")
			}
			for _, c := range changes {
				fmt.Printf("fh: update species %s: %s\n", args[0], c)
			}
			return nil
		},
	}
}
