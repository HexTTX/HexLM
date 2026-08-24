package api

import (
	"errors"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestValidateForcedTrialClientVersionRejectsMissingApp(t *testing.T) {
	require.EqualError(t, validateForcedTrialClientVersion(nil, "1.0.0"), "应用配置不能为空")
	for _, app := range []*models.App{
		{ForceUpdate: true, MinVersion: "  "},
		{ForceUpdate: false, MinVersion: "2.0.0"},
	} {
		require.NoError(t, validateForcedTrialClientVersion(app, ""))
	}
}

func TestResolveTrialLoginUserAcceptsCompleteResult(t *testing.T) {
	recorder := httptest.NewRecorder()
	response, _ := gin.CreateTestContext(recorder)
	user := &models.LicenseUser{UserID: "trial-user", Username: "trial"}
	got, ok := resolveTrialLoginUser(response, &services.CreateTrialLoginSessionResult{User: user})
	require.True(t, ok)
	require.Same(t, user, got)
}

func TestTrialLoginErrorMessageMapsServiceFailures(t *testing.T) {
	tests := []struct {
		err     error
		message string
	}{
		{services.ErrTrialUsernameGenerate, "生成试用账号失败"},
		{services.ErrTrialUserCreate, "创建试用账号失败"},
		{services.ErrTrialSessionCreate, "会话创建失败"},
		{services.ErrTrialLoginMetadataUpdate, "更新登录信息失败"},
		{services.ErrTrialRecordCreate, "创建试用记录失败"},
		{errors.New("unexpected failure"), "创建试用账号失败"},
	}
	for _, tt := range tests {
		t.Run(tt.message, func(t *testing.T) {
			require.Equal(t, tt.message, trialLoginErrorMessage(errors.Join(errors.New("wrapped"), tt.err)))
		})
	}
}

func TestResolveTrialLoginUserWritesSystemErrorForIncompleteResult(t *testing.T) {
	recorder := httptest.NewRecorder()
	response, _ := gin.CreateTestContext(recorder)
	_, ok := resolveTrialLoginUser(response, &services.CreateTrialLoginSessionResult{SessionToken: "token"})
	require.False(t, ok)
	assertBusinessError(t, recorder, kit.CodeSystemError, kit.GetErrorMessage(kit.CodeSystemError))
}
