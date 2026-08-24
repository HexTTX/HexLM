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

type loginDataField struct {
	key             string
	expected        string
	mismatchMessage string
}

// ValidateClientVersion 验证客户端版本
func ValidateClientVersion(app *models.App, clientVersion string) error {
	if app == nil {
		return fmt.Errorf("应用配置不能为空")
	}
	if app.ForceUpdate && app.MinVersion != "" {
		if compareVersion(clientVersion, app.MinVersion) < 0 {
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
	for _, field := range []loginDataField{
		{key: "app_id", expected: app.AppID, mismatchMessage: "应用ID不匹配"},
		{key: "login_mode", expected: app.LoginMode, mismatchMessage: "登录模式不匹配"},
		{key: "encryption_mode", expected: app.EncryptionMode, mismatchMessage: "加密模式不匹配"},
	} {
		if err := validateLoginDataField(clientData, field); err != nil {
			return err
		}
	}

	return nil
}

func validateLoginDataField(clientData map[string]interface{}, field loginDataField) error {
	clientValue, exists := clientData[field.key]
	if !exists {
		return fmt.Errorf("缺少必要参数：%s", field.key)
	}

	value, ok := clientValue.(string)
	if !ok {
		return fmt.Errorf("参数类型无效：%s", field.key)
	}
	if value != field.expected {
		return fmt.Errorf("%s", field.mismatchMessage)
	}
	return nil
}
