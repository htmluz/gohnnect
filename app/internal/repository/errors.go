package repository

import "errors"

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a record already exists (duplicate key).
var ErrConflict = errors.New("conflict")
