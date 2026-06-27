package validate

import (
	"sync"

	"github.com/go-playground/validator/v10"
)

var (
	once     sync.Once
	instance *validator.Validate
)

// Instance returns the shared validator instance.
func Instance() *validator.Validate {
	once.Do(func() {
		instance = validator.New(validator.WithRequiredStructEnabled())
	})

	return instance
}

// Struct validates a struct using the shared validator instance.
func Struct(s interface{}) error {
	return Instance().Struct(s)
}
