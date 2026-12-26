package lga

import (
	"errors"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// restGas is what FHPII and FHPIII share, so one test covers both.
type restGas interface {
	automaton.System
	automaton.Chooser
	Mass() automaton.Quantity
	MomentumQ() automaton.Quantity
	MomentumR() automaton.Quantity
	Density(states []automaton.State, block int) ([][]float64, error)
	Velocity(states []automaton.State, block int) (ux, uy [][]float64, err error)
	Run(start automaton.State, steps int, choose func(step, cell int) bool) (automaton.State, error)
	Validate() error
}

func restGases(width, height int, walls []bool) map[string]restGas {
	return map[string]restGas{
		"FHPII":  FHPII{Width: width, Height: height, Walls: walls},
		"FHPIII": FHPIII{Width: width, Height: height, Walls: walls},
	}
}

var restTables = map[string]*restTable{"FHPII": fhpII, "FHPIII": fhpIII}

// invariants are the mass and axial momentum of one cell.
type invariants struct{ mass, q, r int }

func invariantsOf(s uint8) invariants {
	v := invariants{mass: bits.OnesCount8(s)}
	for d, step := range fhpSteps {
		if s>>d&1 == 1 {
			v.q += step[0]
			v.r += step[1]
		}
	}
	return v
}

// turn rotates a state by 60° counterclockwise.
func turn(s uint8) uint8 {
	moving := s &^ restBit
	return (moving<<1|moving>>5)&63 | s&restBit
}

// mirror reflects a state across the east-west axis.
func mirror(s uint8) uint8 {
	out := s & restBit
	for d := range 6 {
		if s>>d&1 == 1 {
			out |= 1 << ((6 - d) % 6)
		}
	}
	return out
}

func TestRestTablesConserveAndAreSymmetric(t *testing.T) {
	for name, table := range restTables {
		for choice := range 2 {
			var seen [128]bool
			for s := range uint8(128) {
				out := table[choice][s]
				if invariantsOf(out) != invariantsOf(s) {
					t.Errorf("%s choice %d: %07b to %07b changes mass or momentum", name, choice, s, out)
				}
				if seen[out] {
					t.Errorf("%s choice %d: two states become %07b", name, choice, out)
				}
				seen[out] = true
				if table[1-choice][out] != s {
					t.Errorf("%s choice %d: the opposite choice does not restore %07b", name, choice, s)
				}
				if table[choice][turn(s)] != turn(out) {
					t.Errorf("%s choice %d: %07b is not symmetric under a 60° turn", name, choice, s)
				}
				if table[1-choice][mirror(s)] != mirror(out) {
					t.Errorf("%s choice %d: %07b is not symmetric under reflection with the opposite choice", name, choice, s)
				}
			}
		}
	}
}

// TestFHPIIIOutcomes derives the possible outcomes from the definition: every
// other state with the same mass and momentum, but the same rest particle where
// five states share both.
func TestFHPIIIOutcomes(t *testing.T) {
	classes := make(map[invariants][]uint8)
	for s := range uint8(128) {
		classes[invariantsOf(s)] = append(classes[invariantsOf(s)], s)
	}
	active := 0
	for s := range uint8(128) {
		var want []uint8
		class := classes[invariantsOf(s)]
		for _, other := range class {
			if other != s && (len(class) < 5 || other&restBit == s&restBit) {
				want = append(want, other)
			}
		}
		if len(want) == 0 {
			want = []uint8{s}
		} else {
			active++
		}
		got := []uint8{fhpIII[0][s], fhpIII[1][s]}
		slices.Sort(got)
		if got = slices.Compact(got); !slices.Equal(got, want) {
			t.Errorf("%07b becomes %07b, want %07b", s, got, want)
		}
	}
	if active != 76 {
		t.Errorf("%d states change, want 76", active)
	}
}

// TestRestCollisions pins the choice for one state of every kind; the 60°
// symmetry above fixes the others. docs/lga-primer.md has the same list.
func TestRestCollisions(t *testing.T) {
	const R = HexRest
	state := func(particles ...int) uint8 {
		var s uint8
		for _, p := range particles {
			s |= 1 << p
		}
		return s
	}
	type row struct{ from, ifTrue, ifFalse []int }
	both := []row{
		{[]int{0, 3}, []int{1, 4}, []int{2, 5}},
		{[]int{0, 3, R}, []int{1, 4, R}, []int{2, 5, R}},
		{[]int{0, 2, 4}, []int{1, 3, 5}, []int{1, 3, 5}},
		{[]int{0, 2, 4, R}, []int{1, 3, 5, R}, []int{1, 3, 5, R}},
		{[]int{0, R}, []int{1, 5}, []int{1, 5}},
		{[]int{1, 5}, []int{0, R}, []int{0, R}},
	}
	onlyIII := []row{
		{[]int{1, 2, 4, 5}, []int{0, 2, 3, 5}, []int{0, 1, 3, 4}},
		{[]int{1, 2, 4, 5, R}, []int{0, 2, 3, 5, R}, []int{0, 1, 3, 4, R}},
		{[]int{1, 5, R}, []int{0, 1, 4}, []int{0, 2, 5}},
		{[]int{0, 1, 4}, []int{0, 2, 5}, []int{1, 5, R}},
		{[]int{0, 2, 5}, []int{1, 5, R}, []int{0, 1, 4}},
		{[]int{0, 1, 3, 5}, []int{0, 1, 4, R}, []int{0, 2, 5, R}},
		{[]int{0, 1, 4, R}, []int{0, 2, 5, R}, []int{0, 1, 3, 5}},
		{[]int{0, 2, 5, R}, []int{0, 1, 3, 5}, []int{0, 1, 4, R}},
		{[]int{0, 1, 2, 4, 5}, []int{0, 1, 3, 5, R}, []int{0, 1, 3, 5, R}},
		{[]int{0, 1, 3, 5, R}, []int{0, 1, 2, 4, 5}, []int{0, 1, 2, 4, 5}},
	}
	check := func(name string, table *restTable, rows []row) {
		for _, r := range rows {
			if got := table[1][state(r.from...)]; got != state(r.ifTrue...) {
				t.Errorf("%s %v with true becomes %07b, want %v", name, r.from, got, r.ifTrue)
			}
			if got := table[0][state(r.from...)]; got != state(r.ifFalse...) {
				t.Errorf("%s %v with false becomes %07b, want %v", name, r.from, got, r.ifFalse)
			}
		}
	}
	check("FHPII", fhpII, both)
	check("FHPIII", fhpIII, both)
	check("FHPIII", fhpIII, onlyIII)

	active := 0
	for s := range uint8(128) {
		if fhpII[1][s] != s {
			active++
		}
	}
	if active != 22 {
		t.Errorf("FHPII: %d states change, want 22", active)
	}
	for _, r := range onlyIII {
		if s := state(r.from...); fhpII[0][s] != s || fhpII[1][s] != s {
			t.Errorf("FHPII changes %v, which only FHPIII collides", r.from)
		}
	}
}

// Without a rest particle and away from the two-mover rule, both gases collide
// as FHP does.
func TestRestTablesExtendFHP(t *testing.T) {
	for s := range uint8(64) {
		var p [6]bool
		for d := range p {
			p[d] = s>>d&1 == 1
		}
		for choice, ccw := range []bool{false, true} {
			out := collideFHP(p, ccw)
			var want uint8
			for d, present := range out {
				if present {
					want |= 1 << d
				}
			}
			if want == s {
				continue
			}
			for name, table := range restTables {
				if table[choice][s] != want || table[choice][s|restBit] != want|restBit {
					t.Errorf("%s choice %d: %06b does not collide as in FHP", name, choice, s)
				}
			}
		}
	}
}

// boltzmannViscosity computes the shear viscosity of a table in the Boltzmann
// approximation at density d per bit, from the decay rate of the stress mode
// cos 2θ. The gas has unit speed, so viscosity is (1/rate - 1/2)/4.
func boltzmannViscosity(table *restTable, d float64) float64 {
	var stress [7]float64
	for i := range 6 {
		stress[i] = math.Cos(2 * math.Pi * float64(i) / 3)
	}
	change := 0.0
	for s := range uint8(128) {
		n := float64(bits.OnesCount8(s))
		probability := math.Pow(d, n) * math.Pow(1-d, 7-n)
		before := 0.0
		for i, q := range stress {
			before += q * float64(s>>i&1)
		}
		for choice := range 2 {
			after := 0.0
			for i, q := range stress {
				after += q * float64(table[choice][s]>>i&1)
			}
			change += probability * before * (after - before) / 2
		}
	}
	rate := -change / (d * (1 - d) * 3)
	return (1/rate - 0.5) / 4
}

// FHP-III is self-dual: holes collide as particles do. The choice that turns a
// state into another may differ for its complement.
func TestFHPIIIIsSelfDual(t *testing.T) {
	outcomes := func(s uint8) []uint8 {
		out := []uint8{fhpIII[0][s], fhpIII[1][s]}
		slices.Sort(out)
		return out
	}
	for s := range uint8(128) {
		want := outcomes(s)
		for i := range want {
			want[i] ^= 127
		}
		slices.Sort(want)
		if got := outcomes(s ^ 127); !slices.Equal(got, want) {
			t.Errorf("the complement of %07b becomes %07b, want %07b", s, got, want)
		}
	}
}

// The Boltzmann viscosities of FHP-II and FHP-III from Table 1 of Frisch et al.,
// Lattice Gas Hydrodynamics in Two and Three Dimensions, 1987.
func TestRestViscosityMatchesLiterature(t *testing.T) {
	for _, d := range []float64{0.05, 0.1, 0.2, 0.3, 0.5, 0.7} {
		e := 1 - d
		two := 1/(28*d*e*e*e*(1-4*d/7)) - 1.0/8
		three := 1/(28*d*e*(1-8*d*e/7)) - 1.0/8
		if got := boltzmannViscosity(fhpII, d); math.Abs(got-two) > 1e-9 {
			t.Errorf("FHPII at density %v: viscosity %v, want %v", d, got, two)
		}
		if got := boltzmannViscosity(fhpIII, d); math.Abs(got-three) > 1e-9 {
			t.Errorf("FHPIII at density %v: viscosity %v, want %v", d, got, three)
		}
	}
}

// TestRestSingleParticleMoves places one particle per bit in an empty lattice
// and checks where it is after one step. The rest particle stays.
func TestRestSingleParticleMoves(t *testing.T) {
	const width, height = 5, 4
	for name, gas := range restGases(width, height, nil) {
		for d, s := range fhpRestSteps {
			start := make(automaton.State, gas.Cells()*7)
			start[(1*width+2)*7+d] = true // cell (q=2, r=1)
			states, err := automaton.Simulate(gas, start, 1, simulateChoice)
			if err != nil {
				t.Fatal(err)
			}
			want := make(automaton.State, len(start))
			want[((1+s[1]+height)%height*width+(2+s[0]+width)%width)*7+d] = true
			if !slices.Equal(states[1], want) {
				t.Errorf("%s: particle %d did not move by %v", name, d, s)
			}
		}
	}
}

// TestRestConservedExhaustively checks one step from every state and every
// choice of two-cell lattices, with and without a wall.
func TestRestConservedExhaustively(t *testing.T) {
	for _, walls := range [][]bool{nil, {true, false}} {
		for name, gas := range restGases(2, 1, walls) {
			quantities := []automaton.Quantity{gas.Mass()}
			if walls == nil {
				quantities = append(quantities, gas.MomentumQ(), gas.MomentumR())
			}
			for mask := range 1 << 14 {
				start := make(automaton.State, 14)
				for i := range start {
					start[i] = mask>>i&1 == 1
				}
				for choices := range 4 {
					states, err := automaton.Simulate(gas, start, 1, func(_, cell int) []bool { return []bool{choices>>cell&1 == 1} })
					if err != nil {
						t.Fatal(err)
					}
					for i, q := range quantities {
						if value(q, states[0], 7) != value(q, states[1], 7) {
							t.Fatalf("%s walls=%v: quantity %d changes from %014b", name, walls, i, mask)
						}
					}
				}
			}
		}
	}
}

func TestRestWalls(t *testing.T) {
	for name, gas := range restGases(3, 1, []bool{false, true, false}) {
		if gas.Choices(1) != 0 || gas.Choices(0) != 1 {
			t.Fatalf("%s: choices %d %d, want 1 and 0 at the wall", name, gas.Choices(0), gas.Choices(1))
		}
		start := make(automaton.State, gas.Cells()*7)
		start[0*7+HexE] = true // moving east into the wall at cell 1
		start[1*7+HexRest] = true
		states, err := automaton.Simulate(gas, start, 2, simulateChoice)
		if err != nil {
			t.Fatal(err)
		}
		hit := make(automaton.State, len(start))
		hit[1*7+HexW], hit[1*7+HexRest] = true, true
		back := make(automaton.State, len(start))
		back[0*7+HexW], back[1*7+HexRest] = true, true
		if !slices.Equal(states[1], hit) || !slices.Equal(states[2], back) {
			t.Errorf("%s: the mover was not reflected, or the rest particle did not stay on the wall", name)
		}
	}
}

func TestRestRunMatchesSimulate(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 7))
	for _, size := range [][2]int{{1, 1}, {2, 1}, {1, 2}, {1, 3}, {3, 2}, {13, 7}} {
		for _, withWalls := range []bool{false, true} {
			var walls []bool
			if withWalls {
				walls = make([]bool, size[0]*size[1])
				for c := range walls {
					walls[c] = r.Float64() < 0.25
				}
			}
			for name, gas := range restGases(size[0], size[1], walls) {
				start := make(automaton.State, gas.Cells()*7)
				for i := range start {
					start[i] = r.Float64() < 0.4
				}
				before := slices.Clone(start)
				want, err := automaton.Simulate(gas, start, 25, simulateChoice)
				if err != nil {
					t.Fatal(err)
				}
				for _, steps := range []int{0, 1, 25} {
					got, err := gas.Run(start, steps, func(step, cell int) bool {
						if walls != nil && walls[cell] {
							t.Errorf("%s: choose called for wall cell %d", name, cell)
						}
						return hashChoice(step, cell)
					})
					if err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(got, want[steps]) {
						t.Errorf("%s %v walls=%v: Run differs after %d steps", name, size, withWalls, steps)
					}
				}
				if !slices.Equal(start, before) {
					t.Errorf("%s: Run changed start", name)
				}
			}
		}
	}
}

func TestRestQuantitiesAndFlowFields(t *testing.T) {
	for name, gas := range restGases(2, 2, nil) {
		if gas.Bits() != 7 || len(gas.Mass()) != 28 || len(gas.MomentumQ()) != 16 || len(gas.MomentumR()) != 16 {
			t.Errorf("%s: bits or quantity sizes", name)
		}
		s := make(automaton.State, gas.Cells()*7)
		s[HexE], s[HexNE], s[HexRest] = true, true, true
		ux, uy, err := gas.Velocity([]automaton.State{s}, 2)
		if err != nil {
			t.Fatal(err)
		}
		// Momentum (3/2, √3/2) shared by three particles.
		if math.Abs(ux[0][0]-0.5) > 1e-12 || math.Abs(uy[0][0]-math.Sqrt(3)/6) > 1e-12 {
			t.Errorf("%s: velocity (%g, %g)", name, ux[0][0], uy[0][0])
		}
		// East is one step along q, north-east one along r, west minus one along q.
		moving := make(automaton.State, len(s))
		moving[HexNE], moving[7+HexNE], moving[14+HexW], moving[21+HexRest] = true, true, true, true
		if q, r := value(gas.MomentumQ(), moving, 7), value(gas.MomentumR(), moving, 7); q != -1 || r != 2 {
			t.Errorf("%s: momentum (%d, %d), want (-1, 2)", name, q, r)
		}
		density, err := gas.Density([]automaton.State{s}, 1)
		if err != nil || density[0][0] != 3 || density[1][1] != 0 {
			t.Errorf("%s: density %v, error %v", name, density, err)
		}
	}
}

func TestRestValidates(t *testing.T) {
	for name, gas := range restGases(0, 2, nil) {
		if err := gas.Validate(); !errors.Is(err, ErrInput) {
			t.Errorf("%s zero width: %v", name, err)
		}
		if _, err := gas.Run(nil, 1, hashChoice); !errors.Is(err, ErrInput) {
			t.Errorf("%s zero width run: %v", name, err)
		}
	}
	for name, gas := range restGases(2, 2, []bool{true}) {
		if err := gas.Validate(); !errors.Is(err, ErrInput) {
			t.Errorf("%s walls length: %v", name, err)
		}
	}
	for name, gas := range restGases(2, 2, nil) {
		_, short := gas.Run(make(automaton.State, 24), 1, hashChoice) // the size of an FHP state
		_, negative := gas.Run(make(automaton.State, 28), -1, hashChoice)
		_, noChoose := gas.Run(make(automaton.State, 28), 1, nil)
		for i, err := range []error{short, negative, noChoose} {
			if !errors.Is(err, ErrInput) {
				t.Errorf("%s case %d: %v, want ErrInput", name, i, err)
			}
		}
	}
}

func BenchmarkFHPIIIRun(b *testing.B) {
	f := FHPIII{Width: 128, Height: 128}
	start := make(automaton.State, f.Cells()*7)
	r := rand.New(rand.NewPCG(9, 10))
	for i := range start {
		start[i] = r.Float64() < 0.3
	}
	for b.Loop() {
		if _, err := f.Run(start, 20, hashChoice); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFHPIIISimulate(b *testing.B) {
	f := FHPIII{Width: 128, Height: 128}
	start := make(automaton.State, f.Cells()*7)
	r := rand.New(rand.NewPCG(9, 10))
	for i := range start {
		start[i] = r.Float64() < 0.3
	}
	for b.Loop() {
		if _, err := automaton.Simulate(f, start, 20, simulateChoice); err != nil {
			b.Fatal(err)
		}
	}
}
