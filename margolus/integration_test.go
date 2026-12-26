//go:build resolverintegration

package margolus

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/digest"
	"github.com/Yui-Qi-Tang/calx/sat"
	"github.com/Yui-Qi-Tang/calx/sat/cadical"
)

// solve requires the guarantee for the returned answer. For SAT it replays the run
// and returns its first state as grid cells.
func solve(t *testing.T, r *cadical.Runner, id string, g Grid, q automaton.Query) (sat.Status, []bool) {
	t.Helper()
	e, err := automaton.Compile(context.Background(), g, q)
	if err != nil {
		t.Fatal(err)
	}
	cnf, err := e.CNF()
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Solve(context.Background(), id, cnf)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.Require(sat.Requirements{SATModelChecked: true, UNSATProofChecked: true}); err != nil {
		t.Fatal(err)
	}
	if result.Status != sat.SAT {
		return result.Status, nil
	}
	history, err := e.Decode(result.Assignment)
	if err != nil {
		t.Fatal(err)
	}
	if err := automaton.Replay(g, history); err != nil {
		t.Fatal(err)
	}
	start, err := g.At(history.States[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	return result.Status, start
}

func TestRealToolsMargolus(t *testing.T) {
	for _, name := range []string{"CALX_CADICAL", "CALX_CADICAL_DIGEST", "CALX_DRAT", "CALX_DRAT_DIGEST", "CALX_ARTIFACTS"} {
		if os.Getenv(name) == "" {
			t.Fatalf("%s is required for explicit acceptance", name)
		}
	}
	r, err := cadical.New(cadical.Config{
		SolverPath: os.Getenv("CALX_CADICAL"), SolverDigest: digest.Digest(os.Getenv("CALX_CADICAL_DIGEST")),
		CheckerPath: os.Getenv("CALX_DRAT"), CheckerDigest: digest.Digest(os.Getenv("CALX_DRAT_DIGEST")),
		ArtifactDir: filepath.Join(os.Getenv("CALX_ARTIFACTS"), "margolus"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Particles move at most one cell per step in each direction, so a cell in the
	// middle of an empty square stays empty for as many steps as the square reaches.
	t.Run("arrival", func(t *testing.T) {
		g := Grid{Width: 12, Height: 12, Rule: BilliardBall()}
		const steps = 4
		for radius, want := range map[int]sat.Status{steps - 1: sat.SAT, steps: sat.UNSAT} {
			start := automaton.Pattern{}
			for dy := -radius; dy <= radius; dy++ {
				for dx := -radius; dx <= radius; dx++ {
					start[g.Bit(6+dx, 6+dy, 0)] = false
				}
			}
			q := automaton.Query{Steps: steps, Start: start, Goal: automaton.Pattern{g.Bit(6, 6, steps): true}}
			if status, _ := solve(t, r, fmt.Sprintf("arrival-%d", radius), g, q); status != want {
				t.Errorf("empty radius %d: status %s, want %s", radius, status, want)
			}
		}
	})

	// A square is hidden at both ends of a run. For each hidden cell the solver says
	// whether its start value could be different. The answers are compared with a run
	// from each of the 16 starts that fit what is known at time 0.
	t.Run("hidden", func(t *testing.T) {
		const size, steps = 6, 5
		g := Grid{Width: size, Height: size, Rule: BilliardBall()}
		rng := rand.New(rand.NewPCG(3, 12)) // two hidden cells are certain and two are not
		truth := randomCells(rng, size*size)
		end := run(t, g, truth, 0, steps)
		hidden := func(cell int) bool { return cell%size/2 == 1 && cell/size/2 == 1 }
		start, goal := automaton.Pattern{}, automaton.Pattern{}
		var cells []int
		for cell := range truth {
			x, y := cell%size, cell/size
			if hidden(cell) {
				cells = append(cells, cell)
				continue
			}
			start[g.Bit(x, y, 0)] = truth[cell]
			goal[g.Bit(x, y, steps)] = end[cell]
		}
		differs := map[int]bool{}
		for guess := range 1 << len(cells) {
			other := append([]bool(nil), truth...)
			for i, cell := range cells {
				other[cell] = guess>>i&1 == 1
			}
			fits := true
			for cell, live := range run(t, g, other, 0, steps) {
				fits = fits && (hidden(cell) || live == end[cell])
			}
			for _, cell := range cells {
				differs[cell] = differs[cell] || fits && other[cell] != truth[cell]
			}
		}
		for _, cell := range cells {
			bit := g.Bit(cell%size, cell/size, 0)
			start[bit] = !truth[cell]
			status, _ := solve(t, r, fmt.Sprintf("hidden-%d", cell), g, automaton.Query{Steps: steps, Start: start, Goal: goal})
			delete(start, bit)
			if want := map[bool]sat.Status{true: sat.SAT, false: sat.UNSAT}[differs[cell]]; status != want {
				t.Errorf("cell %d: status %s, want %s", cell, status, want)
			}
		}
	})
}
