package margolus

import (
	"errors"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
	"github.com/Yui-Qi-Tang/calx/lga"
)

func randomRule(rng *rand.Rand) Rule {
	var r Rule
	for i, v := range rng.Perm(16) {
		r[i] = uint8(v)
	}
	return r
}

func randomCells(rng *rand.Rand, n int) []bool {
	cells := make([]bool, n)
	for i := range cells {
		cells[i] = rng.IntN(2) == 0
	}
	return cells
}

func run(t *testing.T, g Grid, cells []bool, from, to int) []bool {
	t.Helper()
	out, err := g.Run(cells, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func count(cells []bool) int {
	n := 0
	for _, live := range cells {
		if live {
			n++
		}
	}
	return n
}

// textbook takes the step from time t by asking for every cell which block it is
// in. It shares no code with the package.
func textbook(g Grid, cells []bool, t int) []bool {
	next := make([]bool, len(cells))
	odd := t%2 != 0
	for y := range g.Height {
		for x := range g.Width {
			dx, dy := x%2, y%2
			if odd {
				dx, dy = 1-dx, 1-dy
			}
			block := 0
			for i := range 4 {
				cx, cy := (x-dx+i%2+g.Width)%g.Width, (y-dy+i/2+g.Height)%g.Height
				if cells[cy*g.Width+cx] {
					block += 1 << i
				}
			}
			next[y*g.Width+x] = g.Rule[block]>>(dx+2*dy)&1 == 1
		}
	}
	return next
}

// Run and the System follow the textbook step for any rule, from even, odd and
// negative times, and Run comes back to where it started.
func TestRunAndSimulateFollowTheRule(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for width := 2; width <= 8; width += 2 {
		for height := 2; height <= 8; height += 2 {
			for from := -3; from <= 3; from++ {
				g := Grid{Width: width, Height: height, Rule: randomRule(rng)}
				start := randomCells(rng, width*height)
				input := slices.Clone(start)
				s, err := g.State(start, from)
				if err != nil {
					t.Fatal(err)
				}
				states, err := automaton.Simulate(g, s, 9, nil)
				if err != nil {
					t.Fatal(err)
				}
				want := slices.Clone(start)
				for k, s := range states {
					now := from + k
					got, err := g.At(s, now)
					if err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(got, want) {
						t.Fatalf("%dx%d from %d: Simulate differs at time %d", width, height, from, now)
					}
					if !slices.Equal(run(t, g, start, from, now), want) {
						t.Fatalf("%dx%d from %d: Run differs at time %d", width, height, from, now)
					}
					if !slices.Equal(run(t, g, want, now, from), start) {
						t.Fatalf("%dx%d: Run from %d back to %d does not return to the start", width, height, now, from)
					}
					want = textbook(g, want, now)
				}
				if !slices.Equal(start, input) {
					t.Fatal("Run changed its input")
				}
			}
		}
	}
}

func TestBitWrapsCoordinates(t *testing.T) {
	g := Grid{Width: 6, Height: 4, Rule: BilliardBall()}
	for now := -2; now <= 2; now++ {
		seen := map[automaton.Bit]bool{}
		for y := range 4 {
			for x := range 6 {
				b := g.Bit(x, y, now)
				seen[b] = true
				if g.Bit(x-6, y+4, now) != b || g.Bit(x+12, y-8, now) != b {
					t.Errorf("(%d, %d) at time %d does not wrap", x, y, now)
				}
			}
		}
		if len(seen) != g.Cells()*g.Bits() {
			t.Errorf("time %d: %d different bits, want %d", now, len(seen), g.Cells()*g.Bits())
		}
	}
}

func half(block uint8) uint8 { return bits.Reverse8(block) >> 4 }

// The two tables follow from the descriptions in their comments.
func TestNamedRules(t *testing.T) {
	billiard, critters := BilliardBall(), Critters()
	for block := range uint8(16) {
		want := block
		if n := bits.OnesCount8(block); n == 1 {
			want = half(block)
		} else if block == 0b1001 || block == 0b0110 {
			want = ^block & 15
		}
		if billiard[block] != want {
			t.Errorf("BilliardBall maps %04b to %04b, want %04b", block, billiard[block], want)
		}
		switch bits.OnesCount8(block) {
		case 2:
			want = block
		case 3:
			want = half(^block & 15)
		default:
			want = ^block & 15
		}
		if critters[block] != want {
			t.Errorf("Critters maps %04b to %04b, want %04b", block, critters[block], want)
		}
	}
	for name, r := range map[string]Rule{"BilliardBall": billiard, "Critters": critters} {
		if _, ok := r.inverse(); !ok {
			t.Errorf("%s has no inverse", name)
		}
	}
	if inverse, _ := billiard.inverse(); inverse != billiard {
		t.Error("BilliardBall is not its own inverse")
	}
}

func TestLongRuns(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	start := randomCells(rng, 16*16)
	g := Grid{Width: 16, Height: 16, Rule: BilliardBall()}
	end := run(t, g, start, 0, 1001)
	if count(end) != count(start) {
		t.Errorf("billiard balls: %d particles became %d", count(start), count(end))
	}
	if slices.Equal(end, start) || !slices.Equal(run(t, g, end, 1001, 0), start) {
		t.Error("billiard balls do not return to the start")
	}
	g.Rule = Critters()
	end = run(t, g, start, 0, 1001)
	if count(end) != len(start)-count(start) {
		t.Errorf("critters: %d live cells became %d after an odd number of steps", count(start), count(end))
	}
	if !slices.Equal(run(t, g, end, 1001, 0), start) {
		t.Error("critters do not return to the start")
	}
}

// Turning every block half way round, except that a diagonal pair takes the other
// diagonal, is the HPP gas on a grid turned by 45°: HPP cell (a, b) is the block
// around the corner (a-b, a+b). The particles stay away from the edges, because
// the two periodic grids have different shapes.
func TestGasRuleIsHPP(t *testing.T) {
	var gas Rule
	for block := range uint8(16) {
		gas[block] = half(block)
	}
	gas[0b1001], gas[0b0110] = 0b0110, 0b1001
	const n, steps = 40, 8
	h := lga.HPP{Width: n, Height: n}
	g := Grid{Width: 2 * n, Height: 2 * n, Rule: gas}
	at := func(bit int) int {
		cell := bit / 4
		a, b := cell%n-n/2, cell/n-n/2
		x, y := n+a-b, n+a+b
		switch bit % 4 {
		case lga.North:
			x--
		case lga.West:
			x, y = x-1, y-1
		case lga.South:
			y--
		}
		return y*2*n + x
	}
	rng := rand.New(rand.NewPCG(7, 8))
	hpp := make(automaton.State, 4*n*n)
	cells := make([]bool, 4*n*n)
	for b := n/2 - 5; b < n/2+5; b++ {
		for a := n/2 - 5; a < n/2+5; a++ {
			for d := range 4 {
				if bit := 4*(b*n+a) + d; (a+b)%2 == 0 && rng.IntN(2) == 0 {
					hpp[bit], cells[at(bit)] = true, true
				}
			}
		}
	}
	hpp, err := h.Run(hpp, steps)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]bool, len(cells))
	for bit, live := range hpp {
		if live {
			want[at(bit)] = true
		}
	}
	if got := run(t, g, cells, 0, steps); !slices.Equal(got, want) {
		t.Error("the gas rule differs from lga.HPP")
	}
}

func TestInputErrors(t *testing.T) {
	valid := Grid{Width: 2, Height: 4, Rule: BilliardBall()}
	if err := valid.Validate(); err != nil {
		t.Error(err)
	}
	cells := make([]bool, 8)
	tooBig := BilliardBall()
	tooBig[3] = 16
	merging := BilliardBall()
	merging[7] = 15
	for name, g := range map[string]Grid{
		"no width":   {Height: 2, Rule: BilliardBall()},
		"no height":  {Width: 2, Rule: BilliardBall()},
		"odd width":  {Width: 3, Height: 2, Rule: BilliardBall()},
		"odd height": {Width: 2, Height: 3, Rule: BilliardBall()},
		"zero rule":  {Width: 2, Height: 4},
		"entry 16":   {Width: 2, Height: 4, Rule: tooBig},
	} {
		if err := g.Validate(); !errors.Is(err, ErrInput) {
			t.Errorf("%s: error %v, want ErrInput", name, err)
		}
		if _, err := g.Run(cells, 0, 1); !errors.Is(err, ErrInput) {
			t.Errorf("%s: Run error %v, want ErrInput", name, err)
		}
	}
	for name, call := range map[string]func() error{
		"State size": func() error { _, err := valid.State(cells[:7], 0); return err },
		"At size":    func() error { _, err := valid.At(automaton.State(cells[:7]), 0); return err },
		"Run size":   func() error { _, err := valid.Run(cells[:7], 0, 1); return err },
		"no inverse": func() error {
			_, err := Grid{Width: 2, Height: 4, Rule: merging}.Run(cells, 1, 0)
			return err
		},
	} {
		if err := call(); !errors.Is(err, ErrInput) {
			t.Errorf("%s: error %v, want ErrInput", name, err)
		}
	}
	if _, err := (Grid{Width: 2, Height: 4, Rule: merging}).Run(cells, 0, 3); err != nil {
		t.Errorf("a rule without inverse must run forward: %v", err)
	}
}
