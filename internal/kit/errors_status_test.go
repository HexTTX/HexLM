package kit

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrorCodeToHTTPStatusRequestTooLarge(t *testing.T) {
	require.Equal(t, http.StatusRequestEntityTooLarge, ErrorCodeToHTTPStatus(CodeRequestTooLarge))
}
