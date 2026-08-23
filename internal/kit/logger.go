/******************************************************************************
 *  File: internal/kit/logger.go
 *  Description: Shared utilities for logger, providing securityLogCore
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"fmt"
	"hexlm/config"
	"log"
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	// Keep logging calls safe while bootstrap is still initializing services.
	Logger        = zap.NewNop()
	SugaredLogger = Logger.Sugar()
)

// InitLogger 初始化日志系统
func InitLogger(logDir string, level string, isDev bool) error {
	// 从配置文件读取日志轮转配置（如果配置文件未加载，使用默认值）
	maxSize := config.GetLogMaxSize()       // 日志文件大小限制（MB）
	maxBackups := config.GetLogMaxBackups() // 日志备份保留数量
	maxAge := config.GetLogMaxAge()         // 日志保留时间（天）
	compress := config.GetLogCompress()     // 是否压缩旧日志文件
	securityMaxSize, securityMaxBackups, securityMaxAge, err := securityRotationLimits(maxSize, maxBackups, maxAge)
	if err != nil {
		return err
	}

	// 1. 配置日志级别
	var zapLevel zapcore.Level
	switch level {
	case "debug":
		zapLevel = zapcore.DebugLevel
	case "info":
		zapLevel = zapcore.InfoLevel
	case "warn":
		zapLevel = zapcore.WarnLevel
	case "error":
		zapLevel = zapcore.ErrorLevel
	default:
		zapLevel = zapcore.InfoLevel
	}

	// 2. 配置编码器
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "time",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	// 3. 创建 Core（控制台 + 文件）
	consoleEncoder := zapcore.NewConsoleEncoder(encoderConfig)
	fileEncoder := zapcore.NewJSONEncoder(encoderConfig)

	// 检查日志目录是否存在且可写
	var logDirWritable bool
	if err := os.MkdirAll(logDir, 0750); err == nil {
		// 尝试创建测试文件
		testFile := filepath.Join(logDir, ".write_test")
		if f, err := os.Create(testFile); err == nil { // #nosec G304 -- test file is constructed below the configured log directory
			if closeErr := f.Close(); closeErr == nil {
				if removeErr := os.Remove(testFile); removeErr == nil || os.IsNotExist(removeErr) {
					logDirWritable = true
				}
			}
		}
	}

	// 控制台输出（始终可用）
	consoleCore := zapcore.NewCore(
		consoleEncoder,
		zapcore.AddSync(os.Stdout),
		zapLevel,
	)

	// 如果日志目录不可用，只使用控制台输出
	if !logDirWritable {
		Logger = zap.New(consoleCore, zap.AddCaller())
		SugaredLogger = Logger.Sugar()
		return nil
	}

	// 使用 lumberjack 实现日志轮转
	// ⚠️ 风险点：日志配置来自 config.yaml，请根据实际需求调整
	// 💾 磁盘占用估算：maxSize(MB) × maxBackups = 总占用空间
	// 日志文件
	allLogFile := &lumberjack.Logger{
		Filename:   filepath.Join(logDir, "app.log"),
		MaxSize:    maxSize,    // MB - 从配置文件读取
		MaxBackups: maxBackups, // 保留备份数 - 从配置文件读取
		MaxAge:     maxAge,     // 保留天数 - 从配置文件读取
		Compress:   compress,   // 是否压缩 - 从配置文件读取
	}

	errorLogFile := &lumberjack.Logger{
		Filename:   filepath.Join(logDir, "error.log"),
		MaxSize:    maxSize,    // MB - 从配置文件读取
		MaxBackups: maxBackups, // 保留备份数 - 从配置文件读取
		MaxAge:     maxAge * 3, // 错误日志保留时间更长（3倍）
		Compress:   compress,   // 是否压缩 - 从配置文件读取
	}

	// 安全事件日志（单独文件，保留更长时间用于审计）
	securityLogFile := &lumberjack.Logger{
		Filename:   filepath.Join(logDir, "security.log"),
		MaxSize:    securityMaxSize,
		MaxBackups: securityMaxBackups,
		MaxAge:     securityMaxAge,
		Compress:   compress, // 是否压缩 - 从配置文件读取
	}

	// 所有日志文件输出
	allFileCore := zapcore.NewCore(
		fileEncoder,
		zapcore.AddSync(allLogFile),
		zapLevel,
	)

	// 错误日志文件输出
	errorFileCore := zapcore.NewCore(
		fileEncoder,
		zapcore.AddSync(errorLogFile),
		zapcore.ErrorLevel,
	)

	// 安全事件日志文件输出
	securityFileCore := newSecurityLogCore(
		fileEncoder,
		zapcore.AddSync(securityLogFile),
	)

	// 组合 Core（控制台 + 文件）
	core := zapcore.NewTee(consoleCore, allFileCore, errorFileCore, securityFileCore)

	// 4. 创建 Logger
	Logger = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	SugaredLogger = Logger.Sugar()

	return nil
}

func securityRotationLimits(maxSize, maxBackups, maxAge int) (int, int, int, error) {
	if maxSize <= 0 || maxBackups < 0 || maxAge < 0 {
		return 0, 0, 0, fmt.Errorf("invalid log rotation configuration")
	}
	maxInt := int(^uint(0) >> 1)
	if maxBackups > maxInt/3 || maxAge > maxInt/6 {
		return 0, 0, 0, fmt.Errorf("log rotation configuration overflows int")
	}
	securityMaxSize := maxSize / 2
	if securityMaxSize < 1 {
		securityMaxSize = 1
	}
	return securityMaxSize, maxBackups * 3, maxAge * 6, nil
}

type securityLogCore struct {
	zapcore.Core
}

func newSecurityLogCore(encoder zapcore.Encoder, writer zapcore.WriteSyncer) zapcore.Core {
	return securityLogCore{Core: zapcore.NewCore(encoder, writer, zapcore.DebugLevel)}
}

func (c securityLogCore) With(fields []zap.Field) zapcore.Core {
	return securityLogCore{Core: c.Core.With(fields)}
}

func (c securityLogCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return checked.AddCore(entry, c)
	}
	return checked
}

func (c securityLogCore) Write(entry zapcore.Entry, fields []zap.Field) error {
	for _, field := range fields {
		if field.Key == "event_type" && field.Type == zapcore.StringType && field.String == "security" {
			return c.Core.Write(entry, fields)
		}
	}
	return nil
}

// SyncLogger 刷新日志缓冲
func SyncLogger() {
	if Logger != nil {
		if err := Logger.Sync(); err != nil {
			log.Printf("sync logger: %v", err)
		}
	}
}
