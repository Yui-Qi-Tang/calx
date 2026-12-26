package lga

import "github.com/Yui-Qi-Tang/calx/automaton"

// FHPII is the FHP-II lattice gas: the lattice, cell order and choice bits of
// FHP, plus at most one rest particle per cell at bit HexRest. A rest particle
// does not move.
//
// Collisions: those of FHP, whether or not a rest particle is present, and a
// single mover with a rest particle becomes the two movers at 60° on either side
// of it, and back. 22 of the 128 states of a cell can change, which makes the gas
// less viscous than FHP. Everything else passes through.
//
// Wall cells reflect every mover and have no choice bit. A rest particle on a wall
// stays there and still counts in Mass and Density. Walls is nil or has one entry
// per cell. Call Validate before use.
type FHPII struct {
	Width, Height int
	Walls         []bool
}

var fhpII = fhpIITable()

func (f FHPII) geometry() geometry {
	return geometry{width: f.Width, height: f.Height, walls: f.Walls, bits: 7, moving: 6, steps: fhpRestSteps, velocity: fhpRestVelocity}
}

// Validate checks the dimensions and the length of Walls.
func (f FHPII) Validate() error { return f.geometry().validate() }

// Cells returns Width*Height.
func (f FHPII) Cells() int { return f.Width * f.Height }

// Bits returns 7, one bit per direction and HexRest.
func (FHPII) Bits() int { return 7 }

// Inputs lists the particles arriving at cell in direction order, then the
// cell's own rest particle.
func (f FHPII) Inputs(cell int) []automaton.Bit { return f.geometry().arrivals(cell) }

// Choices is 1 for a fluid cell and 0 for a wall cell.
func (f FHPII) Choices(cell int) int {
	if f.geometry().wall(cell) {
		return 0
	}
	return 1
}

// Next collides the arriving particles with the cell's choice bit, or reflects
// them at a wall cell.
func (f FHPII) Next(cell int, in, out []bool) {
	if g := f.geometry(); g.wall(cell) {
		g.bounce(in, out)
		return
	}
	fhpII.next(in, out)
}

// Mass counts every particle, moving or at rest.
func (f FHPII) Mass() automaton.Quantity { return f.geometry().mass() }

// MomentumQ and MomentumR are the total momentum in the axial basis; see
// FHP.MomentumQ.
func (f FHPII) MomentumQ() automaton.Quantity {
	return weighted(f.geometry().all(), axialWeights(0))
}

// MomentumR is the r component of the axial momentum; see FHP.MomentumQ.
func (f FHPII) MomentumR() automaton.Quantity {
	return weighted(f.geometry().all(), axialWeights(1))
}

// Density returns the mean number of particles per cell, moving or at rest, in
// each block×block region of axial indices, averaged over every given state.
func (f FHPII) Density(states []automaton.State, block int) ([][]float64, error) {
	return f.geometry().density(states, block)
}

// Velocity returns the mean Cartesian momentum per particle (ux, uy) in each
// block×block region of axial indices over every given state. Rest particles
// count as particles without momentum.
func (f FHPII) Velocity(states []automaton.State, block int) (ux, uy [][]float64, err error) {
	return f.geometry().meanVelocity(states, block)
}

// Run advances an FHP-II state by steps and returns the final state. choose
// supplies the choice bit of every fluid cell at every step, as Simulate's
// choose does; it is not called for wall cells. It gives the same result as
// automaton.Simulate with the same choices, typically much faster, and keeps
// only the current state in memory.
func (f FHPII) Run(start automaton.State, steps int, choose func(step, cell int) bool) (automaton.State, error) {
	return fhpII.run(f.geometry(), start, steps, choose)
}
