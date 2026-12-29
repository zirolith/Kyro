package execution

import (
	"encoding/hex"
	"strings"
	"testing"
)

const fingerprintTestToken = "test-session-token"

func TestIdempotencyKeyHashMatchesIndependentVector(t *testing.T) {
	got := hex.EncodeToString(IdempotencyKeyHash(fingerprintTestToken, "key-123"))
	const want = "367e0da1e4d9ccb940592a01000eb21a306428933453b4bf8de651ee6f22df1e"
	if got != want {
		t.Fatalf("IdempotencyKeyHash() = %s, want %s", got, want)
	}
}

func TestRequestFingerprintMatchesIndependentVector(t *testing.T) {
	got := hex.EncodeToString(RequestFingerprint(
		fingerprintTestToken,
		"python",
		"print(1)\n",
		"hello\n",
		"kyro-mock-v1/python",
	))
	const want = "3b90c9949b7655419c27610e8b6e996619d36f61178172e9c2a2005a2846c4ba"
	if got != want {
		t.Fatalf("RequestFingerprint() = %s, want %s", got, want)
	}
}

func TestRequestFingerprintChangesWithEveryInput(t *testing.T) {
	base := RequestFingerprint(fingerprintTestToken, "python", "print(1)", "", "kyro-mock-v1/python")
	cases := map[string][]byte{
		"token":    RequestFingerprint("other-token", "python", "print(1)", "", "kyro-mock-v1/python"),
		"language": RequestFingerprint(fingerprintTestToken, "c", "print(1)", "", "kyro-mock-v1/python"),
		"source":   RequestFingerprint(fingerprintTestToken, "python", "print(2)", "", "kyro-mock-v1/python"),
		"stdin":    RequestFingerprint(fingerprintTestToken, "python", "print(1)", "x", "kyro-mock-v1/python"),
		"profile":  RequestFingerprint(fingerprintTestToken, "python", "print(1)", "", "kyro-mock-v2/python"),
	}
	for name, got := range cases {
		if string(got) == string(base) {
			t.Errorf("%s change did not alter fingerprint", name)
		}
	}
}

func TestFingerprintDistinguishesFieldBoundaries(t *testing.T) {
	a := RequestFingerprint(fingerprintTestToken, "python", "ab", "c", "p")
	b := RequestFingerprint(fingerprintTestToken, "python", "a", "bc", "p")
	if string(a) == string(b) {
		t.Fatal("length-prefixed fingerprint collided across field boundaries")
	}
}

func TestValidationLimits(t *testing.T) {
	valid := SubmitRequest{Language: "python", Source: "print(1)", Stdin: "x"}
	if err := ValidateSubmit(valid); err != nil {
		t.Fatalf("ValidateSubmit(valid) error = %v", err)
	}
	cases := []struct {
		name string
		req  SubmitRequest
	}{
		{"unknown language", SubmitRequest{Language: "ruby", Source: "x"}},
		{"missing source", SubmitRequest{Language: "python"}},
		{"source too large", SubmitRequest{Language: "python", Source: strings.Repeat("a", MaxSourceBytes+1)}},
		{"stdin too large", SubmitRequest{Language: "python", Source: "x", Stdin: strings.Repeat("a", MaxStdinBytes+1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateSubmit(tc.req); err == nil {
				t.Fatal("ValidateSubmit() error = nil, want validation error")
			}
		})
	}
}

func TestValidateIdempotencyKey(t *testing.T) {
	if err := ValidateIdempotencyKey("key_123"); err != nil {
		t.Fatalf("ValidateIdempotencyKey(valid) error = %v", err)
	}
	for _, key := range []string{"", "has space", "line\nbreak", strings.Repeat("a", MaxIdempotencyKeyBytes+1)} {
		if err := ValidateIdempotencyKey(key); err == nil {
			t.Errorf("ValidateIdempotencyKey(%q) error = nil", key)
		}
	}
}

func TestActiveStatusSetIsExact(t *testing.T) {
	active := []Status{StatusQueued, StatusMockProcessing, StatusCancelRequested}
	for _, status := range active {
		if !status.Active() {
			t.Errorf("%q Active() = false, want true", status)
		}
		if status.Terminal() {
			t.Errorf("%q Terminal() = true, want false", status)
		}
	}
	for _, status := range []Status{StatusCompleted, StatusCancelled, StatusInfrastructureFailed} {
		if status.Active() {
			t.Errorf("%q Active() = true, want false", status)
		}
		if !status.Terminal() {
			t.Errorf("%q Terminal() = false, want true", status)
		}
	}
}
