package shared

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

func TestCycles(t *testing.T) {
	tests := []struct {
		name  string
		nodes []string
		edges map[string][]string
		want  [][]string
	}{
		{"no edges", []string{"a", "b"}, nil, nil},
		{"chain", []string{"a", "b", "c"}, map[string][]string{"a": {"b"}, "b": {"c"}}, nil},
		{"diamond", []string{"a", "b", "c", "d"}, map[string][]string{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}}, nil},
		{"self import is no group", []string{"a"}, map[string][]string{"a": {"a"}}, nil},
		{"pair", []string{"a", "b"}, map[string][]string{"a": {"b"}, "b": {"a"}}, [][]string{{"a", "b"}}},
		{
			"two loops through the same nodes are one group",
			[]string{"a", "b", "c"},
			map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a", "b"}},
			[][]string{{"a", "b", "c"}},
		},
		{
			"a one-way edge does not join two groups",
			[]string{"a", "b", "c", "d"},
			map[string][]string{"a": {"b"}, "b": {"a", "c"}, "c": {"d"}, "d": {"c"}},
			[][]string{{"a", "b"}, {"c", "d"}},
		},
		{
			"largest first, then by name",
			[]string{"z", "y", "x", "d", "c", "b", "a"},
			map[string][]string{"a": {"b"}, "b": {"a"}, "c": {"d"}, "d": {"c"}, "x": {"y"}, "y": {"z"}, "z": {"x"}},
			[][]string{{"x", "y", "z"}, {"a", "b"}, {"c", "d"}},
		},
		{"edge to an unlisted node", []string{"a"}, map[string][]string{"a": {"b"}, "b": {"a"}}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Cycles(tt.nodes, tt.edges); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Cycles() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestCycles_LongChain covers a graph far deeper than any real one. It takes
// many seconds if closing a component scans the whole stack.
func TestCycles_LongChain(t *testing.T) {
	const length = 100_000
	nodes := make([]string, length)
	edges := make(map[string][]string, length)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("n%06d", i)
	}
	for i := range nodes {
		edges[nodes[i]] = []string{nodes[(i+1)%length]}
	}

	got := Cycles(nodes, edges)
	if len(got) != 1 || len(got[0]) != length {
		t.Fatalf("got %d groups, want one group of %d", len(got), length)
	}

	delete(edges, nodes[length-1])
	if got := Cycles(nodes, edges); len(got) != 0 {
		t.Errorf("got %d groups for an open chain, want none", len(got))
	}
}

// TestCycles_MatchesReachability compares the search with the definition: two
// nodes are in one group when each can reach the other.
func TestCycles_MatchesReachability(t *testing.T) {
	random := rand.New(rand.NewSource(94))
	for round := range 400 {
		nodes, edges := randomGraph(random)
		want := groupsByReachability(nodes, edges)
		if got := Cycles(nodes, edges); !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: Cycles() = %v, want %v for %v", round, got, want, edges)
		}

		for _, targets := range edges {
			random.Shuffle(len(targets), func(i, j int) { targets[i], targets[j] = targets[j], targets[i] })
		}
		random.Shuffle(len(nodes), func(i, j int) { nodes[i], nodes[j] = nodes[j], nodes[i] })
		if got := Cycles(nodes, edges); !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: result depends on the order of nodes or edges: %v, want %v", round, got, want)
		}
	}
}

func randomGraph(random *rand.Rand) ([]string, map[string][]string) {
	nodes := make([]string, 2+random.Intn(12))
	for i := range nodes {
		nodes[i] = fmt.Sprintf("n%02d", i)
	}
	edges := make(map[string][]string)
	for range random.Intn(2 * len(nodes)) {
		from, to := nodes[random.Intn(len(nodes))], nodes[random.Intn(len(nodes))]
		edges[from] = append(edges[from], to)
	}
	return nodes, edges
}

func groupsByReachability(nodes []string, edges map[string][]string) [][]string {
	reaches := make(map[string]map[string]bool)
	for _, start := range nodes {
		reaches[start] = make(map[string]bool)
		queue := []string{start}
		for len(queue) > 0 {
			node := queue[0]
			queue = queue[1:]
			for _, target := range edges[node] {
				if !reaches[start][target] {
					reaches[start][target] = true
					queue = append(queue, target)
				}
			}
		}
	}

	var groups [][]string
	grouped := make(map[string]bool)
	for _, node := range nodes { // nodes are sorted, so members and first members are too
		if grouped[node] {
			continue
		}
		group := []string{node}
		for _, other := range nodes {
			if other != node && reaches[node][other] && reaches[other][node] {
				group = append(group, other)
			}
		}
		if len(group) < 2 {
			continue
		}
		for _, member := range group {
			grouped[member] = true
		}
		groups = append(groups, group)
	}
	slices.SortStableFunc(groups, func(a, b []string) int { return len(b) - len(a) })
	return groups
}
