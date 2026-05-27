package api

import (
	"fmt"
	"regexp"
	"strings"

	"hexmlm/database/models"
)

// validateUsername 验证用户名格式
func validateUsername(username string) error {
	// 检查用户名长度
	if len(username) < 3 || len(username) > 32 {
		return fmt.Errorf("用户名长度必须在3-32位之间")
	}

	// 检查用户名字符集（只允许字母、数字、下划线、连字符）
	regex := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	if !regex.MatchString(username) {
		return fmt.Errorf("用户名只能包含字母、数字、下划线和连字符")
	}

	// 检查是否以数字开头或结尾
	if username[0] >= '0' && username[0] <= '9' {
		return fmt.Errorf("用户名不能以数字开头")
	}

	// 检查是否以连字符或下划线开头或结尾
	if username[0] == '-' || username[0] == '_' {
		return fmt.Errorf("用户名不能以连字符或下划线开头")
	}
	if username[len(username)-1] == '-' || username[len(username)-1] == '_' {
		return fmt.Errorf("用户名不能以连字符或下划线结尾")
	}

	// 检查是否为保留用户名
	if isReservedUsername(username) {
		return fmt.Errorf("该用户名已被系统保留，请使用其他用户名")
	}

	return nil
}

// 保留用户名列表（系统保留的用户名）
var reservedUsernames = map[string]bool{
	// 系统相关
	"admin":         true,
	"root":          true,
	"system":        true,
	"administrator": true,
	"superuser":     true,
	"moderator":     true,
	"owner":         true,
	"api":           true,
	"test":          true,
	"demo":          true,

	// 常见系统账户
	"guest":     true,
	"anonymous": true,
	"null":      true,
	"undefined": true,
	"unknown":   true,

	// 技术相关
	"www":       true,
	"webmaster": true,
	"support":   true,
	"help":      true,
	"info":      true,
	"sales":     true,
	"billing":   true,
	"account":   true,
	"security":  true,
	"service":   true,

	// 敏感操作
	"delete": true,
	"remove": true,
	"reset":  true,
	"change": true,
	"update": true,
	"create": true,
	"edit":   true,

	// 其他
	"hexon": true,
	"hexlm": true,
	"HexLM": true,
}

// isReservedUsername 检查是否为保留用户名
func isReservedUsername(username string) bool {
	// 转换为小写进行比较
	usernameLower := strings.ToLower(username)
	return reservedUsernames[usernameLower]
}

// validateUsernameWithConfig 验证用户名格式
func validateUsernameWithConfig(username string, app *models.App) error {
	// 检查用户名长度（固定规则：3-20位）
	if len(username) < 3 || len(username) > 20 {
		return fmt.Errorf("用户名长度必须在3-20位之间")
	}

	// 检查用户名字符集（只允许字母、数字、下划线、连字符）
	regex := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	if !regex.MatchString(username) {
		return fmt.Errorf("用户名只能包含字母、数字、下划线和连字符")
	}

	// 检查是否以数字开头或结尾
	if username[0] >= '0' && username[0] <= '9' {
		return fmt.Errorf("用户名不能以数字开头")
	}

	// 检查是否以连字符或下划线开头或结尾
	if username[0] == '-' || username[0] == '_' {
		return fmt.Errorf("用户名不能以连字符或下划线开头")
	}
	if username[len(username)-1] == '-' || username[len(username)-1] == '_' {
		return fmt.Errorf("用户名不能以连字符或下划线结尾")
	}

	// 检查是否为保留用户名
	if isReservedUsername(username) {
		return fmt.Errorf("该用户名已被系统保留，请使用其他用户名")
	}

	return nil
}

// validatePasswordStrengthWithConfig 验证密码强度
func validatePasswordStrengthWithConfig(password string, app *models.App) error {
	// 检查密码长度（固定规则：至少6位）
	if len(password) < 6 {
		return fmt.Errorf("密码长度至少 6 位")
	}

	// 检查数字（固定规则：必须包含数字）
	hasDigit := regexp.MustCompile(`[0-9]`).MatchString(password)
	if !hasDigit {
		return fmt.Errorf("密码必须包含数字")
	}

	return nil
}

// ValidateClientVersion 验证客户端版本
func ValidateClientVersion(app *models.App, clientVersion string) error {
	if app.ForceUpdate && app.MinVersion != "" {
		// 简单版本比较（实际可能需要更复杂的版本比较逻辑）
		if clientVersion < app.MinVersion {
			return fmt.Errorf("客户端版本过低，最低要求：%s", app.MinVersion)
		}
	}
	return nil
}

// ValidateLoginData 二次校检登录数据
func ValidateLoginData(app *models.App, clientData map[string]interface{}) error {
	// 这里可以实现配置对比逻辑
	// 例如：检查客户端发送的配置是否与服务端配置一致
	// 如果不一致，记录日志并返回错误

	// 示例：检查关键配置项
	expectedKeys := []string{"app_id", "login_mode", "encryption_mode"}
	for _, key := range expectedKeys {
		clientValue, exists := clientData[key]
		if !exists {
			return fmt.Errorf("缺少必要参数：%s", key)
		}

		// 可以根据需要添加更详细的校验逻辑
		switch key {
		case "app_id":
			if clientValue != app.AppID {
				return fmt.Errorf("应用ID不匹配")
			}
		case "login_mode":
			if clientValue != app.LoginMode {
				return fmt.Errorf("登录模式不匹配")
			}
		case "encryption_mode":
			if clientValue != app.EncryptionMode {
				return fmt.Errorf("加密模式不匹配")
			}
		}
	}

	return nil
}
