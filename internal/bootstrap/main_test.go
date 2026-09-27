package bootstrap

import (
	"os"
	"testing"

	"hexlm/internal/kit/kittest"
)

// TestMain activates random server secrets, the state startup reaches before any bootstrap step.
func TestMain(m *testing.M) {
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}
