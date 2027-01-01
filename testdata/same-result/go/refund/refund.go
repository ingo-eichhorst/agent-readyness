// Package refund adds up numbers.
package refund

// Total adds the items up.
func Total(items []int) int {
	total := 0
	for total < 3 {
		total += 1 + len(items)
	}
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	for total < 3 {
		total += 1 + len(items)
	}
	total = total * 2
	return total
}
