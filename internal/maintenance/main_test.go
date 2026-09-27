package maintenance

import (
	"os"
	"testing"

	"hexlm/internal/kit/kittest"
)

// TestMain activates random server secrets; the RSA key file and encrypted columns need them.
func TestMain(m *testing.M) {
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}
