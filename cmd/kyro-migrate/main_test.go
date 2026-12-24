package main

import (
	"strings"
	"testing"
)

func TestRunRejectsInvalidMigrationConfigWithoutLeakingSecret(t *testing.T) {
	const secret = "super-secret-password"
	t.Setenv("KYRO_MIGRATION_DATABASE_URL", "postgres://user:"+secret+"@localhost:notaport/kyro")
	t.Setenv("KYRO_LOG_LEVEL", "")
	t.Setenv("KYRO_LOG_FORMAT", "")

	err := run()
	if err == nil {
		t.Fatal("run() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("run() error leaked secret: %q", err)
	}
}
