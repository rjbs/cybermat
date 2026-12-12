package momentum

import "container/heap"

// state is where a search over a board has the ball, as a cell's index,
// and which gems are left, packed together.
type state uint32

func pack(s spot, left uint16) state { return state(s.Y*Cols+s.X)<<16 | state(left) }

func (s state) at() spot { c := int(s >> 16); return spot{c % Cols, c / Cols} }

func (s state) left() uint16 { return uint16(s) }

type entry struct {
	st   state
	cost int
}

type queue []entry

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(entry)) }
func (q *queue) Pop() any {
	old := *q
	e := old[len(old)-1]
	*q = old[:len(old)-1]
	return e
}

// route is the quickest way to collect every gem in left from cell from,
// by safe moves: the directions to move in, in order.  A move costs pause
// ticks spent before it, plus the time the ball takes to slide, so a
// large pause looks for the fewest moves.  ok is false if there's no way.
//
// It's Dijkstra's search over states of where the ball is and which gems
// are left: no more than Cols × Rows × 2^Gems of them, and far fewer are
// reachable.
func (b *Board) route(from spot, left uint16, pause int) (dirs []int, ok bool) {
	type link struct {
		prev state
		dir  int
	}
	start := pack(from, left)
	best := map[state]int{start: 0}
	came := map[state]link{}
	q := &queue{{start, 0}}
	for q.Len() > 0 {
		e := heap.Pop(q).(entry)
		if e.cost > best[e.st] {
			continue
		}
		if e.st.left() == 0 {
			for s := e.st; s != start; s = came[s].prev {
				dirs = append(dirs, came[s].dir)
			}
			for i, j := 0, len(dirs)-1; i < j; i, j = i+1, j-1 {
				dirs[i], dirs[j] = dirs[j], dirs[i]
			}
			return dirs, true
		}
		for d := range steps {
			m := b.Move(e.st.at(), d)
			if !m.safe() {
				continue
			}
			next := pack(m.end(), e.st.left()&^m.Gems)
			cost := e.cost + pause*SlideStep + len(m.Path)*CellSteps
			if c, seen := best[next]; seen && c <= cost {
				continue
			}
			best[next] = cost
			came[next] = link{e.st, d}
			heap.Push(q, entry{next, cost})
		}
	}
	return nil, false
}
