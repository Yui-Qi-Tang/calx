// Package margolus implements block automata on the Margolus neighborhood as
// automaton.System values, so the same rule drives forward simulation, backward
// simulation and bounded SAT analysis. The grid is cut into 2×2 blocks, and each
// step rewrites every block by one table. The cut moves by one cell in both
// directions between steps, which lets neighboring blocks interact.
package margolus

import (
	"errors"
	"fmt"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// ErrInput marks a malformed grid, rule, state or list of cells, or a backward
// run of a rule that has no inverse.
var ErrInput = errors.New("invalid margolus input")

// Rule maps the contents of a 2×2 block to its next contents. Bit dx+2*dy is the
// cell at offset (dx, dy) in the block. A rule that is a permutation of 0 to 15
// is reversible.
type Rule [16]uint8

// BilliardBall is Margolus's billiard-ball rule. A lone particle in a block
// crosses to the opposite corner, so it moves along a diagonal. Two particles on
// a diagonal take the other diagonal. Every other block stays as it is. The rule
// keeps the number of particles and is its own inverse.
func BilliardBall() Rule {
	return Rule{0, 8, 4, 3, 2, 5, 9, 7, 1, 6, 10, 11, 12, 13, 14, 15}
}

// Critters is the reversible rule of that name. A block with two live cells stays
// as it is, and every other block is complemented; one with three live cells is
// also turned half way round. A step turns n live cells in a block into 4-n, so
// the number of live cells is not kept.
func Critters() Rule {
	return Rule{15, 14, 13, 3, 11, 5, 6, 1, 7, 9, 10, 2, 12, 4, 8, 0}
}

// inverse reports false if r is not a permutation. r must be valid.
func (r Rule) inverse() (Rule, bool) {
	var inv Rule
	var seen [16]bool
	for from, to := range r {
		if seen[to] {
			return Rule{}, false
		}
		seen[to] = true
		inv[to] = uint8(from)
	}
	return inv, true
}

// Grid is a periodic Width×Height grid of cells that evolves by Rule. Both sizes
// are even. A list of cells holds cell (x, y) at index y*Width+x. The step from
// time t to t+1 rewrites the blocks whose cell at offset (0, 0) has two even
// coordinates if t is even, and two odd ones if t is odd.
//
// As an automaton.System, a Grid has one automaton cell for each block, not for
// each grid cell. A state at time t holds the blocks that the step to t rewrote.
// Every state is therefore a valid grid, but because the cut moves, one state bit
// is a different grid cell at each time. Use State, At and Bit to convert. Call
// Validate before use; the System methods and Bit assume a valid value.
type Grid struct {
	Width, Height int
	Rule          Rule
}

// Validate checks the dimensions and the entries of Rule. It rejects the zero
// Rule, which would clear the grid.
func (g Grid) Validate() error {
	if g.Width < 2 || g.Height < 2 || g.Width%2 != 0 || g.Height%2 != 0 {
		return fmt.Errorf("%w: width and height must be even and at least 2", ErrInput)
	}
	if g.Rule == (Rule{}) {
		return fmt.Errorf("%w: rule is not set", ErrInput)
	}
	for from, to := range g.Rule {
		if to > 15 {
			return fmt.Errorf("%w: rule maps block %d to %d, and a block is at most 15", ErrInput, from, to)
		}
	}
	return nil
}

// Cells returns the number of blocks, Width*Height/4.
func (g Grid) Cells() int { return g.Width / 2 * (g.Height / 2) }

// Bits returns 4, one bit per cell of a block.
func (Grid) Bits() int { return 4 }

// Inputs lists the four cells that the next cut puts together in block cell. They
// come from four different blocks of the current cut, or from fewer on a grid that
// is two cells wide or high.
func (g Grid) Inputs(cell int) []automaton.Bit {
	w, h := g.Width/2, g.Height/2
	i, j := cell%w, cell/w
	right, up := (i+1)%w, (j+1)%h
	return []automaton.Bit{
		{Cell: j*w + i, Index: 3},
		{Cell: j*w + right, Index: 2},
		{Cell: up*w + i, Index: 1},
		{Cell: up*w + right, Index: 0},
	}
}

// Next rewrites one block by Rule.
func (g Grid) Next(_ int, in, out []bool) {
	block := 0
	for i, live := range in {
		if live {
			block |= 1 << i
		}
	}
	for i := range out {
		out[i] = g.Rule[block]>>i&1 == 1
	}
}

// Bit returns the state bit that holds grid cell (x, y) at time t. In a Query,
// Start is at time 0 and Goal at time Steps, if the run starts at time 0. The
// coordinates wrap around the grid, and t may be negative.
//
// Forbidden and Violates apply the same bits at every time, and those are grid
// cells that move one step along a diagonal each time. To ask whether cell (x, y)
// is live at some time up to n, use one query for each number of steps k from 0 to
// n, with Bit(x, y, k) in Goal.
func (g Grid) Bit(x, y, t int) automaton.Bit {
	// At time t, block (0, 0) has its first cell at (t-1, t-1).
	x, y = mod(x-t+1, g.Width), mod(y-t+1, g.Height)
	return automaton.Bit{Cell: y/2*(g.Width/2) + x/2, Index: y%2*2 + x%2}
}

func mod(a, n int) int { return (a%n + n) % n }

func (g Grid) check(size int) error {
	if err := g.Validate(); err != nil {
		return err
	}
	if size != g.Width*g.Height {
		return fmt.Errorf("%w: need one entry per grid cell", ErrInput)
	}
	return nil
}

// State returns the state that holds cells at time t. How the cells evolve depends
// only on whether t is even or odd, but the state depends on t itself: read step k
// of a run from it with At at time t+k.
func (g Grid) State(cells []bool, t int) (automaton.State, error) {
	if err := g.check(len(cells)); err != nil {
		return nil, err
	}
	s := make(automaton.State, len(cells))
	for i, live := range cells {
		b := g.Bit(i%g.Width, i/g.Width, t)
		s[4*b.Cell+b.Index] = live
	}
	return s, nil
}

// At returns the grid cells that s holds at time t. It undoes State.
func (g Grid) At(s automaton.State, t int) ([]bool, error) {
	if err := g.check(len(s)); err != nil {
		return nil, err
	}
	cells := make([]bool, len(s))
	for i := range cells {
		b := g.Bit(i%g.Width, i/g.Width, t)
		cells[i] = s[4*b.Cell+b.Index]
	}
	return cells, nil
}

// Run takes the cells at time from and returns them at time to. If to is before
// from, it runs backward, which needs a reversible Rule. Forward it gives the
// cells that At reads from automaton.Simulate. It does not change cells.
func (g Grid) Run(cells []bool, from, to int) ([]bool, error) {
	if err := g.check(len(cells)); err != nil {
		return nil, err
	}
	out := append([]bool(nil), cells...)
	for t := from; t < to; t++ {
		g.rewrite(out, g.Rule, t)
	}
	if to < from {
		inverse, ok := g.Rule.inverse()
		if !ok {
			return nil, fmt.Errorf("%w: rule has no inverse, so it cannot run backward", ErrInput)
		}
		for t := from - 1; t >= to; t-- {
			g.rewrite(out, inverse, t)
		}
	}
	return out, nil
}

// rewrite applies rule to the blocks of the step from time t to t+1.
func (g Grid) rewrite(cells []bool, rule Rule, t int) {
	first := mod(t, 2)
	for y := first; y < g.Height; y += 2 {
		row, up := y*g.Width, (y+1)%g.Height*g.Width
		for x := first; x < g.Width; x += 2 {
			right := (x + 1) % g.Width
			at := [4]int{row + x, row + right, up + x, up + right}
			block := 0
			for i, cell := range at {
				if cells[cell] {
					block |= 1 << i
				}
			}
			for i, cell := range at {
				cells[cell] = rule[block]>>i&1 == 1
			}
		}
	}
}
