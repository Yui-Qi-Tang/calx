// Command evolve searches for a cellular automaton rule by evolution and, with
// -check, proves it: random mutation proposes, the checked solver decides, and
// each counterexample joins the starts that score the next proposal.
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
	"slices"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/digest"
	"github.com/Yui-Qi-Tang/calx/sat"
	"github.com/Yui-Qi-Tang/calx/sat/cadical"
)

// The task: from every start, a ring of cells must hold one common value after
// steps steps. A rule sees a cell and its two neighbors on each side.
const (
	cells     = 11
	steps     = 22
	neighbors = 5
	entries   = 1 << neighbors // rule table size

	samples        = 20     // random starts that score a rule at first
	maxStall       = 2_000  // mutations without progress before a restart
	maxEvaluations = 50_000 // mutations tried in one climb
)

// ring is the caller's system. Bit k of an index into rule is the value of the
// k-th neighbor from the left.
type ring struct{ rule []bool }

func (ring) Cells() int { return cells }

func (ring) Bits() int { return 1 }

func (ring) Inputs(cell int) []automaton.Bit {
	in := make([]automaton.Bit, neighbors)
	for k := range in {
		in[k] = automaton.Bit{Cell: (cell + k - neighbors/2 + cells) % cells}
	}
	return in
}

func (r ring) Next(_ int, in, out []bool) {
	entry := 0
	for k, alive := range in {
		if alive {
			entry |= 1 << k
		}
	}
	out[0] = r.rule[entry]
}

func main() {
	check := flag.Bool("check", false, "prove the rule with checked SAT queries; needs the CALX_* tool variables")
	artifacts := flag.String("artifacts", "artifacts/go-evolve", "new run directory for -check; parent must exist and the run directory must not exist")
	seed := flag.Uint64("seed", 1, "random seed")
	flag.Parse()
	rng := rand.New(rand.NewPCG(*seed, 0))
	var err error
	if *check {
		err = runCheck(context.Background(), rng, *artifacts)
	} else {
		err = search(rng)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// picture draws bits in a row: ● is true, ○ is false.
func picture(bits []bool) string {
	out := ""
	for _, alive := range bits {
		if alive {
			out += "●"
		} else {
			out += "○"
		}
	}
	return out
}

func randomBits(rng *rand.Rand, n int) []bool {
	bits := make([]bool, n)
	for i := range bits {
		bits[i] = rng.IntN(2) == 1
	}
	return bits
}

func randomStarts(rng *rand.Rand) []automaton.State {
	starts := make([]automaton.State, samples)
	for i := range starts {
		starts[i] = randomBits(rng, cells)
	}
	return starts
}

// blink fixes the two entries that see a common value, so that a ring with one
// common value flips as a whole and never loses it again.
func blink(rule []bool) {
	rule[0], rule[entries-1] = true, false
}

func randomRule(rng *rand.Rand) []bool {
	rule := randomBits(rng, entries)
	blink(rule)
	return rule
}

// mutate returns a copy of rule with one entry flipped on average.
func mutate(rng *rand.Rand, rule []bool) []bool {
	out := slices.Clone(rule)
	for i := range out {
		if rng.IntN(entries) == 0 {
			out[i] = !out[i]
		}
	}
	blink(out)
	return out
}

// score sums, over starts, how many cells agree with the final majority. A rule
// that passes every start scores cells*len(starts).
func score(rule []bool, starts []automaton.State) (int, error) {
	total := 0
	for _, start := range starts {
		states, err := automaton.Simulate(ring{rule}, start, steps, nil)
		if err != nil {
			return 0, err
		}
		alive := 0
		for _, v := range states[steps] {
			if v {
				alive++
			}
		}
		total += max(alive, cells-alive)
	}
	return total, nil
}

// climb is a (1+1) evolutionary algorithm: it keeps a mutant that scores at
// least as well, and restarts from a random rule when it stalls. It returns a
// rule that passes every start and the number of mutants scored. starts is
// fixed during a climb, so scores within it are comparable.
func climb(rng *rand.Rand, rule []bool, starts []automaton.State) ([]bool, int, error) {
	best, err := score(rule, starts)
	if err != nil {
		return nil, 0, err
	}
	n, stall := 0, 0
	for best < cells*len(starts) {
		if n == maxEvaluations {
			return nil, n, errors.New("no rule passed every start within the evaluation limit")
		}
		next := mutate(rng, rule)
		if stall == maxStall {
			next, best, stall = randomRule(rng), 0, 0
		}
		s, err := score(next, starts)
		if err != nil {
			return nil, n, err
		}
		n++
		stall++
		if s > best {
			stall = 0
		}
		if s >= best {
			rule, best = next, s
		}
	}
	return rule, n, nil
}

// search evolves a rule with no solver. Passing the samples is not a proof.
func search(rng *rand.Rand) error {
	rule, evaluations, err := climb(rng, randomRule(rng), randomStarts(rng))
	if err != nil {
		return err
	}
	return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), struct {
		Rule        string `json:"rule"`
		Evaluations int    `json:"evaluations"`
		Passed      int    `json:"passed_starts"`
	}{Rule: picture(rule), Evaluations: evaluations, Passed: samples})
}

// runCheck alternates evolution and proof until no start defeats the rule. Each
// counterexample is new, because the rule passed every start collected so far.
func runCheck(ctx context.Context, rng *rand.Rand, artifacts string) error {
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
	out := struct {
		Rule            string     `json:"rule"`
		Evaluations     int        `json:"evaluations"`
		Counterexamples []string   `json:"counterexamples"`
		Failure         sat.Status `json:"failing_start"`
	}{}
	rule, starts := randomRule(rng), randomStarts(rng)
	for {
		passing, evaluations, err := climb(rng, rule, starts)
		if err != nil {
			return err
		}
		rule = passing
		out.Evaluations += evaluations
		status, start, err := failingStart(ctx, runner, fmt.Sprintf("rule-%d", len(out.Counterexamples)), rule)
		if err != nil {
			return err
		}
		if status == sat.UNSAT {
			out.Rule, out.Failure = picture(rule), status
			return json.MarshalEncode(jsontext.NewEncoder(os.Stdout), out)
		}
		starts = append(starts, start)
		out.Counterexamples = append(out.Counterexamples, picture(start))
	}
}

// failingStart asks for a start that leaves the ring without a common value. In
// such a ring some true cell has a false right neighbor. The rule is the same at
// every cell, so rotating the start puts that pair at cells 0 and 1, and asking
// about those two covers every case.
func failingStart(ctx context.Context, r *cadical.Runner, id string, rule []bool) (sat.Status, automaton.State, error) {
	sys := ring{rule}
	encoding, err := automaton.Compile(ctx, sys, automaton.Query{
		Steps: steps,
		Goal:  automaton.Pattern{{Cell: 0}: true, {Cell: 1}: false},
	})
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
	if err := automaton.Replay(sys, run); err != nil {
		return "", nil, fmt.Errorf("replaying %s: %w", id, err)
	}
	return result.Status, run.States[0], nil
}
