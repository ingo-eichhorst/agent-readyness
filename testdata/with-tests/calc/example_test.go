package calc_test

import (
	"testing"

	"example.com/with-tests/calc"
)

func TestAddFromOutside(t *testing.T) {
	if got := calc.Add(2, 2); got != 4 {
		t.Errorf("Add(2, 2) = %d, want 4", got)
	}
}
