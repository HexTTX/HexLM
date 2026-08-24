/******************************************************************************
 *  File: api/client_login_coverage_edge_test.go
 *  Description: Coverage tests for client login finalization error mapping
 ******************************************************************************/

package api

import (
	"errors"
	"net/http"
	"testing"

	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestClientAccountLoginFlowMapsFinalizationErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "banned user", err: services.ErrAccountLoginFinalizeUserBanned, wantStatus: http.StatusOK},
		{name: "locked user", err: services.ErrAccountLoginFinalizeUserLocked, wantStatus: http.StatusOK},
		{name: "expired user", err: services.ErrAccountLoginFinalizeUserExpired, wantStatus: http.StatusOK},
		{name: "device rebind limit", err: services.ErrAccountLoginFinalizeDeviceRebindLimit, wantStatus: http.StatusOK},
		{name: "invalid verification code", err: services.ErrVerificationCodeInvalid, wantStatus: http.StatusOK},
		{name: "used verification code", err: services.ErrVerificationCodeUsed, wantStatus: http.StatusOK},
		{name: "expired verification code", err: services.ErrVerificationCodeExpired, wantStatus: http.StatusOK},
		{name: "unexpected failure", err: errors.New("session persistence failed"), wantStatus: http.StatusOK},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, app, user, _ := setupClientAuthTestEnv(t)
			_, recorder, flow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{
				AuthCode: "account_user",
				Password: "secret",
				DeviceID: "device-finalize-error",
			})

			flow.rejectFinalizeError(&user, testCase.err)

			require.Equal(t, testCase.wantStatus, recorder.Code)
			require.NotEmpty(t, recorder.Body.String())
		})
	}
}
