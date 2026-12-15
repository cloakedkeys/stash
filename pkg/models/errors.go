package models

import (
	"database/sql"
	"errors"
	"fmt"
)

var (
	// ErrNotFound signifies entities which are not found
	ErrNotFound = errors.New("not found")

	// ErrConversion signifies conversion errors
	ErrConversion = errors.New("conversion error")

	ErrScraperSource = errors.New("invalid ScraperSource")
)

// FileNotFoundError keeps the public error message independent of the database.
type FileNotFoundError struct {
	ID FileID
}

func (e *FileNotFoundError) Error() string {
	return fmt.Sprintf("file with id %d not found", e.ID)
}

func (e *FileNotFoundError) Unwrap() error {
	return sql.ErrNoRows
}
