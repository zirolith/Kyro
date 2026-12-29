package secureid

import (
	"regexp"
	"testing"
)

func TestNewUUIDReturnsVersion4UUID(t *testing.T) {
	id, err := NewUUID()
	if err != nil {
		t.Fatalf("NewUUID() error = %v", err)
	}
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !pattern.MatchString(id) {
		t.Fatalf("NewUUID() = %q, want a version 4 UUID", id)
	}
}

func TestNewUUIDReturnsDistinctValues(t *testing.T) {
	first, err := NewUUID()
	if err != nil {
		t.Fatalf("NewUUID() error = %v", err)
	}
	second, err := NewUUID()
	if err != nil {
		t.Fatalf("NewUUID() error = %v", err)
	}
	if first == second {
		t.Fatalf("NewUUID() returned duplicate value %q", first)
	}
}

func TestIsUUIDAcceptsCanonicalLowercaseOnly(t *testing.T) {
	if !IsUUID("00000000-0000-4000-8000-000000000001") {
		t.Fatal("IsUUID(valid) = false")
	}
	for _, value := range []string{
		"",
		"not-a-uuid",
		"00000000-0000-4000-8000-00000000000g",
		"00000000-0000-4000-8000-000000000001/extra",
	} {
		if IsUUID(value) {
			t.Errorf("IsUUID(%q) = true, want false", value)
		}
	}
}

func TestNewTokenReturnsURLSafeHighEntropyToken(t *testing.T) {
	token, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken() error = %v", err)
	}
	if len(token) != 43 {
		t.Fatalf("len(NewToken()) = %d, want 43", len(token))
	}
	pattern := regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	if !pattern.MatchString(token) {
		t.Fatalf("NewToken() = %q, want unpadded base64url", token)
	}
}
