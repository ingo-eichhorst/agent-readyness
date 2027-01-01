// Package invoice adds up numbers.
package invoice

// Total adds the items up.
func Total(items []int) int {
	total := 0
	if len(items) > 1 {
		total += items[0]
	}
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	if len(items) > 1 {
		total += items[0]
	}
	total = total * 2
	return total
}
