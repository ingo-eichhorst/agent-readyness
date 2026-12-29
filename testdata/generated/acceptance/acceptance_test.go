// Package acceptance holds handwritten tests only. It sorts before every other
// package of the module and has no source file that could lead to go.mod.
package acceptance

import (
	"testing"

	"example.com/generated/mixed"
	"example.com/generated/model"
)

func TestLabel(t *testing.T) {
	if got := mixed.Label(model.Order{}); got != "order none" {
		t.Errorf("Label() = %q, want %q", got, "order none")
	}
}
