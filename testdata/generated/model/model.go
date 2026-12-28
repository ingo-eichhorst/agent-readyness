// Package model is handwritten.
package model

// Order is used by the handwritten part of package mixed.
type Order struct{ ID int }

// Invoice is used by the generated package wiring only.
type Invoice struct{ ID int }

// Unused is used by generated tests only.
type Unused struct{ ID int }
