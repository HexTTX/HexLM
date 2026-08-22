package kit

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestLogBusinessEventIgnoresNonStringContextValues(t *testing.T) {
	previousLogger := Logger
	Logger = zap.NewNop()
	t.Cleanup(func() { Logger = previousLogger })

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("GET", "/business", nil)
	context.Set("user_id", 42)
	context.Set("app_id", struct{}{})

	require.NotPanics(t, func() {
		LogBusinessEvent(context, "test", nil)
	})
}

func TestLogBusinessEventAcceptsStringContextValues(t *testing.T) {
	previousLogger := Logger
	Logger = zap.NewNop()
	t.Cleanup(func() { Logger = previousLogger })

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("GET", "/business", nil)
	context.Set("user_id", "user-1")
	context.Set("app_id", "app-1")

	require.NotPanics(t, func() {
		LogBusinessEvent(context, "test", nil)
	})
}

func TestLogErrorIgnoresNonStringUserContextValue(t *testing.T) {
	previousLogger := Logger
	Logger = zap.NewNop()
	t.Cleanup(func() { Logger = previousLogger })

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("POST", "/failure", nil)
	context.Set("user_id", []byte("user-1"))

	require.NotPanics(t, func() {
		LogError(context, errors.New("failure"), "request failed", nil)
	})
}
