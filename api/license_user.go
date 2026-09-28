/******************************************************************************
 *  File: api/license_user.go
 *  Description: HTTP API handlers for license / user, providing CheckUserStatus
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

// CheckUserStatus 检查并更新所有授权用户状态
// 这个函数应该被定时任务调用
func CheckUserStatus() {
	userService := serviceProvider().User()
	userService.CheckUserStatus()
}
