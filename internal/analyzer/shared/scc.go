package shared

import (
	"slices"
	"strings"
)

// Cycles returns the groups of nodes that depend on each other: every strongly
// connected component with two or more nodes. In such a group each node reaches
// every other one, so a group is one tangle, however many loops run through it.
//
// Edges to nodes that are not listed are ignored. Members are sorted, and groups
// come largest first, then by their first member, so the result does not depend
// on the order of nodes or edges.
func Cycles(nodes []string, edges map[string][]string) [][]string {
	order := slices.Clone(nodes)
	slices.Sort(order)

	search := &cycleSearch{
		edges: edges,
		known: make(map[string]bool, len(order)),
		index: make(map[string]int, len(order)),
		low:   make(map[string]int, len(order)),
		open:  make(map[string]bool),
	}
	for _, node := range order {
		search.known[node] = true
	}
	for _, node := range order {
		if _, seen := search.index[node]; !seen {
			search.visitFrom(node)
		}
	}

	slices.SortFunc(search.groups, func(a, b []string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a[0], b[0])
	})
	return search.groups
}

// cycleSearch is the state of Tarjan's algorithm. It keeps its own call stack,
// so a long chain of imports cannot overflow the goroutine stack.
type cycleSearch struct {
	edges  map[string][]string
	known  map[string]bool
	index  map[string]int  // order in which a node was first visited
	low    map[string]int  // smallest index reachable from a node
	open   map[string]bool // visited, but not yet assigned to a component
	stack  []string        // the open nodes, in visiting order
	groups [][]string
}

// visitFrom walks everything reachable from root that has not been visited yet.
func (s *cycleSearch) visitFrom(root string) {
	type frame struct {
		node string
		next int // position of the next edge to follow
	}

	s.enter(root)
	calls := []frame{{node: root}}
	for len(calls) > 0 {
		current := &calls[len(calls)-1]
		node := current.node

		if current.next < len(s.edges[node]) {
			target := s.edges[node][current.next]
			current.next++
			if !s.known[target] {
				continue
			}
			if _, seen := s.index[target]; !seen {
				s.enter(target)
				calls = append(calls, frame{node: target})
			} else if s.open[target] {
				s.low[node] = min(s.low[node], s.index[target])
			}
			continue
		}

		calls = calls[:len(calls)-1]
		if len(calls) > 0 {
			caller := calls[len(calls)-1].node
			s.low[caller] = min(s.low[caller], s.low[node])
		}
		if s.low[node] == s.index[node] {
			s.closeComponent(node)
		}
	}
}

// enter marks a node as visited and open.
func (s *cycleSearch) enter(node string) {
	s.low[node] = len(s.index)
	s.index[node] = len(s.index)
	s.stack = append(s.stack, node)
	s.open[node] = true
}

// closeComponent takes the component that starts at root off the stack and keeps
// it if it has two or more nodes.
func (s *cycleSearch) closeComponent(root string) {
	// Root is found from the top: a search from the bottom is quadratic on long chains.
	start := len(s.stack) - 1
	for s.stack[start] != root {
		start--
	}
	component := slices.Clone(s.stack[start:])
	s.stack = s.stack[:start]
	for _, node := range component {
		s.open[node] = false
	}
	if len(component) > 1 {
		slices.Sort(component)
		s.groups = append(s.groups, component)
	}
}
