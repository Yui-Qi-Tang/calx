package sandpile

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/Yui-Qi-Tang/calx/automaton"
)

// The avalanche of docs/sandpile-primer.md, section 2.
func TestSandpilePrimer(t *testing.T) {
	p := Pile{Width: 3, Height: 3}
	want := [][]int{
		{3, 3, 3, 3, 4, 3, 3, 3, 3},
		{3, 4, 3, 4, 0, 4, 3, 4, 3},
		{5, 0, 5, 0, 4, 0, 5, 0, 5},
		{1, 3, 1, 3, 0, 3, 1, 3, 1},
	}
	start, err := p.State(want[0])
	if err != nil {
		t.Fatal(err)
	}
	states, err := automaton.Simulate(p, start, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	for step, s := range states {
		got, err := p.Heights(s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want[step]) {
			t.Errorf("step %d: %v, want %v", step, got, want[step])
		}
	}
}

func ExamplePile_Settle() {
	p := Pile{Width: 3, Height: 3}
	heights := []int{3, 3, 3, 3, 3, 3, 3, 3, 3}
	heights[4]++ // drop a grain in the middle
	s, err := p.Settle(context.Background(), heights)
	if err != nil {
		panic(err)
	}
	if _, err := fmt.Println(s.Heights, s.Topplings, s.Steps); err != nil {
		panic(err)
	}
	// Output:
	// [1 3 1 3 0 3 1 3 1] [1 1 1 1 2 1 1 1 1] 3
}
