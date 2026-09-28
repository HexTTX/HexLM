/******************************************************************************
 *  File: api/card.go
 *  Description: HTTP API handlers for card, providing CardListResponse and related types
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

// CheckCardStatus 检查并更新所有卡密状态
// 这个函数应该被定时任务调用
func CheckCardStatus() {
	cardService := serviceProvider().Card()
	cardService.CheckCardStatus()
}
