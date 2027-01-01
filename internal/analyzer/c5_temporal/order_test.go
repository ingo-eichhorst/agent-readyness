package c5

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// tiedCommits returns six commits that change twelve files in the same way each time.
func tiedCommits() []commitInfo {
	var commits []commitInfo
	for range 6 {
		commit := commitInfo{Author: "a@example.com"}
		for i := range 12 {
			commit.Files = append(commit.Files, fileChange{Added: 3, Path: fmt.Sprintf("f%02d.py", i)})
		}
		commits = append(commits, commit)
	}
	return commits
}

func TestHotspots_TiesComeByPath(t *testing.T) {
	paths := func(hotspots []types.FileChurn) []string {
		var result []string
		for _, h := range hotspots {
			result = append(result, h.Path)
		}
		return result
	}

	want := []string{"f00.py", "f01.py", "f02.py", "f03.py", "f04.py", "f05.py", "f06.py", "f07.py", "f08.py", "f09.py"}
	if got := paths(buildTopHotspots(tiedCommits(), 10)); !slices.Equal(got, want) {
		t.Errorf("buildTopHotspots = %v, want %v", got, want)
	}
	if _, hotspots := calcHotspotConcentration(tiedCommits()); !slices.Equal(paths(hotspots), want[:1]) {
		t.Errorf("calcHotspotConcentration = %v, want %v", paths(hotspots), want[:1])
	}
}

func TestTemporalCoupling_TiesComeByFileNames(t *testing.T) {
	_, pairs := calcTemporalCoupling(tiedCommits(), minCommitsForCoupling, maxFilesPerCommitCoupling)
	if len(pairs) != 66 {
		t.Fatalf("got %d pairs, want all 66 of 12 files", len(pairs))
	}
	byName := func(a, b types.CoupledPair) int {
		return slices.Compare([]string{a.FileA, a.FileB}, []string{b.FileA, b.FileB})
	}
	if !slices.IsSortedFunc(pairs, byName) {
		t.Errorf("pairs of the same strength are not sorted by name: %v", pairs)
	}
}

func TestSortCoupledPairs_StrongestFirst(t *testing.T) {
	pairs := []types.CoupledPair{
		{FileA: "a", FileB: "b", Coupling: 80, SharedCommits: 9},
		{FileA: "c", FileB: "e", Coupling: 100, SharedCommits: 5},
		{FileA: "c", FileB: "d", Coupling: 100, SharedCommits: 5},
		{FileA: "x", FileB: "y", Coupling: 100, SharedCommits: 7},
	}
	sortCoupledPairs(pairs)

	var got []string
	for _, p := range pairs {
		got = append(got, p.FileA+p.FileB)
	}
	if want := []string{"xy", "cd", "ce", "ab"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The score of a stale repo depends on its age. It must not depend on the time of day.
func TestStaleness_SameOnTheWholeDay(t *testing.T) {
	committed := time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)
	dir := initRepo(t, committed)
	day := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)

	first := stalenessOn(t, dir, day, time.Time{})
	for _, clock := range []time.Duration{time.Nanosecond, 8 * time.Hour, 24*time.Hour - 1} {
		if got := stalenessOn(t, dir, day.Add(clock), time.Time{}); got != first {
			t.Errorf("staleness at %v = %v, at midnight %v", clock, got, first)
		}
	}
}
