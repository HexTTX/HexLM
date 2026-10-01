package wxpay

import (
	"os"
	"testing"

	"hexlm/internal/kit/kittest"
)

// TestMain activates random server secrets; merchant keys are stored encrypted.
func TestMain(m *testing.M) {
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}
