/******************************************************************************
 *  File: api/client_auth_validation.go
 *  Description: HTTP API handlers for client / authentication, exposing ValidateClientVersion, ValidateLoginData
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

package api

import (
	"fmt"

	"hexlm/database/models"
)

// ValidateClientVersion 验证客户端版本
func ValidateClientVersion(app *models.App, clientVersion string) error {
	if app == nil {
		return fmt.Errorf("应用配置不能为空")
	}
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
	if app == nil {
		return fmt.Errorf("应用配置不能为空")
	}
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
		value, ok := clientValue.(string)
		if !ok {
			return fmt.Errorf("参数类型无效：%s", key)
		}

		// 可以根据需要添加更详细的校验逻辑
		switch key {
		case "app_id":
			if value != app.AppID {
				return fmt.Errorf("应用ID不匹配")
			}
		case "login_mode":
			if value != app.LoginMode {
				return fmt.Errorf("登录模式不匹配")
			}
		case "encryption_mode":
			if value != app.EncryptionMode {
				return fmt.Errorf("加密模式不匹配")
			}
		}
	}

	return nil
}
