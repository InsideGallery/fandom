package validate

import "testing"

type testStruct struct {
	Email    string `validate:"required,email"`
	Name     string `validate:"max=100"`
	Optional string `validate:"omitempty,max=10"`
}

func TestStructValid(t *testing.T) {
	s := testStruct{Email: "test@example.com", Name: "John"}
	if err := Struct(&s); err != nil {
		t.Errorf("expected valid, got: %v", err)
	}
}

func TestStructMissingRequired(t *testing.T) {
	s := testStruct{Name: "John"}
	if err := Struct(&s); err == nil {
		t.Error("expected error for missing email")
	}
}

func TestStructInvalidEmail(t *testing.T) {
	s := testStruct{Email: "not-an-email"}
	if err := Struct(&s); err == nil {
		t.Error("expected error for invalid email")
	}
}

func TestStructMaxLength(t *testing.T) {
	long := make([]byte, 101)
	for i := range long {
		long[i] = 'a'
	}

	s := testStruct{Email: "test@example.com", Name: string(long)}
	if err := Struct(&s); err == nil {
		t.Error("expected error for name exceeding max length")
	}
}

func TestStructOptionalEmpty(t *testing.T) {
	s := testStruct{Email: "test@example.com"}
	if err := Struct(&s); err != nil {
		t.Errorf("expected valid with empty optional, got: %v", err)
	}
}

func TestStructOptionalOverMax(t *testing.T) {
	s := testStruct{Email: "test@example.com", Optional: "12345678901"}
	if err := Struct(&s); err == nil {
		t.Error("expected error for optional exceeding max")
	}
}

func TestInstanceSingleton(t *testing.T) {
	v1 := Instance()
	v2 := Instance()

	if v1 != v2 {
		t.Error("Instance() should return the same validator")
	}
}
