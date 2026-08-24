/******************************************************************************
 *  File: internal/kit/logger_test.go
 *  Description: Unit tests for logger module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"bytes"
	"hexlm/config"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestSecurityRotationLimitsValidateAndClamp(t *testing.T) {
	size, backups, age, err := securityRotationLimits(1, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 1, size)
	require.Zero(t, backups)
	require.Zero(t, age)

	_, _, _, err = securityRotationLimits(0, 0, 0)
	require.Error(t, err)
	_, _, _, err = securityRotationLimits(1, -1, 0)
	require.Error(t, err)
	_, _, _, err = securityRotationLimits(1, 0, int(^uint(0)>>1))
	require.Error(t, err)
}

func TestSecurityLogCoreOnlyWritesSecurityEvents(t *testing.T) {
	var output bytes.Buffer
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	logger := zap.New(newSecurityLogCore(encoder, zapcore.AddSync(&output)))
	logger.Warn("routine warning")
	logger.Error("routine error")
	logger.Info("ordinary info")
	logger.Warn("Security Event", zap.String("event_type", "security"), zap.String("event", "test"))
	require.NoError(t, logger.Sync())

	content := output.String()
	require.Contains(t, content, `"event_type":"security"`)
	require.NotContains(t, content, "routine warning")
	require.NotContains(t, content, "routine error")
	require.NotContains(t, content, "ordinary info")
	require.True(t, strings.Contains(content, `"event":"test"`))
}

func TestInitLoggerFallsBackToConsoleAndAppliesLevel(t *testing.T) {
	previousLogger := Logger
	previousSugaredLogger := SugaredLogger
	previousConfig := config.ConfigData
	config.ConfigData = nil
	t.Cleanup(func() {
		Logger = previousLogger
		SugaredLogger = previousSugaredLogger
		config.ConfigData = previousConfig
	})

	require.NoError(t, InitLogger("", "debug", false))
	require.NotNil(t, Logger.Check(zap.DebugLevel, "debug event"))
	require.NotNil(t, Logger.Check(zap.InfoLevel, "info event"))
	require.NotNil(t, SugaredLogger)

	require.NoError(t, InitLogger("", "unexpected", false))
	require.Nil(t, Logger.Check(zap.DebugLevel, "debug event"))
	require.NotNil(t, Logger.Check(zap.InfoLevel, "info event"))
}

func TestInitLoggerRejectsInvalidRotationConfiguration(t *testing.T) {
	previousLogger := Logger
	previousSugaredLogger := SugaredLogger
	previousConfig := config.ConfigData
	config.ConfigData = &config.Config{Logging: config.LoggingConfig{MaxSize: 0}}
	t.Cleanup(func() {
		Logger = previousLogger
		SugaredLogger = previousSugaredLogger
		config.ConfigData = previousConfig
	})

	require.Error(t, InitLogger(t.TempDir(), "info", false))
	require.Same(t, previousLogger, Logger)
	require.Same(t, previousSugaredLogger, SugaredLogger)
}
