package lga

import (
	"fmt"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// HexRest is the bit of the rest particle in FHPII and FHPIII. It is a bit
// index, not a direction: only HexE to HexSE take part in arithmetic modulo 6.
const HexRest = 6

// fhpRestSteps and fhpRestVelocity extend the FHP-I directions with a rest
// particle, which stays in its cell.
var (
	fhpRestSteps    = append(append([][2]int(nil), fhpSteps...), [2]int{})
	fhpRestVelocity = append(append([][2]float64(nil), fhpVelocity...), [2]float64{})
)

// restTable maps a choice bit and the seven arriving particles of a fluid cell
// to the seven that leave it. Bit d of a state is direction d, or HexRest. A
// state that is in no cycle passes through.
type restTable [2][128]uint8

func newRestTable() *restTable {
	var t restTable
	for s := range uint8(128) {
		t[0][s], t[1][s] = s, s
	}
	return &t
}

// cycle makes each state collide into the next one when the choice bit is true
// and into the previous one when it is false. Two states simply swap.
func (t *restTable) cycle(states ...uint8) {
	for i, s := range states {
		next := states[(i+1)%len(states)]
		t[1][s] = next
		t[0][next] = s
	}
}

const restBit = 1 << HexRest

// movers returns the state with a particle in each direction, taken modulo 6.
func movers(directions ...int) uint8 {
	var s uint8
	for _, d := range directions {
		s |= 1 << (d % 6)
	}
	return s
}

// fhpI adds the FHP-I collisions, with and without a rest particle: a head-on
// pair rotates by 60°, counterclockwise when the choice bit is true, and the
// symmetric triples swap.
func (t *restTable) fhpI() {
	for _, rest := range []uint8{0, restBit} {
		t.cycle(movers(0, 3)|rest, movers(1, 4)|rest, movers(2, 5)|rest)
		t.cycle(movers(0, 2, 4)|rest, movers(1, 3, 5)|rest)
	}
}

func fhpIITable() *restTable {
	t := newRestTable()
	t.fhpI()
	for i := range 6 {
		// A mover and a rest particle become the two movers beside it, and back.
		t.cycle(movers(i)|restBit, movers(i+1, i+5))
	}
	return t
}

func fhpIIITable() *restTable {
	t := newRestTable()
	t.fhpI()
	for _, rest := range []uint8{0, restBit} {
		// A pair of holes rotates like a pair of particles.
		t.cycle(movers(1, 2, 4, 5)|rest, movers(2, 3, 5, 0)|rest, movers(3, 4, 0, 1)|rest)
	}
	for i := range 6 {
		// Every state in a line has the same mass and the same momentum along i.
		t.cycle(movers(i)|restBit, movers(i+1, i+5))
		t.cycle(movers(i+1, i+5)|restBit, movers(i, i+1, i+4), movers(i, i+5, i+2))
		t.cycle(movers(i, i+1, i+5, i+3), movers(i, i+1, i+4)|restBit, movers(i, i+5, i+2)|restBit)
		t.cycle(movers(i, i+1, i+2, i+4, i+5), movers(i, i+1, i+5, i+3)|restBit)
	}
	return t
}

// next applies t to one fluid cell. in holds the seven arrivals and the choice.
func (t *restTable) next(in, out []bool) {
	var s uint8
	for d, present := range in[:7] {
		if present {
			s |= 1 << d
		}
	}
	choice := 0
	if in[7] {
		choice = 1
	}
	s = t[choice][s]
	for d := range out {
		out[d] = s>>d&1 == 1
	}
}

// run is Run for FHPII and FHPIII. It keeps one byte per cell.
func (t *restTable) run(g geometry, start automaton.State, steps int, choose func(step, cell int) bool) (automaton.State, error) {
	if err := g.validate(); err != nil {
		return nil, err
	}
	if len(start) != g.cells()*g.bits {
		return nil, fmt.Errorf("%w: state size", ErrInput)
	}
	if steps < 0 || choose == nil {
		return nil, fmt.Errorf("%w: negative steps or nil choose", ErrInput)
	}
	current, arrived := make([]uint8, g.cells()), make([]uint8, g.cells())
	for i, present := range start {
		if present {
			current[i/g.bits] |= 1 << (i % g.bits)
		}
	}
	for step := range steps {
		g.streamBytes(arrived, current)
		for c, s := range arrived {
			switch {
			case g.wall(c):
				moving := s &^ restBit // the rest particle stays
				current[c] = (moving<<3|moving>>3)&63 | s&restBit
			case choose(step, c):
				current[c] = t[1][s]
			default:
				current[c] = t[0][s]
			}
		}
	}
	out := make(automaton.State, len(start))
	for i := range out {
		out[i] = current[i/g.bits]>>(i%g.bits)&1 == 1
	}
	return out, nil
}

// streamBytes writes to dst the particles that arrive at each cell from src.
func (g geometry) streamBytes(dst, src []uint8) {
	clear(dst)
	w := g.width
	for y := range g.height {
		row := dst[y*w : (y+1)*w]
		for d, s := range g.steps {
			bit := uint8(1) << d
			from := (y - s[1] + g.height) % g.height
			old := src[from*w : (from+1)*w]
			switch s[0] {
			case 0:
				for x := range row {
					row[x] |= old[x] & bit
				}
			case 1:
				row[0] |= old[w-1] & bit
				for x := range w - 1 {
					row[x+1] |= old[x] & bit
				}
			case -1:
				row[w-1] |= old[0] & bit
				for x := range w - 1 {
					row[x] |= old[x+1] & bit
				}
			}
		}
	}
}
