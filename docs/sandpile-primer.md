# Sandpile primer

This page explains what the `sandpile` package does. A sandpile is an
[automaton](automata-primer.md) whose cells hold grains of sand. Every pile and
answer below was produced by running Calx, with the pinned CaDiCaL and DRAT-trim
for the answers. [`sandpile/primer_test.go`](../sandpile/primer_test.go) checks the
avalanche of section 2 without a solver.

## 1. The rule

`sandpile.Pile` is a grid of cells. The number of grains in a cell is its
**height**. In every step, each cell with four or more grains **topples**: it loses
four grains, and each of its four neighbors gains one. All such cells topple at
once. The edges are open, so a grain that topples over an edge is lost.

A pile in which every height is at most 3 is **stable**. Drop one more grain on it
and one cell may topple, which can make its neighbors topple, and so on. That
chain is an **avalanche**.

## 2. One avalanche

Every cell of this 3×3 grid holds three grains, and one more lands in the middle.
Bold cells topple in the next step:

| Start | Step 1 | Step 2 | Step 3 |
| :---: | :---: | :---: | :---: |
| 3 3 3<br/>3 **4** 3<br/>3 3 3 | 3 **4** 3<br/>**4** 0 **4**<br/>3 **4** 3 | **5** 0 **5**<br/>0 **4** 0<br/>**5** 0 **5** | 1 3 1<br/>3 0 3<br/>1 3 1 |

At step 3 every cell is stable. The avalanche took three steps and ten topplings:
two in the middle and one in every other cell.

`Settle` returns that result: the final heights, how often each cell toppled, and
the number of steps.

```go
p := sandpile.Pile{Width: 3, Height: 3}
heights := []int{3, 3, 3, 3, 4, 3, 3, 3, 3}
s, err := p.Settle(ctx, heights)
// s.Heights   is [1 3 1 3 0 3 1 3 1]
// s.Topplings is [1 1 1 1 2 1 1 1 1]
// s.Steps     is 3
```

To build a pile up, add a grain to `s.Heights` and settle it again. To see every
step, turn the heights into a state with `p.State` and run `automaton.Simulate`.

## 3. A pile as bits

If every cell has at most seven grains, the same is true after a step: a cell keeps up
to three and gains up to four. A state therefore holds each height in three bits, lowest first:

| Height | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 |
| --- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| Bit 0 | 0 | 1 | 0 | 1 | 0 | 1 | 0 | 1 |
| Bit 1 | 0 | 0 | 1 | 1 | 0 | 0 | 1 | 1 |
| Bit 2, `sandpile.Topples` | 0 | 0 | 0 | 0 | 1 | 1 | 1 | 1 |

Cell (x, y) is cell `y*Width + x`. Every combination of bits is a valid pile, so a
solver cannot answer with a state that no pile has.

`Settle` works on heights and accepts taller piles. `State` rejects a height above 7.

## 4. Asking the solver

Simulation follows one pile. A solver can ask about all of them: **if one grain lands on
cell A of a stable pile and A topples, can cell B be ready to topple k steps later?**

```go
start := automaton.Pattern{}
for cell := range p.Cells() {
	start[automaton.Bit{Cell: cell, Index: sandpile.Topples}] = cell == a
}
start[automaton.Bit{Cell: a, Index: 0}] = false // A has four grains, not more
start[automaton.Bit{Cell: a, Index: 1}] = false
goal := automaton.Pattern{{Cell: b, Index: sandpile.Topples}: true}
q := automaton.Query{Steps: k, Start: start, Goal: goal}
```

- **Fix `Topples` for every cell in Start.** A cell left out is free, and the solver
  would let a neighbor of B topple by itself. The two low bits of the other
  cells stay free, so the answer covers every stable pile. Without the last two lines
  A could start with up to seven grains, which one grain cannot cause.
- **`Steps` is exact.** "Within k steps" takes one query for each number of steps.
- **`Topples` at step k** means that the cell has four or more grains after k steps. It
  loses them in the next step. In the table above, the middle has `Topples` at the
  start.

`examples/sandpile -check` asks this for opposite corners of a 4×4 grid. The answers
are UNSAT for 1 to 5 steps, with checked proofs, because an avalanche moves at most one
cell per step and the corners are six cells apart. The answer is SAT for 6: on a grid
that is full except for the dropped grain, the avalanche does move that fast.

## 5. Limits

- An answer covers one grid size and one number of steps.
- `Pile` offers no `automaton.Quantity`: the number of grains falls at the edges, and
  a `Quantity` cannot weight the bits 1, 2 and 4. The tests compare every
  step with a separate version of the rule instead.
- The edges are always open. On a periodic grid an avalanche need not end.
- `Settle` always ends, but tall piles on large grids take many steps. Cancel it
  through its context.
