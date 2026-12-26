package sandpile

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// textbook applies the rule to heights without using the package.
func textbook(width, height int, z []int) []int {
	next := slices.Clone(z)
	for y := range height {
		for x := range width {
			if z[y*width+x] < 4 {
				continue
			}
			next[y*width+x] -= 4
			for _, d := range [][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
				if a, b := x+d[0], y+d[1]; a >= 0 && a < width && b >= 0 && b < height {
					next[b*width+a]++
				}
			}
		}
	}
	return next
}

func randomHeights(rng *rand.Rand, cells, limit int) []int {
	z := make([]int, cells)
	for i := range z {
		z[i] = rng.IntN(limit)
	}
	return z
}

func settle(t *testing.T, p Pile, heights []int) Settled {
	t.Helper()
	s, err := p.Settle(context.Background(), heights)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Every height that fits in a state follows the textbook rule, on grids down to
// a single cell, and Settle takes the same steps to the same end.
func TestSimulateAndSettleFollowTheRule(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for width := 1; width <= 5; width++ {
		for height := 1; height <= 5; height++ {
			for range 10 {
				p := Pile{Width: width, Height: height}
				z := randomHeights(rng, p.Cells(), 8)
				settled := settle(t, p, z)
				start, err := p.State(z)
				if err != nil {
					t.Fatal(err)
				}
				states, err := automaton.Simulate(p, start, settled.Steps+1, nil)
				if err != nil {
					t.Fatal(err)
				}
				topplings := make([]int, p.Cells())
				for step, s := range states {
					got, err := p.Heights(s)
					if err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(got, z) {
						t.Fatalf("%dx%d step %d: heights %v, want %v", width, height, step, got, z)
					}
					stable := true
					for cell, h := range z {
						if topples := s[3*cell+Topples]; topples != (h >= 4) {
							t.Fatalf("cell %d of height %d: Topples is %v", cell, h, topples)
						}
						if h >= 4 {
							topplings[cell]++
							stable = false
						}
					}
					if stable != (step >= settled.Steps) {
						t.Fatalf("%dx%d step %d: stable %v, but Settle took %d steps", width, height, step, stable, settled.Steps)
					}
					z = textbook(width, height, z)
				}
				if !slices.Equal(settled.Heights, z) || !slices.Equal(settled.Topplings, topplings) {
					t.Fatalf("%dx%d: Settle gave %+v, want heights %v and topplings %v", width, height, settled, z, topplings)
				}
			}
		}
	}
}

// The order of topplings does not matter in a sandpile, so toppling one random
// cell at a time gives the same pile. Heights above 7 are included.
func TestSettleIsIndependentOfOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 50 {
		p := Pile{Width: 1 + rng.IntN(6), Height: 1 + rng.IntN(6)}
		z := randomHeights(rng, p.Cells(), 20)
		input := slices.Clone(z)
		got := settle(t, p, input)
		if !slices.Equal(input, z) {
			t.Fatal("Settle changed its input")
		}
		topplings := make([]int, p.Cells())
		for {
			var unstable []int
			for cell, h := range z {
				if h >= 4 {
					unstable = append(unstable, cell)
				}
			}
			if len(unstable) == 0 {
				break
			}
			cell := unstable[rng.IntN(len(unstable))]
			one := make([]int, p.Cells())
			one[cell] = 4
			z[cell] -= 4
			for i, grains := range textbook(p.Width, p.Height, one) {
				z[i] += grains
			}
			topplings[cell]++
		}
		if !slices.Equal(got.Heights, z) || !slices.Equal(got.Topplings, topplings) {
			t.Fatalf("Settle gave %+v, want heights %v and topplings %v", got, z, topplings)
		}
	}
}

// The piles that a full pile can reach form a group, whose identity e is the
// settled 2m - settle(2m) for the full pile m. Adding e to m gives m again.
func TestIdentityPile(t *testing.T) {
	for _, c := range []struct {
		size int
		want []int
	}{
		{2, []int{2, 2, 2, 2}},
		{3, []int{2, 1, 2, 1, 0, 1, 2, 1, 2}},
	} {
		p := Pile{Width: c.size, Height: c.size}
		twice := slices.Repeat([]int{6}, p.Cells())
		rest := settle(t, p, twice).Heights
		for i := range rest {
			rest[i] = twice[i] - rest[i]
		}
		identity := settle(t, p, rest).Heights
		if !slices.Equal(identity, c.want) {
			t.Errorf("identity of size %d is %v, want %v", c.size, identity, c.want)
		}
		full := slices.Repeat([]int{3}, p.Cells())
		sum := slices.Clone(full)
		for i := range sum {
			sum[i] += identity[i]
		}
		if got := settle(t, p, sum).Heights; !slices.Equal(got, full) {
			t.Errorf("size %d: full pile plus identity settles to %v", c.size, got)
		}
	}
}

func TestInputErrors(t *testing.T) {
	p := Pile{Width: 2, Height: 1}
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"no width":        func() error { return Pile{Height: 1}.Validate() },
		"no height":       func() error { return Pile{Width: 1}.Validate() },
		"State pile":      func() error { _, err := Pile{}.State(nil); return err },
		"State size":      func() error { _, err := p.State([]int{1}); return err },
		"State negative":  func() error { _, err := p.State([]int{0, -1}); return err },
		"State above 7":   func() error { _, err := p.State([]int{0, 8}); return err },
		"Heights pile":    func() error { _, err := Pile{}.Heights(nil); return err },
		"Heights size":    func() error { _, err := p.Heights(make(automaton.State, 5)); return err },
		"Settle pile":     func() error { _, err := Pile{}.Settle(ctx, nil); return err },
		"Settle size":     func() error { _, err := p.Settle(ctx, []int{1, 2, 3}); return err },
		"Settle negative": func() error { _, err := p.Settle(ctx, []int{-1, 5}); return err },
	} {
		if err := call(); !errors.Is(err, ErrInput) {
			t.Errorf("%s: error %v, want ErrInput", name, err)
		}
	}
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
}

func TestSettleStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := Pile{Width: 1, Height: 1}
	if _, err := p.Settle(ctx, []int{4}); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v, want context.Canceled", err)
	}
}
