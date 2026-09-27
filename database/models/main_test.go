package models

import (
	"os"
	"testing"

	"hexlm/internal/kit/kittest"
)

// TestMain activates random server secrets; App hooks seal keys with the storage key.
func TestMain(m *testing.M) {
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}
