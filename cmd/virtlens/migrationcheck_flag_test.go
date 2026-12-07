package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheMigrationCheckMemoryFlagIsInTheHelpWithItsDefault(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	if !strings.Contains(out.String(), "-migration-check-memory") || !strings.Contains(out.String(), "(default 256)") {
		t.Errorf("help:\n%s", out.String())
	}
}

func TestAMigrationCheckMemoryOfZeroIsRefused(t *testing.T) {
	err := run([]string{"serve", "--login", "--migration-check-memory", "0"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--migration-check-memory") {
		t.Errorf("%v", err)
	}
}
