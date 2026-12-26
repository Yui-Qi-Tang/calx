// Package sandpile implements the Bak-Tang-Wiesenfeld sandpile as an
// automaton.System, so the same rule drives forward simulation and bounded SAT
// analysis. A cell with four or more grains topples: it loses four, and each of
// its four neighbors gains one. All such cells topple in the same step.
package sandpile

import (
	"context"
	"errors"
	"fmt"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// ErrInput marks a malformed pile, state or list of heights.
var ErrInput = errors.New("invalid sandpile input")

// Topples is the state bit that is true when a cell has four or more grains, so
// that it topples in the next step.
const Topples = 2

// Pile is a Width×Height grid of cells with open edges: grains that topple over
// an edge are lost. Cell (x, y) has index y*Width+x.
//
// A state holds each cell's number of grains, its height, from 0 to 7 in binary,
// lowest bit first. No step leads out of that range: such a cell keeps at most
// three grains and gains at most four. Every state is a valid pile. Call Validate
// before use; the System methods assume a valid value.
type Pile struct {
	Width, Height int
}

// Validate checks the dimensions.
func (p Pile) Validate() error {
	if p.Width < 1 || p.Height < 1 {
		return fmt.Errorf("%w: width and height must be at least 1", ErrInput)
	}
	return nil
}

// Cells returns Width*Height.
func (p Pile) Cells() int { return p.Width * p.Height }

// Bits returns 3.
func (Pile) Bits() int { return 3 }

// Inputs lists the two low bits of cell, the grains it keeps, and then the
// Topples bit of each neighbor.
func (p Pile) Inputs(cell int) []automaton.Bit {
	in := []automaton.Bit{{Cell: cell, Index: 0}, {Cell: cell, Index: 1}}
	for _, n := range p.neighbors(nil, cell) {
		in = append(in, automaton.Bit{Cell: n, Index: Topples})
	}
	return in
}

// Next adds the grains that arrive to the grains that the cell keeps.
func (Pile) Next(_ int, in, out []bool) {
	height := 0
	if in[0] {
		height++
	}
	if in[1] {
		height += 2
	}
	for _, arrives := range in[2:] {
		if arrives {
			height++
		}
	}
	for i := range out {
		out[i] = height>>i&1 == 1
	}
}

// neighbors appends the up to four neighbors of cell to buf.
func (p Pile) neighbors(buf []int, cell int) []int {
	x, y := cell%p.Width, cell/p.Width
	if x+1 < p.Width {
		buf = append(buf, cell+1)
	}
	if y+1 < p.Height {
		buf = append(buf, cell+p.Width)
	}
	if x > 0 {
		buf = append(buf, cell-1)
	}
	if y > 0 {
		buf = append(buf, cell-p.Width)
	}
	return buf
}

// State returns the state with the given height in every cell, each from 0 to 7.
func (p Pile) State(heights []int) (automaton.State, error) {
	if err := p.check(heights); err != nil {
		return nil, err
	}
	s := make(automaton.State, 3*len(heights))
	for cell, h := range heights {
		if h > 7 {
			return nil, fmt.Errorf("%w: cell %d has height %d, and a state holds at most 7", ErrInput, cell, h)
		}
		for i := range 3 {
			s[3*cell+i] = h>>i&1 == 1
		}
	}
	return s, nil
}

// Heights returns the height of every cell in s.
func (p Pile) Heights(s automaton.State) ([]int, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if len(s) != 3*p.Cells() {
		return nil, fmt.Errorf("%w: state size", ErrInput)
	}
	heights := make([]int, p.Cells())
	for i, bit := range s {
		if bit {
			heights[i/3] += 1 << (i % 3)
		}
	}
	return heights, nil
}

func (p Pile) check(heights []int) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if len(heights) != p.Cells() {
		return fmt.Errorf("%w: heights must have one entry per cell", ErrInput)
	}
	for cell, h := range heights {
		if h < 0 {
			return fmt.Errorf("%w: cell %d has negative height %d", ErrInput, cell, h)
		}
	}
	return nil
}

// Settled is a pile that has become stable.
type Settled struct {
	Heights   []int // every cell has at most 3
	Topplings []int // how often each cell toppled
	Steps     int   // steps until no cell toppled any more
}

// Settle topples heights until every cell is stable. It accepts any height from 0
// and does not change heights. For heights up to 7 it takes the same steps as
// automaton.Simulate; a taller cell also topples only once per step. After one
// grain is added to a stable pile, the sum of Topplings is the avalanche size.
//
// The grid loses grains at its edges, so every pile settles. Tall piles on large
// grids take long; ctx is checked before every step.
func (p Pile) Settle(ctx context.Context, heights []int) (Settled, error) {
	if err := p.check(heights); err != nil {
		return Settled{}, err
	}
	h := append([]int(nil), heights...)
	topplings := make([]int, len(h))
	listed := make([]bool, len(h))
	var active, next, near []int
	for cell := range h {
		if h[cell] >= 4 {
			active = append(active, cell)
		}
	}
	steps := 0
	for ; len(active) > 0; steps++ {
		if err := ctx.Err(); err != nil {
			return Settled{}, err
		}
		for _, cell := range active {
			h[cell] -= 4
			topplings[cell]++
			near = p.neighbors(near[:0], cell)
			for _, n := range near {
				h[n]++
			}
		}
		// Only a cell that toppled or gained a grain can topple next.
		next = next[:0]
		for _, cell := range active {
			near = append(p.neighbors(near[:0], cell), cell)
			for _, n := range near {
				if h[n] >= 4 && !listed[n] {
					listed[n] = true
					next = append(next, n)
				}
			}
		}
		for _, cell := range next {
			listed[cell] = false
		}
		active, next = next, active
	}
	return Settled{Heights: h, Topplings: topplings, Steps: steps}, nil
}
