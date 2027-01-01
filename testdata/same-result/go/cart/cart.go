// Package cart adds up numbers.
package cart

// Total adds the items up.
func Total(items []int) int {
	total := 0
	for _, item := range items {
		total += item
	}
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	for _, item := range items {
		total += item
	}
	total = total * 2
	return total
}
