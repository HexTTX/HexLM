package bootstrap

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInitQueueRegistersClientLoginLogHandler(t *testing.T) {
	source, err := os.ReadFile("bootstrap.go")
	require.NoError(t, err)

	require.Contains(t, string(source), "services.RegisterClientLoginLogQueueHandler()")
}
