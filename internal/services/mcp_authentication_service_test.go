package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMCPAuthenticationServiceWithContextGuardsNilDB(t *testing.T) {
	svc := &MCPAuthenticationService{db: nil}
	scoped := svc.WithContext(context.Background())
	require.Same(t, svc, scoped)

	_, _, err := svc.AuthenticateContext(context.Background(), MCPTokenSecretPrefix+"dummy", time.Now())
	require.ErrorIs(t, err, ErrMCPAuthenticationDown)
}
