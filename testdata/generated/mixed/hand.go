// Package mixed holds one handwritten and one generated file.
package mixed

import "example.com/generated/model"

// Label needs OrderName from the generated file to type-check.
func Label(order model.Order) string {
	return "order " + OrderName(order.ID)
}
