// Command shop uses every package once.
package main

import (
	"example.com/shop/cart"
	"example.com/shop/invoice"
	"example.com/shop/order"
	"example.com/shop/refund"
	"example.com/shop/stock"
	"example.com/shop/ticket"
)

func main() {
	println(cart.Total(nil))
	println(invoice.Total(nil))
	println(order.Total(nil))
	println(refund.Total(nil))
	println(stock.Total(nil))
	println(ticket.Total(nil))
}
