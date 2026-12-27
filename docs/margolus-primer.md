# Block automata primer

This page explains what the `margolus` package does. A block automaton is an
[automaton](automata-primer.md) that rewrites 2×2 blocks of cells instead of single
cells. Its rule can be reversible, so a run can be taken back to its start. Every grid
and answer below was produced by running Calx, with the pinned CaDiCaL and DRAT-trim
for the answers. [`margolus/primer_test.go`](../margolus/primer_test.go) checks the
collision of section 2 without a solver.

## 1. Two cuts

The grid is cut into 2×2 blocks. A step rewrites every block by one table, and no
block sees its neighbors. The next step cuts the grid one cell further in both
directions, so that cells from four different blocks meet in a new one. The two cuts
take turns:

```text
time 0 to 1          time 1 to 2
+-----+-----+        a | b   b | a
| a a | b b |        --+-------+--
| a a | b b |        c | d   d | c
+-----+-----+        c | d   d | c
| c c | d d |        --+-------+--
| c c | d d |        a | b   b | a
+-----+-----+
```

The grid is periodic: in the second cut the four corners form one block. Both sizes
must be even.

A `margolus.Rule` is the table: 16 entries, one for each content of a block. Bit
`dx + 2*dy` of an entry is the cell at offset (dx, dy) in the block. Two rules come with
the package, and any other table with entries 0 to 15 works too:

- `BilliardBall()`: a lone particle in a block crosses to the opposite corner, two on a
  diagonal take the other diagonal, and everything else stays.
- `Critters()`: a block with two live cells stays, and every other block is
  complemented; one with three live cells is also turned half way round.

## 2. A collision, forward and back

Two billiard-ball particles meet head-on on a 4×4 grid. Cell (0, 0) is at the lower
left:

```text
time 0     time 1     time 2     time 3
· · · ●    · · · ·    · · · ·    ● · · ·
· · · ·    · · ● ·    · ● · ·    · · · ·
· · · ·    · ● · ·    · · ● ·    · · · ·
● · · ·    · · · ·    · · · ·    · · · ●
```

At time 1 they share a block on a diagonal, so they leave on the other one.

A rule is **reversible** when no two entries of its table are equal: every block then
has exactly one predecessor. When the second time is before the first, `Run` goes backward:
it applies the inverse table and takes the cuts in reverse order.

```go
g := margolus.Grid{Width: 4, Height: 4, Rule: margolus.BilliardBall()}
end, err := g.Run(start, 0, 3)
back, err := g.Run(end, 3, 0) // the same cells as start
```

The arguments of `Run` are the time of the given cells and the time wanted. They
matter, because they say which cut comes next. Continue a run with
`g.Run(end, 3, 10)`, not `g.Run(end, 0, 7)`.

## 3. A grid as a state

One automaton cell is one block, with four bits. A state at time t holds the blocks that
the step to t rewrote, and the next step takes one cell from each of four blocks. No bit
records whose turn it is, and every state is a valid grid. With a turn bit in every cell,
a solver could mix the two cuts, which no real run does, unless each query fixed all
of those bits.

The price is that the cut moves, so **one state bit is a different grid cell at each
time**. Three functions convert:

| Call | Result |
| --- | --- |
| `g.State(cells, t)` | The state that holds these grid cells at time t |
| `g.At(state, t)` | The grid cells of a state at time t |
| `g.Bit(x, y, t)` | The state bit of cell (x, y) at time t |

## 4. Asking the solver

A reversible run needs no solver when one end is known completely: `Run` gives the other. A solver helps when **both ends are known only in part**.

`examples/margolus -check` hides the same 4×4 square of an 8×8 grid at time 0 and at time
8. It fixes the other cells at both ends:

```go
q.Start[g.Bit(x, y, 0)] = start[cell]
q.Goal[g.Bit(x, y, steps)] = end[cell]
```

One query finds a history that fits. Then, for each hidden cell, another query asks for
a history with the opposite value at time 0. If that is UNSAT, with a checked proof, the
cell is certain. In the example 13 of the 16 hidden cells are, and three are not: two
starts fit what is known, and they differ in those three. How many cells are certain depends on the grid and on the number of
steps.

- **Take Goal bits at time `Steps`**, and Start bits at time 0. `Bit` with another time
  names another cell, and no error reports it.
- **`Forbidden` and `Violates` name the same bits at every time**, which are different
  grid cells. "Cell (x, y) is not live up to time n" takes one query for each number of
  steps k from 0 to n, with `g.Bit(x, y, k)` in Goal.

## 5. Limits

- An answer covers one grid size and one number of steps.
- The package offers no `automaton.Quantity`. Whether a rule keeps the number of
  particles can be read from its table: it does exactly when every entry has as many
  true bits as its index. That covers every grid size, and a solver proof covers one.
  `BilliardBall` passes that test and `Critters` does not.
- A query has one start and one goal. It cannot ask for one arrangement of particles that
  works for several inputs, as designing a billiard-ball logic gate would need.
