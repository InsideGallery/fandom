package validate

import (
	"errors"
	"fmt"
)

// MongoDB input validation limits.
const (
	// MaxIDLength is the maximum allowed length for document identifiers.
	MaxIDLength = 128

	// MaxFilterStringLength is the maximum allowed length for string values
	// used in MongoDB filter queries.
	MaxFilterStringLength = 512

	// MaxEmailLength is the maximum allowed length for email addresses
	// used as MongoDB filter values.
	MaxEmailLength = 254
)

// Input validation errors returned by MongoDB sanitization helpers.
var (
	ErrEmptyID      = errors.New("identifier must not be empty")
	ErrIDTooLong    = fmt.Errorf("identifier exceeds maximum length of %d", MaxIDLength)
	ErrInvalidIDFmt = errors.New("identifier contains invalid characters")
	ErrStringValue  = errors.New("string value exceeds maximum length")
)

// MongoID validates a string intended for use as a MongoDB document identifier
// or filter value. It ensures the string is non-empty, within MaxIDLength, and
// contains only safe printable ASCII characters (no control characters).
func MongoID(s string) error {
	if s == "" {
		return ErrEmptyID
	}

	if len(s) > MaxIDLength {
		return ErrIDTooLong
	}

	for _, c := range s {
		if c < 0x20 || c == 0x7f {
			return ErrInvalidIDFmt
		}
	}

	return nil
}

// IsHexString returns true if s contains only hexadecimal characters [0-9a-fA-F]
// and optional dashes, and does not exceed maxLen.
func IsHexString(s string, maxLen int) bool {
	if len(s) == 0 || len(s) > maxLen {
		return false
	}

	for _, c := range s {
		if (c < 'a' || c > 'f') && (c < 'A' || c > 'F') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}

	return true
}

// MongoStringValue validates a string value intended for use in a MongoDB
// filter or update operation. Returns an error if the string exceeds maxLen.
func MongoStringValue(s string, maxLen int) error {
	if len(s) > maxLen {
		return fmt.Errorf("%w: %d > %d", ErrStringValue, len(s), maxLen)
	}

	return nil
}
