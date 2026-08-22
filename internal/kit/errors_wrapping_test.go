package kit

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppErrorHelpersRecognizeWrappedErrors(t *testing.T) {
	appErr := NewAppError(CodeSystemError, errors.New("root cause"))
	wrapped := fmt.Errorf("wrapped: %w", appErr)

	require.True(t, IsAppError(wrapped))
	got, ok := AsAppError(wrapped)
	require.True(t, ok)
	require.Same(t, appErr, got)
	require.Same(t, appErr, WrapError(wrapped, CodeParamError))
	require.Same(t, appErr, WrapErrorWithReason(wrapped, CodeParamError, "ignored"))
}
