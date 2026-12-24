package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func TestOpenConnectionErrorDoesNotExposeDetails(t *testing.T) {
	_, err := postgres.Open(context.Background(), "postgres://user:super-secret@127.0.0.1:1/kyro?sslmode=disable", postgres.ApplicationNameAPI)
	if err == nil {
		t.Fatal("Open() error = nil, want error")
	}
	for _, leaked := range []string{"127.0.0.1", "super-secret", "kyro"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("Open() error leaked %q: %q", leaked, err)
		}
	}
}

func TestOpenRejectsEmptyURL(t *testing.T) {
	if _, err := postgres.Open(context.Background(), " ", postgres.ApplicationNameAPI); err == nil {
		t.Fatal("Open() error = nil, want error")
	}
}

func TestOpenRejectsInvalidConfigWithoutLeakingSecret(t *testing.T) {
	secret := "super-secret-password"
	_, err := postgres.Open(context.Background(), "postgres://user:"+secret+"@localhost:notaport/db", postgres.ApplicationNameAPI)
	if err == nil {
		t.Fatal("Open() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("Open() error leaked secret: %q", err)
	}
}

func TestOpenRequiresApplicationName(t *testing.T) {
	if _, err := postgres.Open(context.Background(), "postgres://user@127.0.0.1:1/db", " "); err == nil {
		t.Fatal("Open() error = nil, want error")
	}
}
