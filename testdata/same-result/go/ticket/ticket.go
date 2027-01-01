// Package ticket adds up numbers.
package ticket

// Total adds the items up.
func Total(items []int) int {
	total := 0
	go func() {
		println(len(items))
	}()
	total = total * 2
	return total
}

// Again is a copy of Total.
func Again(items []int) int {
	total := 0
	go func() {
		println(len(items))
	}()
	total = total * 2
	return total
}
