// Command sandpile drops one grain on a full sandpile and lets the avalanche
// settle. With -check it asks a solver how soon one grain dropped in a corner of a
// stable pile can make the opposite corner topple.
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/digest"
	"github.com/Yui-Qi-Tang/calx/sandpile"
	"github.com/Yui-Qi-Tang/calx/sat"
	"github.com/Yui-Qi-Tang/calx/sat/cadical"
)

func main() {
	check := flag.Bool("check", false, "run checked SAT queries; needs the CALX_* tool variables")
	artifacts := flag.String("artifacts", "artifacts/go-sandpile", "new run directory for -check; parent must exist and the run directory must not exist")
	flag.Parse()
	var err error
	if *check {
		err = runCheck(context.Background(), *artifacts)
	} else {
		err = avalanche(context.Background())
	}
	if err != nil {
		log.Fatal(err)
	}
}

// rows splits heights into the rows of the grid.
func rows(p sandpile.Pile, heights []int) [][]int {
	var out [][]int
	for y := range p.Height {
		out = append(out, heights[y*p.Width:(y+1)*p.Width])
	}
	return out
}

// avalanche drops a grain in the middle of a grid that is full: every cell has
// three grains, the most a stable cell can have.
func avalanche(ctx context.Context) error {
	p := sandpile.Pile{Width: 5, Height: 5}
	heights := make([]int, p.Cells())
	for cell := range heights {
		heights[cell] = 3
	}
	heights[2*p.Width+2]++
	settled, err := p.Settle(ctx, heights)
	if err != nil {
		return err
	}
	size := 0
	for _, n := range settled.Topplings {
		size += n
	}
	return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), struct {
		Heights   [][]int `json:"heights"`
		Topplings [][]int `json:"topplings"`
		Size      int     `json:"avalanche_size"`
		Steps     int     `json:"steps"`
	}{rows(p, settled.Heights), rows(p, settled.Topplings), size, settled.Steps})
}

// runCheck drops a grain in one corner of any stable pile, so that the corner has
// four grains, and asks for each number of steps whether the opposite corner has
// four or more then.
func runCheck(ctx context.Context, artifacts string) error {
	runner, err := cadical.New(cadical.Config{
		SolverPath:    os.Getenv("CALX_CADICAL"),
		SolverDigest:  digest.Digest(os.Getenv("CALX_CADICAL_DIGEST")),
		CheckerPath:   os.Getenv("CALX_DRAT"),
		CheckerDigest: digest.Digest(os.Getenv("CALX_DRAT_DIGEST")),
		ArtifactDir:   artifacts,
	})
	if err != nil {
		return err
	}
	p := sandpile.Pile{Width: 4, Height: 4}
	// The other cells must be stable at first. Otherwise the solver could let a
	// neighbor of the far corner topple by itself.
	start := automaton.Pattern{}
	for cell := range p.Cells() {
		start[automaton.Bit{Cell: cell, Index: sandpile.Topples}] = cell == 0
	}
	// Four grains, not more: the low bits of cell 0 are false.
	start[automaton.Bit{Cell: 0, Index: 0}] = false
	start[automaton.Bit{Cell: 0, Index: 1}] = false
	goal := automaton.Pattern{{Cell: p.Cells() - 1, Index: sandpile.Topples}: true}

	var answers []sat.Status
	for steps := 1; steps <= 8; steps++ {
		status, heights, err := solve(ctx, runner, fmt.Sprintf("step-%d", steps), p, automaton.Query{Steps: steps, Start: start, Goal: goal})
		if err != nil {
			return err
		}
		answers = append(answers, status)
		if status == sat.SAT {
			return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), struct {
				Answers []sat.Status `json:"far_corner_topples_by_step"`
				Start   [][]int      `json:"start"`
			}{answers, rows(p, heights)})
		}
	}
	return errors.New("the far corner does not topple within 8 steps")
}

// solve compiles a query, runs the checked solver, requires the evidence for the
// answer, and returns the starting heights of a replayed SAT run.
func solve(ctx context.Context, r *cadical.Runner, id string, p sandpile.Pile, q automaton.Query) (sat.Status, []int, error) {
	encoding, err := automaton.Compile(ctx, p, q)
	if err != nil {
		return "", nil, err
	}
	formula, err := encoding.CNF()
	if err != nil {
		return "", nil, err
	}
	result, err := r.Solve(ctx, id, formula)
	if err != nil {
		return "", nil, err
	}
	if err := result.Require(sat.Requirements{SATModelChecked: true, UNSATProofChecked: true}); err != nil {
		return "", nil, err
	}
	if result.Status != sat.SAT {
		return result.Status, nil, nil
	}
	run, err := encoding.Decode(result.Assignment)
	if err != nil {
		return "", nil, err
	}
	if err := automaton.Replay(p, run); err != nil {
		return "", nil, fmt.Errorf("replaying %s: %w", id, err)
	}
	heights, err := p.Heights(run.States[0])
	return result.Status, heights, err
}
