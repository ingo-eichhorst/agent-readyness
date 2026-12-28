// Package native is handwritten. The go command compiles a rewritten copy of
// this file, and that copy carries the header of a generated file.
package native

// #include <stdlib.h>
import "C"

// Abs returns the absolute value of number.
func Abs(number int) int {
	return int(C.abs(C.int(number)))
}
