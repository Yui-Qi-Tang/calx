package lga

import "github.com/Yui-Qi-Tang/calx/automaton"

// FHPIII is the FHP-III lattice gas: the lattice, cell order and choice bits of
// FHP, plus at most one rest particle per cell at bit HexRest. A rest particle
// does not move.
//
// Collisions: every state that shares its mass and momentum with another state
// changes into one of those, 76 of the 128 states of a cell. That makes the gas
// less viscous than FHPII. Where five states share both values, the rest particle
// stays as it is. Where two outcomes remain, the choice bit selects one; for a
// pair of particles or of holes, true is counterclockwise. docs/lga-primer.md
// lists every collision.
//
// Wall cells reflect every mover and have no choice bit. A rest particle on a wall
// stays there and still counts in Mass and Density. Walls is nil or has one entry
// per cell. Call Validate before use.
type FHPIII struct {
	Width, Height int
	Walls         []bool
}

var fhpIII = fhpIIITable()

func (f FHPIII) geometry() geometry {
	return geometry{width: f.Width, height: f.Height, walls: f.Walls, bits: 7, moving: 6, steps: fhpRestSteps, velocity: fhpRestVelocity}
}

// Validate checks the dimensions and the length of Walls.
func (f FHPIII) Validate() error { return f.geometry().validate() }

// Cells returns Width*Height.
func (f FHPIII) Cells() int { return f.Width * f.Height }

// Bits returns 7, one bit per direction and HexRest.
func (FHPIII) Bits() int { return 7 }

// Inputs lists the particles arriving at cell in direction order, then the
// cell's own rest particle.
func (f FHPIII) Inputs(cell int) []automaton.Bit { return f.geometry().arrivals(cell) }

// Choices is 1 for a fluid cell and 0 for a wall cell.
func (f FHPIII) Choices(cell int) int {
	if f.geometry().wall(cell) {
		return 0
	}
	return 1
}

// Next collides the arriving particles with the cell's choice bit, or reflects
// them at a wall cell.
func (f FHPIII) Next(cell int, in, out []bool) {
	if g := f.geometry(); g.wall(cell) {
		g.bounce(in, out)
		return
	}
	fhpIII.next(in, out)
}

// Mass counts every particle, moving or at rest.
func (f FHPIII) Mass() automaton.Quantity { return f.geometry().mass() }

// MomentumQ and MomentumR are the total momentum in the axial basis; see
// FHP.MomentumQ.
func (f FHPIII) MomentumQ() automaton.Quantity {
	return weighted(f.geometry().all(), axialWeights(0))
}

// MomentumR is the r component of the axial momentum; see FHP.MomentumQ.
func (f FHPIII) MomentumR() automaton.Quantity {
	return weighted(f.geometry().all(), axialWeights(1))
}

// Density returns the mean number of particles per cell, moving or at rest, in
// each block×block region of axial indices, averaged over every given state.
func (f FHPIII) Density(states []automaton.State, block int) ([][]float64, error) {
	return f.geometry().density(states, block)
}

// Velocity returns the mean Cartesian momentum per particle (ux, uy) in each
// block×block region of axial indices over every given state. Rest particles
// count as particles without momentum.
func (f FHPIII) Velocity(states []automaton.State, block int) (ux, uy [][]float64, err error) {
	return f.geometry().meanVelocity(states, block)
}

// Run advances an FHP-III state by steps and returns the final state. choose
// supplies the choice bit of every fluid cell at every step, as Simulate's
// choose does; it is not called for wall cells. It gives the same result as
// automaton.Simulate with the same choices, typically much faster, and keeps
// only the current state in memory.
func (f FHPIII) Run(start automaton.State, steps int, choose func(step, cell int) bool) (automaton.State, error) {
	return fhpIII.run(f.geometry(), start, steps, choose)
}
