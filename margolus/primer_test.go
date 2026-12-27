package margolus

import (
	"fmt"
	"slices"
	"testing"
)

// picture draws the grid with its highest row first, as the primer does.
func picture(g Grid, cells []bool) []string {
	var rows []string
	for y := g.Height - 1; y >= 0; y-- {
		row := ""
		for _, live := range cells[y*g.Width : (y+1)*g.Width] {
			if live {
				row += "●"
			} else {
				row += "·"
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// The head-on collision of docs/margolus-primer.md, section 2, forward and back.
func TestMargolusPrimer(t *testing.T) {
	g := Grid{Width: 4, Height: 4, Rule: BilliardBall()}
	want := [][]string{
		{"···●", "····", "····", "●···"},
		{"····", "··●·", "·●··", "····"},
		{"····", "·●··", "··●·", "····"},
		{"●···", "····", "····", "···●"},
	}
	start := make([]bool, 16)
	start[0], start[15] = true, true
	for now := range want {
		if got := picture(g, run(t, g, start, 0, now)); !slices.Equal(got, want[now]) {
			t.Errorf("time %d: %v, want %v", now, got, want[now])
		}
	}
	if back := run(t, g, run(t, g, start, 0, 3), 3, 0); !slices.Equal(back, start) {
		t.Error("running back does not give the start")
	}
}

func ExampleGrid_Run() {
	g := Grid{Width: 4, Height: 4, Rule: BilliardBall()}
	start := make([]bool, 16)
	start[0] = true // one particle in cell (0, 0)
	end, err := g.Run(start, 0, 3)
	if err != nil {
		panic(err)
	}
	back, err := g.Run(end, 3, 0)
	if err != nil {
		panic(err)
	}
	if _, err := fmt.Println(slices.Index(end, true), slices.Equal(back, start)); err != nil {
		panic(err)
	}
	// Output:
	// 15 true
}
