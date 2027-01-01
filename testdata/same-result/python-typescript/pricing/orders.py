"""Prices of orders."""


def order_total(items):
    total = 0
    for item in items:
        total += item.price
        total += item.tax
    total = total * 2
    return total


def order_label(order):
    label = order.name
    if order.express:
        label = label + "!"
        label = label.upper()
    print(label)
    return label


def order_retry(action):
    count = 0
    while count < 3:
        action()
        count += 1
    assert count == 3
    return count
