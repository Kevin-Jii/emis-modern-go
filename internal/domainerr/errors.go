// Package domainerr contains persistence-independent errors shared at application boundaries.
package domainerr

import "errors"

var (
	ErrNotFound     = errors.New("record not found")
	ErrConflict     = errors.New("concurrent modification")
	ErrAccessDenied = errors.New("record is outside the current data scope")
)
