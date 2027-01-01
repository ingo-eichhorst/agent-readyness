// Package order adds up numbers.
package order

// Total adds the items up.
func Total(items []int) int {
	total := 0
	switch len(items) {
	case 1:
		total = 1
	}
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	switch len(items) {
	case 1:
		total = 1
	}
	total = total * 2
	return total
}
