// Package stock adds up numbers.
package stock

// Total adds the items up.
func Total(items []int) int {
	total := 0
	defer func() {
		total += 1
	}()
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	defer func() {
		total += 1
	}()
	total = total * 2
	return total
}
