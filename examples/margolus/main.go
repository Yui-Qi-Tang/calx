// Command margolus runs billiard-ball particles forward and back again. With
// -check it hides a square of the grid at both ends of a run and lets a solver
// recover what was there at the start.
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/digest"
	"github.com/Yui-Qi-Tang/calx/margolus"
	"github.com/Yui-Qi-Tang/calx/sat"
	"github.com/Yui-Qi-Tang/calx/sat/cadical"
)

func main() {
	check := flag.Bool("check", false, "run checked SAT queries; needs the CALX_* tool variables")
	artifacts := flag.String("artifacts", "artifacts/go-margolus", "new run directory for -check; parent must exist and the run directory must not exist")
	flag.Parse()
	var err error
	if *check {
		err = runCheck(context.Background(), *artifacts)
	} else {
		err = thereAndBack()
	}
	if err != nil {
		log.Fatal(err)
	}
}

// draw returns the rows of the grid, the highest first.
func draw(g margolus.Grid, symbol func(cell int) string) []string {
	var rows []string
	for y := g.Height - 1; y >= 0; y-- {
		row := ""
		for x := range g.Width {
			row += symbol(y*g.Width + x)
		}
		rows = append(rows, row)
	}
	return rows
}

func particle(live bool) string {
	if live {
		return "●"
	}
	return "·"
}

// scatter puts a particle in about one cell in three, from a fixed seed.
func scatter(g margolus.Grid) []bool {
	rng := rand.New(rand.NewPCG(0, 0))
	cells := make([]bool, g.Width*g.Height)
	for cell := range cells {
		cells[cell] = rng.IntN(3) == 0
	}
	return cells
}

func thereAndBack() error {
	g := margolus.Grid{Width: 16, Height: 6, Rule: margolus.BilliardBall()}
	start := scatter(g)
	end, err := g.Run(start, 0, 1000)
	if err != nil {
		return err
	}
	back, err := g.Run(end, 1000, 0)
	if err != nil {
		return err
	}
	return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), struct {
		Start []string `json:"start"`
		End   []string `json:"after_1000_steps"`
		Back  []string `json:"back_at_0"`
	}{
		draw(g, func(cell int) string { return particle(start[cell]) }),
		draw(g, func(cell int) string { return particle(end[cell]) }),
		draw(g, func(cell int) string { return particle(back[cell]) }),
	})
}

// runCheck knows the grid at time 0 and at time 8, except for the same 4×4 square
// at both times. The end is incomplete, so running backward is not possible.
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
	const steps = 8
	g := margolus.Grid{Width: 8, Height: 8, Rule: margolus.BilliardBall()}
	start := scatter(g)
	end, err := g.Run(start, 0, steps)
	if err != nil {
		return err
	}
	hidden := func(cell int) bool {
		x, y := cell%g.Width, cell/g.Width
		return x >= 2 && x < 6 && y >= 2 && y < 6
	}
	q := automaton.Query{Steps: steps, Start: automaton.Pattern{}, Goal: automaton.Pattern{}}
	for cell := range start {
		if x, y := cell%g.Width, cell/g.Width; !hidden(cell) {
			q.Start[g.Bit(x, y, 0)] = start[cell]
			q.Goal[g.Bit(x, y, steps)] = end[cell]
		}
	}

	// One history that fits, and then for each hidden cell whether another history
	// has the opposite value there. If none has, the cell is certain.
	status, found, err := solve(ctx, runner, "history", g, q)
	if err != nil {
		return err
	}
	if status != sat.SAT {
		return errors.New("no history fits")
	}
	certain := map[int]bool{}
	for cell := range start {
		if !hidden(cell) {
			continue
		}
		bit := g.Bit(cell%g.Width, cell/g.Width, 0)
		q.Start[bit] = !found[cell]
		status, _, err := solve(ctx, runner, fmt.Sprintf("cell-%d", cell), g, q)
		if err != nil {
			return err
		}
		delete(q.Start, bit)
		certain[cell] = status == sat.UNSAT
	}
	return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), struct {
		Start     []string `json:"start"`
		Known     []string `json:"known"`
		Recovered []string `json:"recovered"`
	}{
		draw(g, func(cell int) string { return particle(start[cell]) }),
		draw(g, func(cell int) string {
			if hidden(cell) {
				return "?"
			}
			return particle(start[cell])
		}),
		draw(g, func(cell int) string {
			if hidden(cell) && !certain[cell] {
				return "?"
			}
			return particle(found[cell])
		}),
	})
}

// solve compiles a query, runs the checked solver, requires the evidence for the
// answer, and returns the starting cells of a replayed SAT run.
func solve(ctx context.Context, r *cadical.Runner, id string, g margolus.Grid, q automaton.Query) (sat.Status, []bool, error) {
	encoding, err := automaton.Compile(ctx, g, q)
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
	if err := automaton.Replay(g, run); err != nil {
		return "", nil, fmt.Errorf("replaying %s: %w", id, err)
	}
	cells, err := g.At(run.States[0], 0)
	return result.Status, cells, err
}
