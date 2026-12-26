//go:build resolverintegration

package sandpile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/digest"
	"github.com/Yui-Qi-Tang/calx/sat"
	"github.com/Yui-Qi-Tang/calx/sat/cadical"
)

// solve requires the guarantee for the returned answer, and returns the heights
// at every step of a replayed SAT run.
func solve(t *testing.T, r *cadical.Runner, id string, p Pile, q automaton.Query) (sat.Status, [][]int) {
	t.Helper()
	e, err := automaton.Compile(context.Background(), p, q)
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
	run, err := e.Decode(result.Assignment)
	if err != nil {
		t.Fatal(err)
	}
	if err := automaton.Replay(p, run); err != nil {
		t.Fatal(err)
	}
	var heights [][]int
	for _, s := range run.States {
		h, err := p.Heights(s)
		if err != nil {
			t.Fatal(err)
		}
		heights = append(heights, h)
	}
	return result.Status, heights
}

func TestRealToolsSandpile(t *testing.T) {
	for _, name := range []string{"CALX_CADICAL", "CALX_CADICAL_DIGEST", "CALX_DRAT", "CALX_DRAT_DIGEST", "CALX_ARTIFACTS"} {
		if os.Getenv(name) == "" {
			t.Fatalf("%s is required for explicit acceptance", name)
		}
	}
	r, err := cadical.New(cadical.Config{
		SolverPath: os.Getenv("CALX_CADICAL"), SolverDigest: digest.Digest(os.Getenv("CALX_CADICAL_DIGEST")),
		CheckerPath: os.Getenv("CALX_DRAT"), CheckerDigest: digest.Digest(os.Getenv("CALX_DRAT_DIGEST")),
		ArtifactDir: filepath.Join(os.Getenv("CALX_ARTIFACTS"), "sandpile"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Only cell 0 topples at first. An avalanche moves one cell per step, so the
	// opposite corner of a 3×3 grid can topple at step 4 and not before.
	t.Run("spread", func(t *testing.T) {
		p := Pile{Width: 3, Height: 3}
		start := automaton.Pattern{}
		for cell := range p.Cells() {
			start[automaton.Bit{Cell: cell, Index: Topples}] = cell == 0
		}
		goal := automaton.Pattern{{Cell: 8, Index: Topples}: true}
		for steps := 1; steps <= 4; steps++ {
			status, heights := solve(t, r, fmt.Sprintf("spread-%d", steps), p, automaton.Query{Steps: steps, Start: start, Goal: goal})
			if want := map[bool]sat.Status{true: sat.SAT, false: sat.UNSAT}[steps == 4]; status != want {
				t.Fatalf("%d steps: status %s, want %s", steps, status, want)
			}
			if status == sat.SAT && (heights[0][0] < 4 || heights[4][8] < 4) {
				t.Fatalf("heights %v do not start and end with the two corners toppling", heights)
			}
		}
	})

	// A toppling cell always leaves a grain behind in its neighbor. A state that
	// could topple in one direction only would make this SAT.
	t.Run("whole-topplings", func(t *testing.T) {
		p := Pile{Width: 2, Height: 1}
		empty := automaton.Pattern{}
		for cell := range p.Cells() {
			for i := range p.Bits() {
				empty[automaton.Bit{Cell: cell, Index: i}] = false
			}
		}
		q := automaton.Query{Steps: 1, Start: automaton.Pattern{{Cell: 0, Index: Topples}: true}, Goal: empty}
		if status, heights := solve(t, r, "whole-topplings", p, q); status != sat.UNSAT {
			t.Fatalf("status %s with heights %v, want UNSAT", status, heights)
		}
	})
}
