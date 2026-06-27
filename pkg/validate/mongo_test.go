package validate

import (
	"errors"
	"strings"
	"testing"
)

func TestMongoIDValid(t *testing.T) {
	valid := []string{
		"abc123",
		"550e8400-e29b-41d4-a716-446655440000",
		"67890abcdef",
		"user@example.com",
		"some-id-with-dashes",
	}

	for _, id := range valid {
		if err := MongoID(id); err != nil {
			t.Errorf("MongoID(%q) = %v, want nil", id, err)
		}
	}
}

func TestMongoIDEmpty(t *testing.T) {
	err := MongoID("")
	if !errors.Is(err, ErrEmptyID) {
		t.Errorf("MongoID('') = %v, want ErrEmptyID", err)
	}
}

func TestMongoIDTooLong(t *testing.T) {
	long := strings.Repeat("a", MaxIDLength+1)

	err := MongoID(long)
	if !errors.Is(err, ErrIDTooLong) {
		t.Errorf("MongoID(len=%d) = %v, want ErrIDTooLong", len(long), err)
	}
}

func TestMongoIDMaxLength(t *testing.T) {
	exact := strings.Repeat("a", MaxIDLength)
	if err := MongoID(exact); err != nil {
		t.Errorf("MongoID(len=%d) = %v, want nil", len(exact), err)
	}
}

func TestMongoIDControlChars(t *testing.T) {
	invalid := []string{
		"abc\x00def",
		"abc\ndef",
		"abc\tdef",
		"\x01id",
		"id\x7f",
	}

	for _, id := range invalid {
		err := MongoID(id)
		if !errors.Is(err, ErrInvalidIDFmt) {
			t.Errorf("MongoID(%q) = %v, want ErrInvalidIDFmt", id, err)
		}
	}
}

func TestIsHexStringValid(t *testing.T) {
	cases := []struct {
		s      string
		maxLen int
		want   bool
	}{
		{"abcdef0123456789", 128, true},
		{"ABCDEF", 128, true},
		{"550e8400-e29b-41d4-a716-446655440000", 128, true},
		{"", 128, false},
		{"xyz", 128, false},
		{"abc", 2, false},
		{"ab", 2, true},
		{"ab!cd", 128, false},
	}

	for _, tc := range cases {
		got := IsHexString(tc.s, tc.maxLen)
		if got != tc.want {
			t.Errorf("IsHexString(%q, %d) = %v, want %v", tc.s, tc.maxLen, got, tc.want)
		}
	}
}

func TestMongoStringValueValid(t *testing.T) {
	if err := MongoStringValue("hello", 10); err != nil {
		t.Errorf("MongoStringValue('hello', 10) = %v, want nil", err)
	}
}

func TestMongoStringValueExact(t *testing.T) {
	s := strings.Repeat("a", 100)
	if err := MongoStringValue(s, 100); err != nil {
		t.Errorf("MongoStringValue(len=100, max=100) = %v, want nil", err)
	}
}

func TestMongoStringValueTooLong(t *testing.T) {
	s := strings.Repeat("a", 101)

	err := MongoStringValue(s, 100)
	if !errors.Is(err, ErrStringValue) {
		t.Errorf("MongoStringValue(len=101, max=100) = %v, want ErrStringValue", err)
	}
}

func TestMongoStringValueEmpty(t *testing.T) {
	if err := MongoStringValue("", 100); err != nil {
		t.Errorf("MongoStringValue('', 100) = %v, want nil", err)
	}
}
