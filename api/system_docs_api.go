/******************************************************************************
 *  File: api/system_docs_api.go
 *  Description: HTTP API handlers for system / API, providing endpointWorkflowLink and related types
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
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

func normalizeDocParams(params []gin.H) []gin.H {
	normalized := make([]gin.H, 0, len(params))
	for _, param := range params {
		item := make(gin.H, len(param)+3)
		for key, value := range param {
			item[key] = value
		}

		paramType, _ := item["type"].(string)
		if _, ok := item["location"]; !ok {
			switch paramType {
			case "header", "query", "path":
				item["location"] = paramType
			default:
				item["location"] = "body"
			}
		}
		if _, ok := item["schema"]; !ok {
			switch paramType {
			case "header", "query", "path":
				item["schema"] = "string"
			default:
				item["schema"] = paramType
			}
		}
		if _, ok := item["requirement"]; !ok {
			if required, _ := item["required"].(bool); required {
				item["requirement"] = "required"
			} else {
				item["requirement"] = "optional"
			}
		}

		normalized = append(normalized, item)
	}

	return normalized
}

func docsEndpoint(method, path, name, desc string, auth bool, params []gin.H, response string) gin.H {
	schema := docsSchemaFromResponseExample(response)
	ensureResponseSchemaDescriptions(schema, "")
	normalizedParams := normalizeDocParams(params)
	applyEndpointDocumentation(path, name, desc, normalizedParams, schema)
	payloadMode := "plain"
	if strings.HasPrefix(path, "/client/") {
		payloadMode = "encrypted"
	}
	endpoint := gin.H{
		"method":                method,
		"path":                  path,
		"name":                  name,
		"desc":                  desc,
		"auth":                  auth,
		"params":                normalizedParams,
		"response":              response,
		"response_schema":       schema,
		"request_payload_mode":  payloadMode,
		"response_payload_mode": payloadMode,
	}
	applyEndpointWorkflow(path, endpoint)
	applyEndpointErrorGuidance(path, endpoint)
	applyEndpointExamples(path, endpoint)
	applyEndpointLifecycle(path, endpoint)
	return endpoint
}

func docsMCPTokenEndpoint(method, path, name, desc string, auth bool, params []gin.H, response string) gin.H {
	endpoint := docsEndpoint(method, path, name, desc, auth, params, response)
	schema, _ := endpoint["response_schema"].([]gin.H)
	applyMCPTokenResponseDocumentation(schema)
	endpoint["response_schema"] = schema
	return endpoint
}

func applyMCPTokenResponseDocumentation(fields []gin.H) {
	descriptions := map[string]string{ // #nosec G101 -- API documentation describes token fields but contains no credential values.
		"token":            "创建成功时一次性返回的 MCP Token 明文",
		"metadata":         "MCP Token 安全元数据",
		"id":               "MCP Token 标识",
		"owner_user_id":    "Token 所属账户标识",
		"name":             "Token 名称",
		"prefix":           "可安全展示的 Token 前缀",
		"permission_level": "Token 权限级别",
		"expires_at":       "Token 到期时间",
		"revoked_at":       "Token 撤销时间",
		"last_used_at":     "Token 最近使用时间",
		"created_at":       "Token 创建时间",
		"total":            "Token 总数",
		"items":            "MCP Token 列表",
	}
	helps := map[string]string{ // #nosec G101 -- API documentation describes token handling but contains no credential values.
		"token":            "只在创建成功响应中出现一次；客户端必须立即安全保存，后续接口不会再次返回。",
		"metadata":         "用于后续展示和管理，不包含 Token 明文或哈希。",
		"id":               "用于撤销指定的 MCP Token。",
		"owner_user_id":    "表示该 Token 归属的后台账户。",
		"name":             "用于在账户安全页区分不同的自动化集成。",
		"prefix":           "仅供人工识别 Token，不能用于认证。",
		"permission_level": "read_only 只允许读取，operations 允许本提案开放的低风险操作。",
		"expires_at":       "到达该时间后 Token 会立即失效。",
		"revoked_at":       "非空表示 Token 已永久撤销，无法恢复。",
		"last_used_at":     "Token 尚未使用时为 null。",
		"created_at":       "用于审计 Token 的创建时间。",
		"total":            "当前账户下返回的 MCP Token 数量。",
		"items":            "仅含可安全展示的 Token 元数据，包含已撤销记录。",
	}

	for _, field := range fields {
		name, _ := field["name"].(string)
		if description, ok := descriptions[name]; ok {
			field["desc"] = description
			field["help"] = helps[name]
		}
		if children, ok := field["fields"].([]gin.H); ok {
			applyMCPTokenResponseDocumentation(children)
		}
	}
}

type endpointWorkflowLink struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

type endpointWorkflow struct {
	Previous []endpointWorkflowLink `json:"previous,omitempty"`
	Next     []endpointWorkflowLink `json:"next,omitempty"`
}

type endpointErrorGuidance struct {
	Code      int    `json:"code"`
	Condition string `json:"condition"`
	Action    string `json:"action"`
}

type endpointExamples struct {
	Request     string `json:"request,omitempty"`
	Success     string `json:"success"`
	Failure     string `json:"failure"`
	FailureCode int    `json:"failure_code"`
}

type endpointLifecycle struct {
	Since              string `json:"since"`
	Deprecated         bool   `json:"deprecated,omitempty"`
	DeprecationMessage string `json:"deprecation_message,omitempty"`
	ReplacementPath    string `json:"replacement_path,omitempty"`
}

type apiDocFieldConstraint struct {
	Enum      []string `json:"enum,omitempty"`
	Format    string   `json:"format,omitempty"`
	Minimum   *float64 `json:"minimum,omitempty"`
	Maximum   *float64 `json:"maximum,omitempty"`
	Unit      string   `json:"unit,omitempty"`
	Sensitive bool     `json:"sensitive,omitempty"`
}

func docRange(minimum, maximum float64) apiDocFieldConstraint {
	return apiDocFieldConstraint{Minimum: &minimum, Maximum: &maximum}
}

const apiDocsCloudConfigItemsKeyPath = "items.key"
const apiDocsDataAddedPointsPath = "data.added_points"
const apiDocsDataAddedTimePath = "data.added_time"
const apiDocsDataBalancePointsPath = "data.balance_points"
const apiDocsDataBalanceTimePath = "data.balance_time"
const apiDocsDataCanRechargePath = "data.can_recharge"
const apiDocsDataCodePath = "data.code"
const apiDocsDataIsPermanentPath = "data.is_permanent"
const apiDocsDataIsUnlimitedPointsPath = "data.is_unlimited_points"
const apiDocsDataKeyPath = "data.key"
const apiDocsDataSizePath = "data.size"
const apiDocsDataTypePath = "data.type"
const apiDocsDataUpdatedAtPath = "data.updated_at"
const apiDocsDataUsageTypePath = "data.usage_type"
const apiDocsDataValuePath = "data.value"
const apiDocsItemsAfterPointsPath = "items.after_points"
const apiDocsItemsAfterTimePath = "items.after_time"
const apiDocsItemsBeforePointsPath = "items.before_points"
const apiDocsItemsBeforeTimePath = "items.before_time"
const apiDocsItemsTypePath = "items.type"
const apiDocsItemsStatusPath = "items.status"
const apiDocsItemsConfigPath = "items.config"
const apiDocsItemsIsPermanentPath = "items.is_permanent"
const apiDocsItemsPointsValuePath = "items.points_value"
const apiDocsItemsTimeValuePath = "items.time_value"
const apiDocsReconciliationReasonPath = "items.reason"
const apiDocsItemsTotalCountPath = "items.total_count"
const apiDocsOrderNotificationDeliveryPath = "notifications.delivery"
const apiDocsOrderNotificationRefundPath = "notifications.refund"
const apiDocsRefundStatusPath = "refund.status"
const apiDocsItemsOrderNoPath = "items.order_no"
const apiDocsSystemChangelogPath = "/api/v1/system/changelog"
const apiDocsDeleteSuccessResponse = `{"message":"删除成功"}`
const apiDocsStatusUpdateSuccessResponse = `{"message":"状态更新成功"}`
const apiDocsSuccessResponse = `{"success":true}`
const apiDocsPermanentEntitlementDescription = "是否拥有永久时长权益"
const apiDocsPermanentEntitlementHelp = "为 true 时用户不因时长耗尽而失效。"
const apiDocsPermanentTimeEntitlementDescription = "是否为永久时长权益"
const apiDocsMaskedCardCodeDescription = "脱敏后的卡密"
const apiDocsCardTypeDescription = "卡密类型"
const apiDocsCardUsageTypeDescription = "卡密用途"
const apiDocsRechargeAvailableDescription = "是否可用于充值"
const apiDocsItemsAdminRemarkPath = "items.admin_remark"
const apiDocsItemsCompletedAtPath = "items.completed_at"
const apiDocsItemsSourcePath = "items.source"
const apiDocsItemsTotalAmountPath = "items.total_amount"
const apiDocsItemsUnitPricePath = "items.unit_price"
const apiDocsMarketOrderDetailPath = "/api/v1/market/orders/:id"
const apiDocsMarketProductDetailPath = "/api/v1/market/products/:id"
const apiDocsAvailableTimeBalanceDescription = "可用时长余额"
const apiDocsAvailableTimeBalanceHelp = "时长计费应用使用该值判断可用时长。"
const apiDocsAvailablePointsBalanceDescription = "可用点数余额"
const apiDocsAvailablePointsBalanceHelp = "点数计费应用使用该值判断可用点数。"
const apiDocsCurrentCardStatusDescription = "卡密当前状态"
const apiDocsUnlimitedPointsEntitlementDescription = "是否拥有无限点数权益"
const apiDocsUnlimitedPointsEntitlementHelp = "为 true 时用户不因点数耗尽而失效，且点数余额不会被扣减。"

var endpointWorkflowByPath = map[string]endpointWorkflow{
	"/public/client/config": {
		Next: []endpointWorkflowLink{
			{Path: "/client/service/status", Name: "获取服务状态", Label: "检查服务可用性"},
			{Path: "/client/auth/capabilities", Name: "获取登录能力", Label: "读取登录能力"},
		},
	},
	"/client/service/status": {
		Previous: []endpointWorkflowLink{{Path: "/public/client/config", Name: "获取客户端配置", Label: "读取启动配置"}},
		Next:     []endpointWorkflowLink{{Path: "/client/auth/capabilities", Name: "获取登录能力", Label: "读取登录能力"}, {Path: "/client/version", Name: "检查版本更新", Label: "检查更新"}},
	},
	"/client/auth/capabilities": {
		Previous: []endpointWorkflowLink{{Path: "/public/client/config", Name: "获取客户端配置", Label: "读取启动配置"}, {Path: "/client/service/status", Name: "获取服务状态", Label: "确认服务可用"}},
		Next:     []endpointWorkflowLink{{Path: "/client/register", Name: "用户注册", Label: "注册账户"}, {Path: "/client/trial-login", Name: "试用登录", Label: "创建试用会话"}, {Path: "/client/login", Name: "统一登录", Label: "建立登录会话"}},
	},
	"/client/register": {
		Previous: []endpointWorkflowLink{{Path: "/client/auth/capabilities", Name: "获取登录能力", Label: "确认开放注册"}},
		Next:     []endpointWorkflowLink{{Path: "/client/login", Name: "统一登录", Label: "使用新账户登录"}},
	},
	"/client/trial-login": {
		Previous: []endpointWorkflowLink{{Path: "/client/auth/capabilities", Name: "获取登录能力", Label: "确认开放试用"}},
		Next:     []endpointWorkflowLink{{Path: "/client/heartbeat", Name: "心跳保活", Label: "维持试用会话"}, {Path: "/client/license/status", Name: "获取授权状态", Label: "读取试用权益"}},
	},
	"/client/login": {
		Previous: []endpointWorkflowLink{{Path: "/client/auth/capabilities", Name: "获取登录能力", Label: "确认登录方式"}, {Path: "/client/account/check", Name: "账号状态预检", Label: "预检账户状态"}},
		Next:     []endpointWorkflowLink{{Path: "/client/heartbeat", Name: "心跳保活", Label: "维持登录会话"}, {Path: "/client/verify", Name: "验证会话", Label: "验证当前会话"}, {Path: "/client/license/status", Name: "获取授权状态", Label: "读取授权权益"}},
	},
	"/client/account/check": {
		Next: []endpointWorkflowLink{{Path: "/client/login", Name: "统一登录", Label: "账户可用后登录"}, {Path: "/client/device/switch/check", Name: "设备换绑检查", Label: "设备不匹配时预检换绑"}},
	},
	"/client/device/switch/check": {
		Previous: []endpointWorkflowLink{{Path: "/client/account/check", Name: "账号状态预检", Label: "发现设备不匹配"}},
		Next:     []endpointWorkflowLink{{Path: "/client/device/switch", Name: "登录前设备换绑", Label: "执行设备换绑"}},
	},
	"/client/device/switch": {
		Previous: []endpointWorkflowLink{{Path: "/client/device/switch/check", Name: "设备换绑检查", Label: "确认可换绑"}},
		Next:     []endpointWorkflowLink{{Path: "/client/login", Name: "统一登录", Label: "换绑后重新登录"}},
	},
	"/client/recharge/preview": {
		Next: []endpointWorkflowLink{{Path: "/client/recharge", Name: "卡密充值", Label: "确认后执行充值"}},
	},
	"/client/recharge": {
		Previous: []endpointWorkflowLink{{Path: "/client/recharge/preview", Name: "充值前预估", Label: "确认充值内容"}},
	},
	"/client/reset/request": {
		Next: []endpointWorkflowLink{{Path: "/client/reset/send-code", Name: "发送重置验证码", Label: "发送验证码"}, {Path: "/client/reset/verify", Name: "验证找回身份", Label: "使用可用方式验证身份"}},
	},
	"/client/reset/send-code": {
		Previous: []endpointWorkflowLink{{Path: "/client/reset/request", Name: "发起重置请求", Label: "读取可用找回方式"}},
		Next:     []endpointWorkflowLink{{Path: "/client/reset/verify", Name: "验证找回身份", Label: "提交验证码验证"}},
	},
	"/client/reset/verify": {
		Previous: []endpointWorkflowLink{{Path: "/client/reset/request", Name: "发起重置请求", Label: "选择找回方式"}, {Path: "/client/reset/send-code", Name: "发送重置验证码", Label: "使用验证码验证"}},
		Next:     []endpointWorkflowLink{{Path: "/client/reset/password", Name: "使用令牌重置密码", Label: "使用重置令牌设置新密码"}},
	},
	"/api/shop/precheck": {
		Next: []endpointWorkflowLink{{Path: "/api/shop/products", Name: "获取商城商品", Label: "读取可购买商品"}, {Path: "/api/shop/channels", Name: "获取商城支付渠道", Label: "读取可用支付渠道"}, {Path: "/api/shop/promotions", Name: "获取商城促销活动", Label: "读取可用促销"}},
	},
	"/api/shop/products": {
		Previous: []endpointWorkflowLink{{Path: "/api/shop/precheck", Name: "商城访问预检", Label: "确认商城可用"}},
		Next:     []endpointWorkflowLink{{Path: "/api/shop/orders", Name: "创建商城订单", Label: "选择商品后创建订单"}},
	},
	"/api/shop/channels": {
		Previous: []endpointWorkflowLink{{Path: "/api/shop/precheck", Name: "商城访问预检", Label: "确认商城可用"}},
		Next:     []endpointWorkflowLink{{Path: "/api/shop/orders", Name: "创建商城订单", Label: "选择渠道后创建订单"}},
	},
	"/api/shop/promotions": {
		Previous: []endpointWorkflowLink{{Path: "/api/shop/precheck", Name: "商城访问预检", Label: "确认商城可用"}},
		Next:     []endpointWorkflowLink{{Path: "/api/shop/orders", Name: "创建商城订单", Label: "提交促销后创建订单"}},
	},
	"/api/shop/orders": {
		Previous: []endpointWorkflowLink{{Path: "/api/shop/products", Name: "获取商城商品", Label: "选择商品"}, {Path: "/api/shop/channels", Name: "获取商城支付渠道", Label: "选择支付渠道"}},
		Next:     []endpointWorkflowLink{{Path: "/api/shop/orders/:order_no", Name: "查询商城订单", Label: "查询支付状态"}},
	},
	"/api/shop/orders/:order_no": {
		Previous: []endpointWorkflowLink{{Path: "/api/shop/orders", Name: "创建商城订单", Label: "取得订单号"}},
	},
}

func applyEndpointWorkflow(path string, endpoint gin.H) {
	workflow, ok := endpointWorkflowByPath[path]
	if !ok {
		return
	}
	endpoint["workflow"] = workflow
}

var endpointErrorGuidanceByPath = map[string][]endpointErrorGuidance{
	"/public/client/config": {
		{Code: 106, Condition: "请求签名、路径、时间戳或随机值与服务端校验不一致", Action: "重新按原始请求体和路径生成签名；不要复用 nonce。"},
		{Code: 107, Condition: "应用 ID 不存在或应用已停用", Action: "核对 X-App-ID，并联系应用管理员确认应用状态。"},
		{Code: 108, Condition: "应用认证信息不匹配", Action: "检查应用配置与当前环境是否一致，再重新获取配置。"},
		{Code: 110, Condition: "指定版本不存在", Action: "更新 X-Version-ID 为应用已发布的版本标识。"},
		{Code: 111, Condition: "指定版本已停用", Action: "升级或切换到应用当前启用的版本。"},
		{Code: 112, Condition: "同一 nonce 已被使用", Action: "为每次请求生成新的随机 nonce 后重试。"},
		{Code: 113, Condition: "请求时间戳超出允许窗口", Action: "校正本地时间后生成新的时间戳和签名。"},
	},
	"/client/register": {
		{Code: 109, Condition: "注册请求触发频率限制", Action: "等待限流窗口结束后再提交，避免循环重试。"},
		{Code: 209, Condition: "应用未开放用户注册", Action: "隐藏注册入口，并提示用户使用已有账户登录。"},
		{Code: 401, Condition: "用户名已被占用", Action: "提示用户更换用户名后重新提交。"},
		{Code: 402, Condition: "邮箱已绑定其他账户", Action: "提示用户使用其他邮箱或进入密码找回流程。"},
		{Code: 403, Condition: "手机号已绑定其他账户", Action: "提示用户使用其他手机号或进入密码找回流程。"},
		{Code: 300, Condition: "当前设备已被封禁", Action: "停止注册请求，并联系管理员处理设备状态。"},
	},
	"/client/login": {
		{Code: 201, Condition: "账号或密码不正确", Action: "提示用户核对凭据；连续失败时按响应中的 retry_after 限制重试。"},
		{Code: 203, Condition: "账号处于锁定状态", Action: "展示锁定提示，等待解锁或按应用流程找回账户。"},
		{Code: 204, Condition: "账号已被禁用", Action: "停止登录重试，并提示用户联系管理员。"},
		{Code: 210, Condition: "当前登录方式未启用", Action: "根据登录能力接口结果切换到可用登录方式。"},
		{Code: 300, Condition: "当前设备已被封禁", Action: "停止登录请求，并联系管理员处理设备状态。"},
		{Code: 304, Condition: "登录设备与账户绑定设备不匹配", Action: "先执行设备换绑检查，再按结果决定是否发起换绑。"},
		{Code: 600, Condition: "图形或业务验证码错误、缺失或已过期", Action: "重新获取验证码并携带 captcha_id 后再次提交。"},
	},
	"/client/recharge/preview": {
		{Code: 200, Condition: "会话无效或未登录", Action: "先完成登录并刷新会话令牌，再重新预估。"},
		{Code: 500, Condition: "卡密不存在", Action: "核对卡密输入，避免继续请求实际充值接口。"},
		{Code: 501, Condition: "卡密已被使用", Action: "停止充值并提示用户更换卡密；不要重复提交当前卡密。"},
		{Code: 502, Condition: "卡密已过期", Action: "提示用户更换有效卡密。"},
		{Code: 505, Condition: "卡密不支持充值", Action: "根据卡密用途改走对应业务流程。"},
	},
	"/client/recharge": {
		{Code: 200, Condition: "会话无效或未登录", Action: "先完成登录并刷新会话令牌，再重新充值。"},
		{Code: 500, Condition: "卡密不存在", Action: "核对卡密输入，避免重复提交。"},
		{Code: 501, Condition: "卡密已被使用", Action: "停止充值并提示用户更换卡密；不要重复提交当前卡密。"},
		{Code: 502, Condition: "卡密已过期", Action: "提示用户更换有效卡密。"},
		{Code: 505, Condition: "卡密不支持充值", Action: "根据卡密用途改走对应业务流程。"},
	},
	"/client/reset/verify": {
		{Code: 400, Condition: "待验证账户不存在", Action: "提示用户核对用户名，或重新发起找回流程。"},
		{Code: 600, Condition: "验证码错误或已失效", Action: "重新获取验证码后再次验证。"},
		{Code: 601, Condition: "验证码已过期", Action: "重新发送验证码，不能复用旧验证码。"},
		{Code: 606, Condition: "密保答案不正确", Action: "提示用户重新填写；连续失败时不要自动重试。"},
		{Code: 607, Condition: "当前找回场景未启用验证码", Action: "根据找回方式配置切换到可用验证方式。"},
		{Code: 811, Condition: "当前身份验证未通过", Action: "保留用户输入并提示修正对应验证凭据。"},
	},
	"/client/reset/password": {
		{Code: 603, Condition: "重置令牌无效", Action: "返回身份验证步骤，重新取得有效的 reset_token。"},
		{Code: 604, Condition: "重置令牌已过期", Action: "重新完成身份验证获取新令牌后再设置密码。"},
	},
	"/client/deduct": {
		{Code: 200, Condition: "会话无效或未登录", Action: "先刷新登录会话，再重新发起扣点。"},
		{Code: 800, Condition: "可用点数不足", Action: "阻止本次业务执行，并提示用户充值或减少扣减数量。"},
		{Code: 808, Condition: "服务端未能完成扣费", Action: "不要假设扣费成功；先查询授权或余额状态后再决定是否重试。"},
	},
	"/api/shop/orders": {
		{Code: 704, Condition: "支付渠道创建支付失败", Action: "保留用户商品选择，提示更换支付渠道或稍后重试。"},
		{Code: 750, Condition: "订单金额低于支付渠道限制", Action: "提示最低支付金额并调整商品或数量。"},
		{Code: 751, Condition: "订单金额超过支付渠道限制", Action: "提示最高支付金额并拆分或调整订单。"},
		{Code: 752, Condition: "已达到每日支付限额", Action: "停止创建订单，并提示用户次日或改用其他渠道。"},
		{Code: 753, Condition: "已达到当前支付渠道限额", Action: "提示用户改用其他可用支付渠道。"},
	},
}

func applyEndpointErrorGuidance(path string, endpoint gin.H) {
	guidance, ok := endpointErrorGuidanceByPath[path]
	if !ok {
		return
	}
	endpoint["error_guidance"] = guidance
}

var endpointExamplesByPath = map[string]endpointExamples{
	"/client/register": {
		Request:     `{"username":"demo_user","password":"DemoPass123","email":"demo@example.com","device_id":"DEVICE-001","client_version":"1.0.0"}`,
		Success:     `{"code":100,"message":"注册成功","data":{"user_id":"user_demo","username":"demo_user","token":"SESSION_TOKEN","is_permanent":false,"is_unlimited_points":false}}`,
		Failure:     `{"code":401,"message":"账号已存在"}`,
		FailureCode: 401,
	},
	"/client/login": {
		Request:     `{"authCode":"demo_user","password":"DemoPass123","device_id":"DEVICE-001","client_version":"1.0.0"}`,
		Success:     `{"code":100,"message":"登录成功","data":{"token":"SESSION_TOKEN","is_permanent":false,"is_unlimited_points":false}}`,
		Failure:     `{"code":201,"message":"用户名或密码错误","data":{"captcha_required":true}}`,
		FailureCode: 201,
	},
	"/client/recharge/preview": {
		Request:     `{"cardCode":"DEMO-CARD-001","device_id":"DEVICE-001","client_version":"1.0.0"}`,
		Success:     `{"code":100,"data":{"can_recharge":true,"added_time":3600,"added_points":0,"is_permanent":false,"is_unlimited_points":false,"confirm_api":"/client/recharge"}}`,
		Failure:     `{"code":501,"message":"卡密已使用"}`,
		FailureCode: 501,
	},
	"/client/recharge": {
		Request:     `{"cardCode":"DEMO-CARD-001","device_id":"DEVICE-001","client_version":"1.0.0"}`,
		Success:     `{"code":100,"message":"充值成功","data":{"added_time":3600,"added_points":0,"balance_time":7200,"balance_points":100,"is_permanent":false,"is_unlimited_points":false}}`,
		Failure:     `{"code":501,"message":"卡密已使用"}`,
		FailureCode: 501,
	},
	"/client/reset/verify": {
		Request:     `{"username":"demo_user","method":"email","code":"123456"}`,
		Success:     `{"code":100,"data":{"reset_token":"RESET_TOKEN","expires_in":900}}`,
		Failure:     `{"code":600,"message":"验证码错误"}`,
		FailureCode: 600,
	},
	"/client/reset/password": {
		Request:     `{"reset_token":"RESET_TOKEN","new_password":"DemoPass456"}`,
		Success:     `{"code":100,"message":"密码重置成功"}`,
		Failure:     `{"code":603,"message":"重置令牌无效"}`,
		FailureCode: 603,
	},
	"/client/deduct": {
		Request:     `{"points":1,"reason":"feature_run"}`,
		Success:     `{"code":100,"data":{"deducted":1,"balance_time":7200,"balance_points":99}}`,
		Failure:     `{"code":800,"message":"余额不足"}`,
		FailureCode: 800,
	},
	"/api/shop/orders": {
		Request:     `{"shop_key":"demo-shop","product_id":"product_demo","payment_channel_id":"channel_demo","buyer_email":"buyer@example.com","query_password":"DemoPass456"}`,
		Success:     `{"code":100,"data":{"order_no":"ORD202604211000000001","order_token":"short-lived-token","total_amount":25.5,"pay_url":"https://pay.example.com/order"}}`,
		Failure:     `{"code":750,"message":"支付金额低于限制"}`,
		FailureCode: 750,
	},
}

func applyEndpointExamples(path string, endpoint gin.H) {
	examples, ok := endpointExamplesByPath[path]
	if !ok {
		return
	}
	endpoint["examples"] = examples
}

var endpointLifecycleByPath = map[string]endpointLifecycle{
	"/api/v1/system/status": {
		Since:              "3.4.5",
		Deprecated:         true,
		DeprecationMessage: "该聚合状态接口仅为兼容旧版管理端保留；新页面应按刷新频率拆分读取服务状态和系统指标。",
		ReplacementPath:    "/api/v1/system/services",
	},
	"/api/v1/system/metrics": {
		Since: "3.5.0",
	},
	"/api/v1/system/services": {
		Since: "3.5.0",
	},
	"/api/v1/system/accounts": {
		Since: "3.5.0",
	},
	"/client/access/decision": {
		Since: "3.5.0",
	},
}

func applyEndpointLifecycle(path string, endpoint gin.H) {
	lifecycle, ok := endpointLifecycleByPath[path]
	if !ok {
		return
	}
	endpoint["lifecycle"] = lifecycle
}

func docsEndpointWithResponseSchema(method, path, name, desc string, auth bool, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpoint(method, path, name, desc, auth, params, response)
	addResponseSchemaDescriptions(schema, map[string]string{
		"code":    "业务结果码",
		"message": "结果说明",
		"data":    "接口业务数据",
	}, map[string]string{
		"code":    "100 表示成功，其他值需按状态码处理。",
		"message": "用于展示或诊断当前处理结果。",
		"data":    "字段内容由当前接口的业务场景定义。",
	}, "")
	ensureResponseSchemaDescriptions(schema, "")
	endpointParams, _ := endpoint["params"].([]gin.H)
	applyEndpointDocumentation(path, name, desc, endpointParams, schema)
	endpoint["response_schema"] = schema
	return endpoint
}

func docsSchemaField(name, fieldType string, required bool, fields ...gin.H) gin.H {
	field := gin.H{
		"name":     name,
		"type":     fieldType,
		"required": required,
	}
	if len(fields) > 0 {
		field["fields"] = fields
	}
	return field
}

func docsSchemaFromResponseExample(response string) []gin.H {
	var value map[string]interface{}
	if err := json.Unmarshal([]byte(response), &value); err != nil {
		return nil
	}
	return docsSchemaFieldsFromValue(value)
}

func docsSchemaFieldsFromValue(value map[string]interface{}) []gin.H {
	fields := make([]gin.H, 0, len(value))
	names := make([]string, 0, len(value))
	for name := range value {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		item := value[name]
		fieldType := "string"
		var children []gin.H
		switch typed := item.(type) {
		case map[string]interface{}:
			fieldType, children = "object", docsSchemaFieldsFromValue(typed)
		case []interface{}:
			fieldType = "array"
			if len(typed) > 0 {
				if object, ok := typed[0].(map[string]interface{}); ok {
					children = docsSchemaFieldsFromValue(object)
				}
			}
		case bool:
			fieldType = "boolean"
		case float64:
			fieldType = "number"
		}
		field := docsSchemaField(name, fieldType, true, children...)
		fields = append(fields, field)
	}
	return fields
}

func ensureResponseSchemaDescriptions(fields []gin.H, prefix string) {
	for _, field := range fields {
		name, _ := field["name"].(string)
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if _, ok := field["desc"]; !ok {
			field["desc"] = responseFieldDescription(name)
		}
		if _, ok := field["help"]; !ok {
			field["help"] = fmt.Sprintf("%s（字段路径：%s）", field["desc"], path)
		}
		if children, ok := field["fields"].([]gin.H); ok {
			ensureResponseSchemaDescriptions(children, path)
		}
	}
}

func responseFieldDescription(name string) string {
	if isNumericResponseFieldName(name) {
		return "状态码映射值"
	}
	if strings.HasPrefix(name, "/") {
		return "接口路径"
	}
	if description, ok := commonResponseFieldDescriptions[name]; ok {
		return description
	}
	if description, ok := extendedResponseFieldDescriptions[name]; ok {
		return description
	}
	parts := strings.Split(name, "_")
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		label, ok := responseFieldTokenLabels[part]
		if !ok {
			return name
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, "")
}

const (
	apiDocsShopKeyDescription              = "商城公开标识；与 app_id 二选一"
	apiDocsShopAppIDDescription            = "应用 ID；与 shop_key 二选一"
	apiDocsShopBuyerEmailDescription       = "订单找回邮箱"
	apiDocsShopPromotionIDDescription      = "促销活动 ID"
	apiDocsShopPromotionCodeDescription    = "游客输入的优惠代码；服务端会重新校验"
	apiDocsShopQueryPasswordDescription    = "订单查询密码" // #nosec G101 -- API field label, not a credential value.
	apiDocsShopKeyParameterDescription     = "填写商城公开标识；与 app_id 二选一。"
	apiDocsShopAppIDParameterDescription   = "填写商城所属应用 ID；与 shop_key 二选一。"
	apiDocsShopQuotedAmountDescription     = "商品接口返回的服务端整数报价"
	apiDocsShopQuantityDescription         = "购买数量，默认 1"
	apiDocsOperationSuccessDescription     = "操作是否成功"
	apiDocsLastHeartbeatDescription        = "最近心跳时间"
	apiDocsDeviceBindingEnabledDescription = "是否启用设备绑定"
	apiDocsLastLoginDescription            = "最近登录时间"
	apiDocsMaxQuantityPerOrderDescription  = "单笔最大购买数量"
	apiDocsDataDevicePath                  = "data.device"
	apiDocsDataDeviceBindingEnabledPath    = "data.device.bind_enabled"
)

func isNumericResponseFieldName(name string) bool {
	if name == "" {
		return false
	}
	for _, char := range name {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// #nosec G101 -- static API documentation field labels only; no credential values are stored here.
var extendedResponseFieldDescriptions = map[string]string{
	"database":              "数据库运行时快照",
	"database_type":         "数据库类型",
	"available":             "数据库连接是否可用",
	"max_open_connections":  "连接池最大连接数",
	"open_connections":      "连接池当前打开连接数",
	"in_use_connections":    "连接池正在使用的连接数",
	"idle_connections":      "连接池空闲连接数",
	"wait_count":            "连接池等待次数",
	"wait_duration_ms":      "连接池累计等待时长",
	"max_idle_closed":       "因最大空闲数关闭的连接数",
	"max_idle_time_closed":  "因空闲超时关闭的连接数",
	"max_lifetime_closed":   "因生命周期到期关闭的连接数",
	"sqlite_lock_conflicts": "SQLite 锁或忙冲突累计数",
	"slow_query_statistics": "慢查询统计快照",
	"total_queries":         "监控窗口内查询总数",
	"slow_queries":          "监控窗口内慢查询数",
	"slow_rate":             "慢查询占比",
	"access_token_expire":   "访问令牌过期时间", "action": "操作动作", "active_sessions": "活跃会话数", "added_points": "新增点数", "added_time": "新增时长", "admin_count": "管理员数量", "admin_remark": "管理员备注", "affected_users": "受影响用户数", "after_money": "变更后金额", "agent_id": "代理商标识", "allow_multi_device": "是否允许多设备", "allow_multi_instance": "是否允许多开", "announcement_id": "公告标识", "apply_to_products": "适用商品", "apply_to_users": "适用用户", "authorized_apps": "已授权应用", "before_money": "变更前金额", "bind_enabled": apiDocsDeviceBindingEnabledDescription, "build_number": "构建编号", "buyer_id": "购买用户标识", "cachedCPU": "缓存 CPU 使用率", "can_recharge": "是否可充值", "can_switch": "是否可换绑", "cancelled_at": "取消时间", "captcha": "验证码配置", "card_id": "卡密标识", "cards": "卡密列表", "challenges": "验证挑战列表", "channel_id": "渠道标识", "checked_apps": "已检查应用数", "checked_at": "检查时间", "checked_fields": "已检查字段数", "client_version": "客户端版本", "code_cooldown": "验证码冷却时间", "column_no": "列号", "completed_at": "完成时间", "complexity": "复杂度", "confirm_api": "确认接口路径", "cost": "成本", "cost_points": "点数成本", "cost_time": "时长成本", "daily_limited": "是否达到每日限制", "daily_reset_limit": "每日重置限制", "days_until_expiry": "距到期天数", "deducted": "已扣减点数", "default_quota": "默认额度", "delivered_at": "发货时间", "delivery_id": "投递标识", "desc": "描述", "display_name": "显示名称", "downloaded_at": "下载时间", "draft": "草稿数量", "dry_run": "是否模拟执行", "effective_at": "生效时间", "email.password": "邮箱密码配置", "email.smtp_host": "SMTP 服务地址", "email_state": "邮箱状态", "encrypted": "是否加密", "end_at": "结束时间", "ended": "已结束数量", "event_type": "事件类型", "event_types": "事件类型列表", "exists": "是否存在", "expire_at": "过期时间", "expires_in": "剩余有效期（秒）", "extra_data": "附加数据", "fail_count": "失败次数", "fail_reason": "失败原因", "failures": "失败项列表", "fetch_time": "获取时间", "files_added": "新增文件数", "files_removed": "移除文件数", "force_password_change": "是否强制修改密码", "free_quota": "免费额度", "free_quota_enabled": "是否启用免费额度", "get": "获取数量", "go_version": "Go 版本", "goroutine": "协程数量", "has_valid_cert": "是否有有效证书", "hint": "提示信息", "idle_minutes": "空闲分钟数", "inactive": "未启用数量", "incidents": "事件列表", "invoke_count": "调用次数", "ip_lock_seconds": "IP 锁定时长（秒）", "ip_max_fails": "IP 最大失败次数", "ip_window_seconds": "IP 统计窗口（秒）", "isWindows": "是否为 Windows", "jwt": "JWT 配置", "last_active_at": "最近活跃时间", "last_changed_at": "最近变更时间", "last_heartbeat_at": apiDocsLastHeartbeatDescription, "last_invoked_at": "最近调用时间", "last_login_at": apiDocsLastLoginDescription, "latency_ms": "延迟（毫秒）", "license": "授权信息", "license_user_id": "授权用户标识", "max_quantity_per_order": apiDocsMaxQuantityPerOrderDescription, "limits": "限制配置", "line_no": "行号", "lock_enabled": "是否启用锁定", "locked_at": "锁定时间", "locked_reason": "锁定原因", "log_id": "日志标识", "login_modes": "登录方式列表", "max_devices": "最大设备数", "max_instances": "最大实例数", "min_purchase": "最低购买金额", "module": "模块", "money_change": "金额变动", "need_unbind_card": "是否需要解绑卡", "new_balance": "新余额", "new_device_id": "新设备标识", "new_device_type": "新设备类型", "next_retry_at": "下次重试时间", "numCPU": "CPU 核心数", "ok": apiDocsOperationSuccessDescription, "old_balance": "原余额", "old_device_id": "原设备标识", "old_device_type": "原设备类型", "openapi": "OpenAPI 文档", "operator_id": "操作人标识", "paid_at": "支付时间", "password_changed_at": "密码修改时间", "password_reset_enabled": "是否启用密码重置", "password_state": "密码状态", "path": "路径", "paths": "路径列表", "pay_url": "支付地址", "peak_today": "今日峰值", "percent": "百分比", "pid": "进程标识", "points_change": "点数变动", "process_memory_mb": "进程内存（MB）", "processed_at": "处理时间", "processed_by": "处理人", "qr_code": "二维码内容", "quantity": "数量", "rate_limits": "频率限制配置", "read_at": "阅读时间", "record_id": "记录标识", "reencrypted_apps": "已重加密应用数", "reencrypted_fields": "已重加密字段数", "refresh_token_expire": "刷新令牌过期时间", "refunded": "已退款数量", "refunded_at": "退款时间", "register_enabled": "是否开放注册", "related_id": "关联记录标识", "reset_code_cooldown": "重置验证码冷却时间", "reset_code_daily_limit": "每日重置验证码限制", "reset_daily_limit": "每日重置次数限制", "reset_token": "密码重置令牌", "response_body": "响应正文", "response_body_excerpt": "响应正文摘要", "revoked": "已撤销数量", "scheduled_at": "计划执行时间", "seed": "随机种子", "sent_at": "发送时间", "serial_no": "序列号", "session_id": "会话标识", "skipped_apps": "跳过应用数", "sms_enabled": "是否启用短信", "sold": "已售数量", "soldout": "售罄数量", "sort_order": "排序值", "start_at": "开始时间", "supply_order_id": "供货订单标识", "synced_at": "同步时间", "target_id": "目标标识", "team_members": "团队成员", "tech_stack": "技术栈", "tested_at": "测试时间", "time_change": "时长变动", "timestamp": "时间戳", "total_points_in": "累计获得点数", "total_points_out": "累计消耗点数", "total_saving": "累计优惠金额", "total_time_in": "累计增加时长", "total_time_out": "累计消耗时长", "two_factor_enabled": "是否启用双因素认证", "unbind_log_id": "解绑记录标识", "uptime": "运行时长", "uptime_seconds": "运行时长（秒）", "use_time": "使用时间", "use_user": "使用用户", "used_percent": "已用百分比", "userip_lock_seconds": "用户 IP 锁定时长（秒）", "userip_max_fails": "用户 IP 最大失败次数", "userip_window_seconds": "用户 IP 统计窗口（秒）",
}

// #nosec G101 -- static API documentation field labels only; no credential values are stored here.
var commonResponseFieldDescriptions = map[string]string{
	"id": "记录唯一标识", "app_id": "所属应用标识", "user_id": "关联用户标识", "username": "用户名", "name": "名称", "title": "标题", "description": "说明内容", "content": "内容", "message": "处理结果说明", "code": "业务结果码", "status": "当前状态", "type": "类型", "created_at": "创建时间", "updated_at": "更新时间", "deleted_at": "删除时间", "published_at": "发布时间", "expires_at": "到期时间", "total": "记录总数", "items": "记录列表", "page": "当前页码", "page_size": "每页数量", "count": "数量", "enabled": "是否启用", "active": "是否启用", "available": "是否可用", "success": apiDocsOperationSuccessDescription, "reason": "原因代码", "error": "错误信息", "url": "访问地址", "download_url": "下载地址", "version": "版本号", "version_code": "版本代码", "file_size": "文件大小（字节）", "file_hash": "文件完整性校验值", "price": "价格", "amount": "金额", "total_amount": "总金额", "amount_minor": "最小货币单位金额", "total_amount_minor": "总金额的整数最小货币单位", "display_amount_minor": "报价的整数最小货币单位金额", "quote_expires_at": "报价有效截止时间", "quote_token": "短期优惠报价凭据", "discount_rate": "优惠折扣比例", "has_discount": "是否应用优惠", "currency": "货币代码", "payment_init_status": "支付初始化状态", "balance": "余额", "balance_time": apiDocsAvailableTimeBalanceDescription, "balance_points": apiDocsAvailablePointsBalanceDescription, "is_permanent": "是否拥有永久时长权益", "is_unlimited_points": apiDocsUnlimitedPointsEntitlementDescription, "phone": "手机号", "email": "邮箱地址", "ip": "IP 地址", "device_id": "设备标识", "device_info": "设备信息", "token": "会话令牌", "order_no": "订单号", "order_id": "订单标识", "product_id": "商品标识", "product_name": "商品名称", "promotion_id": "促销活动标识", "payment_method": "支付方式", "payment_no": "支付流水号", "image": "图片数据", "icon": "图标标识", "data": "接口业务数据", "challenge_id": "验证挑战标识", "checkout_pass": "下单放行凭证",
}

var responseFieldTokenLabels = map[string]string{
	"app": "应用", "api": "接口", "status": "状态", "user": "用户", "agent": "代理商", "order": "订单", "product": "商品", "card": "卡密", "payment": "支付", "channel": "渠道", "check": "检查", "config": "配置", "system": "系统", "server": "服务端", "session": "会话", "device": "设备", "version": "版本", "update": "更新", "time": "时间", "date": "日期", "start": "开始", "end": "结束", "created": "创建", "updated": "更新", "deleted": "删除", "last": "最近", "next": "下次", "total": "总", "count": "数量", "amount": "金额", "price": "价格", "rate": "比例", "size": "大小", "file": "文件", "error": "错误", "message": "消息", "code": "代码", "type": "类型", "name": "名称", "url": "地址", "key": "密钥", "value": "值", "public": "公开", "private": "私有", "enabled": "启用", "active": "活跃", "available": "可用", "success": "成功", "failed": "失败", "pending": "待处理", "pinned": "置顶", "paid": "已支付", "used": "已使用", "unused": "未使用", "online": "在线", "offline": "离线", "force": "强制", "has": "是否有", "is": "是否", "can": "是否可", "allow": "允许", "max": "最大", "min": "最小", "limit": "限制", "usage": "使用", "login": "登录", "logout": "退出", "read": "已读", "view": "查看", "download": "下载", "upload": "上传", "balance": "余额", "points": "点数", "commission": "佣金", "profit": "利润", "sales": "销售", "supply": "供货", "audit": "审计", "log": "日志", "role": "角色", "permission": "权限", "target": "目标", "source": "来源", "method": "方式", "mode": "模式", "level": "等级", "priority": "优先级", "remark": "备注", "detail": "详情", "content": "内容", "title": "标题", "description": "说明", "email": "邮箱", "phone": "手机号", "ip": "IP", "token": "令牌", "hash": "哈希", "retry": "重试", "duration": "耗时", "latency": "延迟", "memory": "内存", "disk": "磁盘", "cpu": "CPU", "maintenance": "维护中", "auth": "认证", "account": "账户", "banner": "横幅", "before": "变更前", "after": "变更后", "approved": "已批准", "cancelled": "已取消", "completed": "已完成", "confirmed": "已确认", "delivered": "已发货", "discount": "优惠", "expired": "已过期", "expires": "过期", "fee": "手续费", "gift": "赠送", "health": "健康", "heartbeat": "心跳", "interval": "间隔", "locked": "锁定", "market": "商城", "operator": "操作人", "published": "发布", "rejected": "已拒绝", "scheduled": "计划", "sent": "已发送", "stock": "库存", "trigger": "触发", "trial": "试用", "unbind": "解绑", "unit": "单价", "webhook": "Webhook", "width": "宽度", "height": "高度", "daily": "每日", "today": "今日", "avg": "平均", "fixed": "固定", "original": "原始", "related": "关联", "request": "请求", "response": "响应", "runtime": "运行时", "timeout": "超时", "process": "进程", "platform": "平台", "category": "分类", "capabilities": "能力", "provider": "提供商", "serial": "序列号", "arch": "架构", "build": "构建", "environment": "环境", "stack": "堆栈", "fatal": "致命", "warn": "警告", "info": "信息", "debug": "调试", "refresh": "刷新", "secret": "密钥", "preview": "预览", "result": "结果", "summary": "摘要", "progress": "进度", "initials": "首字母", "avatar": "头像", "contact": "联系人", "color": "颜色", "tag": "标签", "note": "备注", "label": "标签", "question": "问题", "questions": "问题列表", "challenge": "挑战", "attempts": "尝试次数", "incident": "事件", "metric": "指标", "metrics": "指标列表", "service": "服务", "services": "服务列表", "link": "链接", "links": "链接列表", "record": "记录", "records": "记录列表", "mapping": "映射", "mappings": "映射列表", "users": "用户", "apps": "应用", "fields": "字段", "orders": "订单", "bytes": "字节", "gb": "GB", "scenes": "场景", "methods": "方式", "features": "功能", "certs": "证书", "changes": "变更", "channels": "渠道列表", "products": "商品列表", "promotions": "促销活动列表", "events": "事件列表", "processed": "已处理", "processing": "处理中", "tested": "已测试", "mapped": "映射后", "buyer": "购买人",
}

func mergeDocParams(groups ...[]gin.H) []gin.H {
	merged := make([]gin.H, 0)
	for _, group := range groups {
		merged = append(merged, group...)
	}
	return merged
}

func clientBootstrapEndpoint(method, path, name, desc string, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, false, params, response, schema)
	endpoint["auth_profile"] = "client_bootstrap"
	endpoint["session_requirement"] = "none"
	endpoint["request_payload_mode"] = "plain"
	endpoint["response_payload_mode"] = "plain"

	headerHelp := map[string]string{
		"X-App-ID":     "填写后台创建的应用 ID；应用不存在或已禁用时，请求会失败。",
		"X-Timestamp":  "使用 Unix 秒级时间戳；服务端仅接受前后 5 分钟内的值。",
		"X-Nonce":      "每次请求生成新的随机值；配置接口使用数据库保存摘要，5 分钟内跨实例拒绝重放。",
		"X-Device-ID":  "客户端生成的设备唯一标识，不能为空。",
		"X-Version-ID": "必须是当前应用已启用的版本标识，否则请求会失败。",
	}
	endpointParams, _ := endpoint["params"].([]gin.H)
	for _, param := range endpointParams {
		name, _ := param["name"].(string)
		param["location"] = "header"
		param["schema"] = "string"
		param["help"] = headerHelp[name]
		if required, _ := param["required"].(bool); required {
			param["requirement"] = "required"
		} else {
			param["requirement"] = "optional"
		}
	}

	addResponseSchemaDescriptions(schema, map[string]string{
		"code":                              "业务结果码",
		"message":                           "结果说明",
		"data":                              "应用启动配置",
		"data.encryption_mode":              "后续客户端请求使用的加密模式",
		"data.consult_key":                  "static 或 dynamic 模式的公开协商公钥",
		"data.config_signature":             "v1 协商配置校验值",
		"data.update_required":              "是否建议客户端升级",
		"data.force_update":                 "是否必须升级后才能继续使用",
		"data.download_url":                 "更新包下载地址",
		"data.update_message":               "升级提示文案",
		"data.heartbeat_interval":           "建议心跳间隔（秒）",
		"data.login_mode":                   "当前应用允许的登录方式",
		"data.billing_mode":                 "当前应用的计费模式",
		"data.system_announcements":         "启动时需要展示的系统公告",
		"data.system_announcements.id":      "公告标识",
		"data.system_announcements.title":   "公告标题",
		"data.system_announcements.content": "公告正文",
		"data.system_announcements.type":    "公告展示类型",
	}, map[string]string{
		"code":                              "100 表示成功，其他值需按状态码处理。",
		"message":                           "用于展示或诊断当前处理结果。",
		"data":                              "展开后读取客户端启动所需的配置字段。",
		"data.encryption_mode":              "后续客户端请求应按此模式处理。",
		"data.consult_key":                  "仅 static 或 dynamic 模式需要使用。",
		"data.config_signature":             "v1 仅校验 encryption_mode、consult_key 和 billing_mode；SDK 仅在已预置 version key 时验证，不能将其视为全配置不可伪造签名。",
		"data.update_required":              "为 true 时应提示用户升级。",
		"data.force_update":                 "为 true 时客户端必须阻止继续使用旧版本。",
		"data.download_url":                 "有更新时提供更新包下载地址。",
		"data.update_message":               "有更新时向用户展示的提示内容。",
		"data.heartbeat_interval":           "客户端可按该秒数安排心跳请求。",
		"data.login_mode":                   "客户端仅展示该模式支持的登录入口。",
		"data.billing_mode":                 "用于展示与处理应用的计费单位。",
		"data.system_announcements":         "客户端启动时按公告类型展示这些内容。",
		"data.system_announcements.id":      "公告的唯一标识。",
		"data.system_announcements.title":   "公告展示标题。",
		"data.system_announcements.content": "公告展示正文。",
		"data.system_announcements.type":    "决定公告的客户端展示方式。",
	}, "")

	return endpoint
}

func addClientSessionResponseDescriptions(schema []gin.H) {
	// #nosec G101 -- response schema descriptions identify token fields but contain no token values.
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.token":                     "当前会话令牌",
		"data.user_id":                   "登录用户标识",
		"data.username":                  "登录用户名",
		"data.vip_level":                 "当前会员等级",
		apiDocsDataBalanceTimePath:       apiDocsAvailableTimeBalanceDescription,
		apiDocsDataBalancePointsPath:     apiDocsAvailablePointsBalanceDescription,
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementDescription,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementDescription,
		"data.heartbeat_interval":        "建议心跳间隔（秒）",
		"data.announcements":             "登录后待展示的公告列表",
	}, map[string]string{
		"data.token":                     "后续需要登录态的客户端请求应携带此令牌。",
		"data.user_id":                   "用于标识当前登录账户。",
		"data.username":                  "用于客户端展示当前账户名称。",
		"data.vip_level":                 "用于展示账户当前会员等级。",
		apiDocsDataBalanceTimePath:       apiDocsAvailableTimeBalanceHelp,
		apiDocsDataBalancePointsPath:     apiDocsAvailablePointsBalanceHelp,
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementHelp,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementHelp,
		"data.heartbeat_interval":        "客户端可按该秒数安排心跳请求。",
		"data.announcements":             "客户端登录完成后按公告规则展示。",
	}, "")
}

func clientLoginEndpoint(method, path, name, desc string, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, false, params, response, schema)
	addClientSessionResponseDescriptions(schema)

	return endpoint
}

func clientTrialLoginEndpoint(method, path, name, desc string, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, false, params, response, schema)
	addClientSessionResponseDescriptions(schema)
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.trial_user": "是否为本次自动创建的试用账户",
	}, map[string]string{
		"data.trial_user": "为 true 时表示当前会话属于试用账户。",
	}, "")

	return endpoint
}

func clientRegistrationEndpoint(method, path, name, desc string, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, false, params, response, schema)
	addClientSessionResponseDescriptions(schema)

	return endpoint
}

func clientVersionEndpoint(method, path, name, desc string, params []gin.H, response string, schema []gin.H) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, false, params, response, schema)
	descriptions := map[string]string{
		"data.has_update":   "是否有可用更新",
		"data.force_update": "是否必须更新后才能继续使用",
		"data.version":      "可更新到的目标版本号",
		"data.version_code": "目标版本代码",
		"data.title":        "更新标题",
		"data.description":  "更新内容说明",
		"data.download_url": "更新包下载地址",
		"data.file_size":    "更新包文件大小（字节）",
		"data.file_hash":    "更新包完整性校验值",
		"data.published_at": "版本发布时间",
	}
	helps := map[string]string{
		"data.has_update":   "为 true 时客户端应展示更新提示。",
		"data.force_update": "为 true 时客户端应阻止继续使用旧版本。",
		"data.version":      "用于展示目标版本并进行版本比较。",
		"data.version_code": "用于按整数版本代码进行兼容判断。",
		"data.title":        "用于更新弹窗标题。",
		"data.description":  "用于展示本次更新内容。",
		"data.download_url": "客户端可从该地址下载更新包。",
		"data.file_size":    "用于展示更新包体积。",
		"data.file_hash":    "下载后可用于校验文件完整性。",
		"data.published_at": "采用服务端返回的时间格式。",
	}
	addResponseSchemaDescriptions(schema, descriptions, helps, "")

	return endpoint
}

func clientEndpointWithResponseSchema(method, path, name, desc string, auth bool, params []gin.H, response string, schema []gin.H, enrich func([]gin.H)) gin.H {
	endpoint := docsEndpointWithResponseSchema(method, path, name, desc, auth, params, response, schema)
	enrich(schema)

	return endpoint
}

func addClientCaptchaConfigResponseDescriptions(schema []gin.H) {
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.enabled":    "图形验证码是否启用",
		"data.complexity": "图形验证码复杂度",
	}, map[string]string{
		"data.enabled":    "为 true 时，客户端应在要求验证码的场景展示图形验证码输入。",
		"data.complexity": "用于选择与服务端一致的验证码展示和校验难度。",
	}, "")
}

func addClientCaptchaResponseDescriptions(schema []gin.H) {
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.captcha_id": "本次图形验证码标识",
		"data.image":      "图形验证码图像",
		"data.expires_in": "验证码有效期（秒）",
	}, map[string]string{
		"data.captcha_id": "提交登录请求时，需与验证码答案一并携带。",
		"data.image":      "为可直接渲染的 base64 data URL。",
		"data.expires_in": "超过该时长后应重新获取验证码。",
	}, "")
}

func addClientAccountSummaryResponseDescriptions(schema []gin.H) {
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.user_id":                   "当前用户标识",
		"data.username":                  "当前用户名",
		"data.vip_level":                 "当前会员等级",
		apiDocsDataBalanceTimePath:       apiDocsAvailableTimeBalanceDescription,
		apiDocsDataBalancePointsPath:     apiDocsAvailablePointsBalanceDescription,
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementDescription,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementDescription,
		"data.status":                    "当前账户状态",
	}, map[string]string{
		"data.user_id":                   "用于标识当前会话所属账户。",
		"data.username":                  "用于客户端展示当前账户名称。",
		"data.vip_level":                 "用于展示账户当前会员等级。",
		apiDocsDataBalanceTimePath:       apiDocsAvailableTimeBalanceHelp,
		apiDocsDataBalancePointsPath:     apiDocsAvailablePointsBalanceHelp,
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementHelp,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementHelp,
		"data.status":                    "用于判断账户是否处于可登录、锁定或禁用等状态。",
	}, "")
}

func addClientSessionVerificationResponseDescriptions(schema []gin.H) {
	addClientAccountSummaryResponseDescriptions(schema)
	addResponseSchemaDescriptions(schema, map[string]string{
		"authorized": "当前会话是否通过授权校验",
	}, map[string]string{
		"authorized": "为 false 时客户端应停止需要授权的业务操作。",
	}, "")
}

func addClientUserProfileResponseDescriptions(schema []gin.H) {
	addClientAccountSummaryResponseDescriptions(schema)
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.email":         "用户邮箱",
		"data.device_id":     "当前绑定设备标识",
		"data.login_count":   "累计登录次数",
		"data.last_login_at": apiDocsLastLoginDescription,
		"data.created_at":    "账户创建时间",
	}, map[string]string{
		"data.email":         "未绑定邮箱时可能为空。",
		"data.device_id":     "用于标识当前账户绑定的客户端设备。",
		"data.login_count":   "用于展示账户历史登录统计。",
		"data.last_login_at": "采用服务端返回的时间格式。",
		"data.created_at":    "采用服务端返回的时间格式。",
	}, "")
}

func addClientHeartbeatResponseDescriptions(schema []gin.H) {
	addResponseSchemaDescriptions(schema, map[string]string{
		"data":                      "本次心跳确认成功时返回的会话存活数据",
		"data.server_time":          "服务端当前 Unix 时间戳",
		"data.session_status":       "当前会话在线状态",
		"data.next_heartbeat":       "建议下次心跳间隔（秒）",
		"data.verify_interval":      "建议授权复核间隔（秒）",
		"data.access_decision_mode": "授权决策模式",
	}, map[string]string{
		"data":                      "仅 HTTP 2xx 表示本次心跳已确认。HTTP 503 表示 SQLite 持久化背压、本次 liveness 未确认；客户端必须带退避重试，不能将其当作会话续期成功。",
		"data.server_time":          "客户端可用于校正与服务端的时间差。",
		"data.session_status":       "用于判断会话是否仍处于正常在线状态。",
		"data.next_heartbeat":       "客户端应按该间隔发送下一次心跳。",
		"data.verify_interval":      "客户端可按该间隔发起低频授权复核。",
		"data.access_decision_mode": "用于决定客户端采用何种授权检查策略。",
	}, "")
}

func addClientAccessDecisionResponseDescriptions(schema []gin.H) {
	addResponseSchemaDescriptions(schema, map[string]string{
		"data.allowed":                   "当前操作是否允许执行",
		"data.reason":                    "授权决策原因代码",
		"data.message":                   "授权决策说明",
		"data.action":                    "本次评估的授权动作",
		"data.billing_mode":              "当前应用计费模式",
		apiDocsDataBalanceTimePath:       "当前可用时长余额",
		apiDocsDataBalancePointsPath:     "当前可用点数余额",
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementDescription,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementDescription,
		"data.session_status":            "当前会话状态",
		"data.feature_code":              "本次评估的功能标识",
		"data.quantity":                  "本次评估的调用数量",
		"data.server_time":               "服务端当前 Unix 时间戳",
	}, map[string]string{
		"data.allowed":                   "为 false 时客户端应阻止本次运行或功能调用。",
		"data.reason":                    "用于按稳定代码处理拒绝或允许原因。",
		"data.message":                   "可直接用于向用户展示当前授权结论。",
		"data.action":                    "对应请求中的 run 或 feature 动作。",
		"data.billing_mode":              "决定客户端应关注时长还是点数余额。",
		apiDocsDataBalanceTimePath:       apiDocsAvailableTimeBalanceHelp,
		apiDocsDataBalancePointsPath:     apiDocsAvailablePointsBalanceHelp,
		apiDocsDataIsPermanentPath:       apiDocsPermanentEntitlementHelp,
		apiDocsDataIsUnlimitedPointsPath: apiDocsUnlimitedPointsEntitlementHelp,
		"data.session_status":            "用于判断当前会话是否仍可继续使用。",
		"data.feature_code":              "action 为 feature 时返回对应功能标识。",
		"data.quantity":                  "用于反映本次授权评估的调用数量。",
		"data.server_time":               "客户端可用于校正与服务端的时间差。",
	}, "")
}

func addClientLicenseStatusResponseDescriptions(schema []gin.H) {
	descriptions := map[string]string{
		"data.authorized": "当前账户是否已获授权", "data.expired": "当前授权是否过期", "data.user": "账户资料", "data.user.user_id": "用户标识", "data.user.username": "用户名", "data.user.email": "用户邮箱", "data.user.phone": "用户手机号", "data.user.vip_level": "会员等级", "data.user.status": "账户状态", "data.user.is_permanent": apiDocsPermanentEntitlementDescription, "data.user.created_at": "账户创建时间", "data.user.last_login_at": apiDocsLastLoginDescription, "data.user.last_login_ip": "最近登录 IP", "data.user.login_count": "累计登录次数",
		"data.balance": "账户余额信息", "data.balance.billing_mode": "应用计费模式", "data.balance.balance_time": apiDocsAvailableTimeBalanceDescription, "data.balance.balance_points": apiDocsAvailablePointsBalanceDescription, "data.balance.is_permanent": apiDocsPermanentEntitlementDescription, "data.balance.allow_expired_login": "过期后是否允许登录", "data.balance.renew_recommended": "是否建议续费",
		apiDocsDataDevicePath: "设备绑定与限制信息", apiDocsDataDeviceBindingEnabledPath: apiDocsDeviceBindingEnabledDescription, "data.device.device_id": "当前绑定设备标识", "data.device.unbind_quota": "剩余解绑额度", "data.device.unbind_count_today": "今日解绑次数", "data.device.max_unbinds_daily": "每日最多解绑次数", "data.device.last_unbind_at": "最近解绑时间", "data.device.allow_multi_instance": "是否允许多开", "data.device.allow_multi_device": "是否允许多设备", "data.device.max_instances": "最大同时运行实例数", "data.device.max_devices": "最大绑定设备数",
		"data.unbind": "可用解绑方式与费用", "data.unbind.free_quota_available": "是否有免费解绑额度", "data.unbind.balance_available": "是否可用余额解绑", "data.unbind.card_available": "是否可用卡密解绑", "data.unbind.cost_time": "解绑消耗时长", "data.unbind.cost_points": "解绑消耗点数",
		"data.session": "当前会话汇总", "data.session.current": "当前会话信息", "data.session.current.session_id": "当前会话标识", "data.session.current.device_id": "会话设备标识", "data.session.current.device_info": "会话设备描述", "data.session.current.ip": "会话 IP 地址", "data.session.current.status": "会话状态", "data.session.current.last_heartbeat_at": apiDocsLastHeartbeatDescription, "data.session.current.is_online": "当前是否在线", "data.session.online_count": "当前在线会话数", "data.session.heartbeat_interval": "建议心跳间隔（秒）", "data.server_time": "服务端当前 Unix 时间戳",
	}
	addResponseSchemaDescriptions(schema, descriptions, descriptions, "")
}

func addClientAccountCheckResponseDescriptions(schema []gin.H) {
	descriptions := map[string]string{
		"data.exists": "账户是否存在", "data.can_login": "当前是否允许登录", "data.reason": "预检结果原因代码", "data.message": "预检结果说明", "data.next_action": "客户端下一步建议动作", "data.user_id": "匹配的用户标识", "data.username": "匹配的用户名", "data.status": "账户状态", "data.expired": "授权是否过期", "data.locked": "账户是否锁定", "data.locked_seconds": "剩余锁定时长（秒）", "data.verification_required": "当前场景是否要求验证码", "data.verification_available": "是否有可用验证方式", apiDocsDataDevicePath: "设备匹配结果", apiDocsDataDeviceBindingEnabledPath: apiDocsDeviceBindingEnabledDescription, "data.device.bound": "账户是否已绑定设备", "data.device.matched": "当前设备是否匹配", "data.device.needs_switch": "是否需要执行设备换绑", "data.device.switch_check_api": "换绑预检接口路径", "data.device.switch_api": "设备换绑接口路径",
	}
	addResponseSchemaDescriptions(schema, descriptions, descriptions, "")
}

func addClientAccountQueryResponseDescriptions(schema []gin.H) {
	descriptions := map[string]string{"data.username": "查询到的用户名", "data.status": "当前账户状态", apiDocsDataIsPermanentPath: apiDocsPermanentEntitlementDescription}
	addResponseSchemaDescriptions(schema, descriptions, descriptions, "")
}

func addClientCardCheckResponseDescriptions(schema []gin.H) {
	descriptions := map[string]string{"data.exists": "卡密是否存在", "data.usable": "卡密当前是否可用", "data.reason": "预检原因代码", "data.status_text": "卡密状态说明", "data.next_action": "客户端下一步建议动作", apiDocsDataCodePath: apiDocsMaskedCardCodeDescription, apiDocsDataTypePath: apiDocsCardTypeDescription, apiDocsDataUsageTypePath: apiDocsCardUsageTypeDescription, "data.status": "卡密状态", apiDocsDataIsPermanentPath: apiDocsPermanentTimeEntitlementDescription, "data.can_login": "是否可用于登录", apiDocsDataCanRechargePath: apiDocsRechargeAvailableDescription, "data.can_unbind": "是否可用于解绑", "data.bound_user": "是否已绑定用户"}
	addResponseSchemaDescriptions(schema, descriptions, descriptions, "")
}

func addClientCardQueryResponseDescriptions(schema []gin.H) {
	descriptions := map[string]string{apiDocsDataCodePath: apiDocsMaskedCardCodeDescription, apiDocsDataTypePath: apiDocsCardTypeDescription, "data.status": apiDocsCurrentCardStatusDescription, apiDocsDataIsPermanentPath: apiDocsPermanentTimeEntitlementDescription}
	addResponseSchemaDescriptions(schema, descriptions, descriptions, "")
}

func addResponseSchemaDescriptions(fields []gin.H, descriptions, helps map[string]string, prefix string) {
	for _, field := range fields {
		name, _ := field["name"].(string)
		fieldPath := name
		if prefix != "" {
			fieldPath = prefix + "." + name
		}
		if desc, ok := descriptions[fieldPath]; ok {
			field["desc"] = desc
		}
		if help, ok := helps[fieldPath]; ok {
			field["help"] = help
		}
		if childFields, ok := field["fields"].([]gin.H); ok {
			addResponseSchemaDescriptions(childFields, descriptions, helps, fieldPath)
		}
	}
}

type endpointDocumentation struct {
	parameterHelp        map[string]string
	responseDescriptions map[string]string
	responseHelp         map[string]string
}

type endpointFieldConstraints struct {
	parameters map[string]apiDocFieldConstraint
	response   map[string]apiDocFieldConstraint
}

var endpointFieldConstraintsByPath = map[string]endpointFieldConstraints{
	"/public/client/config": {parameters: map[string]apiDocFieldConstraint{
		"X-Timestamp":  {Format: "unix-seconds", Unit: "秒"},
		"X-Nonce":      {Format: "unique-random"},
		"X-Version-ID": {Format: "semver"},
	}, response: map[string]apiDocFieldConstraint{
		"data.encryption_mode":    {Enum: []string{"lightweight", "static", "dynamic"}},
		"data.heartbeat_interval": {Unit: "秒"},
	}},
	"/client/version": {parameters: map[string]apiDocFieldConstraint{
		"version":      {Format: "semver"},
		"version_code": {Minimum: floatPointer(0)},
		"platform":     {Enum: []string{"windows", "android", "ios"}},
	}},
	"/client/access/decision": {parameters: map[string]apiDocFieldConstraint{
		"action":   {Enum: []string{"run", "feature"}},
		"quantity": {Minimum: floatPointer(1)},
	}},
	"/client/errors/report": {parameters: map[string]apiDocFieldConstraint{
		"level":     {Enum: []string{"debug", "info", "warn", "error", "fatal"}},
		"line_no":   {Minimum: floatPointer(1)},
		"column_no": {Minimum: floatPointer(1)},
	}},
	"/client/deduct": {parameters: map[string]apiDocFieldConstraint{
		"points": {Minimum: floatPointer(1)},
	}},
	"/api/v1/cloud/functions": {parameters: map[string]apiDocFieldConstraint{
		"runtime":      {Enum: []string{"javascript", "js"}},
		"timeout":      docRange(1, 30),
		"trigger_type": {Enum: []string{"manual"}},
	}},
	"/api/v1/cloud/functions/:id": {parameters: map[string]apiDocFieldConstraint{
		"runtime":      {Enum: []string{"javascript", "js"}},
		"timeout":      docRange(1, 30),
		"trigger_type": {Enum: []string{"manual"}},
	}},
	"/api/v1/cloud/functions/:id/run": {response: map[string]apiDocFieldConstraint{
		"duration": {Format: "duration"},
	}},
	"/api/shop/orders": {response: map[string]apiDocFieldConstraint{
		"total_amount":       {Unit: "货币金额"},
		"total_amount_minor": {Unit: "最小货币单位"},
		"expires_at":         {Format: "datetime"},
	}},
}

func floatPointer(value float64) *float64 {
	return &value
}

// endpointDocumentationByPath captures the behavior that a field-name-only
// description cannot express: a value's unit, valid range, or the client's
// required next action depends on the endpoint that returned it.
// #nosec G101 -- this static documentation map names sensitive request/response fields but contains no secret values.
var endpointDocumentationByPath = map[string]endpointDocumentation{
	"/api/v1/system/metrics": {
		responseDescriptions: map[string]string{"metrics": "主机资源指标", "database": "数据库连接池与 SQLite 运行时指标", "heartbeat_diagnostics": "仅管理员系统指标返回的心跳失败与持久化压力聚合诊断", "heartbeat_diagnostics.total": "进程启动后累计诊断事件数", "heartbeat_diagnostics.by_stage": "按认证或心跳处理阶段聚合的事件计数", "heartbeat_diagnostics.by_stage.client_auth": "客户端协议认证阶段事件数", "heartbeat_diagnostics.by_reason": "按固定失败原因聚合的事件计数", "heartbeat_diagnostics.by_reason.timestamp": "时间戳校验失败事件数", "heartbeat_diagnostics.by_reason.persistence_enqueued": "延后心跳已合并进入待刷写队列", "heartbeat_diagnostics.by_reason.persistence_queue_full": "待刷写队列无法接收新的 session", "heartbeat_diagnostics.by_reason.persistence_flush_success": "后台刷写成功", "heartbeat_diagnostics.by_reason.persistence_flush_error": "后台刷写失败", "heartbeat_diagnostics.by_reason.persistence_flush_cancelled": "后台刷写前会话已失效", "heartbeat_diagnostics.by_reason.persistence_flush_dropped": "后台刷写超过重试上限后丢弃"},
		responseHelp:         map[string]string{"metrics": "用于高频观察 CPU、内存和磁盘资源。", "database": "用于关联连接池等待与 SQLite 锁冲突。", "heartbeat_diagnostics": "不含请求、会话或认证材料，只向管理员暴露，用于定位心跳失败来源。", "heartbeat_diagnostics.total": "进程重启后归零。", "heartbeat_diagnostics.by_stage": "键为 client_auth、session_auth 或 heartbeat。", "heartbeat_diagnostics.by_stage.client_auth": "请求在客户端协议认证前被拒绝。", "heartbeat_diagnostics.by_reason": "键为稳定诊断原因；未知原因不会写入。", "heartbeat_diagnostics.by_reason.timestamp": "检查客户端时钟和时间戳窗口。", "heartbeat_diagnostics.by_reason.persistence_enqueued": "用于确认延后写入没有被丢弃。", "heartbeat_diagnostics.by_reason.persistence_queue_full": "出现该值应降低负载或升级数据库。", "heartbeat_diagnostics.by_reason.persistence_flush_success": "用于观察后台写回吞吐。", "heartbeat_diagnostics.by_reason.persistence_flush_error": "用于排查 SQLite 或存储失败。", "heartbeat_diagnostics.by_reason.persistence_flush_cancelled": "会话在后台回写前已失效，未修改数据库。", "heartbeat_diagnostics.by_reason.persistence_flush_dropped": "持续失败时队列会有限重试后释放该条目；后续心跳可重新入队。"},
	},
	"/client/service/status": {
		responseDescriptions: map[string]string{
			"data.available": "客户端服务是否可用", "data.maintenance": "服务是否处于维护状态", "data.message": "当前服务状态说明", "data.app_status": "应用运行状态", "data.server_time": "服务端当前 Unix 时间戳", "data.heartbeat_interval": "建议心跳间隔（秒）", "data.version": "服务端当前应用版本", "data.min_version": "允许访问的最低客户端版本", "data.force_update": "是否强制升级客户端", "data.auth_capabilities_api": "登录能力配置接口路径", "data.version_check_api": "版本检查接口路径",
		},
		responseHelp: map[string]string{
			"data.available": "为 false 时不应继续发起登录、授权或业务请求。", "data.maintenance": "为 true 时客户端应展示维护状态并暂停可写操作。", "data.message": "可直接展示为启动失败或维护提示。", "data.app_status": "active 表示应用可用；其他状态应按不可用处理。", "data.server_time": "可用于校正本地时间与服务端的时间差。", "data.heartbeat_interval": "登录成功后按此秒数安排会话保活。", "data.version": "用于展示当前服务端配置的应用版本。", "data.min_version": "低于该版本的客户端应提示升级。", "data.force_update": "为 true 时旧客户端必须完成升级后才能继续使用。", "data.auth_capabilities_api": "启动后可请求此路径决定登录、注册和验证码入口。", "data.version_check_api": "启动后可请求此路径获取完整更新包信息。",
		},
	},
	"/client/announcements": {
		responseDescriptions: map[string]string{
			"data": "当前可向客户端展示的公告列表", "data.priority": "公告展示优先级", "data.pinned": "是否置顶展示", "data.target_users": "公告目标用户范围", "data.target_version": "公告目标客户端版本", "data.view_count": "累计阅读次数", "data.trigger_type": "公告触发时机", "data.trigger_value": "触发条件数值", "data.idle_minutes": "空闲触发所需分钟数", "data.category": "公告业务分类", "data.user_id": "公告发布人标识",
		},
		responseHelp: map[string]string{
			"data": "服务端已按应用、发布时间、有效期和投放规则筛选；客户端按返回顺序处理。", "data.priority": "数值越高优先级越高，可用于决定多条公告的展示顺序。", "data.pinned": "为 true 时应优先或固定展示在公告列表顶部。", "data.target_users": "表示本条公告的投放范围，客户端无需再次筛选。", "data.target_version": "非空时表示仅面向匹配版本投放，服务端已完成筛选。", "data.view_count": "仅作展示统计，不应用于客户端的阅读状态判断。", "data.trigger_type": "决定公告在登录、启动、空闲等哪个时机展示。", "data.trigger_value": "与 trigger_type 配合使用，例如延迟或次数阈值。", "data.idle_minutes": "仅空闲触发的公告使用，达到该分钟数后可展示。", "data.category": "用于客户端按业务类别归档或过滤公告。", "data.user_id": "仅用于审计和管理展示，不代表公告接收用户。",
		},
	},
	"/client/announcements/:id/read": {
		parameterHelp:        map[string]string{"id": "填写公告列表返回的 id；只能标记当前应用内仍有效的公告。"},
		responseDescriptions: map[string]string{"data.announcement_id": "已处理的公告标识", "data.read": "当前用户是否已读", "data.confirmed": "当前用户是否已确认"},
		responseHelp:         map[string]string{"data.announcement_id": "与请求路径中的公告 ID 对应，可用于更新本地公告状态。", "data.read": "成功后固定为 true，客户端可移除未读标记。", "data.confirmed": "本接口不确认公告，通常返回 false；需要确认时调用 confirm 接口。"},
	},
	"/client/announcements/:id/confirm": {
		parameterHelp:        map[string]string{"id": "填写公告列表返回的 id；只能确认当前应用内仍有效的公告。"},
		responseDescriptions: map[string]string{"data.announcement_id": "已处理的公告标识", "data.read": "当前用户是否已读", "data.confirmed": "当前用户是否已确认"},
		responseHelp:         map[string]string{"data.announcement_id": "与请求路径中的公告 ID 对应，可用于更新本地公告状态。", "data.read": "成功后固定为 true，确认动作同时写入已读回执。", "data.confirmed": "成功后固定为 true，表示用户已确认阅读重要公告。"},
	},
	"/client/error-mappings": {
		responseDescriptions: map[string]string{"mappings": "原始业务状态码到对外状态码的映射表"},
		responseHelp:         map[string]string{"mappings": "键是服务端原始业务码，值是当前应用对客户端暴露的映射码；客户端应在展示或分支判断前按该表转换。"},
	},
	"/client/errors/report": {
		parameterHelp: map[string]string{
			"level": "可选 debug、info、warn、error 或 fatal；未传按 error 记录。", "module": "填写产生异常的客户端模块，如 script、runtime 或 network。", "error_code": "填写客户端内部稳定错误码，便于聚合同类问题。", "message": "填写可读的错误摘要，避免包含令牌、密码等敏感数据。", "stack": "填写原始错误堆栈；过长内容会增加日志体积。", "file_name": "填写报错文件或脚本名称。", "line_no": "填写从 1 开始的报错行号。", "column_no": "填写从 1 开始的报错列号。", "extra_data": "可填写 JSON 字符串补充运行上下文，禁止放置敏感凭据。", "device_id": "可选设备标识，用于关联同一设备的错误。", "device_info": "可选设备环境描述，如操作系统和硬件信息。", "client_version": "可选客户端版本，用于定位版本回归。",
		},
		responseDescriptions: map[string]string{"data.id": "已保存的错误日志记录标识"},
		responseHelp:         map[string]string{"data.id": "用于在后续诊断或管理端日志查询中定位本次上报。"},
	},
	"/client/device/switch/check": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp:        map[string]string{"authCode": "账号模式填写用户名，卡密模式填写已绑定的登录卡密。", "password": "仅账号模式填写密码；卡密模式必须留空。", "unbind_card": "可选解绑卡密；免费额度、余额不足或达到每日限制时才会使用。", "device_id": "填写准备绑定的新设备唯一标识，不能为空。", "device_info": "可选新设备描述，用于审计和设备展示。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与版本校验。"},
		responseDescriptions: map[string]string{"data.can_switch": "当前是否允许换绑", "data.method": "本次可用的换绑方式", "data.need_unbind_card": "是否需要提供解绑卡密", "data.daily_limited": "是否已达到每日换绑限制", "data.free_quota": "剩余免费换绑次数", "data.cost_time": "余额换绑消耗时长", "data.cost_points": "余额换绑消耗点数"},
		responseHelp:         map[string]string{"data.can_switch": "为 false 时不得调用实际换绑接口，应根据 message 提示用户。", "data.method": "可能为 free_quota、balance 或 card，决定确认页应展示的扣费或卡密输入。", "data.need_unbind_card": "为 true 时调用换绑接口必须携带有效 unbind_card。", "data.daily_limited": "为 true 表示免费或余额换绑已受每日限制影响。", "data.free_quota": "仅供展示剩余免费机会，实际执行时仍以服务端校验为准。", "data.cost_time": "method 为 balance 且时长计费时将扣除的秒数。", "data.cost_points": "method 为 balance 且点数计费时将扣除的点数。", apiDocsDataBalanceTimePath: "用于在确认前展示当前剩余时长。", apiDocsDataBalancePointsPath: "用于在确认前展示当前剩余点数。"},
	},
	"/client/device/switch": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp:        map[string]string{"authCode": "账号模式填写用户名，卡密模式填写已绑定的登录卡密。", "password": "仅账号模式填写密码；卡密模式必须留空。", "unbind_card": "预检要求时填写有效解绑卡密。", "device_id": "填写要替换为绑定设备的新设备唯一标识。", "device_info": "可选新设备描述，用于审计和设备展示。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与版本校验。"},
		responseDescriptions: map[string]string{"data.method": "实际执行的换绑方式", "data.device_id": "换绑后的设备标识", "data.free_quota": "换绑后剩余免费次数"},
		responseHelp:         map[string]string{"data.method": "表示本次实际采用 free_quota、balance 或 card 方式，可能与预检结果不同。", "data.device_id": "成功后账户已绑定到该设备，客户端应刷新本地设备状态。", "data.free_quota": "成功后服务端剩余的免费换绑次数。", apiDocsDataBalanceTimePath: "成功扣费或换绑后的时长余额。", apiDocsDataBalancePointsPath: "成功扣费或换绑后的点数余额。"},
	},
	"/client/recharge/preview": {
		parameterHelp:        map[string]string{"cardCode": "填写待充值卡密；本接口只预估，不会消耗卡密。", "device_id": "可选当前设备标识，用于记录调用环境。", "device_info": "可选设备描述，用于审计。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与版本校验。"},
		responseDescriptions: map[string]string{apiDocsDataCanRechargePath: "卡密当前是否允许充值", "data.card_id": "充值卡记录标识", apiDocsDataCodePath: "脱敏后的充值卡密", apiDocsDataUsageTypePath: "卡密使用方式", apiDocsDataAddedTimePath: "预计新增时长", apiDocsDataAddedPointsPath: "预计新增点数", apiDocsDataIsPermanentPath: "是否会授予永久时长权益", "data.before_time": "充值前时长余额", "data.before_points": "充值前点数余额", "data.after_time": "充值后预计时长余额", "data.after_points": "充值后预计点数余额", "data.confirm_api": "实际充值接口路径"},
		responseHelp:         map[string]string{apiDocsDataCanRechargePath: "为 true 时才可向 confirm_api 发起实际充值；预估不锁定卡密。", "data.card_id": "仅用于展示或审计，不应代替 cardCode 发起充值。", apiDocsDataCodePath: "已脱敏，不能用于实际充值或再次查询。", apiDocsDataUsageTypePath: "用于提示卡密是否一次性、可复用或受其他规则限制。", apiDocsDataAddedTimePath: "单位为秒；时长型卡密预计增加的授权时长。", apiDocsDataAddedPointsPath: "点数型卡密预计增加的可用点数。", apiDocsDataIsPermanentPath: "为 true 时确认充值后会授予永久时长权益，added_time 为 0。", "data.before_time": "实际充值前的当前时长余额快照。", "data.before_points": "实际充值前的当前点数余额快照。", "data.after_time": "按当前状态计算的预估余额，实际执行以服务端结果为准。", "data.after_points": "按当前状态计算的预估余额，实际执行以服务端结果为准。", "data.expires_at": "非空时表示卡密或预估结果的有效截止时间。", "data.confirm_api": "使用原 cardCode 调用该路径完成充值。"},
	},
	"/client/recharge": {
		parameterHelp:        map[string]string{"cardCode": "填写待消费的充值卡密；成功后卡密会按其用途更新为已使用或扣减余额。", "device_id": "可选当前设备标识，用于记录充值来源。", "device_info": "可选设备描述，用于审计。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与版本校验。"},
		responseDescriptions: map[string]string{apiDocsDataAddedTimePath: "本次实际新增时长", apiDocsDataAddedPointsPath: "本次实际新增点数", apiDocsDataBalanceTimePath: "充值后的时长余额", apiDocsDataBalancePointsPath: "充值后的点数余额", apiDocsDataIsPermanentPath: "用户当前是否拥有永久时长权益"},
		responseHelp:         map[string]string{apiDocsDataAddedTimePath: "单位为秒；为 0 表示本次充值未增加时长。", apiDocsDataAddedPointsPath: "为 0 表示本次充值未增加点数。", apiDocsDataBalanceTimePath: "客户端应使用该值覆盖本地时长余额缓存。", apiDocsDataBalancePointsPath: "客户端应使用该值覆盖本地点数余额缓存。", apiDocsDataIsPermanentPath: "为 true 时用户不因时长耗尽而失效，客户端应覆盖本地权益状态。"},
	},
	"/client/deduct": {
		parameterHelp:        map[string]string{"points": "填写本次要扣减的正整数点数，最小为 1。", "reason": "可选扣点原因，建议使用稳定业务标识，便于审计和对账。"},
		responseDescriptions: map[string]string{"data.deducted": "本次实际扣减点数", apiDocsDataBalanceTimePath: "扣点后的时长余额", apiDocsDataBalancePointsPath: "扣点后的点数余额", "data.heartbeat_interval": "建议心跳间隔（秒）"},
		responseHelp:         map[string]string{"data.deducted": "成功时通常等于请求 points；客户端应以实际返回值为准。", apiDocsDataBalanceTimePath: "未参与扣点，仍返回最新时长余额供客户端同步。", apiDocsDataBalancePointsPath: "客户端应使用该值覆盖本地点数余额缓存。", "data.heartbeat_interval": "可用于保持后续会话保活频率与服务端配置一致。"},
	},
	"/client/auth/capabilities": {
		responseDescriptions: map[string]string{"data.auth": "账户认证能力配置", "data.captcha": "图形验证码能力配置", apiDocsDataDevicePath: "设备绑定能力配置", "data.unbind": "设备解绑能力配置", "data.trial": "试用登录能力配置", "data.limits": "频率与会话限制配置", "data.auth.login_modes": "允许的登录方式", "data.auth.auth_methods": "允许的找回验证方式", "data.captcha.scenes": "需要图形验证码的业务场景", "data.unbind.default_quota": "默认免费解绑额度", "data.unbind.daily_limit": "每日解绑次数限制", "data.trial.card_type": "试用账户的计费类型"},
		responseHelp:         map[string]string{"data.auth": "客户端据此决定是否显示账户登录、卡密登录、注册和找回入口。", "data.captcha": "客户端据此决定在哪些场景请求并展示图形验证码。", "data.device": "客户端据此限制多开、多设备登录并展示对应提示。", "data.unbind": "客户端据此展示可用解绑方式、免费次数和扣费信息。", "data.trial": "客户端据此决定是否展示试用入口及其初始权益。", "data.limits": "客户端可用这些秒数与次数限制节流本地交互。", "data.auth.login_modes": "数组包含 account 或 card；仅展示服务端允许的登录入口。", "data.auth.account_login_enabled": "为 false 时隐藏或禁用账号密码登录。", "data.auth.card_login_enabled": "为 false 时隐藏或禁用卡密登录。", "data.auth.register_enabled": "为 false 时不应提供注册入口。", "data.auth.password_reset_enabled": "为 false 时不应提供找回或重置密码入口。", "data.auth.auth_methods": "仅允许使用数组中返回的方式完成身份找回。", "data.auth.email_enabled": "为 false 时不要提供邮件验证码选项。", "data.auth.sms_enabled": "为 false 时不要提供短信验证码选项。", "data.captcha.enabled": "为 true 时在服务端要求的场景必须完成图形验证码。", "data.captcha.complexity": "用于选择与服务端配置相匹配的验证码展示难度。", "data.captcha.scenes": "只有列出的场景可能要求图形验证码。", apiDocsDataDeviceBindingEnabledPath: "为 false 时客户端不应要求或展示绑定设备。", "data.device.allow_multi_instance": "为 false 时同一账号不应并行运行多个实例。", "data.device.allow_multi_device": "为 false 时同一账号只允许绑定有限设备。", "data.device.max_instances": "允许的同时在线客户端实例上限。", "data.device.max_devices": "允许绑定的设备数量上限。", "data.unbind.free_quota_enabled": "为 true 时可优先尝试使用免费解绑次数。", "data.unbind.balance_enabled": "为 true 时免费次数不足后可使用余额解绑。", "data.unbind.card_enabled": "为 true 时可使用解绑卡密完成换绑。", "data.unbind.default_quota": "新用户或默认配置下的免费解绑次数。", "data.unbind.daily_limit": "当天可执行解绑的最大次数。", "data.unbind.cost_time": "余额解绑时需要扣除的时长，单位为秒。", "data.unbind.cost_points": "余额解绑时需要扣除的点数。", "data.trial.enabled": "为 true 时客户端才可展示并调用试用登录。", "data.trial.trial_time": "试用账户初始时长权益，单位为秒。", "data.trial.trial_points": "试用账户初始点数权益。", "data.trial.card_type": "决定试用权益以时长还是点数为主。", "data.limits.heartbeat_interval": "建议会话保活的默认秒数。", "data.limits.reset_code_cooldown": "再次发送找回验证码前需等待的秒数。", "data.limits.reset_code_daily_limit": "单日最多发送的找回验证码次数。", "data.limits.reset_daily_limit": "单日最多发起的密码重置次数。"},
	},
	"/client/auth/methods": {
		responseDescriptions: map[string]string{"data.methods": "当前账户可用的找回验证方式", "data.methods.method": "验证方式代码", "data.methods.label": "验证方式显示名称", "data.methods.description": "验证方式说明", "data.rate_limits": "找回流程频率限制", "data.rate_limits.code_cooldown": "验证码发送冷却时间", "data.rate_limits.daily_code_limit": "每日验证码发送上限", "data.rate_limits.daily_reset_limit": "每日重置上限"},
		responseHelp:         map[string]string{"data.methods": "客户端应只让用户选择列表中返回的方式。", "data.methods.method": "提交后续找回接口时使用的稳定枚举值。", "data.methods.label": "可直接显示给用户的验证方式名称。", "data.methods.description": "用于说明该方式会如何验证用户身份。", "data.rate_limits": "用于在客户端提前节流，实际限制仍以服务端返回为准。", "data.rate_limits.code_cooldown": "发送验证码后需等待的秒数。", "data.rate_limits.daily_code_limit": "当天还能发送验证码的次数上限。", "data.rate_limits.daily_reset_limit": "当天允许完成密码重置的次数上限。"},
	},
	"/client/send-code": {
		parameterHelp:        map[string]string{"type": "填写 register、login、reset_pwd 或 recharge；必须是当前应用启用的验证场景。", "target": "填写合法邮箱地址或中国大陆手机号，验证码将发送到此目标。"},
		responseDescriptions: map[string]string{"data.expires_in": "验证码有效期（秒）"},
		responseHelp:         map[string]string{"data.expires_in": "从本次发送起计算；超过该时间后验证码不可再用于对应业务场景。"},
	},
	"/client/reset/request": {
		parameterHelp:        map[string]string{"username": "填写需要找回密码的账户名；接口仅返回该账户当前可用的验证方式。"},
		responseDescriptions: map[string]string{"data.user_id": "待找回账户标识", "data.username": "待找回账户名称", "data.methods": "该账户可用的身份验证方式", "data.methods.method": "验证方式代码", "data.methods.hint": "脱敏后的验证目标提示", "data.methods.questions": "需要回答的密保问题"},
		responseHelp:         map[string]string{"data.user_id": "仅作客户端状态关联，不可替代 username 调用后续重置接口。", "data.username": "确认当前找回流程对应的账户。", "data.methods": "客户端只能从此列表选择下一步的验证方式。", "data.methods.method": "作为 reset/send-code 与 reset/verify 的 method 参数。", "data.methods.hint": "可用于提示验证码会发送到哪个脱敏联系方式。", "data.methods.questions": "method 为 security 时按顺序收集并提交密保答案。"},
	},
	"/client/reset/send-code": {
		parameterHelp:        map[string]string{"username": "填写已通过重置预检的账户名。", "method": "仅可填写该账户支持的 email 或 sms；先通过 reset/request 获取可用方式。"},
		responseDescriptions: map[string]string{"data.expires_in": "重置验证码有效期（秒）"},
		responseHelp:         map[string]string{"data.expires_in": "在有效期内携带验证码调用 reset/verify，过期后必须重新发送。"},
	},
	"/client/reset/verify": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp:        map[string]string{"username": "填写需要重置密码的账户名。", "method": "填写 email、sms、security、device、card 或 manual，并按方式提供对应凭据。", "code": "email、sms 或 manual 方式填写收到的验证码或人工重置码。", "answer1": "security 方式填写第一道密保答案。", "answer2": "security 方式填写第二道密保答案。", "device_id": "device 方式填写账户当前绑定的设备标识。", "card_code": "card 方式填写可用于验证身份的卡密。"},
		responseDescriptions: map[string]string{"data.reset_token": "一次性密码重置令牌", "data.expires_in": "重置令牌有效期（秒）"},
		responseHelp:         map[string]string{"data.reset_token": "仅用于下一步 reset/password；应短暂保存在内存，不能写入长期存储或日志。", "data.expires_in": "在此秒数内完成重置；超时后需重新验证身份。"},
	},
	"/client/reset/password": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp: map[string]string{"username": "填写已完成身份验证的账户名。", "reset_token": "填写 reset/verify 返回的未过期令牌，仅能使用一次。", "new_password": "填写符合账户密码规则的新密码，不应在客户端日志中输出。"},
	},
	"/client/change-password": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp: map[string]string{"username": "填写要修改密码的账户名。", "email_or_phone": "填写该账户已绑定的邮箱或手机号，用于验证身份。", "old_password": "填写当前密码；校验失败不会修改密码。", "new_password": "填写符合账户密码规则的新密码，不应复用旧密码。", "verification_code": "应用启用验证码时填写对应场景的有效验证码。", "device_id": "可选设备标识，用于设备封禁检查与操作审计。", "device_info": "可选设备环境描述，用于改密日志。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与校验。"},
	},
	"/client/forget-password": {
		// #nosec G101 -- API documentation describes credential field names, not values.
		parameterHelp: map[string]string{"username": "填写要重置密码的账户名。", "email_or_phone": "填写该账户已绑定的邮箱或手机号，必须与账户资料一致。", "new_password": "填写符合账户密码规则的新密码，不应记录到日志。", "verification_code": "应用启用验证码时填写 reset_pwd 场景的有效验证码。", "device_id": "可选设备标识，用于设备封禁检查与操作审计。", "device_info": "可选设备环境描述，用于忘密日志。", "client_version": "可选当前客户端版本，应用开启强制升级时会参与校验。"},
	},
	"/client/configs": {
		responseDescriptions: map[string]string{"data": "当前应用启用的云配置键值集合", "data.version": "示例云配置值", "data.update_url": "示例云配置值"},
		responseHelp:         map[string]string{"data": "对象的键由后台配置决定；服务端按 client_visible_key ASC 返回当前应用全部启用配置，不使用固定条数截断。客户端应按已知键读取，未知键可忽略以保持前后兼容。", "data.version": "这是名为 version 的示例配置，并非接口固定字段。", "data.update_url": "这是名为 update_url 的示例配置，并非接口固定字段。"},
	},
	"/client/configs/:key": {
		parameterHelp:        map[string]string{"key": "填写后台已启用的云配置键名；键不存在或未启用时返回不存在。"},
		responseDescriptions: map[string]string{apiDocsDataKeyPath: "实际读取到的配置键名", apiDocsDataValuePath: "按配置类型转换后的配置值", apiDocsDataTypePath: "配置值类型", "data.version": "配置修订版本"},
		responseHelp:         map[string]string{apiDocsDataKeyPath: "与请求键一致，可用于确认本地缓存项。", apiDocsDataValuePath: "number 和 boolean 会转换为对应 JSON 类型；json 类型保持 JSON 字符串由客户端自行解析。", apiDocsDataTypePath: "可能为 string、number、boolean 或 json，决定客户端如何消费 value。", "data.version": "配置每次更新会递增，可用于客户端缓存失效判断。"},
	},
	"/client/pushes": {
		parameterHelp:        map[string]string{"type": "可选 notification、message 或 command，只返回该类型的当前用户可见推送。", "unread_only": "传 true、1、yes 或 on 时仅返回未读推送。", "page": "从 1 开始的页码；小于 1 时服务端会按 1 处理。", "page_size": "单页数量，范围 1 到 100；超出范围时服务端按默认 20 处理。"},
		responseDescriptions: map[string]string{"data.total": "符合筛选条件的推送总数", "data.items": "当前页可见推送列表", "data.items.data": "推送附带业务数据", "data.items.read": "当前用户是否已读", "data.items.read_at": "当前用户阅读时间"},
		responseHelp:         map[string]string{"data.total": "用于计算分页；不是当前页返回条数。", "data.items": "服务端已按应用、用户、设备和筛选条件过滤。", "data.items.id": "标记已读时作为路径参数使用。", "data.items.created_at": "推送任务创建时间。", "data.items.sent_at": "推送实际下发时间，未发送时可能为空。", "data.items.title": "客户端展示的推送标题。", "data.items.content": "客户端展示的推送正文。", "data.items.data": "通常是 JSON 字符串；仅 command 或业务自定义场景需要解析。", "data.items.type": "决定客户端按通知、消息还是命令处理该推送。", "data.items.read": "为 false 时可展示未读状态。", "data.items.read_at": "成功标记已读后的服务端时间，未读时为空。"},
	},
	"/client/pushes/:id/read": {
		parameterHelp:        map[string]string{"id": "填写 pushes 列表中的推送 ID；只能标记当前用户可见的推送。"},
		responseDescriptions: map[string]string{"data.id": "已标记的推送标识", "data.read_at": "服务端记录的阅读时间"},
		responseHelp:         map[string]string{"data.id": "可用于更新本地列表中对应推送的已读状态。", "data.read_at": "采用服务端时间；客户端不需要自行生成阅读时间。"},
	},
	"/client/storage": {
		parameterHelp:        map[string]string{"key": "填写当前用户私有存储键名，最长 100 个字符。", "value": "填写要保存的字符串值；容量限制以服务端配置为准。"},
		responseDescriptions: map[string]string{apiDocsDataKeyPath: "已写入的存储键名", apiDocsDataSizePath: "当前键值占用字节数", apiDocsDataUpdatedAtPath: "本次写入后的更新时间", "data.items": "当前用户的存储键列表", "data.total": "存储键总数", "data.total_size": "已用总存储大小", "data.max_size": "允许的最大总存储大小", "data.max_items": "允许的最大存储键数量"},
		responseHelp:         map[string]string{apiDocsDataKeyPath: "用于更新客户端本地存储索引。", apiDocsDataValuePath: "读取接口返回的原始字符串；如保存 JSON 需由客户端自行解析。", apiDocsDataSizePath: "单位为字节，可用于展示单项占用。", apiDocsDataUpdatedAtPath: "采用服务端时间，可用于本地同步冲突判断。", "data.items": "只返回键和元数据，不返回完整值；需要值时逐项读取。", "data.items.key": "可作为读取或删除接口的路径参数。", "data.items.size": "该键当前值占用的字节数。", "data.items.updated_at": "该键最后写入时间。", "data.total": "当前用户已保存的键数量。", "data.total_size": "当前用户所有值占用的总字节数。", "data.max_size": "总容量上限，写入前可据此提前提示用户。", "data.max_items": "键数量上限为 1024；达到上限后只能覆盖或删除现有键。"},
	},
	"/client/storage/:key": {
		parameterHelp:        map[string]string{"key": "填写当前用户已保存的私有存储键名。"},
		responseDescriptions: map[string]string{apiDocsDataKeyPath: "读取到的存储键名", apiDocsDataValuePath: "该键保存的原始字符串值", apiDocsDataSizePath: "该值占用字节数", apiDocsDataUpdatedAtPath: "该键最后更新时间"},
		responseHelp:         map[string]string{apiDocsDataKeyPath: "与请求键一致，可用于确认本地缓存项。", apiDocsDataValuePath: "服务端不会自动解析 JSON；如业务保存 JSON 字符串需由客户端自行解析。", apiDocsDataSizePath: "单位为字节，可用于展示或容量控制。", apiDocsDataUpdatedAtPath: "采用服务端时间，可用于决定是否覆盖本地缓存。"},
	},
	"/api/shop/precheck": {
		parameterHelp:        map[string]string{"app_id": "填写商城所属应用 ID；应用不存在时不应继续加载商品或创建订单。"},
		responseDescriptions: map[string]string{"exists": "应用是否存在", "active": "应用是否处于启用状态", "market_enabled": "应用是否开放商城", "promotion_enabled": "应用是否开放优惠活动", "checkout_available": "公开商城购买发布门是否开启"},
		responseHelp:         map[string]string{"exists": "为 false 时应用 ID 无效，商城应展示不可用状态。", "active": "为 false 时应用已停用，不应继续提供购买流程。", "market_enabled": "为 false 时即使应用存在也不应展示商品或支付入口。", "promotion_enabled": "为 false 时公开商城不得展示或提交优惠活动、优惠代码及旧优惠报价凭据。", "checkout_available": "为 false 时只允许浏览公开商品，不应提交下单请求。"},
	},
	"/api/shop/products": {
		parameterHelp:        map[string]string{"app_id": "填写商城所属应用 ID，仅返回该应用当前上架商品。"},
		responseDescriptions: map[string]string{"products": "可购买商品列表", "products.original_price": "优惠前原价", "products.time_value": "购买后增加的时长", "products.points_value": "购买后增加的点数", "products.is_permanent": "是否为永久时长权益", "products.card_usage_type": "购买后生成卡密的用途", "products.unbind_quota": "换绑卡可用次数", "products.stock": "当前库存", "products.max_quantity_per_order": apiDocsMaxQuantityPerOrderDescription, "products.has_discount": "当前是否已应用优惠", "products.discount_rate": "优惠折扣比例", "products.promotion_id": "服务端选定的公开优惠活动", "products.display_amount_minor": "服务端报价的整数最小货币单位金额", "products.currency": "报价币种", "products.quote_expires_at": "报价有效截止时间", "products.checkout_available": "该商品当前是否允许公开购买", "products.checkout_unavailable_code": "商品不可购买的稳定原因代码", "app_name": "商城应用名称", "app_icon": "商城所属应用图标", "total": "可购买商品总数", "promotion_enabled": "应用是否开放优惠活动", "checkout_available": "公开商城购买发布门是否开启"},
		responseHelp:         map[string]string{"products": "服务端已过滤未上架商品；按返回顺序展示。", "products.id": "创建订单时作为 product_id 提交。", "products.name": "商城展示名称。", "products.description": "商城展示的商品说明。", "products.type": "商品权益类型，通常为 time 或 points。", "products.price": "已应用当前促销后的实际支付单价；promotion_enabled 为 false 时为基础商品价格。", "products.original_price": "未应用促销时的标价，用于展示划线价。", "products.time_value": "时长型商品成功支付后增加的时长，单位由商品定义。", "products.points_value": "点数型商品成功支付后增加的点数。", "products.is_permanent": "为 true 时权益为永久，time_value 固定为 0，展示层应优先显示永久。", "products.stock": "-1 通常表示无限库存；库存状态仍以创建订单时服务端复验为准。", "products.sold": "累计销售数量，仅用于展示统计。", "products.sort_order": "用于客户端按后台设定的顺序展示商品。", "products.max_quantity_per_order": "单笔订单可购买的最大整数数量；不建立或累计游客身份。", "products.has_discount": "为 true 时 price 已是优惠价。", "products.discount_rate": "折扣系数，例如 0.85 表示八五折。", "products.promotion_id": "创建订单时原样提交，服务端会在锁定商品后重算；优惠活动关闭时为空。", "products.display_amount_minor": "创建订单时必须原样提交，服务端用它检测报价是否过期或变化。", "products.currency": "创建订单时由服务端固定，不接受客户端覆盖。", "products.quote_expires_at": "仅供展示；最终报价仍以服务端锁定事务为准。", "products.checkout_available": "为 false 时购买按钮必须禁用。", "products.checkout_unavailable_code": "仅用于稳定的 UI 提示，不可替代服务端校验。", "app_name": "用于商城页标题或品牌展示。", "app_icon": "可直接用于商城顶栏的应用图标地址或数据 URL。", "total": "当前商品数量。", "promotion_enabled": "为 false 时不得展示优惠区域，也不得向公开优惠、渠道、挑战或下单接口提交优惠字段。", "checkout_available": "为 false 时商城只读，公开 POST 会被发布门拒绝。"},
	},
	"/api/shop/channels": {
		parameterHelp:        map[string]string{"shop_key": apiDocsShopKeyParameterDescription, "app_id": apiDocsShopAppIDParameterDescription, "product_id": "填写 products 接口返回的商品 ID；服务端按该商品的当前报价筛选渠道。", "quantity": apiDocsShopQuantityDescription, "quote_token": "可选的短期优惠报价凭据；仅由 quote 接口返回，用于按服务端确认的折后金额筛选渠道。不得放入 URL 或持久化存储。"},
		responseDescriptions: map[string]string{"channels": "当前可用支付渠道列表", "channels.code": "创建订单使用的支付渠道代码", "channels.fee_rate": "支付手续费率", "channels.min_amount": "单笔最小支付金额", "channels.max_amount": "单笔最大支付金额", "channels.daily_limit": "当日支付限额", "channels.health_status": "支付渠道健康状态", "channels.latency_ms": "最近支付通道延迟", "total": "可用支付渠道数量"},
		responseHelp:         map[string]string{"channels": "服务端已按商品当前报价排除未启用、不健康、金额范围或当日额度不适用的渠道；传入 quote_token 时只使用其绑定的金额，绝不接受优惠代码或客户端金额。创建订单时仍会事务内复验。", "channels.id": "创建订单时作为 payment_channel_id 提交。", "channels.name": "可直接展示给购买用户的支付方式名称。", "channels.code": "渠道类型代码，仅用于展示和诊断。", "channels.icon": "客户端可用来选择支付方式图标。", "channels.fee_rate": "用于在支付前向用户说明可能的通道手续费。", "channels.min_amount": "低于该金额不能使用此渠道。", "channels.max_amount": "高于该金额不能使用此渠道。", "channels.daily_limit": "渠道的单日累计金额上限。", "channels.health_status": "仅供状态展示；列表中的渠道应已可用。", "channels.latency_ms": "单位为毫秒，仅用于诊断或排序参考。", "total": "当前可选择的支付渠道数量。", "errors.promotion_disabled": "HTTP 403；应用关闭优惠活动时，带 quote_token、promotion_id 或其他优惠凭据的请求统一返回 code=promotion_disabled，且不创建预留。"},
	},
	"/api/shop/promotions": {
		parameterHelp:        map[string]string{"app_id": "填写商城所属应用 ID，仅返回当前时间有效且公开的促销活动。"},
		responseDescriptions: map[string]string{"promotions": "当前可用促销活动列表", "promotions.banner": "促销横幅图片地址", "promotions.discount_type": "优惠计算方式", "promotions.discount_value": "优惠数值", "promotions.gift_time": "赠送时长", "promotions.gift_points": "赠送点数", "promotions.min_purchase": "适用优惠的最低购买金额", "promotions.end_at": "促销结束时间", "total": "可用促销活动数量"},
		responseHelp:         map[string]string{"promotions": "仅包含当前有效活动；优惠活动开关关闭时返回空数组和 total=0；创建订单时仍应提交 promotion_id 让服务端重新校验。", "promotions.id": "创建订单时作为 promotion_id 提交。", "promotions.name": "商城展示的促销名称。", "promotions.description": "商城展示的促销规则说明。", "promotions.banner": "可作为商城促销区域的图片来源。", "promotions.type": "促销业务类型，用于选择展示样式。", "promotions.discount_type": "例如 percent 或 fixed，决定 discount_value 的计算方式。", "promotions.discount_value": "percent 通常表示百分比数值；fixed 表示固定减免金额。", "promotions.gift_time": "gift 或 bundle 活动赠送的时长权益，单位由应用计费规则定义。", "promotions.gift_points": "gift 或 bundle 活动赠送的点数权益。", "promotions.min_purchase": "订单金额未达到该值时不应承诺优惠生效。", "promotions.end_at": "超过该服务端时间后活动不再适用。", "total": "当前可选择的促销活动数量。"},
	},
	"/api/shop/orders": {
		parameterHelp:        map[string]string{"shop_key": apiDocsShopKeyParameterDescription, "app_id": apiDocsShopAppIDParameterDescription, "product_id": "填写 products 接口返回的可购买商品 ID。", "payment_channel_id": "填写 channels 接口返回的收款渠道 ID。", "buyer_email": "用于订单找回的邮箱。", "query_password": "8-64 个 Unicode 字符的订单查询密码。", "promotion_id": "填写 products 接口返回的服务端促销 ID。", "display_amount_minor": "填写 products 接口返回的整数报价；服务端会在事务内重算，变化时返回 409。"},
		responseDescriptions: map[string]string{"order_no": "新创建的商城订单号", "shop_key": "商城公开标识", "order_token": "短期订单访问令牌", "order_token_expires_at": "短期订单访问令牌到期时间", "total_amount": "实际应支付金额", "total_amount_minor": "实际应支付的整数最小货币单位金额", "pay_url": "支付跳转地址", "qr_code": "支付二维码内容", "expires_at": "订单支付截止时间"},
		responseHelp:         map[string]string{"order_no": "查询支付状态时作为路径参数使用。", "order_token": "仅通过 Authorization Bearer 传递，不应写入 URL 或日志。", "order_token_expires_at": "令牌到期后需使用查询密码重新授权。", "total_amount": "已按商品和有效促销计算；前端不能自行修改金额。", "total_amount_minor": "支付和回调对账使用的规范整数金额。", "pay_url": "浏览器支付场景跳转到该地址；使用前应按支付渠道规则处理。", "qr_code": "扫码支付场景将该内容编码为二维码；为空时优先使用 pay_url。", "expires_at": "超过该 RFC3339 时间不得继续使用原支付入口。"},
	},
	"/api/shop/orders/:order_no/recover": {
		parameterHelp:        map[string]string{"order_no": "填写需要找回的商城订单号。", "email": "填写下单时预留的邮箱地址。"},
		responseDescriptions: map[string]string{"message": "统一的找回受理提示", "recovery_id": "本次找回申请的短期代次标识"},
		responseHelp:         map[string]string{"message": "无论订单或邮箱是否匹配，接口均返回相同的 202 受理响应。", "recovery_id": "仅在当前浏览器内存中配合验证码提交，不应写入 URL、日志或持久化存储。"},
	},
	"/api/shop/orders/email-access": {
		parameterHelp:        map[string]string{"shop_key": apiDocsShopKeyParameterDescription, "app_id": apiDocsShopAppIDParameterDescription, "email": "填写下单时使用的邮箱地址。", "query_password": "填写订单查询密码。"},
		responseDescriptions: map[string]string{"orders": "当前商城中已授权的最近订单列表", "orders.order_no": "商城订单号", "orders.status": "订单支付状态", "orders.created_at": "订单创建时间", "orders.total_amount_minor": "订单规范整数金额", "orders.currency": "订单币种", "orders.order_token": "该订单的短期访问令牌", "orders.expires_at": "短期访问令牌到期时间"},
		responseHelp:         map[string]string{"orders": "最多返回五笔；每笔订单都已通过邮箱和查询密码校验。", "orders.order_no": "仅用于选择订单并构造详情页路径。", "orders.order_token": "仅通过 Authorization Bearer 传递，不应写入 URL 或日志；未选择订单前只保留在当前页面内存。", "orders.total_amount_minor": "使用整数最小货币单位，前端展示时再换算。", "orders.expires_at": "令牌到期后需重新使用邮箱和查询密码授权。"},
	},
	"/api/shop/orders/:order_no/reset-query-password": {
		parameterHelp:        map[string]string{"order_no": "填写找回申请对应的商城订单号。", "recovery_id": "填写 recover 接口返回的代次标识。", "code": "填写邮件中的一次性六位验证码。", "password": "填写新的 8-64 Unicode 标量查询密码。"},
		responseDescriptions: map[string]string{"message": "查询密码更新结果"},
		responseHelp:         map[string]string{"message": "成功后所有旧订单访问会话都会被撤销，需用新密码重新授权。"},
	},
	"/api/shop/orders/:order_no": {
		parameterHelp:        map[string]string{"order_no": "填写创建订单接口返回的商城订单号。"},
		responseDescriptions: map[string]string{"order_no": "商城订单号", "status": "订单支付状态", "total_amount": "订单实际支付金额", "total_amount_minor": "订单规范整数金额", "payment_method": "实际支付渠道", "product_name": "购买商品名称", "fulfillment_status": "订单履约状态", "notifications": "按业务事件记录当前一代通知状态", apiDocsOrderNotificationDeliveryPath: "订单交付通知状态", apiDocsOrderNotificationRefundPath: "订单退款结果通知状态", "notification_status": "交付通知兼容状态", "card": "仅在已授权且履约成功时返回的卡密摘要", "card.id": "卡密标识", "card.code": "卡密内容", "card.usage_type": "卡密使用类型", "card.type": "卡密权益类型", "card.time_value": "时长权益秒数", "card.points_value": "点数权益数量", "card.is_permanent": "是否为永久权益", "card.is_unlimited_points": "是否为无限点数权益", "card.unbind_quota": "换绑权益次数", "card.status": apiDocsCurrentCardStatusDescription, "card.expires_at": "卡密过期时间", "card_code": "已履约卡密的兼容展示字段", "card_status": apiDocsCurrentCardStatusDescription, "card_expires_at": "卡密过期时间", "card_usage_type": "卡密使用类型", "created_at": "订单创建时间", "paid_at": "支付成功时间"},
		responseHelp:         map[string]string{"order_no": "用于确认当前轮询或详情页对应的订单。", "status": "根据状态决定继续支付、展示成功或提示订单关闭；不要仅以 paid_at 判断。", "total_amount": "服务端记录的订单金额，供支付结果页展示和对账。", "total_amount_minor": "支付与退款边界使用的规范整数金额。", "payment_method": "服务端最终采用的支付渠道代码。", "product_name": "用于支付完成页展示购买内容。", "fulfillment_status": "paid 不等于已发货，必须等待 delivered/completed。", "notifications": "delivery 与 refund 分别表示最新一代交付/退款邮件任务，不混用 recovery。", apiDocsOrderNotificationDeliveryPath: "订单交付通知的当前状态。", apiDocsOrderNotificationRefundPath: "订单退款结果通知的当前状态。", "notification_status": "兼容交付通知轮询；新客户端优先读取 notifications.delivery。", "card": "只在有效订单 Token、履约成功且卡密已关联时出现；响应禁止缓存。", "card.id": "卡密标识，仅在有效授权后返回。", "card.code": "卡密内容，仅在有效授权且履约成功后返回。", "card.usage_type": "卡密使用类型。", "card.type": "卡密权益类型。", "card.time_value": "时长权益秒数。", "card.points_value": "点数权益数量。", "card.is_permanent": "是否为永久权益。", "card.is_unlimited_points": "是否为无限点数权益。", "card.unbind_quota": "换绑权益次数。", "card.status": "卡密当前状态。", "card.expires_at": "卡密过期时间。", "card_code": "兼容旧客户端的卡密内容字段，仅在有效授权且履约成功后返回。", "card_status": "兼容旧客户端的卡密状态字段。", "card_expires_at": "兼容旧客户端的卡密过期时间字段。", "card_usage_type": "兼容旧客户端的卡密使用类型字段。", "created_at": "订单创建的服务端时间。", "paid_at": "仅支付成功后有值，采用服务端时间。"},
	},
	"/api/v1/cloud/configs": {
		responseDescriptions: map[string]string{"items": "符合筛选条件的云配置项", apiDocsCloudConfigItemsKeyPath: "配置键名", "items.value": "配置原始值", apiDocsItemsTypePath: "配置值类型", "items.version": "配置修订版本", apiDocsItemsStatusPath: "配置启用状态"},
		responseHelp:         map[string]string{"total": "符合应用、状态和关键字筛选的配置总数。", "items": "用于配置管理列表；客户端实际读取时只会获得启用项。", apiDocsCloudConfigItemsKeyPath: "同一应用内的启用配置键唯一，客户端按此键获取配置。", "items.value": "后台保存的原始文本，客户端接口会依 type 转换类型。", apiDocsItemsTypePath: "决定客户端读取接口如何转换 value，例如 string、number、boolean 或 json。", "items.version": "每次更新递增，可用于审计配置变更和缓存失效。", apiDocsItemsStatusPath: "inactive 配置不会通过客户端配置接口下发。"},
	},
	"/api/v1/cloud/configs/reconciliation-cases": {
		responseDescriptions: map[string]string{"items": "待处理的历史重复配置键", apiDocsCloudConfigItemsKeyPath: "冲突配置键", "items.config_ids": "可选配置 ID，逗号分隔", apiDocsItemsStatusPath: "对账状态"},
		responseHelp:         map[string]string{"items": "迁移发现历史重复启用键时生成；管理员需从 config_ids 中选择一项处理。", apiDocsCloudConfigItemsKeyPath: "同一应用内被隔离的历史重复键。", "items.config_ids": "仅可提交其中一个 ID 到结案接口。", apiDocsItemsStatusPath: "pending 表示尚未选择恢复下发的配置。"},
	},
	"/api/v1/cloud/configs/reconciliation-cases/resolve": {
		responseDescriptions: map[string]string{"id": "已启用的配置 ID", "key": "配置键名", "value": "已选配置原始值", "version": "处理后配置修订版本", "status": "启用状态"},
		responseHelp:         map[string]string{"id": "必须属于指定应用和待处理对账项。", "key": "处理后该键恢复唯一客户端可见值。", "value": "返回管理员显式确认后被启用的原始值。", "version": "处理会递增选中配置的版本。", "status": "成功后固定为 active。"},
	},
	"/api/v1/cloud/configs/stats": {
		responseHelp: map[string]string{"total": "当前应用范围内的配置总数。", "active": "会向客户端下发的启用配置数量。", "inactive": "保留在后台但不会向客户端下发的配置数量。"},
	},
	"/api/v1/cloud/functions": {
		responseDescriptions: map[string]string{"items": "符合筛选条件的云函数列表", "items.code": "函数源码", "items.runtime": "函数运行时", "items.timeout": "单次执行超时秒数", "items.trigger_type": "触发类型", "items.trigger_config": "触发器配置", "items.invoke_count": "累计调用次数", "items.last_invoked_at": "最近调用时间", "items.avg_duration": "平均执行耗时"},
		responseHelp:         map[string]string{"total": "符合应用和状态筛选的云函数总数。", "items": "列表中的代码和触发配置来自后台保存值，展示时应注意敏感业务逻辑。", "items.code": "函数入口为 main(params)；修改前应先验证兼容性。", "items.runtime": "当前生产运行时以 javascript/js 为主，决定代码语法和可用能力。", "items.timeout": "单位为秒，超过后服务端会中止本次执行。", "items.trigger_type": "当前固定为 manual，仅由受认证的管理员手动运行。", "items.trigger_config": "当前必须为空；系统不提供 HTTP、事件或计划触发配置。", "items.invoke_count": "累计成功或尝试执行次数，用于运营统计。", "items.last_invoked_at": "最近一次执行的服务端时间，未执行时为空。", "items.avg_duration": "平均耗时，单位为毫秒，可用于观察性能回归。"},
	},
	"/api/v1/cloud/functions/reconciliation-cases": {
		responseDescriptions: map[string]string{"items": "历史自动触发配置停用后待管理员处理的对账项", "items.cloud_function_id": "对应云函数 ID", "items.original_trigger_type": "迁移前的触发类型", "items.original_trigger_config": "迁移前保留的触发配置快照", apiDocsReconciliationReasonPath: "停用原因", apiDocsItemsStatusPath: "当前对账状态"},
		responseHelp:         map[string]string{"items": "仅返回当前管理员和应用范围内 status=pending 的历史对账项；这些函数已被规范化为 inactive/manual，接口不会执行函数。", "items.original_trigger_config": "仅供管理员审查迁移前配置，不代表当前仍支持该触发能力。", apiDocsItemsStatusPath: "pending 表示尚未明确恢复为手动运行；管理员确认后可通过云函数状态操作启用。"},
	},
	"/api/v1/cloud/functions/:id/run": {
		parameterHelp:        map[string]string{"id": "填写要调试执行的云函数 ID；服务端会校验该函数属于当前管理范围。", "params": "传入 main(params) 的 JSON 对象；序列化后最大 32768 bytes。"},
		responseDescriptions: map[string]string{"result": "函数返回结果", "duration": "本次执行耗时", "timestamp": "本次执行时间", "code": "执行失败代码", "error": "执行失败详情"},
		responseHelp:         map[string]string{"success": "为 true 时 result 才代表函数正常返回；false 时优先查看 code 和 error。", "result": "保持函数返回的 JSON 结构，仅用于调试展示，不保证稳定契约。", "duration": "本次执行耗时字符串，可用于判断是否接近 timeout。", "timestamp": "服务端记录的执行时间。", "code": "失败时返回稳定错误码，例如并发限制；可据此决定是否重试。", "error": "失败时返回可读原因，不应直接暴露给终端用户。"},
	},
	"/api/v1/cloud/pushes": {
		responseDescriptions: map[string]string{"items": "云推送任务列表", "items.data": "推送附加业务数据", "items.target_type": "推送目标类型", "items.target_value": "推送目标值", "items.failure_reason": "失败原因代码", "items.scheduled_at": "计划发送时间", apiDocsItemsTotalCountPath: "目标总数", "items.success_count": "可拉取数", "items.fail_count": "投递失败数", "items.read_count": "已读数"},
		responseHelp:         map[string]string{"total": "符合筛选条件的推送任务总数。", "items": "用于后台任务列表；状态转换和投递统计以服务端记录为准。", "items.data": "通常为 JSON 字符串，客户端仅在对应推送类型需要时解析。", "items.target_type": "仅支持 all、user、device，决定 target_value 的解释方式。", "items.target_value": "多个目标通常使用逗号分隔；all 类型必须为空。", "items.failure_reason": "failed 状态的非敏感失败原因代码，例如 unsupported_target_type。", "items.scheduled_at": "非空表示定时发送时间；为空的 pending 任务可立即发送。", "items.sent_at": "任务实际开始或完成发送的服务端时间。", apiDocsItemsTotalCountPath: "本次下发命中的目标数，用作成功率分母。", "items.success_count": "服务端已匹配、可供客户端拉取的目标数；不代表设备已收到。", "items.fail_count": "投递失败数，可作为重试决策参考。", "items.read_count": "客户端已读回执数，不等同于客户端接收确认。"},
	},
	"/api/v1/cloud/pushes/:id/send": {
		parameterHelp: map[string]string{"id": "填写待发送状态的云推送任务 ID；非待发送任务会被服务端拒绝。"},
		responseHelp:  map[string]string{"target_count": "本次实际匹配的目标数量，不代表所有目标都已成功送达。"},
	},
	"/api/v1/cloud/storage": {
		responseDescriptions: map[string]string{"items": "云文件索引列表", "items.path": "存储相对路径", "items.url": "文件访问地址", "items.size": "文件大小", "items.hash": "文件校验哈希", "items.category": "文件分类", "items.is_public": "是否允许公开访问", "items.download_count": "累计下载次数"},
		responseHelp:         map[string]string{"total": "符合应用、分类和关键字筛选的文件总数。", "items": "列表反映已同步的文件索引；实际文件异常时可运行同步接口修复。", "items.path": "内部存储路径，用于管理和同步，不应直接暴露为下载链接。", "items.url": "可供前端访问的文件地址；非公开文件仍应遵循访问控制。", "items.size": "单位为字节，用于容量统计和下载提示。", "items.hash": "用于校验文件完整性，不是访问凭据。", "items.category": "image、document、video、audio 或 other，用于列表筛选和展示。", "items.is_public": "为 true 时可直接公开访问；为 false 时必须走受控访问流程。", "items.download_count": "累计下载统计，不保证实时精确。"},
	},
	"/api/v1/cloud/storage/sync": {
		responseHelp: map[string]string{"success": "为 true 表示目录扫描及索引同步已完成。", "synced_at": "本次同步完成的服务端时间。", "files_added": "扫描后新增的索引记录数。", "files_removed": "扫描后移除的失效索引记录数。"},
	},
	"/api/v1/market/products": {
		responseDescriptions: map[string]string{"items": "商品管理列表", "items.original_price": "商品原价", apiDocsItemsTimeValuePath: "购买后增加时长", apiDocsItemsPointsValuePath: "购买后增加点数", apiDocsItemsIsPermanentPath: apiDocsPermanentTimeEntitlementDescription, "items.card_usage_type": "生成卡密用途", "items.unbind_quota": "换绑卡可用次数", "items.stock": "可售库存", "items.sold": "累计销量", "items.max_quantity_per_order": apiDocsMaxQuantityPerOrderDescription},
		responseHelp:         map[string]string{"total": "符合应用、状态、类型和关键字筛选的商品总数。", "items": "后台商品列表；公开商城仅展示 active 且可售商品。", apiDocsItemsTypePath: "time、points 或 combo，决定支付成功后的权益发放方式。", "items.price": "当前后台销售价，单位由应用货币设置决定。", "items.original_price": "用于展示划线价，不参与最终支付结算。", apiDocsItemsTimeValuePath: "时长权益数值；永久商品固定为 0。", apiDocsItemsPointsValuePath: "点数权益数值。", apiDocsItemsIsPermanentPath: "仅 time 商品可为 true；为 true 表示永久时长权益。", "items.stock": "-1 表示无限库存；0 表示已售罄或不可继续下单。", "items.sold": "累计完成销售数量，用于运营统计。", "items.max_quantity_per_order": "正数限制同一订单可购买的最大数量；默认 1。"},
	},
	"/api/v1/market/orders": {
		responseDescriptions: map[string]string{"items": "销售订单列表", apiDocsItemsUnitPricePath: "订单商品单价", apiDocsItemsTotalAmountPath: "订单实付金额", "items.discount_amount": "订单优惠金额", apiDocsItemsIsPermanentPath: "订单权益快照是否为永久时长", "items.payment_no": "三方支付流水号", "items.delivered_at": "发货时间", apiDocsItemsCompletedAtPath: "完成时间", "items.refunded_at": "退款时间", "items.cancelled_at": "取消时间", apiDocsItemsSourcePath: "订单来源", apiDocsItemsAdminRemarkPath: "管理员备注", "items.is_shop_order": "是否为受控商城订单", "items.fulfillment": "商城卡密发货状态", "items.fulfillment.status": "发货任务状态", "items.fulfillment.review_reason": "需要人工复核的原因", "items.fulfillment.card_id": "已发放的卡密记录 ID", "items.fulfillment.delivered_at": "卡密发放完成时间", "items.receipt": "商城付款收据状态", "items.receipt.status": "付款收据当前状态", "items.notifications": "商城订单通知投递状态", "items.notifications.delivery": "发货通知投递状态", "items.notifications.refund": "退款通知投递状态"},
		responseHelp:         map[string]string{"total": "符合筛选条件的订单总数。", "items": "用于订单管理列表；金额、状态和时间均以服务端为准。", apiDocsItemsUnitPricePath: "下单时采用的商品单价，后续商品调价不会回写历史订单。", apiDocsItemsTotalAmountPath: "订单最终应收或已收金额，不应由前端重新计算。", "items.discount_amount": "促销、优惠代码等带来的减免金额。", apiDocsItemsIsPermanentPath: "为 true 时为永久时长商品的下单快照，展示层应优先显示永久。", "items.payment_no": "支付渠道返回的流水号，用于对账和问题排查。", apiDocsItemsStatusPath: "订单状态机当前状态；退款相关状态只能由退款申请、渠道结算或人工对账流程写入。", "items.delivered_at": "订单权益或商品已发放的服务端时间。", apiDocsItemsCompletedAtPath: "订单完成闭环的服务端时间。", "items.refunded_at": "退款成功的服务端时间。", "items.cancelled_at": "订单取消的服务端时间。", apiDocsItemsSourcePath: "标识订单来自公开商城、管理端或其他业务来源。", apiDocsItemsAdminRemarkPath: "仅供管理人员内部备注，不会下发给购买用户。", "items.is_shop_order": "为 true 时可使用商城专用的收据、发货和通知运营操作。", "items.fulfillment": "仅商城订单提供；普通订单不返回此字段。", "items.fulfillment.status": "pending、processing、delivered、failed 或 manual_review。", "items.fulfillment.review_reason": "仅人工复核时返回，不包含卡密或购买凭据。", "items.fulfillment.card_id": "用于定位已发放卡密；卡密明文必须走受审计的查看接口。", "items.fulfillment.delivered_at": "服务端确认卡密已发放的时间。", "items.receipt": "仅商城订单提供，表示付款证据的本地处理状态。", "items.receipt.status": "pending、verified、rejected 或 manual_review。", "items.notifications": "以 delivery 和 refund 为键，值为最近一次通知投递状态。", "items.notifications.delivery": "订单发货完成通知的投递状态。", "items.notifications.refund": "退款成功或失败通知的投递状态。"},
	},
	apiDocsMarketOrderDetailPath: {
		responseDescriptions: map[string]string{"is_shop_order": "是否为受控商城订单", "fulfillment": "商城卡密发货状态", "fulfillment.status": "发货任务状态", "fulfillment.review_reason": "需要人工复核的原因", "fulfillment.card_id": "已发放的卡密记录 ID", "fulfillment.delivered_at": "卡密发放完成时间", "receipt": "商城付款收据状态", "receipt.status": "付款收据当前状态", "notifications": "商城订单通知投递状态", apiDocsOrderNotificationDeliveryPath: "发货通知投递状态", apiDocsOrderNotificationRefundPath: "退款通知投递状态"},
		responseHelp:         map[string]string{"is_shop_order": "为 true 时可使用商城专用的收据、发货和通知运营操作。", "fulfillment": "仅商城订单提供；普通订单不返回此字段。", "fulfillment.status": "pending、processing、delivered、failed 或 manual_review。", "fulfillment.review_reason": "仅人工复核时返回，不包含卡密或购买凭据。", "fulfillment.card_id": "用于定位已发放卡密；卡密明文必须走受审计的查看接口。", "fulfillment.delivered_at": "服务端确认卡密已发放的时间。", "receipt": "仅商城订单提供，表示付款证据的本地处理状态。", "receipt.status": "pending、verified、rejected 或 manual_review。", "notifications": "以 delivery 和 refund 为键，值为最近一次通知投递状态。", apiDocsOrderNotificationDeliveryPath: "订单发货完成通知的投递状态。", apiDocsOrderNotificationRefundPath: "退款成功或失败通知的投递状态。"},
	},
	"/api/v1/market/orders/:id/receipt/reconcile": {
		responseDescriptions: map[string]string{"result": "支付渠道核对结果", "result.order_no": "核对的订单号", "result.local_status": "核对前本地订单状态"},
		responseHelp:         map[string]string{"result": "由支付渠道查询结果驱动，不接受管理员提交的支付结论。", "result.order_no": "用于确认本次核对的订单，不是付款凭据。", "result.local_status": "核对开始时本地保存的订单状态；最终结果以服务端后续状态变更为准。"},
	},
	"/api/v1/market/orders/:id/notifications/resend": {
		responseDescriptions: map[string]string{"delivery": "新建的商城订单通知投递任务", "delivery.event_type": "通知事件类型", "delivery.status": "投递任务初始状态"},
		responseHelp:         map[string]string{"delivery": "每次重发创建独立的投递代和邮件标识，不会重用旧任务。", "delivery.event_type": "只允许发货、退款成功或退款失败通知。", "delivery.status": "pending 表示等待通知调度器发送。"},
	},
	"/api/v1/market/orders/:id/refund": {
		responseDescriptions: map[string]string{"message": "退款申请结果", "refund": "新建的退款记录", apiDocsRefundStatusPath: "退款记录状态"},
		responseHelp:         map[string]string{"message": "表示退款申请已进入受控流程，不代表渠道已经完成退款。", "refund": "与订单关联的唯一退款记录。", apiDocsRefundStatusPath: "pending 表示等待渠道处理。"},
	},
	"/api/v1/market/orders/:id/refund/reconcile": {
		responseDescriptions: map[string]string{"message": "退款对账结果", "refund": "完成对账的退款记录", apiDocsRefundStatusPath: "退款记录状态"},
		responseHelp:         map[string]string{"message": "表示外部结算证据已被管理员记录并完成订单状态转换。", "refund": "已记录外部参考的退款记录。", apiDocsRefundStatusPath: "success 表示人工对账已完成。"},
	},
	"/api/v1/payment/channels": {
		responseDescriptions: map[string]string{"items": "支付渠道列表", apiDocsItemsConfigPath: "支付渠道配置", "items.fee_rate": "费率", "items.fixed_fee": "固定手续费", "items.min_amount": "单笔最小金额", "items.max_amount": "单笔最大金额", "items.health_status": "渠道健康状态", "items.last_health_check": "最近健康检查时间", "items.health_message": "健康检查说明", "items.latency_ms": "渠道延迟", apiDocsItemsTotalAmountPath: "渠道累计交易金额", apiDocsItemsTotalCountPath: "渠道累计交易笔数"},
		responseHelp:         map[string]string{"total": "符合状态和类型筛选的渠道总数。", "items": "用于后台支付渠道管理；公开商城只使用启用且健康的渠道。", apiDocsItemsConfigPath: "配置可能包含脱敏凭据；展示和日志中不得还原或泄露敏感字段。", "items.fee_rate": "按比例收取的通道费率，需与 fixed_fee 一并参与成本评估。", "items.fixed_fee": "每笔固定手续费，可能为 0。", "items.min_amount": "低于该金额的订单不能选择该渠道。", "items.max_amount": "0 表示不限制；正数表示单笔金额上限。", "items.health_status": "healthy 才表示最近检查可用；仍以实际下单结果为准。", "items.last_health_check": "最近一次服务端健康探测时间。", "items.health_message": "最近健康检查的可读结果，仅用于后台诊断。", "items.latency_ms": "最近探测耗时，单位为毫秒。", apiDocsItemsTotalAmountPath: "通过该渠道累计处理的订单金额。", apiDocsItemsTotalCountPath: "通过该渠道累计处理的订单笔数。"},
	},
	"/api/v1/payment/channels/reconciliation-cases": {
		responseDescriptions: map[string]string{"items": "支付渠道待对账项列表", "items.id": "对账项 ID", "items.order_id": "待对账订单 ID", apiDocsItemsOrderNoPath: "待对账订单号", "items.app_id": "订单所属应用 ID", "items.payment_method": "订单历史支付方式代码", apiDocsReconciliationReasonPath: "需要人工确认的原因", apiDocsItemsStatusPath: "当前对账状态", "items.created_at": "对账项创建时间", "items.updated_at": "对账项更新时间"},
		responseHelp:         map[string]string{"items": "仅返回当前管理员可管理范围内仍处于 pending 状态的历史订单。", "items.id": "用于后续定位该条历史对账记录。", "items.order_id": "解析接口使用的订单主键。", apiDocsItemsOrderNoPath: "面向后台展示和人工核对的订单号。", "items.app_id": "用于确认订单所属应用及管理员权限范围。", "items.payment_method": "历史订单保存的渠道代码，可能对应多个候选渠道。", apiDocsReconciliationReasonPath: "说明无法安全自动确定渠道归属的原因。", apiDocsItemsStatusPath: "pending 表示尚未完成渠道归属确认。", "items.created_at": "服务端创建待对账记录的时间。", "items.updated_at": "服务端最后更新待对账记录的时间。"},
	},
	"/api/v1/payment/channels/reconciliation-cases/resolve": {
		responseDescriptions: map[string]string{"message": "支付渠道对账结果"},
		responseHelp:         map[string]string{"message": "表示历史订单已绑定所选启用渠道并完成对账。"},
	},
	"/api/v1/payment/channels/:id/test": {
		responseHelp: map[string]string{"success": "为 true 表示本次配置校验和连通性测试成功。", "channel_name": "被测试渠道的展示名称。", "channel_type": "被测试渠道类型。", "channel_code": "被测试渠道的稳定代码。", "latency_ms": "本次探测耗时，单位为毫秒。", "tested_at": "服务端完成测试的时间。"},
	},
	"/api/v1/payment/channels/:id/certs": {
		responseDescriptions: map[string]string{"certs": "平台证书列表", "certs.serial_no": "证书序列号", "certs.effective_at": "证书生效时间", "certs.expire_at": "证书到期时间", "certs.is_expired": "证书是否过期", "certs.days_until_expiry": "距到期天数", "has_valid_cert": "是否存在有效证书"},
		responseHelp:         map[string]string{"channel_id": "证书所属支付渠道 ID。", "channel_name": "证书所属支付渠道名称。", "certs": "微信支付等需要平台证书的渠道返回证书项；其他渠道可为空。", "certs.serial_no": "用于与支付平台证书或告警信息对应。", "certs.effective_at": "证书开始生效的服务端时间。", "certs.expire_at": "证书失效时间，应在到期前刷新。", "certs.is_expired": "为 true 时该证书不能继续用于有效签名校验。", "certs.days_until_expiry": "用于提前展示证书续期告警。", "has_valid_cert": "为 false 时支付渠道应视为不可安全使用。"},
	},
	"/api/v1/promotions": {
		responseDescriptions: map[string]string{"items": "促销活动列表", "items.discount_type": "优惠计算方式", "items.discount_value": "优惠数值", "items.gift_time": "赠送时长", "items.gift_points": "赠送点数", "items.min_purchase": "最低消费额", "items.max_usage_total": "总使用上限", "items.max_usage_user": "单用户使用上限", "items.apply_to_products": "适用商品范围", "items.apply_to_users": "适用用户范围", "items.usage_count": "已使用次数", "items.total_saving": "累计优惠金额"},
		responseHelp:         map[string]string{"total": "符合筛选条件的活动总数。", "items": "用于后台活动列表；公开商城仍会在创建订单时重新校验适用性。", "items.discount_type": "percent 或 fixed，决定 discount_value 是比例还是固定金额。", "items.discount_value": "仅 discount 类型活动使用；具体解释由 discount_type 决定。", "items.gift_time": "gift 类型活动赠送的时长权益，单位由应用计费规则定义。", "items.gift_points": "gift 类型活动赠送的点数权益。", "items.min_purchase": "订单金额达到该值后才可应用活动。", "items.max_usage_total": "0 通常表示不限总次数；正数表示活动累计使用上限。", "items.max_usage_user": "0 通常表示不限个人次数；正数表示单用户使用上限。", "items.apply_to_products": "JSON 字符串的商品 ID 范围，客户端或订单服务按其限制适用商品。", "items.apply_to_users": "all、new、vip 等用户范围，决定活动可见和可用人群。", "items.start_at": "活动开始的服务端时间，未到开始时间不能使用。", "items.end_at": "活动结束的服务端时间，到期后不能使用。", "items.usage_count": "已经成功应用活动的次数。", "items.total_saving": "活动累计带来的优惠金额，用于运营分析。"},
	},
	"/api/v1/agents": {
		responseDescriptions: map[string]string{"items": "代理商列表", "items.discount_rate": "代理折扣率", "items.balance": "代理余额", "items.total_sales": "累计销售额", "items.total_orders": "累计订单数", "items.commission_rate": "佣金率", "items.authorized_apps": "已授权应用列表", "items.last_active_at": "最近活跃时间"},
		responseHelp:         map[string]string{"total": "符合状态、等级和关键字筛选的代理商总数。", "items": "用于代理管理列表；余额和授权范围应以本次返回为准。", "items.discount_rate": "以百分比表达的代理进货折扣，例如 85 表示按标价的 85% 结算。", "items.balance": "代理可用于供货等业务的当前金额余额。", "items.total_sales": "代理累计销售金额，用于经营统计。", "items.total_orders": "代理累计订单数量。", "items.commission_rate": "以百分比表达的佣金结算比例。", "items.authorized_apps": "代理可经营的应用 ID 集合，供货操作必须在此范围内。", "items.last_active_at": "代理最近一次活跃的服务端时间。"},
	},
	"/api/v1/agents/ledger": {
		responseDescriptions: map[string]string{"items": "代理余额流水", "items.log_id": "流水记录标识", "items.money_change": "本次金额变动", "items.before_money": "变动前金额", "items.after_money": "变动后金额", "items.related_type": "关联业务类型", "items.related_id": "关联业务记录标识"},
		responseHelp:         map[string]string{"total": "符合筛选条件的代理流水总数。", "items": "按时间返回的余额变更记录，用于对账而不是修改余额。", "items.money_change": "正数表示入账，负数表示扣减；金额精度以服务端结算规则为准。", "items.before_money": "本次流水写入前的代理余额快照。", "items.after_money": "本次流水写入后的代理余额快照，应满足 before_money + money_change。", "items.related_type": "说明流水由供货订单、充值、补偿或管理调整等何种业务产生。", "items.related_id": "关联业务记录 ID，可用于跳转至对应详情。", "items.remark": "创建流水时记录的业务备注，仅供内部核对。"},
	},
	"/api/v1/agents/:id/recharge": {
		parameterHelp: map[string]string{"id": "填写要充值的代理商 ID。", "amount": "填写大于 0 的充值金额。", "remark": "可选内部充值备注，用于余额流水审计。"},
		responseHelp:  map[string]string{"old_balance": "充值写入前的代理余额。", "amount": "本次成功入账金额。", "new_balance": "充值后的代理余额，应等于 old_balance 加 amount。"},
	},
	"/api/v1/agents/supply": {
		responseDescriptions: map[string]string{"items": "代理供货订单列表", apiDocsItemsOrderNoPath: "供货订单号", "items.card_usage_type": "冻结的卡密用途", "items.unbind_quota": "冻结的换绑次数", "items.snapshot_status": "制卡快照状态", "items.snapshot_source": "制卡快照来源", "items.quantity": "供货数量", apiDocsItemsUnitPricePath: "供货单价", "items.total_price": "供货总价", "items.cards": "本次生成或交付的卡密", apiDocsItemsCompletedAtPath: "完成时间", apiDocsItemsAdminRemarkPath: "管理员备注"},
		responseHelp:         map[string]string{"total": "符合筛选条件的供货订单总数。", "items": "用于供货管理列表；卡密内容仅应向具备权限的管理人员展示。", apiDocsItemsOrderNoPath: "供货业务的稳定编号，可用于与代理流水和审计记录关联。", "items.quantity": "本次请求或订单中的卡密数量。", apiDocsItemsUnitPricePath: "代理实际结算单价，不一定等于公开商品售价。", "items.total_price": "本订单向代理扣除或结算的总金额。", apiDocsItemsStatusPath: "pending、processing、completed 或 failed，决定是否允许重试、删除或查看卡密。", "items.cards": "completed 后返回的卡密集合；属于敏感信息，不应写入前端长期日志。", apiDocsItemsCompletedAtPath: "供货完成并生成卡密的服务端时间。", apiDocsItemsAdminRemarkPath: "仅供内部处理备注，不会提供给代理端。"},
	},
	"/api/v1/agents/supply/:id/snapshot": {
		responseDescriptions: map[string]string{"id": "供货订单标识", "order_no": "供货订单号", "snapshot_status": "制卡快照状态", "snapshot_source": "制卡快照来源"},
		responseHelp:         map[string]string{"id": "用于后续处理该供货订单。", "order_no": "可用于与代理余额流水和审计记录关联。", "snapshot_status": "ready 表示已可按冻结权益制卡；manual_review 表示仍需人工处理。", "snapshot_source": "admin_product 表示本次由管理员选择商品补全快照。"},
	},
	"/api/v1/agents/audit": {
		responseDescriptions: map[string]string{"items": "代理提卡审计记录", "items.card_id": "卡密记录标识", "items.card_code": "卡密值", "items.supply_order_id": "关联供货订单标识", "items.supply_order": "关联供货订单号", "items.fetch_time": "提卡时间", "items.use_time": "使用时间", "items.use_user": "使用卡密的用户"},
		responseHelp:         map[string]string{"total": "符合筛选条件的代理审计记录总数。", "items": "一条记录表示代理取得的一张卡密及后续实际使用状态。", "items.card_id": "卡密内部主键，用于审计关联。", "items.card_code": "原始卡密值，属于敏感信息，界面展示和导出均应遵循权限控制。", "items.supply_order_id": "关联供货订单的内部 ID。", "items.supply_order": "关联供货订单号，便于运营人员查找。", "items.fetch_time": "卡密被提取或交付给代理的服务端时间。", "items.use_time": "卡密实际完成使用的服务端时间；未使用时为空。", "items.use_user": "实际消耗该卡密的终端用户名；未使用时为空。", apiDocsItemsStatusPath: "unused、used 或 expired，反映卡密当前审计状态。"},
	},
	"/api/v1/sessions": {
		responseDescriptions: map[string]string{"items": "客户端会话列表", "items.last_heartbeat_at": apiDocsLastHeartbeatDescription, apiDocsItemsStatusPath: "会话在线状态"},
		responseHelp:         map[string]string{"total": "符合应用、在线状态和关键字筛选的会话总数。", "items": "用于会话监控；强制下线时使用 items.id 调用踢出接口。", "items.device_id": "当前会话绑定的设备标识。", "items.device_info": "客户端上报的设备环境描述。", "items.ip": "会话最近请求来源 IP，用于排查异常登录。", "items.user_agent": "会话最近请求的客户端标识。", "items.last_heartbeat_at": "最后一次有效心跳时间，可据此判断会话是否已经失活。", apiDocsItemsStatusPath: "online 表示当前在线；离线历史会话可能仍保留供审计。"},
	},
	"/api/v1/logs/operation": {
		responseDescriptions: map[string]string{"items": "后台操作审计日志", "items.log_id": "操作日志标识", "items.module": "业务模块", "items.action": "操作动作", "items.target_id": "操作对象标识", "items.detail": "操作详情", "items.success": apiDocsOperationSuccessDescription, "items.error": "失败原因"},
		responseHelp:         map[string]string{"total": "符合筛选条件的后台操作日志总数。", "items": "按时间记录后台写操作及其结果，不能用于重放操作。", "items.module": "稳定模块枚举，如 agent、market 或 system。", "items.action": "稳定动作枚举，如 create、update、delete。", "items.target_id": "被操作对象的 ID，可用于跳转到业务详情。", "items.detail": "服务端记录的脱敏业务摘要，便于人工审计。", "items.success": "为 false 时应结合 error 分析失败，不表示请求一定没有副作用。", "items.error": "操作失败时的诊断信息；不应包含凭据或敏感配置。"},
	},
	"/api/v1/logs/script-errors": {
		responseDescriptions: map[string]string{"items": "客户端脚本错误日志", "items.level": "错误级别", "items.error_code": "客户端错误代码", "items.stack": "错误堆栈", "items.file_name": "错误文件名", "items.line_no": "错误行号", "items.column_no": "错误列号", "items.extra_data": "附加诊断数据"},
		responseHelp:         map[string]string{"total": "符合筛选条件的客户端错误日志总数。", "items": "来自客户端主动上报，用于排查问题，不等同于服务端异常。", "items.level": "debug、info、warn、error 或 fatal，决定告警和排查优先级。", "items.error_code": "客户端内部稳定错误码，可用于聚合同类问题。", "items.stack": "原始异常堆栈，内容可能很长且应避免直接暴露给终端用户。", "items.file_name": "出错脚本或文件名。", "items.line_no": "从 1 开始的报错行号。", "items.column_no": "从 1 开始的报错列号。", "items.extra_data": "客户端附带的 JSON 或文本上下文，应按敏感数据策略查看。"},
	},
	"/api/v1/logs/activation": {
		responseDescriptions: map[string]string{"items": "卡密激活日志", "items.card_id": "卡密标识", "items.card_code": "已使用卡密", "items.card_type": "卡密类型", apiDocsItemsTimeValuePath: "本次增加时长", apiDocsItemsPointsValuePath: "本次增加点数", apiDocsItemsBeforeTimePath: "激活前时长", apiDocsItemsAfterTimePath: "激活后时长", apiDocsItemsBeforePointsPath: "激活前点数", apiDocsItemsAfterPointsPath: "激活后点数", apiDocsItemsSourcePath: "激活来源"},
		responseHelp:         map[string]string{"total": "符合筛选条件的激活日志总数。", "items": "记录卡密实际生效并写入用户权益的一次操作。", "items.card_code": "已激活卡密，属于敏感信息，展示时应遵循审计权限。", apiDocsItemsTimeValuePath: "本次因激活增加的时长权益。", apiDocsItemsPointsValuePath: "本次因激活增加的点数权益。", apiDocsItemsBeforeTimePath: "写入激活前的用户时长余额。", apiDocsItemsAfterTimePath: "写入激活后的用户时长余额。", apiDocsItemsBeforePointsPath: "写入激活前的用户点数余额。", apiDocsItemsAfterPointsPath: "写入激活后的用户点数余额。", apiDocsItemsSourcePath: "client、admin 或 agent 等来源，说明由哪个业务流程触发。"},
	},
	"/api/v1/logs/balance": {
		responseDescriptions: map[string]string{"items": "用户余额变动日志", "items.time_change": "时长变动", "items.points_change": "点数变动", "items.money_change": "金额变动", apiDocsItemsBeforeTimePath: "变动前时长", apiDocsItemsAfterTimePath: "变动后时长", apiDocsItemsBeforePointsPath: "变动前点数", apiDocsItemsAfterPointsPath: "变动后点数", "items.before_money": "变动前金额", "items.after_money": "变动后金额", "items.related_type": "关联业务类型", "items.related_id": "关联业务标识"},
		responseHelp:         map[string]string{"total": "符合筛选条件的余额变动记录总数。", "items": "每条记录描述一次已完成的余额写入，适用于对账而非再次执行。", "items.time_change": "正数增加时长、负数扣减时长。", "items.points_change": "正数增加点数、负数扣减点数。", "items.money_change": "金额维度变动，通常用于代理或结算业务。", apiDocsItemsBeforeTimePath: "变动前的时长余额快照。", apiDocsItemsAfterTimePath: "变动后的时长余额快照。", apiDocsItemsBeforePointsPath: "变动前的点数余额快照。", apiDocsItemsAfterPointsPath: "变动后的点数余额快照。", "items.before_money": "变动前的金额余额快照。", "items.after_money": "变动后的金额余额快照。", "items.related_type": "说明由订单、充值、扣减、补偿等何种业务产生。", "items.related_id": "关联业务记录的 ID，可用于追溯来源。"},
	},
	"/api/v1/logs/unbind": {
		responseDescriptions: map[string]string{"items": "设备解绑记录", "items.unbind_log_id": "解绑记录标识", "items.old_device_id": "原绑定设备", "items.new_device_id": "申请绑定的新设备", "items.method": "解绑方式", "items.processed_at": "处理时间", "items.processed_by": "处理人", "items.cost": "解绑成本"},
		responseHelp:         map[string]string{"total": "符合筛选条件的解绑记录总数。", "items": "用于审批与追溯换机行为；批准后会影响用户当前绑定设备。", "items.old_device_id": "申请前绑定的设备标识。", "items.new_device_id": "申请更换后希望绑定的新设备标识。", "items.method": "admin、user、card 或 balance 等解绑方式，决定成本和审批路径。", apiDocsItemsStatusPath: "pending 时可审批或拒绝；已处理记录不应再次审批。", "items.processed_at": "审批或拒绝完成的服务端时间。", "items.processed_by": "实际处理该申请的管理人员标识或名称。", "items.cost": "本次解绑实际消耗的余额或卡密成本。"},
	},
	"/api/v1/announcements": {
		responseDescriptions: map[string]string{"items": "公告管理列表", "items.priority": "展示优先级", "items.pinned": "是否置顶", "items.target_users": "投放用户范围", "items.target_version": "投放版本范围", "items.view_count": "累计阅读数", "items.trigger_type": "展示触发方式", "items.trigger_value": "触发条件值", "items.idle_minutes": "空闲触发分钟数"},
		responseHelp:         map[string]string{"total": "符合应用、状态和类型筛选的公告总数。", "items": "用于后台管理；客户端接口会进一步按有效期和投放规则过滤。", "items.priority": "数值越大展示优先级越高。", apiDocsItemsStatusPath: "draft 不对客户端可见，published 可投放，archived 不再投放。", "items.pinned": "为 true 时客户端应在同类公告中优先展示。", "items.target_users": "all、online、vip 或其他策略范围，决定可投放用户集合。", "items.target_version": "非空时仅向匹配的客户端版本投放。", "items.view_count": "客户端已读回执累计值，仅供运营统计。", "items.trigger_type": "login、idle、days 等展示时机。", "items.trigger_value": "与 trigger_type 搭配的阈值或延迟值。", "items.idle_minutes": "仅 idle 触发模式使用，达到该空闲分钟数后才可展示。"},
	},
	"/api/v1/announcements/tasks": {
		responseDescriptions: map[string]string{"scheduled_at": "计划发送时间", "progress": "发送进度", "sent_count": "已发送数量", "read_count": "已读数量", "fail_reason": "失败原因"},
		responseHelp:         map[string]string{"scheduled_at": "到达该服务端时间后任务才可执行。", "status": "pending、paused、sending、completed 或 failed，决定任务是否可重试或立即发送。", "progress": "任务进度百分比或处理进度值，具体以任务类型实现为准。", "sent_count": "已成功发送的目标数量。", "read_count": "收到客户端已读回执的数量，不代表发送成功数。", "fail_reason": "任务失败时的可读诊断信息，用于后台排查。"},
	},
	"/api/v1/announcements/tasks/:id/send": {
		responseHelp: map[string]string{"target_count": "本次立即发送匹配的目标数量，不等同于最终送达或阅读数量。"},
	},
	"/api/v1/system/security": {
		// #nosec G101 -- API documentation describes redacted security configuration fields, never secrets.
		responseDescriptions: map[string]string{"jwt": "JWT 配置状态", "jwt.secret_preview": "JWT 密钥脱敏预览", "jwt.access_token_expire": "访问令牌有效期", "jwt.refresh_token_expire": "刷新令牌有效期", "captcha": "验证码与锁定策略", "captcha.registration_ip_daily_limit": "每 IP 每日成功注册上限", "challenges": "验证场景能力配置"},
		// #nosec G101 -- API documentation describes redacted security configuration fields, never secrets.
		responseHelp: map[string]string{"jwt": "仅返回状态和脱敏信息；真实 JWT 密钥不会通过接口下发。", "jwt.secret_preview": "只用于确认当前密钥已配置，不能用于签名或恢复真实密钥。", "jwt.access_token_expire": "单位为秒，访问令牌超过该时长后失效。", "jwt.refresh_token_expire": "单位为秒，刷新令牌超过该时长后失效。", "captcha": "控制图形验证码、失败锁定与注册上限策略，修改后影响登录和注册安全。", "captcha.lock_enabled": "为 true 时连续失败会按各窗口规则锁定请求。", "captcha.registration_ip_daily_limit": "单个 IP 当日成功注册的最大次数；0 表示不限制。", "challenges": "控制邮件、短信验证方式和启用的业务场景。", "challenges.scenes": "只有列出的场景可发起对应挑战验证。"},
	},
	"/api/v1/system/security/app-keys/reencrypt": {
		responseDescriptions: map[string]string{"dry_run": "是否为预检查", "total_apps": "应用总数", "checked_apps": "已检查应用数", "reencrypted_apps": "已重加密应用数", "skipped_apps": "跳过应用数", "total_fields": "待处理字段总数", "checked_fields": "已检查字段数", "reencrypted_fields": "已重加密字段数", "failed_fields": "失败字段数", "failures": "失败项"},
		responseHelp:         map[string]string{"dry_run": "为 true 时不会写回任何密文，仅报告可解密性检查结果。", "total_apps": "本次范围内待检查的应用总数。", "checked_apps": "已完成检查的应用数量。", "reencrypted_apps": "真正写回新密文的应用数量；dry-run 时固定为 0。", "skipped_apps": "无需处理或不满足执行条件而跳过的应用数量。", "total_fields": "本次涉及的敏感字段总数。", "checked_fields": "已完成可解密性检查的字段数量。", "reencrypted_fields": "真正重加密写回的字段数量。", "failed_fields": "检查或重加密失败的字段数量。", "failures": "失败字段和原因列表，执行前应先清空或解决其中的问题。"},
	},
	apiDocsSystemChangelogPath: {
		responseDescriptions: map[string]string{"stats": "全部更新日志统计", "stats.total": "更新日志版本总数", "stats.feature": "新功能变更总数", "stats.fix": "问题修复变更总数", "stats.improve": "性能优化变更总数"},
		responseHelp:         map[string]string{"stats": "基于全部更新日志计算，不受当前分页范围影响。", "stats.total": "等于所有历史更新日志的版本数量。", "stats.feature": "统计所有版本中 type 为 feature 的变更项。", "stats.fix": "统计所有版本中 type 为 fix 的变更项。", "stats.improve": "统计所有版本中 type 为 improve 的变更项。"},
	},
	"/api/v1/system/webhooks": {
		responseDescriptions: map[string]string{"items": "网络钩子渠道列表", "items.provider": "通知提供商", "items.min_level": "最低通知级别", "items.event_types": "订阅事件类型", apiDocsItemsConfigPath: "渠道配置", "items.sort_order": "展示排序"},
		responseHelp:         map[string]string{"total": "符合筛选条件的网络钩子渠道总数。", "items": "敏感配置已脱敏，读取后不应当作完整凭据回写。", "items.provider": "决定 config 的字段结构和实际投递协议。", "items.min_level": "低于该级别的事件不会投递至该渠道。", "items.event_types": "JSON 字符串的订阅事件列表，空或特定配置表示默认事件范围。", apiDocsItemsConfigPath: "敏感字段会以脱敏占位返回；更新时传回占位可保留原始密钥。", "items.sort_order": "用于后台渠道展示顺序和投递排序。"},
	},
	"/api/v1/system/webhooks/:id/test": {
		responseDescriptions: map[string]string{"status_code": "测试响应状态码", "request": "测试请求摘要", "response_body": "测试响应正文"},
		responseHelp:         map[string]string{"success": "为 true 表示本次测试投递成功；失败时结合 status_code 和 response_body 排查。", "status_code": "目标服务返回的 HTTP 状态码，网络错误时可能为空或为 0。", "request": "已脱敏的测试请求摘要，仅用于诊断投递目标和方法。", "response_body": "目标服务返回内容，可能包含敏感业务数据，不应直接向普通用户展示。"},
	},
	"/api/v1/system/webhook-deliveries": {
		responseDescriptions: map[string]string{"items": "网络钩子投递日志", "items.delivery_id": "投递记录标识", "items.attempts": "已尝试次数", "items.next_retry_at": "下次重试时间", "items.request_summary": "请求摘要", "items.response_status": "响应状态码", "items.response_body_excerpt": "响应正文摘要", "items.error_message": "错误信息"},
		responseHelp:         map[string]string{"total": "符合筛选条件的投递日志总数。", "items": "每条记录表示一次事件到指定渠道的投递生命周期。", "items.attempts": "已进行的投递尝试次数；超过重试策略后状态会变为最终失败。", "items.next_retry_at": "retrying 状态的下一次计划重试时间；无后续重试时为空。", "items.request_summary": "脱敏后的请求摘要，便于判断目标和方法。", "items.response_status": "目标服务的 HTTP 状态码。", "items.response_body_excerpt": "响应内容截断摘要，仅用于诊断。", "items.error_message": "网络、超时或服务端失败的可读原因。"},
	},
	"/api/v1/system/webhook-deliveries/:id/replay": {
		responseDescriptions: map[string]string{"delivery_id": "新建的重放投递记录标识", "status": "新投递记录状态", "attempts": "新投递记录已尝试次数"},
		responseHelp:         map[string]string{"delivery_id": "重放会保留原失败记录，并创建一条新的待投递记录。", "status": "新建记录初始为 pending。", "attempts": "新建记录从 0 次尝试开始。"},
	},
	"/api/v1/agents/audit/export": {
		responseDescriptions: map[string]string{"count": "本次实际导出记录数", "limit": "单次导出最大记录数", "truncated": "导出结果是否已截断", "records": "本次导出的代理审计记录", "records.card_code": "脱敏后的卡密标识", "records.agent_name": "提取卡密的代理商名称", "records.product_name": "关联商品名称", "records.fetch_time": "卡密提取时间", "records.status": "审计记录当前状态", "records.use_user": "卡密使用用户"},
		responseHelp:         map[string]string{"count": "等于 records 中实际返回的条数。", "limit": "固定为 10000；筛选结果超过此值时不会返回更多记录。", "truncated": "为 true 时仍有匹配记录未包含在本次导出中。", "records": "卡密字段已经脱敏，可直接用于 CSV 审计但不能用于充值或登录。", "records.card_code": "该值保留稳定前后缀，不能恢复或使用原始卡密。", "records.agent_name": "用于按代理商核查卡密发放记录。", "records.product_name": "用于识别该卡密对应的商品。", "records.fetch_time": "采用服务端格式化后的提取时间。", "records.status": "用于区分未使用、已使用或已过期记录。", "records.use_user": "未使用时为空字符串。"},
	},
	"/api/v1/compensations": {
		responseDescriptions: map[string]string{"items": "用户补偿记录", "items.record_id": "补偿记录标识", apiDocsItemsTimeValuePath: "补偿时长", apiDocsItemsPointsValuePath: "补偿点数", "items.processed_at": "处理时间", "items.operator_id": "处理人标识", "items.operator_name": "处理人名称"},
		responseHelp:         map[string]string{"total": "符合筛选条件的补偿记录总数。", "items": "pending 记录尚未影响用户余额，只有批准后才会写入权益。", apiDocsItemsTimeValuePath: "本次补偿的时长权益，实际单位由应用计费规则定义。", apiDocsItemsPointsValuePath: "本次补偿的点数权益。", apiDocsItemsStatusPath: "pending 可批准或拒绝；approved 已执行且不应重复批准。", "items.processed_at": "审批或拒绝完成的服务端时间。", "items.operator_id": "执行审批操作的后台账户标识。", "items.operator_name": "执行审批操作的后台账户显示名。"},
	},
	"/api/v1/sales": {
		responseDescriptions: map[string]string{"items": "销售流水", "items.order_type": "订单类型", "items.amount": "销售金额", "items.cost": "成本金额", "items.profit": "利润金额", "items.commission_rate": "佣金率", "items.commission": "佣金金额", "items.payment_channel": "支付渠道", "items.buyer_type": "购买方类型", "items.buyer_id": "购买方标识", "items.buyer_name": "购买方名称"},
		responseHelp:         map[string]string{"total": "符合筛选条件的销售流水总数。", "items": "用于收入与佣金分析；金额均为订单完成时的历史快照。", "items.order_type": "product、card、agent 等类型，决定商品和购买方的解释方式。", "items.amount": "本笔销售实际金额。", "items.cost": "本笔销售关联的成本金额。", "items.profit": "服务端计算的利润金额，通常为 amount 减 cost 及其他结算项。", "items.commission_rate": "按百分比表达的佣金率。", "items.commission": "本笔订单产生的佣金金额。", "items.payment_channel": "实际使用的支付渠道代码。", "items.buyer_type": "user、agent 或其他购买方类型。", "items.buyer_id": "购买方内部标识，用于关联用户或代理资料。", "items.buyer_name": "购买方展示名称。", apiDocsItemsStatusPath: "销售流水当前结算状态，完成状态才应计入正式收入统计。"},
	},
}

func applyEndpointDocumentation(path, endpointName, endpointDescription string, params, schema []gin.H) {
	documentation, ok := endpointDocumentationByPath[path]
	for _, param := range params {
		name, _ := param["name"].(string)
		if help, exists := documentation.parameterHelp[name]; ok && exists {
			param["help"] = help
			continue
		}
		description, _ := param["desc"].(string)
		param["help"] = fmt.Sprintf("%s接口中的请求字段：%s。", endpointName, description)
	}
	if ok {
		addResponseSchemaDescriptions(schema, documentation.responseDescriptions, documentation.responseHelp, "")
	}
	applyEndpointFieldConstraints(path, params, schema)
	applyContextualResponseHelp(schema, endpointName, endpointDescription, "")
}

func applyEndpointFieldConstraints(path string, params, schema []gin.H) {
	constraints := endpointFieldConstraintsByPath[path]
	for _, param := range params {
		name, _ := param["name"].(string)
		constraint, ok := constraints.parameters[name]
		if !ok {
			constraint, ok = defaultDocFieldConstraint(name)
		}
		if ok {
			param["constraint"] = constraint
		}
	}
	applyResponseFieldConstraints(schema, constraints.response, "")
	applyDefaultResponseFieldConstraints(schema)
}

func applyResponseFieldConstraints(fields []gin.H, constraints map[string]apiDocFieldConstraint, prefix string) {
	for _, field := range fields {
		name, _ := field["name"].(string)
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if constraint, ok := constraints[path]; ok {
			field["constraint"] = constraint
		}
		if children, ok := field["fields"].([]gin.H); ok {
			applyResponseFieldConstraints(children, constraints, path)
		}
	}
}

func applyDefaultResponseFieldConstraints(fields []gin.H) {
	for _, field := range fields {
		name, _ := field["name"].(string)
		if _, exists := field["constraint"]; !exists {
			if constraint, ok := defaultDocFieldConstraint(name); ok {
				field["constraint"] = constraint
			}
		}
		if children, ok := field["fields"].([]gin.H); ok {
			applyDefaultResponseFieldConstraints(children)
		}
	}
}

func defaultDocFieldConstraint(name string) (apiDocFieldConstraint, bool) {
	switch name {
	case "password", "old_password", "new_password":
		return apiDocFieldConstraint{Minimum: floatPointer(8), Maximum: floatPointer(16), Sensitive: true}, true
	case "token", "refresh_token", "reset_token", "X-Sign", "config_signature":
		return apiDocFieldConstraint{Sensitive: true}, true
	case "page":
		return apiDocFieldConstraint{Minimum: floatPointer(1)}, true
	case "page_size":
		return docRange(1, 100), true
	case "expires_in", "heartbeat_interval", "next_heartbeat", "verify_interval", "timeout", "access_token_expire", "refresh_token_expire", "locked_seconds", "cost_time":
		return apiDocFieldConstraint{Unit: "秒"}, true
	case "latency_ms", "avg_duration":
		return apiDocFieldConstraint{Unit: "毫秒"}, true
	case "server_time", "timestamp":
		return apiDocFieldConstraint{Format: "unix-seconds", Unit: "秒"}, true
	}
	return apiDocFieldConstraint{}, false
}

func applyContextualResponseHelp(fields []gin.H, endpointName, endpointDescription, prefix string) {
	for _, field := range fields {
		name, _ := field["name"].(string)
		fieldPath := name
		if prefix != "" {
			fieldPath = prefix + "." + name
		}

		help, _ := field["help"].(string)
		description, _ := field["desc"].(string)
		if strings.Contains(help, "字段路径：") {
			field["help"] = fmt.Sprintf("%s接口中的%s。%s", endpointName, description, endpointDescription)
		}
		if name == "data" && help == "字段内容由当前接口的业务场景定义。" {
			field["help"] = fmt.Sprintf("展开后读取%s接口的业务数据。%s", endpointName, endpointDescription)
		}

		if childFields, ok := field["fields"].([]gin.H); ok {
			applyContextualResponseHelp(childFields, endpointName, endpointDescription, fieldPath)
		}
	}
}

// BuildApiDocs 构建接口文档元数据。
func BuildApiDocs() gin.H {
	endpoint := docsEndpoint
	endpointWithSchema := docsEndpointWithResponseSchema
	schemaField := docsSchemaField
	mergeParams := mergeDocParams

	adminAuthHeader := []gin.H{
		{"name": "Authorization", "type": "header", "required": true, "desc": "管理员登录令牌，格式 Bearer <token>"},
	}
	appIDQueryParam := []gin.H{
		{"name": "app_id", "type": "query", "required": false, "desc": "按应用 ID 过滤"},
	}
	requiredAppIDQueryParam := []gin.H{
		{"name": "app_id", "type": "query", "required": true, "desc": "已授权的应用 ID"},
	}
	statusQueryParam := []gin.H{
		{"name": "status", "type": "query", "required": false, "desc": "按状态过滤，支持 active/inactive/pending/sent/cancelled/failed"},
	}
	typeQueryParam := []gin.H{
		{"name": "type", "type": "query", "required": false, "desc": "按类型过滤"},
	}
	levelQueryParam := []gin.H{
		{"name": "level", "type": "query", "required": false, "desc": "按等级过滤"},
	}
	methodQueryParam := []gin.H{
		{"name": "method", "type": "query", "required": false, "desc": "按方式过滤"},
	}
	moduleQueryParam := []gin.H{
		{"name": "module", "type": "query", "required": false, "desc": "按模块过滤"},
	}
	actionQueryParam := []gin.H{
		{"name": "action", "type": "query", "required": false, "desc": "按动作过滤"},
	}
	keywordQueryParam := []gin.H{
		{"name": "keyword", "type": "query", "required": false, "desc": "关键字搜索"},
	}
	categoryQueryParam := []gin.H{
		{"name": "category", "type": "query", "required": false, "desc": "按分类过滤，如 image/document/video/audio/other"},
	}
	pagingQueryParams := []gin.H{
		{"name": "page", "type": "query", "required": false, "desc": "页码，默认 1"},
		{"name": "page_size", "type": "query", "required": false, "desc": "每页数量，默认 20，最大 100"},
	}
	paymentMethodQueryParam := []gin.H{
		{"name": "payment_method", "type": "query", "required": false, "desc": "按支付方式过滤，如 alipay/wechat/balance/card"},
	}
	dateRangeQueryParams := []gin.H{
		{"name": "start_date", "type": "query", "required": false, "desc": "开始日期，格式 2006-01-02"},
		{"name": "end_date", "type": "query", "required": false, "desc": "结束日期，格式 2006-01-02"},
	}
	agentIDQueryParam := []gin.H{
		{"name": "agent_id", "type": "query", "required": false, "desc": "按代理商 ID 过滤"},
	}
	userIDBodyParam := []gin.H{
		{"name": "user_id", "type": "number", "required": true, "desc": "授权用户主键 ID"},
	}
	idPathParam := []gin.H{
		{"name": "id", "type": "path", "required": true, "desc": "资源 ID"},
	}

	// 客户端接口分组
	apiGroups := []gin.H{
		{
			"id":   "public",
			"name": "公共配置",
			"desc": "无需会话的应用配置、版本、公告与状态码映射接口",
			"endpoints": []gin.H{
				clientBootstrapEndpoint("GET", "/public/client/config", "获取客户端配置", "应用启动时获取加密、更新和运行配置", []gin.H{
					{"name": "X-App-ID", "type": "header", "required": true, "desc": "应用 ID"},
					{"name": "X-Timestamp", "type": "header", "required": true, "desc": "Unix 时间戳（秒）"},
					{"name": "X-Nonce", "type": "header", "required": true, "desc": "随机数，用于防重放"},
					{"name": "X-Device-ID", "type": "header", "required": true, "desc": "设备唯一标识"},
					{"name": "X-Version-ID", "type": "header", "required": true, "desc": "版本标识，如 v1.0.0"},
				}, `{"code":100,"message":"success","data":{"encryption_mode":"lightweight","consult_key":"","config_signature":"abc123","update_required":true,"force_update":false,"download_url":"https://example.com/client.zip","update_message":"发现新版本，建议更新","heartbeat_interval":60,"login_mode":"account","billing_mode":"time","system_announcements":[{"id":"ANN001","title":"维护通知","content":"今晚 23:00 维护","type":"popup"}]}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("encryption_mode", "string", true),
						schemaField("consult_key", "string", false),
						schemaField("config_signature", "string", false),
						schemaField("update_required", "boolean", true),
						schemaField("force_update", "boolean", true),
						schemaField("download_url", "string", false),
						schemaField("update_message", "string", false),
						schemaField("heartbeat_interval", "number", true),
						schemaField("login_mode", "string", true),
						schemaField("billing_mode", "string", true),
						schemaField("system_announcements", "array", false,
							schemaField("id", "string", true),
							schemaField("title", "string", true),
							schemaField("content", "string", true),
							schemaField("type", "string", true),
						),
					),
				}),
				clientVersionEndpoint("GET", "/client/version", "检查版本更新", "检查当前客户端是否需要升级，返回版本说明和下载地址", []gin.H{
					{"name": "version", "type": "query", "required": false, "desc": "当前版本号，如 1.2.3"},
					{"name": "version_code", "type": "query", "required": false, "desc": "当前版本代码"},
					{"name": "platform", "type": "query", "required": false, "desc": "平台标识，如 windows/android/ios"},
				}, `{"code":100,"data":{"has_update":true,"force_update":false,"version":"1.3.0","version_code":130,"title":"新版本发布","description":"修复若干问题","download_url":"https://example.com/client.zip","file_size":10485760,"file_hash":"sha256:xxx","published_at":"2026-04-21T10:00:00Z"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("has_update", "boolean", true),
						schemaField("force_update", "boolean", true),
						schemaField("version", "string", true),
						schemaField("version_code", "number", true),
						schemaField("title", "string", true),
						schemaField("description", "string", true),
						schemaField("download_url", "string", true),
						schemaField("file_size", "number", true),
						schemaField("file_hash", "string", true),
						schemaField("published_at", "string", true),
					),
				}),
				endpointWithSchema("GET", "/client/service/status", "获取服务状态", "客户端启动时检查服务是否可用、是否维护以及基础版本和心跳建议", false, []gin.H{}, `{"code":100,"data":{"available":true,"maintenance":false,"message":"服务可用","app_status":"active","server_time":1776736800,"heartbeat_interval":60,"version":"3.2.0","min_version":"1.0.0","force_update":false,"auth_capabilities_api":"/client/auth/capabilities","version_check_api":"/client/version"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("available", "boolean", true),
						schemaField("maintenance", "boolean", true),
						schemaField("message", "string", true),
						schemaField("app_status", "string", true),
						schemaField("server_time", "number", true),
						schemaField("heartbeat_interval", "number", true),
						schemaField("version", "string", true),
						schemaField("min_version", "string", true),
						schemaField("force_update", "boolean", true),
						schemaField("auth_capabilities_api", "string", true),
						schemaField("version_check_api", "string", true),
					),
				}),
				endpointWithSchema("GET", "/client/announcements", "获取公告列表", "获取当前应用已发布的客户端公告", false, []gin.H{}, `{"code":100,"data":[{"id":"ANN001","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z","app_id":"app_001","title":"系统更新通知","content":"今晚 23:00 进行维护","type":"popup","priority":10,"status":"published","published_at":"2026-04-21T10:00:00Z","expires_at":"2026-04-22T00:00:00Z","pinned":true,"target_users":"all","target_version":"","view_count":128,"trigger_type":"login","trigger_value":0,"idle_minutes":0,"category":"user","user_id":"admin_001"}]}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "array", true,
						schemaField("id", "string", true),
						schemaField("created_at", "string", true),
						schemaField("updated_at", "string", true),
						schemaField("app_id", "string", true),
						schemaField("title", "string", true),
						schemaField("content", "string", true),
						schemaField("type", "string", true),
						schemaField("priority", "number", true),
						schemaField("status", "string", true),
						schemaField("published_at", "string", false),
						schemaField("expires_at", "string", false),
						schemaField("pinned", "boolean", true),
						schemaField("target_users", "string", true),
						schemaField("target_version", "string", true),
						schemaField("view_count", "number", true),
						schemaField("trigger_type", "string", true),
						schemaField("trigger_value", "number", true),
						schemaField("idle_minutes", "number", true),
						schemaField("category", "string", true),
						schemaField("user_id", "string", true),
					),
				}),
				endpointWithSchema("POST", "/client/announcements/:id/read", "标记公告已读", "将当前登录用户对指定公告标记为已读，并累计公告阅读数", true, []gin.H{
					{"name": "id", "type": "path", "required": true, "desc": "公告 ID"},
				}, `{"code":100,"message":"操作成功","data":{"announcement_id":"ANN001","read":true,"confirmed":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("announcement_id", "string", true),
						schemaField("read", "boolean", true),
						schemaField("confirmed", "boolean", true),
					),
				}),
				endpointWithSchema("POST", "/client/announcements/:id/confirm", "确认重要公告", "将当前登录用户对指定公告标记为已读并确认", true, []gin.H{
					{"name": "id", "type": "path", "required": true, "desc": "公告 ID"},
				}, `{"code":100,"message":"操作成功","data":{"announcement_id":"ANN001","read":true,"confirmed":true}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("announcement_id", "string", true),
						schemaField("read", "boolean", true),
						schemaField("confirmed", "boolean", true),
					),
				}),
				endpoint("GET", "/client/error-mappings", "获取状态码映射", "获取当前应用对外状态码映射表，供客户端还原错误含义", false, []gin.H{}, `{"mappings":{"100":5342,"109":6451}}`),
				endpointWithSchema("POST", "/client/errors/report", "上报客户端错误", "上报客户端运行异常、脚本错误或崩溃信息，登录态可选附带 X-Session-Token 以关联用户", false, []gin.H{
					{"name": "level", "type": "string", "required": false, "desc": "错误级别，支持 debug/info/warn/error/fatal，默认 error"},
					{"name": "module", "type": "string", "required": false, "desc": "出错模块，如 script/runtime/network"},
					{"name": "error_code", "type": "string", "required": false, "desc": "客户端内部错误码"},
					{"name": "message", "type": "string", "required": true, "desc": "错误摘要"},
					{"name": "stack", "type": "string", "required": false, "desc": "错误堆栈"},
					{"name": "file_name", "type": "string", "required": false, "desc": "出错文件名"},
					{"name": "line_no", "type": "number", "required": false, "desc": "出错行号"},
					{"name": "column_no", "type": "number", "required": false, "desc": "出错列号"},
					{"name": "extra_data", "type": "string", "required": false, "desc": "额外上下文，建议传 JSON 字符串"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"上报成功","data":{"id":1}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("id", "number", true),
					),
				}),
			},
		},
		{
			"id":   "public-shop",
			"name": "公开商城",
			"desc": "公开销售页使用的商品、支付渠道、促销活动和订单查询接口",
			"endpoints": []gin.H{
				endpointWithSchema("GET", "/api/shop/precheck", "商城访问预检", "检查应用是否存在、是否启用以及是否开放商城购买", false, []gin.H{
					{"name": "app_id", "type": "query", "required": true, "desc": "应用 ID"},
				}, `{"exists":true,"active":true,"market_enabled":true,"promotion_enabled":true,"checkout_available":false}`, []gin.H{
					schemaField("exists", "boolean", true),
					schemaField("active", "boolean", true),
					schemaField("market_enabled", "boolean", true),
					schemaField("promotion_enabled", "boolean", true),
					schemaField("checkout_available", "boolean", true),
				}),
				endpointWithSchema("GET", "/api/shop/announcement", "获取商城公告", "获取指定商城当前启用的置顶公告及联系客服配置；未启用或无有效内容时返回 enabled=false 的空结构，不返回草稿内容", false, []gin.H{
					{"name": "shop_key", "type": "query", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "query", "required": false, "desc": apiDocsShopAppIDDescription},
				}, `{"enabled":true,"title":"店铺公告","content":"今晚 22:00 - 23:00 例行维护","contact_enabled":true,"contact_mode":"link","contact_label":"联系客服","contact_value":"https://example.com/support"}`, []gin.H{
					schemaField("enabled", "boolean", true),
					schemaField("title", "string", false),
					schemaField("content", "string", false),
					schemaField("contact_enabled", "boolean", true),
					schemaField("contact_mode", "string", false),
					schemaField("contact_label", "string", false),
					schemaField("contact_value", "string", false),
				}),
				endpointWithSchema("GET", "/api/shop/announcement/asset/:app_id/:filename", "获取商城公告客服图片", "读取上传模式的客服扫一扫图片（png/jpg/jpeg/webp），图片按应用目录隔离；供公告 contact_value 为本系统相对路径时展示", false, []gin.H{
					{"name": "app_id", "type": "path", "required": true, "desc": "商城所属应用 ID"},
					{"name": "filename", "type": "path", "required": true, "desc": "公告接口 contact_value 返回的图片文件名"},
				}, `{"content_type":"image/png","message":"PNG image binary"}`, []gin.H{
					schemaField("content_type", "string", true),
					schemaField("message", "string", true),
				}),
				endpointWithSchema("GET", "/api/shop/products", "获取商城商品", "获取指定应用当前上架商品，并返回已应用促销后的展示价格", false, []gin.H{
					{"name": "app_id", "type": "query", "required": true, "desc": "应用 ID"},
				}, `{"products":[{"id":"prod_001","name":"月卡","description":"30 天时长商品","type":"time","price":25.5,"original_price":30,"time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"card_usage_type":"login","unbind_quota":0,"stock":100,"sold":18,"sort_order":10,"max_quantity_per_order":1,"has_discount":true,"discount_rate":0.85,"promotion_id":"promo_001","display_amount_minor":2550,"currency":"CNY","quote_expires_at":"2026-05-01T00:00:00Z","checkout_available":false,"checkout_unavailable_code":"checkout_unavailable"}],"app_name":"示例应用","app_icon":"data:image/svg+xml;base64,...","total":1,"promotion_enabled":true,"checkout_available":false}`, []gin.H{
					schemaField("products", "array", true,
						schemaField("id", "string", true),
						schemaField("name", "string", true),
						schemaField("description", "string", true),
						schemaField("type", "string", true),
						schemaField("price", "number", true),
						schemaField("original_price", "number", true),
						schemaField("time_value", "number", true),
						schemaField("points_value", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("card_usage_type", "string", true),
						schemaField("unbind_quota", "number", true),
						schemaField("stock", "number", true),
						schemaField("sold", "number", true),
						schemaField("sort_order", "number", true),
						schemaField("max_quantity_per_order", "number", true),
						schemaField("has_discount", "boolean", true),
						schemaField("discount_rate", "number", true),
						schemaField("promotion_id", "string", true),
						schemaField("display_amount_minor", "number", true),
						schemaField("currency", "string", true),
						schemaField("quote_expires_at", "string", true),
						schemaField("checkout_available", "boolean", true),
						schemaField("checkout_unavailable_code", "string", false),
					),
					schemaField("app_name", "string", true),
					schemaField("app_icon", "string", true),
					schemaField("total", "number", true),
					schemaField("promotion_enabled", "boolean", true),
					schemaField("checkout_available", "boolean", true),
				}),
				endpointWithSchema("POST", "/api/shop/channels", "获取商城支付渠道", "按商品服务端报价或短期优惠报价凭据获取可用且健康的支付渠道", false, []gin.H{
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "product_id", "type": "string", "required": true, "desc": "用于计算服务端报价的商品 ID"},
					{"name": "quantity", "type": "number", "required": false, "desc": apiDocsShopQuantityDescription},
					{"name": "quote_token", "type": "string", "required": false, "desc": "quote 接口返回的短期优惠报价凭据；不得放入 URL"},
				}, `{"channels":[{"id":"pay_001","name":"微信支付","code":"wxpay","icon":"wechat","fee_rate":"0.60%","min_amount":"0.01","max_amount":"5000.00","daily_limit":"50000.00","health_status":"healthy","latency_ms":35}],"total":1}`, []gin.H{
					schemaField("channels", "array", true,
						schemaField("id", "string", true),
						schemaField("name", "string", true),
						schemaField("code", "string", true),
						schemaField("icon", "string", true),
						schemaField("fee_rate", "string", true),
						schemaField("min_amount", "string", true),
						schemaField("max_amount", "string", true),
						schemaField("daily_limit", "string", true),
						schemaField("health_status", "string", true),
						schemaField("latency_ms", "number", true),
					),
					schemaField("total", "number", true),
				}),
				endpointWithSchema("GET", "/api/shop/payment/channels/available", "获取可用支付渠道", "获取当前启用且健康的支付渠道列表；供商城结算页在提交商品报价前展示可选支付方式", false, []gin.H{}, `{"channels":[{"channel_id":"pay_001","channel_name":"微信支付","channel_code":"wxpay","status":"healthy","message":"","latency_ms":35,"last_check":"2026-04-21T10:00:00Z","is_available":true}],"total":1}`, []gin.H{
					schemaField("channels", "array", true,
						schemaField("channel_id", "string", true),
						schemaField("channel_name", "string", true),
						schemaField("channel_code", "string", true),
						schemaField("status", "string", true),
						schemaField("message", "string", true),
						schemaField("latency_ms", "number", true),
						schemaField("last_check", "string", true),
						schemaField("is_available", "boolean", true),
					),
					schemaField("total", "number", true),
				}),
				endpointWithSchema("GET", "/api/shop/promotions", "获取商城促销活动", "获取指定应用当前有效的公开促销活动", false, []gin.H{
					{"name": "app_id", "type": "query", "required": true, "desc": "应用 ID"},
				}, `{"promotions":[{"id":"promo_001","name":"首购优惠","description":"首次购买享 85 折","banner":"https://example.com/banner.png","type":"discount","discount_type":"percent","discount_value":15,"gift_time":0,"gift_points":0,"min_purchase":10,"end_at":"2026-05-01T00:00:00Z"}],"total":1}`, []gin.H{
					schemaField("promotions", "array", true,
						schemaField("id", "string", true),
						schemaField("name", "string", true),
						schemaField("description", "string", true),
						schemaField("banner", "string", true),
						schemaField("type", "string", true),
						schemaField("discount_type", "string", true),
						schemaField("discount_value", "number", true),
						schemaField("gift_time", "number", true),
						schemaField("gift_points", "number", true),
						schemaField("min_purchase", "number", true),
						schemaField("end_at", "string", true),
					),
					schemaField("total", "number", true),
				}),
				endpointWithSchema("POST", "/api/shop/quote", "校验商城优惠代码", "按商品、数量和优惠代码返回短期服务端报价；不接受或返回邮箱、密码等敏感字段。应用关闭优惠活动时返回 HTTP 403 和 code=promotion_disabled。", false, []gin.H{
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "product_id", "type": "string", "required": true, "desc": "商品 ID"},
					{"name": "promotion_code", "type": "string", "required": true, "desc": "游客输入的优惠代码；不得写入 URL 或日志"},
					{"name": "quantity", "type": "number", "required": false, "desc": apiDocsShopQuantityDescription},
				}, `{"promotion_id":"promo_001","quote_token":"opaque-short-lived-token","display_amount_minor":2550,"currency":"CNY","quote_expires_at":"2026-05-01T00:00:00Z","price":25.5,"original_price":30,"has_discount":true,"discount_rate":0.15}`, []gin.H{
					schemaField("promotion_id", "string", true),
					schemaField("quote_token", "string", true),
					schemaField("display_amount_minor", "number", true),
					schemaField("currency", "string", true),
					schemaField("quote_expires_at", "string", true),
					schemaField("price", "number", true),
					schemaField("original_price", "number", true),
					schemaField("has_discount", "boolean", true),
					schemaField("discount_rate", "number", true),
				}),
				endpointWithSchema("POST", "/api/shop/checkout-challenges", "获取商城下单验证码", "当商城下单返回需要验证挑战时，获取图形验证码及挑战 ID；受严格速率限制。应用关闭优惠活动时带优惠字段返回 HTTP 403 和 code=promotion_disabled。", false, []gin.H{
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "product_id", "type": "string", "required": true, "desc": "商品 ID"},
					{"name": "buyer_email", "type": "string", "required": true, "desc": apiDocsShopBuyerEmailDescription},
					{"name": "promotion_id", "type": "string", "required": false, "desc": apiDocsShopPromotionIDDescription},
					{"name": "promotion_code", "type": "string", "required": false, "desc": apiDocsShopPromotionCodeDescription},
					{"name": "display_amount_minor", "type": "number", "required": true, "desc": apiDocsShopQuotedAmountDescription},
					{"name": "quantity", "type": "number", "required": false, "desc": apiDocsShopQuantityDescription},
				}, `{"challenge_id":"uuid-string","image":"data:image/png;base64,...","expires_in":300}`, []gin.H{
					schemaField("challenge_id", "string", true),
					schemaField("image", "string", true),
					schemaField("expires_in", "number", true),
				}),
				endpointWithSchema("POST", "/api/shop/checkout-challenges/verify", "验证商城下单验证码", "提交验证码答案，校验通过后返回一次性下单放行凭证（checkout_pass）。应用关闭优惠活动时带优惠字段返回 HTTP 403 和 code=promotion_disabled。", false, []gin.H{
					{"name": "challenge_id", "type": "string", "required": true, "desc": "挑战 ID"},
					{"name": "answer", "type": "string", "required": true, "desc": "验证码答案"},
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "product_id", "type": "string", "required": false, "desc": "商品 ID"},
					{"name": "buyer_email", "type": "string", "required": false, "desc": apiDocsShopBuyerEmailDescription},
					{"name": "promotion_id", "type": "string", "required": false, "desc": apiDocsShopPromotionIDDescription},
					{"name": "promotion_code", "type": "string", "required": false, "desc": apiDocsShopPromotionCodeDescription},
					{"name": "display_amount_minor", "type": "number", "required": false, "desc": apiDocsShopQuotedAmountDescription},
					{"name": "quantity", "type": "number", "required": false, "desc": apiDocsShopQuantityDescription},
				}, `{"checkout_pass":"pass-token","expires_in":120}`, []gin.H{
					schemaField("checkout_pass", "string", true),
					schemaField("expires_in", "number", true),
				}),
				endpointWithSchema("POST", "/api/shop/orders", "创建商城订单", "按商品、收款渠道、游客邮箱和查询密码创建公开商城订单并发起支付。应用关闭优惠活动时带优惠字段返回 HTTP 403 和 code=promotion_disabled，且不创建订单或预留。", false, []gin.H{
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "product_id", "type": "string", "required": true, "desc": "商品 ID"},
					{"name": "payment_channel_id", "type": "string", "required": true, "desc": "收款渠道 ID"},
					{"name": "buyer_email", "type": "string", "required": true, "desc": apiDocsShopBuyerEmailDescription},
					{"name": "query_password", "type": "string", "required": true, "desc": apiDocsShopQueryPasswordDescription},
					{"name": "promotion_id", "type": "string", "required": false, "desc": apiDocsShopPromotionIDDescription},
					{"name": "promotion_code", "type": "string", "required": false, "desc": apiDocsShopPromotionCodeDescription},
					{"name": "display_amount_minor", "type": "number", "required": true, "desc": apiDocsShopQuotedAmountDescription},
					{"name": "quantity", "type": "number", "required": false, "desc": apiDocsShopQuantityDescription},
					{"name": "checkout_pass", "type": "string", "required": false, "desc": "下单放行凭证；在需要挑战且校验通过后必填"},
				}, `{"order_no":"ORD202604211000000001","shop_key":"demo-shop","order_token":"short-lived-token","order_token_expires_at":"2026-04-21T12:00:00Z","status":"pending","total_amount":"25.50","currency":"CNY","total_amount_minor":2550,"payment_init_status":"ready","pay_url":"https://pay.example.com/order/ORD202604211000000001","qr_code":"weixin://wxpay/bizpayurl?pr=abc","expires_at":"2026-04-21T10:30:00Z"}`, []gin.H{
					schemaField("order_no", "string", true),
					schemaField("shop_key", "string", true),
					schemaField("order_token", "string", true),
					schemaField("order_token_expires_at", "string", true),
					schemaField("status", "string", true),
					schemaField("total_amount", "string", true),
					schemaField("currency", "string", true),
					schemaField("total_amount_minor", "number", true),
					schemaField("payment_init_status", "string", true),
					schemaField("pay_url", "string", true),
					schemaField("qr_code", "string", true),
					schemaField("expires_at", "string", true),
				}),
				endpointWithSchema("POST", "/api/shop/orders/:order_no/access", "授权商城订单", "使用订单查询密码签发短期订单访问令牌", false, []gin.H{
					{"name": "order_no", "type": "path", "required": true, "desc": "订单号"},
					{"name": "query_password", "type": "string", "required": true, "desc": apiDocsShopQueryPasswordDescription},
				}, `{"order_no":"ORD202604211000000001","order_token":"short-lived-token","expires_at":"2026-04-21T10:00:00Z"}`, []gin.H{
					schemaField("order_no", "string", true),
					schemaField("order_token", "string", true),
					schemaField("expires_at", "string", true),
				}),
				endpointWithSchema("POST", "/api/shop/orders/email-access", "按邮箱授权商城订单", "使用邮箱地址和查询密码获取当前商城最近订单的短期访问令牌", false, []gin.H{
					{"name": "shop_key", "type": "string", "required": false, "desc": apiDocsShopKeyDescription},
					{"name": "app_id", "type": "string", "required": false, "desc": apiDocsShopAppIDDescription},
					{"name": "email", "type": "string", "required": true, "desc": "下单时使用的邮箱地址"},
					{"name": "query_password", "type": "string", "required": true, "desc": apiDocsShopQueryPasswordDescription},
				}, `{"orders":[{"order_no":"ORD202604211000000001","product_name":"月卡","data":"1 月","status":"pending","created_at":"2026-04-21 10:00:00","total_amount_minor":2550,"currency":"CNY","order_token":"short-lived-token","expires_at":"2026-04-21T10:00:00Z"}]}`, []gin.H{
					schemaField("orders", "array", true,
						schemaField("order_no", "string", true),
						schemaField("product_name", "string", true),
						schemaField("data", "string", true),
						schemaField("status", "string", true),
						schemaField("created_at", "string", true),
						schemaField("total_amount_minor", "number", true),
						schemaField("currency", "string", true),
						schemaField("order_token", "string", true),
						schemaField("expires_at", "string", true),
					),
				}),
				endpointWithSchema("POST", "/api/shop/orders/:order_no/recover", "申请找回商城订单", "使用订单号和预留邮箱申请一次性查询密码验证码；无论是否匹配均返回 202", false, []gin.H{
					{"name": "order_no", "type": "path", "required": true, "desc": "订单号"},
					{"name": "email", "type": "string", "required": true, "desc": "下单时预留邮箱"},
				}, `{"message":"如订单信息匹配，验证码将发送至预留邮箱。","recovery_id":"opaque-generation-id"}`, []gin.H{
					schemaField("message", "string", true),
					schemaField("recovery_id", "string", true),
				}),
				endpointWithSchema("POST", "/api/shop/orders/:order_no/reset-query-password", "重置商城订单查询密码", "验证找回验证码后更新查询密码并撤销全部旧订单会话", false, []gin.H{
					{"name": "order_no", "type": "path", "required": true, "desc": "订单号"},
					{"name": "recovery_id", "type": "string", "required": true, "desc": "找回申请返回的代次标识"},
					{"name": "code", "type": "string", "required": true, "desc": "邮箱验证码"},
					{"name": "password", "type": "string", "required": true, "desc": "新的订单查询密码"},
				}, `{"message":"查询密码已更新"}`, []gin.H{
					schemaField("message", "string", true),
				}),
				endpointWithSchema("GET", "/api/shop/orders/:order_no", "查询商城订单", "根据商城订单号查询支付状态和商品摘要", false, []gin.H{
					{"name": "order_no", "type": "path", "required": true, "desc": "订单号"},
				}, `{"order_no":"ORD202604211000000001","data":"1 月","status":"paid","total_amount":25.5,"currency":"CNY","total_amount_minor":2550,"payment_init_status":"ready","payment_method":"wxpay","product_name":"月卡","pay_url":"https://pay.example.com/order/ORD202604211000000001","qr_code":"weixin://wxpay/bizpayurl?pr=abc","created_at":"2026-04-21 10:00:00","paid_at":"2026-04-21 10:05:00","delivered_at":"2026-04-21 10:06:00","completed_at":"","expires_at":"2026-04-21T11:00:00Z","fulfillment_status":"delivered","notifications":{"delivery":"sent","refund":""},"notification_status":"sent","card_code":"masked-until-authorized","card_status":"unused","card_expires_at":"2026-05-21 10:05:00","card_usage_type":"login","card":{"id":"card_001","code":"masked-until-authorized","usage_type":"login","type":"month","time_value":2592000,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"unbind_quota":0,"status":"unused","expires_at":"2026-05-21 10:05:00"}}`, []gin.H{
					schemaField("order_no", "string", true),
					schemaField("data", "string", true),
					schemaField("status", "string", true),
					schemaField("total_amount", "number", true),
					schemaField("currency", "string", true),
					schemaField("total_amount_minor", "number", true),
					schemaField("payment_init_status", "string", true),
					schemaField("payment_method", "string", true),
					schemaField("product_name", "string", true),
					schemaField("pay_url", "string", false),
					schemaField("qr_code", "string", false),
					schemaField("created_at", "string", true),
					schemaField("paid_at", "string", true),
					schemaField("delivered_at", "string", true),
					schemaField("completed_at", "string", true),
					schemaField("expires_at", "string", true),
					schemaField("fulfillment_status", "string", true),
					schemaField("notifications", "object", true,
						schemaField("delivery", "string", false),
						schemaField("refund", "string", false),
					),
					schemaField("notification_status", "string", false),
					schemaField("card_code", "string", false),
					schemaField("card_status", "string", false),
					schemaField("card_expires_at", "string", false),
					schemaField("card_usage_type", "string", false),
					schemaField("card", "object", false,
						schemaField("id", "string", true),
						schemaField("code", "string", true),
						schemaField("usage_type", "string", true),
						schemaField("type", "string", true),
						schemaField("time_value", "number", true),
						schemaField("points_value", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("unbind_quota", "number", true),
						schemaField("status", "string", true),
						schemaField("expires_at", "string", true),
					),
				}),
			},
		},
		{
			"id":   "session",
			"name": "注册登录与会话",
			"desc": "用户注册、统一登录、会话验证和心跳保活接口",
			"endpoints": []gin.H{
				clientRegistrationEndpoint("POST", "/client/register", "用户注册", "注册新用户账号，支持邮箱/手机验证码场景校验", []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "password", "type": "string", "required": true, "desc": "登录密码，需满足账户密码规则"},
					{"name": "email", "type": "string", "required": false, "desc": "邮箱"},
					{"name": "phone", "type": "string", "required": false, "desc": "手机号"},
					{"name": "verification_code", "type": "string", "required": false, "desc": "验证码"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"注册成功","data":{"username":"test","balance_time":30,"balance_points":0,"is_permanent":false,"is_unlimited_points":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("username", "string", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
					),
				}),
				clientTrialLoginEndpoint("POST", "/client/trial-login", "试用登录", "创建一个试用账号并直接建立会话，适合无感体验流程", []gin.H{
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"试用登录成功","data":{"token":"session_xxx","user_id":"U10001","username":"trial_ab12cd34ef56","vip_level":1,"balance_time":30,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"heartbeat_interval":30,"trial_user":true,"announcements":[]}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("token", "string", true),
						schemaField("user_id", "string", true),
						schemaField("username", "string", true),
						schemaField("vip_level", "number", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("heartbeat_interval", "number", true),
						schemaField("trial_user", "boolean", true),
						schemaField("announcements", "array", true),
					),
				}),
				clientLoginEndpoint("POST", "/client/login", "统一登录", "统一登录入口，密码为空时按卡密登录，否则按账号密码登录", []gin.H{
					{"name": "authCode", "type": "string", "required": true, "desc": "账号模式为用户名，卡密模式为卡号"},
					{"name": "password", "type": "string", "required": false, "desc": "账号密码，卡密登录时留空"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
					{"name": "verification_code", "type": "string", "required": false, "desc": "登录验证码"},
					{"name": "captcha_id", "type": "string", "required": false, "desc": "图形验证码 ID，仅在返回 captcha_required 时提交"},
					{"name": "captcha", "type": "string", "required": false, "desc": "图形验证码答案，仅在返回 captcha_required 时提交"},
				}, `{"code":100,"message":"登录成功","data":{"token":"session_xxx","user_id":"U10001","username":"test","vip_level":1,"balance_time":30,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"heartbeat_interval":30,"announcements":[]}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("token", "string", true),
						schemaField("user_id", "string", true),
						schemaField("username", "string", true),
						schemaField("vip_level", "number", false),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("heartbeat_interval", "number", true),
						schemaField("announcements", "array", true),
					),
				}),
				clientEndpointWithResponseSchema("GET", "/client/captcha-config", "获取客户端图形验证码配置", "获取客户端图形验证码是否启用和复杂度。客户端请求参与应用认证与响应加密", false, []gin.H{}, `{"code":100,"message":"success","data":{"enabled":true,"complexity":"medium"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("enabled", "boolean", true),
						schemaField("complexity", "string", true),
					),
				}, addClientCaptchaConfigResponseDescriptions),
				clientEndpointWithResponseSchema("GET", "/client/captcha", "获取客户端图形验证码", "返回 captcha_id 和 base64 图片，账密登录返回 captcha_required 后提交 captcha_id 与 captcha", false, []gin.H{}, `{"code":100,"message":"success","data":{"captcha_id":"abc123","image":"data:image/png;base64,...","expires_in":300}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("captcha_id", "string", true),
						schemaField("image", "string", true),
						schemaField("expires_in", "number", true),
					),
				}, addClientCaptchaResponseDescriptions),
				clientEndpointWithResponseSchema("GET", "/client/verify", "验证会话", "验证当前会话是否有效并返回授权状态与余额信息", true, []gin.H{}, `{"code":100,"authorized":true,"data":{"user_id":"U10001","username":"test","vip_level":1,"balance_time":30,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"status":"active"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("authorized", "boolean", true),
					schemaField("data", "object", true,
						schemaField("user_id", "string", true),
						schemaField("username", "string", true),
						schemaField("vip_level", "number", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("status", "string", true),
					),
				}, addClientSessionVerificationResponseDescriptions),
				clientEndpointWithResponseSchema("GET", "/client/user", "获取用户信息", "获取当前登录用户详情", true, []gin.H{}, `{"code":100,"data":{"user_id":"U10001","username":"test","email":"test@example.com","vip_level":1,"balance_time":30,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"status":"active","device_id":"DEVICE001","login_count":12,"last_login_at":"2026-04-21T10:00:00Z","created_at":"2026-01-01T08:00:00Z"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("user_id", "string", true),
						schemaField("username", "string", true),
						schemaField("email", "string", true),
						schemaField("vip_level", "number", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("status", "string", true),
						schemaField("device_id", "string", true),
						schemaField("login_count", "number", true),
						schemaField("last_login_at", "string", true),
						schemaField("created_at", "string", true),
					),
				}, addClientUserProfileResponseDescriptions),
				clientEndpointWithResponseSchema("GET", "/client/license/status", "获取授权状态", "获取当前登录用户的授权、余额、设备、解绑和按心跳新鲜度统计的会话汇总状态", true, []gin.H{}, `{"code":100,"data":{"authorized":true,"expired":false,"user":{"user_id":"U10001","username":"test","email":"test@example.com","phone":"13800000000","vip_level":1,"status":"active","is_permanent":false,"is_unlimited_points":false,"created_at":"2026-01-01T08:00:00Z","last_login_at":"2026-04-21T10:00:00Z","last_login_ip":"127.0.0.1","login_count":12},"balance":{"billing_mode":"time","balance_time":43200,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"allow_expired_login":false,"renew_recommended":false},"device":{"bind_enabled":true,"device_id":"DEVICE001","unbind_quota":2,"unbind_count_today":1,"max_unbinds_daily":3,"last_unbind_at":"2026-04-21T09:00:00Z","allow_multi_instance":false,"allow_multi_device":false,"max_instances":1,"max_devices":1},"unbind":{"free_quota_available":true,"balance_available":true,"card_available":true,"cost_time":60,"cost_points":10},"session":{"current":{"session_id":"S10001","device_id":"DEVICE001","device_info":"Windows 11","ip":"127.0.0.1","status":"active","last_heartbeat_at":"2026-04-21T10:00:00Z","is_online":true},"online_count":1,"heartbeat_interval":60},"server_time":1776736800}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("authorized", "boolean", true),
						schemaField("expired", "boolean", true),
						schemaField("user", "object", true,
							schemaField("user_id", "string", true),
							schemaField("username", "string", true),
							schemaField("email", "string", true),
							schemaField("phone", "string", true),
							schemaField("vip_level", "number", true),
							schemaField("status", "string", true),
							schemaField("is_permanent", "boolean", true),
							schemaField("is_unlimited_points", "boolean", true),
							schemaField("created_at", "string", true),
							schemaField("last_login_at", "string", true),
							schemaField("last_login_ip", "string", true),
							schemaField("login_count", "number", true),
						),
						schemaField("balance", "object", true,
							schemaField("billing_mode", "string", true),
							schemaField("balance_time", "number", true),
							schemaField("balance_points", "number", true),
							schemaField("is_permanent", "boolean", true),
							schemaField("is_unlimited_points", "boolean", true),
							schemaField("allow_expired_login", "boolean", true),
							schemaField("renew_recommended", "boolean", true),
						),
						schemaField("device", "object", true,
							schemaField("bind_enabled", "boolean", true),
							schemaField("device_id", "string", true),
							schemaField("unbind_quota", "number", true),
							schemaField("unbind_count_today", "number", true),
							schemaField("max_unbinds_daily", "number", true),
							schemaField("last_unbind_at", "string", true),
							schemaField("allow_multi_instance", "boolean", true),
							schemaField("allow_multi_device", "boolean", true),
							schemaField("max_instances", "number", true),
							schemaField("max_devices", "number", true),
						),
						schemaField("unbind", "object", true,
							schemaField("free_quota_available", "boolean", true),
							schemaField("balance_available", "boolean", true),
							schemaField("card_available", "boolean", true),
							schemaField("cost_time", "number", true),
							schemaField("cost_points", "number", true),
						),
						schemaField("session", "object", true,
							schemaField("current", "object", true,
								schemaField("session_id", "string", true),
								schemaField("device_id", "string", true),
								schemaField("device_info", "string", true),
								schemaField("ip", "string", true),
								schemaField("status", "string", true),
								schemaField("last_heartbeat_at", "string", true),
								schemaField("is_online", "boolean", true),
							),
							schemaField("online_count", "number", true),
							schemaField("heartbeat_interval", "number", true),
						),
						schemaField("server_time", "number", true),
					),
				}, addClientLicenseStatusResponseDescriptions),
				clientEndpointWithResponseSchema("POST", "/client/heartbeat", "心跳保活", "成功时刷新在线状态并返回服务端时间、会话状态、下次心跳间隔和低频校验建议；HTTP 503 表示 SQLite 持久化背压，本次 liveness 未确认，客户端必须退避重试，不能将其当作会话续期成功", true, []gin.H{}, `{"code":100,"message":"ok","data":{"server_time":1776736800,"session_status":"online","next_heartbeat":60,"verify_interval":300,"access_decision_mode":"event_driven"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("server_time", "number", true),
						schemaField("session_status", "string", true),
						schemaField("next_heartbeat", "number", true),
						schemaField("verify_interval", "number", true),
						schemaField("access_decision_mode", "string", true),
					),
				}, addClientHeartbeatResponseDescriptions),
				clientEndpointWithResponseSchema("POST", "/client/access/decision", "获取授权决策", "返回当前会话对运行或功能调用的只读授权结论，不扣减余额", true, []gin.H{
					{"name": "action", "type": "string", "required": false, "desc": "授权动作，支持 run/feature，默认 run"},
					{"name": "feature_code", "type": "string", "required": false, "desc": "功能标识，action=feature 时必填"},
					{"name": "quantity", "type": "number", "required": false, "desc": "功能调用数量，默认 1"},
				}, `{"code":100,"message":"ok","data":{"allowed":true,"reason":"allowed","message":"允许访问","action":"run","billing_mode":"time","balance_time":30,"balance_points":100,"is_permanent":false,"is_unlimited_points":false,"session_status":"online","feature_code":"","quantity":1,"server_time":1776736800}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("allowed", "boolean", true),
						schemaField("reason", "string", true),
						schemaField("message", "string", true),
						schemaField("action", "string", true),
						schemaField("billing_mode", "string", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("session_status", "string", true),
						schemaField("feature_code", "string", true),
						schemaField("quantity", "number", true),
						schemaField("server_time", "number", true),
					),
				}, addClientAccessDecisionResponseDescriptions),
				endpointWithSchema("POST", "/client/logout", "退出登录", "补结算当前计时会话并注销会话令牌", true, []gin.H{}, `{"code":100,"message":"登出成功"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
			},
		},
		{
			"id":   "account",
			"name": "授权查询与账户操作",
			"desc": "授权查询、卡密充值、解绑和点数扣减等业务接口",
			"endpoints": []gin.H{
				clientEndpointWithResponseSchema("POST", "/client/account/check", "账号状态预检", "登录前检查账号是否存在、是否可登录、是否需要验证码或设备换绑；余额与等级需登录后获取", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "device_id", "type": "string", "required": false, "desc": "当前设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"data":{"exists":true,"can_login":false,"reason":"device_mismatch","message":"当前设备未绑定","next_action":"device_switch","user_id":"U10001","username":"test","status":"active","expired":false,"locked":false,"locked_seconds":0,"verification_required":true,"verification_available":true,"device":{"bind_enabled":true,"bound":true,"matched":false,"needs_switch":true,"switch_check_api":"/client/device/switch/check","switch_api":"/client/device/switch"}}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("exists", "boolean", true),
						schemaField("can_login", "boolean", true),
						schemaField("reason", "string", true),
						schemaField("message", "string", true),
						schemaField("next_action", "string", false),
						schemaField("user_id", "string", false),
						schemaField("username", "string", false),
						schemaField("status", "string", false),
						schemaField("expired", "boolean", false),
						schemaField("locked", "boolean", false),
						schemaField("locked_seconds", "number", false),
						schemaField("verification_required", "boolean", false),
						schemaField("verification_available", "boolean", false),
						schemaField("device", "object", false,
							schemaField("bind_enabled", "boolean", true),
							schemaField("bound", "boolean", true),
							schemaField("matched", "boolean", true),
							schemaField("needs_switch", "boolean", true),
							schemaField("switch_check_api", "string", true),
							schemaField("switch_api", "string", true),
						),
					),
				}, addClientAccountCheckResponseDescriptions),
				clientEndpointWithResponseSchema("POST", "/client/query/account", "账号授权查询", "按账号信息查询授权状态；余额与等级需登录后获取", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"查询成功","data":{"username":"test","status":"active","is_permanent":false,"is_unlimited_points":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("username", "string", true),
						schemaField("status", "string", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
					),
				}, addClientAccountQueryResponseDescriptions),
				clientEndpointWithResponseSchema("POST", "/client/card/check", "卡密状态预检", "登录、充值或换绑前检查卡密用途、状态和下一步动作；卡密面值需登录后获取", false, []gin.H{
					{"name": "card_code", "type": "string", "required": true, "desc": "卡密"},
					{"name": "device_id", "type": "string", "required": false, "desc": "当前设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"data":{"exists":true,"usable":true,"reason":"","status_text":"充值卡可用","next_action":"recharge","code":"ABCD****1234","type":"time","usage_type":"recharge","status":"unused","is_permanent":false,"is_unlimited_points":false,"can_login":false,"can_recharge":true,"can_unbind":false,"bound_user":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("exists", "boolean", true),
						schemaField("usable", "boolean", true),
						schemaField("reason", "string", true),
						schemaField("status_text", "string", true),
						schemaField("next_action", "string", false),
						schemaField("code", "string", false),
						schemaField("type", "string", false),
						schemaField("usage_type", "string", false),
						schemaField("status", "string", false),
						schemaField("is_permanent", "boolean", false),
						schemaField("is_unlimited_points", "boolean", false),
						schemaField("can_login", "boolean", false),
						schemaField("can_recharge", "boolean", false),
						schemaField("can_unbind", "boolean", false),
						schemaField("bound_user", "boolean", false),
					),
				}, addClientCardCheckResponseDescriptions),
				clientEndpointWithResponseSchema("POST", "/client/query/card", "卡密授权查询", "按卡密查询可充值状态；卡密面值需登录后获取", false, []gin.H{
					{"name": "card_code", "type": "string", "required": true, "desc": "卡密"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"查询成功","data":{"code":"ABCD****1234","type":"month","status":"unused","is_permanent":false,"is_unlimited_points":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("code", "string", true),
						schemaField("type", "string", true),
						schemaField("status", "string", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
					),
				}, addClientCardQueryResponseDescriptions),
				endpointWithSchema("POST", "/client/device/switch/check", "设备换绑检查", "登录前检查当前账号或已绑定卡密是否可以切换到新设备", false, []gin.H{
					{"name": "authCode", "type": "string", "required": true, "desc": "账号用户名或已绑定登录卡密"},
					{"name": "password", "type": "string", "required": false, "desc": "账号模式密码；卡密模式留空"},
					{"name": "unbind_card", "type": "string", "required": false, "desc": "解绑卡密，余额不足或达到日限制时使用"},
					{"name": "device_id", "type": "string", "required": true, "desc": "新设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"data":{"can_switch":true,"method":"free_quota","message":"可以使用免费换绑次数","need_unbind_card":false,"daily_limited":false,"free_quota":1,"cost_time":60,"cost_points":30,"balance_time":1200,"balance_points":100}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("can_switch", "boolean", true),
						schemaField("method", "string", true),
						schemaField("message", "string", false),
						schemaField("need_unbind_card", "boolean", false),
						schemaField("daily_limited", "boolean", false),
						schemaField("free_quota", "number", false),
						schemaField("cost_time", "number", false),
						schemaField("cost_points", "number", false),
						schemaField("balance_time", "number", false),
						schemaField("balance_points", "number", false),
					),
				}),
				endpointWithSchema("POST", "/client/device/switch", "登录前设备换绑", "设备不匹配且无法登录时，按免费额度、余额、解绑卡的顺序切换绑定设备", false, []gin.H{
					{"name": "authCode", "type": "string", "required": true, "desc": "账号用户名或已绑定登录卡密"},
					{"name": "password", "type": "string", "required": false, "desc": "账号模式密码；卡密模式留空"},
					{"name": "unbind_card", "type": "string", "required": false, "desc": "解绑卡密，余额不足或达到日限制时使用"},
					{"name": "device_id", "type": "string", "required": true, "desc": "新设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"设备换绑成功","data":{"method":"free_quota","device_id":"device_new","free_quota":1,"balance_time":1200,"balance_points":100}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("method", "string", true),
						schemaField("device_id", "string", false),
						schemaField("free_quota", "number", false),
						schemaField("balance_time", "number", false),
						schemaField("balance_points", "number", false),
					),
				}),
				endpointWithSchema("POST", "/client/recharge/preview", "充值前预估", "使用充值卡前预估增加内容和充值后的余额，不消耗卡密", true, []gin.H{
					{"name": "cardCode", "type": "string", "required": true, "desc": "充值卡密"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"data":{"can_recharge":true,"reason":"","message":"充值卡可用","card_id":"CARD001","code":"ABCD****1234","type":"time","usage_type":"single","status":"unused","added_time":43200,"added_points":0,"is_permanent":false,"is_unlimited_points":false,"before_time":1200,"before_points":100,"after_time":44400,"after_points":100,"expires_at":"2026-05-01T08:00:00Z","confirm_api":"/client/recharge"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("can_recharge", "boolean", true),
						schemaField("reason", "string", true),
						schemaField("message", "string", true),
						schemaField("card_id", "string", true),
						schemaField("code", "string", true),
						schemaField("type", "string", true),
						schemaField("usage_type", "string", true),
						schemaField("status", "string", true),
						schemaField("added_time", "number", true),
						schemaField("added_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("before_time", "number", true),
						schemaField("before_points", "number", true),
						schemaField("after_time", "number", true),
						schemaField("after_points", "number", true),
						schemaField("expires_at", "string", true),
						schemaField("confirm_api", "string", true),
					),
				}),
				endpointWithSchema("POST", "/client/recharge", "卡密充值", "使用充值卡为当前登录用户增加时长或点数", true, []gin.H{
					{"name": "cardCode", "type": "string", "required": true, "desc": "充值卡密"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"充值成功","data":{"added_time":30,"added_points":0,"balance_time":60,"balance_points":100,"is_permanent":false,"is_unlimited_points":false}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("added_time", "number", true),
						schemaField("added_points", "number", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
					),
				}),
				endpointWithSchema("POST", "/client/unbind", "解绑设备", "解绑当前登录设备并关闭当前账号的在线会话", true, []gin.H{}, `{"code":100,"message":"解绑成功"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
				endpointWithSchema("POST", "/client/deduct", "扣减点数", "扣减当前用户点数，适用于计次授权", true, []gin.H{
					{"name": "points", "type": "number", "required": true, "desc": "扣减点数"},
					{"name": "reason", "type": "string", "required": false, "desc": "扣点原因"},
				}, `{"code":100,"message":"扣点成功","data":{"deducted":10,"balance_time":30,"balance_points":90,"is_permanent":false,"is_unlimited_points":false,"heartbeat_interval":60}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("deducted", "number", true),
						schemaField("balance_time", "number", true),
						schemaField("balance_points", "number", true),
						schemaField("is_permanent", "boolean", true),
						schemaField("is_unlimited_points", "boolean", true),
						schemaField("heartbeat_interval", "number", true),
					),
				}),
			},
		},
		{
			"id":   "password",
			"name": "密码找回与改密",
			"desc": "密码重置、验证码发送、身份验证和改密接口",
			"endpoints": []gin.H{
				endpointWithSchema("GET", "/client/auth/capabilities", "获取登录能力", "获取应用登录、注册、验证码、设备绑定、换绑和试用能力配置", false, []gin.H{}, `{"code":100,"data":{"auth":{"login_modes":["account","card"],"account_login_enabled":true,"card_login_enabled":true,"register_enabled":true,"password_reset_enabled":true,"auth_methods":["email","sms"],"email_enabled":true,"sms_enabled":true},"captcha":{"enabled":true,"complexity":"medium","scenes":["register"]},"device":{"bind_enabled":true,"allow_multi_instance":false,"allow_multi_device":false,"max_instances":1,"max_devices":1},"unbind":{"free_quota_enabled":true,"balance_enabled":true,"card_enabled":true,"default_quota":3,"daily_limit":3,"cost_time":60,"cost_points":30},"trial":{"enabled":false,"trial_time":30,"trial_points":0,"card_type":"time"},"limits":{"heartbeat_interval":60,"reset_code_cooldown":60,"reset_code_daily_limit":5,"reset_daily_limit":3}}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("auth", "object", true,
							schemaField("login_modes", "array", true),
							schemaField("account_login_enabled", "boolean", true),
							schemaField("card_login_enabled", "boolean", true),
							schemaField("register_enabled", "boolean", true),
							schemaField("password_reset_enabled", "boolean", true),
							schemaField("auth_methods", "array", true),
							schemaField("email_enabled", "boolean", true),
							schemaField("sms_enabled", "boolean", true),
						),
						schemaField("captcha", "object", true,
							schemaField("enabled", "boolean", true),
							schemaField("complexity", "string", true),
							schemaField("scenes", "array", true),
						),
						schemaField("device", "object", true,
							schemaField("bind_enabled", "boolean", true),
							schemaField("allow_multi_instance", "boolean", true),
							schemaField("allow_multi_device", "boolean", true),
							schemaField("max_instances", "number", true),
							schemaField("max_devices", "number", true),
						),
						schemaField("unbind", "object", true,
							schemaField("free_quota_enabled", "boolean", true),
							schemaField("balance_enabled", "boolean", true),
							schemaField("card_enabled", "boolean", true),
							schemaField("default_quota", "number", true),
							schemaField("daily_limit", "number", true),
							schemaField("cost_time", "number", true),
							schemaField("cost_points", "number", true),
						),
						schemaField("trial", "object", true,
							schemaField("enabled", "boolean", true),
							schemaField("trial_time", "number", true),
							schemaField("trial_points", "number", true),
							schemaField("card_type", "string", true),
						),
						schemaField("limits", "object", true,
							schemaField("heartbeat_interval", "number", true),
							schemaField("reset_code_cooldown", "number", true),
							schemaField("reset_code_daily_limit", "number", true),
							schemaField("reset_daily_limit", "number", true),
						),
					),
				}),
				endpointWithSchema("GET", "/client/auth/methods", "获取认证方式", "获取应用支持的找回方式及频控配置", false, []gin.H{}, `{"code":100,"data":{"methods":[{"method":"email","label":"邮箱验证","description":"通过注册邮箱接收验证码"},{"method":"manual","label":"人工客服","description":"联系客服获取重置码"}],"rate_limits":{"code_cooldown":60,"daily_code_limit":10,"daily_reset_limit":5}}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("methods", "array", true,
							schemaField("method", "string", true),
							schemaField("label", "string", true),
							schemaField("description", "string", true),
						),
						schemaField("rate_limits", "object", true,
							schemaField("code_cooldown", "number", true),
							schemaField("daily_code_limit", "number", true),
							schemaField("daily_reset_limit", "number", true),
						),
					),
				}),
				endpointWithSchema("POST", "/client/send-code", "发送场景验证码", "按场景发送验证码，供注册、登录、改密等流程复用", false, []gin.H{
					{"name": "type", "type": "string", "required": true, "desc": "业务场景，如 register/login/reset_pwd/recharge"},
					{"name": "target", "type": "string", "required": true, "desc": "验证码接收目标，邮箱或手机号"},
				}, `{"code":100,"message":"验证码已发送","data":{"expires_in":600}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("expires_in", "number", true),
					),
				}),
				endpointWithSchema("POST", "/client/reset/request", "发起重置请求", "根据用户名查询可用找回方式", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
				}, `{"code":100,"data":{"user_id":"U10001","username":"test","methods":[{"method":"email","hint":"te***@mail.com","questions":["您母亲的姓名？"]},{"method":"security","questions":["您母亲的姓名？"]},{"method":"manual"}]}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("user_id", "string", true),
						schemaField("username", "string", true),
						schemaField("methods", "array", true,
							schemaField("method", "string", true),
							schemaField("hint", "string", false),
							schemaField("questions", "array", false),
						),
					),
				}),
				endpointWithSchema("POST", "/client/reset/send-code", "发送重置验证码", "向邮箱或手机发送密码重置验证码。邮箱方式使用系统通知配置中的 SMTP 通道真实发送；短信方式当前支持阿里云，模板变量需为 ${code}", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "method", "type": "string", "required": true, "desc": "验证方式，如 email/sms"},
				}, `{"code":100,"message":"验证码已发送","data":{"expires_in":600}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("expires_in", "number", true),
					),
				}),
				endpointWithSchema("POST", "/client/reset/verify", "验证找回身份", "验证验证码、密保、设备、卡密或人工重置码，成功后返回 reset_token", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "method", "type": "string", "required": true, "desc": "验证方式，如 email/sms/security/device/card/manual"},
					{"name": "code", "type": "string", "required": false, "desc": "验证码或人工重置码"},
					{"name": "answer1", "type": "string", "required": false, "desc": "密保答案 1"},
					{"name": "answer2", "type": "string", "required": false, "desc": "密保答案 2"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备 ID"},
					{"name": "card_code", "type": "string", "required": false, "desc": "卡密"},
				}, `{"code":100,"message":"验证成功","data":{"reset_token":"reset_xxx","expires_in":900}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("reset_token", "string", true),
						schemaField("expires_in", "number", true),
					),
				}),
				endpointWithSchema("POST", "/client/reset/password", "使用令牌重置密码", "通过 reset_token 设置新密码", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "reset_token", "type": "string", "required": true, "desc": "重置令牌"},
					{"name": "new_password", "type": "string", "required": true, "desc": "新密码，需满足账户密码规则"},
				}, `{"code":100,"message":"密码重置成功，请重新登录"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
				endpointWithSchema("POST", "/client/change-password", "账号改密", "验证旧密码与验证码后修改密码", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "email_or_phone", "type": "string", "required": true, "desc": "邮箱或手机号"},
					{"name": "old_password", "type": "string", "required": true, "desc": "旧密码"},
					{"name": "new_password", "type": "string", "required": true, "desc": "新密码，需满足账户密码规则"},
					{"name": "verification_code", "type": "string", "required": false, "desc": "验证码"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"改密成功"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
				endpointWithSchema("POST", "/client/forget-password", "账号忘密", "验证身份后直接重设新密码", false, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "用户名"},
					{"name": "email_or_phone", "type": "string", "required": true, "desc": "邮箱或手机号"},
					{"name": "new_password", "type": "string", "required": true, "desc": "新密码，需满足账户密码规则"},
					{"name": "verification_code", "type": "string", "required": false, "desc": "验证码"},
					{"name": "device_id", "type": "string", "required": false, "desc": "设备唯一标识"},
					{"name": "device_info", "type": "string", "required": false, "desc": "设备描述信息"},
					{"name": "client_version", "type": "string", "required": false, "desc": "客户端版本号"},
				}, `{"code":100,"message":"忘密成功"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
			},
		},
		{
			"id":   "cloud",
			"name": "云配置、推送与存储",
			"desc": "云配置读取、客户端推送拉取和用户云存储接口",
			"endpoints": []gin.H{
				endpointWithSchema("GET", "/client/configs", "获取全部云配置", "读取当前应用所有启用的云配置项", true, []gin.H{}, `{"code":100,"data":{"version":"1.0.5","update_url":"https://example.com/update"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("version", "string", true),
						schemaField("update_url", "string", true),
					),
				}),
				endpointWithSchema("GET", "/client/configs/:key", "获取单个云配置", "根据 key 读取单个云配置项", true, []gin.H{
					{"name": "key", "type": "path", "required": true, "desc": "配置键名"},
				}, `{"code":100,"data":{"key":"version","value":"1.0.5","type":"string","version":3}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("key", "string", true),
						schemaField("value", "string", true),
						schemaField("type", "string", true),
						schemaField("version", "number", true),
					),
				}),
				endpointWithSchema("GET", "/client/pushes", "获取云推送列表", "拉取当前用户可见的通知、消息或远程命令", true, []gin.H{
					{"name": "type", "type": "query", "required": false, "desc": "推送类型，支持 notification/message/command"},
					{"name": "unread_only", "type": "query", "required": false, "desc": "是否只返回未读推送"},
					{"name": "page", "type": "query", "required": false, "desc": "页码，默认 1"},
					{"name": "page_size", "type": "query", "required": false, "desc": "每页数量，默认 20，最大 100"},
				}, `{"code":100,"data":{"total":1,"items":[{"id":"PUSH001","created_at":"2026-04-21T09:00:00Z","sent_at":"2026-04-21T10:00:00Z","title":"系统通知","content":"欢迎使用","data":"{\"level\":\"info\"}","type":"notification","read":true,"read_at":"2026-04-21T10:05:00Z"}]}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("total", "number", true),
						schemaField("items", "array", true,
							schemaField("id", "string", true),
							schemaField("created_at", "string", true),
							schemaField("sent_at", "string", true),
							schemaField("title", "string", true),
							schemaField("content", "string", true),
							schemaField("data", "string", true),
							schemaField("type", "string", true),
							schemaField("read", "boolean", true),
							schemaField("read_at", "string", true),
						),
					),
				}),
				endpointWithSchema("POST", "/client/pushes/:id/read", "标记云推送已读", "记录当前用户对指定推送的已读回执", true, []gin.H{
					{"name": "id", "type": "path", "required": true, "desc": "推送 ID"},
				}, `{"code":100,"message":"已标记为已读","data":{"id":"PUSH001","read_at":"2026-04-21T10:05:00Z"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
					schemaField("data", "object", true,
						schemaField("id", "string", true),
						schemaField("read_at", "string", true),
					),
				}),
				endpointWithSchema("POST", "/client/storage", "保存云存储数据", "保存用户私有 KV 数据", true, []gin.H{
					{"name": "key", "type": "string", "required": true, "desc": "存储键名"},
					{"name": "value", "type": "string", "required": true, "desc": "存储值"},
				}, `{"code":100,"data":{"key":"settings","size":256,"updated_at":"2026-04-21T10:00:00Z"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("key", "string", true),
						schemaField("size", "number", true),
						schemaField("updated_at", "string", true),
					),
				}),
				endpointWithSchema("GET", "/client/storage", "列出云存储键", "列出当前用户所有存储键及容量信息；每个用户最多 1024 个键，超过边界的历史数据会显式返回错误", true, []gin.H{}, `{"code":100,"data":{"items":[{"key":"settings","size":256,"updated_at":"2026-04-21T10:00:00Z"}],"total":1,"total_size":256,"max_size":1048576,"max_items":1024}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("items", "array", true,
							schemaField("key", "string", true),
							schemaField("size", "number", true),
							schemaField("updated_at", "string", true),
						),
						schemaField("total", "number", true),
						schemaField("total_size", "number", true),
						schemaField("max_size", "number", true),
						schemaField("max_items", "number", true),
					),
				}),
				endpointWithSchema("GET", "/client/storage/:key", "读取云存储数据", "根据 key 读取存储值", true, []gin.H{
					{"name": "key", "type": "path", "required": true, "desc": "存储键名"},
				}, `{"code":100,"data":{"key":"settings","value":"{\"theme\":\"dark\"}","size":16,"updated_at":"2026-04-21T10:00:00Z"}}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("data", "object", true,
						schemaField("key", "string", true),
						schemaField("value", "string", true),
						schemaField("size", "number", true),
						schemaField("updated_at", "string", true),
					),
				}),
				endpointWithSchema("DELETE", "/client/storage/:key", "删除云存储数据", "根据 key 删除一条存储记录", true, []gin.H{
					{"name": "key", "type": "path", "required": true, "desc": "存储键名"},
				}, `{"code":100,"message":"删除成功"}`, []gin.H{
					schemaField("code", "number", true),
					schemaField("message", "string", true),
				}),
			},
		},
		{
			"id":   "admin-cloud-configs",
			"name": "管理端云配置",
			"desc": "管理后台 `/api/v1/cloud/configs` 的真实接口，用于维护远程配置项",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/cloud/configs", "获取云配置列表", "按应用、状态和关键字检索云配置", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"cfg_001","app_id":"app_001","key":"version","value":"1.0.5","type":"string","description":"当前版本号","version":3,"status":"active","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:05:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/cloud/configs/stats", "获取云配置统计", "返回云配置总数、启用数和停用数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":12,"active":10,"inactive":2}`),
				endpoint("GET", "/api/v1/cloud/configs/reconciliation-cases", "获取历史配置键冲突", "返回当前应用待管理员选择的历史重复启用键", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"items":[{"app_id":"app_001","key":"version","config_ids":"cfg_001,cfg_002","status":"pending","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}]}`),
				endpoint("GET", "/api/v1/cloud/configs/:id", "获取单个云配置", "根据配置 ID 获取完整配置详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"cfg_001","app_id":"app_001","key":"version","value":"1.0.5","type":"string","description":"当前版本号","version":3,"status":"active","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:05:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/cloud/configs", "创建云配置", "创建新的云配置项，未传 type 时默认为 string，未传 status 时默认为 active", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "key", "type": "string", "required": true, "desc": "配置键名"},
					{"name": "value", "type": "string", "required": false, "desc": "配置值"},
					{"name": "type", "type": "string", "required": false, "desc": "配置类型，支持 string/number/boolean/json"},
					{"name": "description", "type": "string", "required": false, "desc": "配置说明"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 active/inactive"},
				}), `{"id":"cfg_001","app_id":"app_001","key":"version","value":"1.0.5","type":"string","description":"当前版本号","version":1,"status":"active","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/cloud/configs/reconciliation-cases/resolve", "处理历史配置键冲突", "从历史重复启用键中明确选择一条配置恢复客户端下发；候选或当前唯一值变化时返回 409", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "key", "type": "string", "required": true, "desc": "待处理配置键"},
					{"name": "config_id", "type": "string", "required": true, "desc": "从待处理项 config_ids 中选择的配置 ID"},
				}), `{"id":"cfg_002","app_id":"app_001","key":"version","value":"1.0.6","type":"string","description":"当前版本号","version":4,"status":"active","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/cloud/configs/:id", "更新云配置", "更新云配置内容，接口接受局部字段更新并自动递增 version；检测到并发版本冲突时返回 409", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "key", "type": "string", "required": false, "desc": "新的配置键名"},
					{"name": "value", "type": "string", "required": false, "desc": "新的配置值"},
					{"name": "type", "type": "string", "required": false, "desc": "新的配置类型"},
					{"name": "description", "type": "string", "required": false, "desc": "新的配置说明"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
				}), `{"id":"cfg_001","app_id":"app_001","key":"version","value":"1.0.6","type":"string","description":"当前版本号","version":4,"status":"active","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z","user_id":"admin_001"}`),
				endpoint("DELETE", "/api/v1/cloud/configs/:id", "删除云配置", "删除指定云配置项", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-cloud-functions",
			"name": "管理端云函数",
			"desc": "管理后台 `/api/v1/cloud/functions` 的真实接口，用于管理云函数与手动调试执行",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/cloud/functions", "获取云函数列表", "按应用和状态检索云函数；所有函数均由管理员手动运行", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"fn_001","app_id":"app_001","name":"syncProfile","description":"同步用户资料","code":"function main(params){ return params; }","runtime":"javascript","timeout":30,"trigger_type":"manual","trigger_config":"","status":"active","invoke_count":18,"last_invoked_at":"2026-04-21T10:00:00Z","avg_duration":14.5,"created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/cloud/functions/stats", "获取云函数统计", "返回云函数总数、启用数和停用数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":6,"active":5,"inactive":1}`),
				endpoint("GET", "/api/v1/cloud/functions/reconciliation-cases", "获取云函数待对账项", "返回历史自动触发配置被停用后保留的原始配置快照；仅供管理员审查，不会触发执行", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"items":[{"cloud_function_id":"fn_legacy","app_id":"app_001","original_trigger_type":"schedule","original_trigger_config":"{\"cron\":\"0 * * * *\"}","reason":"unsupported_trigger_type","status":"pending"}]}`),
				endpoint("POST", "/api/v1/cloud/functions", "创建云函数", "创建新的云函数，未传 timeout 时默认为 30 秒，未传 status 时默认为 active；代码体积最多 65536 bytes，timeout 最多 30 秒", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "name", "type": "string", "required": true, "desc": "函数名称"},
					{"name": "description", "type": "string", "required": false, "desc": "函数说明"},
					{"name": "code", "type": "string", "required": false, "desc": "函数代码，入口为 main(params)，最多 65536 bytes"},
					{"name": "runtime", "type": "string", "required": false, "desc": "运行时，当前以 javascript/js 为主"},
					{"name": "timeout", "type": "number", "required": false, "desc": "执行超时秒数，最多 30 秒"},
					{"name": "trigger_type", "type": "string", "required": false, "desc": "触发类型，当前仅支持 manual；省略时默认为 manual"},
					{"name": "trigger_config", "type": "string", "required": false, "desc": "必须为空；系统不提供自动触发配置"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 active/inactive"},
				}), `{"id":"fn_001","app_id":"app_001","name":"syncProfile","description":"同步用户资料","code":"function main(params){ return params; }","runtime":"javascript","timeout":30,"trigger_type":"manual","trigger_config":"","status":"active","invoke_count":0,"last_invoked_at":null,"avg_duration":0,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/cloud/functions/:id", "更新云函数", "更新云函数内容，支持局部字段更新；代码体积最多 65536 bytes，timeout 最多 30 秒", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的函数名称"},
					{"name": "description", "type": "string", "required": false, "desc": "新的函数说明"},
					{"name": "code", "type": "string", "required": false, "desc": "新的函数代码，最多 65536 bytes"},
					{"name": "runtime", "type": "string", "required": false, "desc": "新的运行时"},
					{"name": "timeout", "type": "number", "required": false, "desc": "新的超时秒数，最多 30 秒"},
					{"name": "trigger_type", "type": "string", "required": false, "desc": "新的触发类型，仅支持 manual"},
					{"name": "trigger_config", "type": "string", "required": false, "desc": "必须为空；系统不提供自动触发配置"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
				}), `{"id":"fn_001","app_id":"app_001","name":"syncProfile","description":"同步并清洗用户资料","code":"function main(params){ return params; }","runtime":"javascript","timeout":30,"trigger_type":"manual","trigger_config":"","status":"active","invoke_count":18,"last_invoked_at":"2026-04-21T10:00:00Z","avg_duration":14.5,"created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:15:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/cloud/functions/:id/status", "更新云函数状态", "仅更新云函数启用状态", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "status", "type": "string", "required": true, "desc": "目标状态，仅支持 active 或 inactive"},
				}), apiDocsStatusUpdateSuccessResponse),
				endpoint("POST", "/api/v1/cloud/functions/:id/run", "运行云函数", "传入调试参数并立即执行云函数，返回结果和耗时；参数 JSON 最多 32768 bytes，单函数最多 2 个并发，单应用最多 10 个并发", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "params", "type": "object", "required": false, "desc": "调试运行时传给 main(params) 的参数对象，JSON 序列化后最多 32768 bytes"},
				}), `{"success":true,"result":{"ok":true},"duration":"15ms","timestamp":"2026-04-21T10:20:00Z","code":"function_concurrency_limit","error":"云函数并发数超过限制"}`),
				endpoint("DELETE", "/api/v1/cloud/functions/:id", "删除云函数", "删除指定云函数", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-cloud-pushes",
			"name": "管理端云推送",
			"desc": "管理后台 `/api/v1/cloud/pushes` 的真实接口，用于创建、发送和重试云推送",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/cloud/pushes", "获取云推送列表", "按应用和状态检索云推送任务", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"push_001","app_id":"app_001","title":"版本更新提醒","content":"请升级到 3.2.0","data":"{\"version\":\"3.2.0\"}","type":"notification","target_type":"all","target_value":"","status":"pending","scheduled_at":"2026-04-21T12:00:00Z","sent_at":null,"total_count":0,"success_count":0,"fail_count":0,"read_count":0,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/cloud/pushes/stats", "获取云推送统计", "返回推送总数、待发送数、已发送数和已取消数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":8,"pending":2,"sent":5,"cancelled":1}`),
				endpoint("POST", "/api/v1/cloud/pushes", "创建云推送", "创建新的云推送任务，支持立即发送前的待发送状态和定时发送", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "title", "type": "string", "required": true, "desc": "推送标题"},
					{"name": "content", "type": "string", "required": false, "desc": "推送正文"},
					{"name": "data", "type": "string", "required": false, "desc": "附加数据 JSON 字符串"},
					{"name": "type", "type": "string", "required": false, "desc": "推送类型，支持 notification/message/command"},
					{"name": "target_type", "type": "string", "required": true, "desc": "目标类型，支持 all/user/device"},
					{"name": "target_value", "type": "string", "required": false, "desc": "目标值，多个值使用逗号分隔"},
					{"name": "scheduled_at", "type": "string", "required": false, "desc": "定时发送时间，格式 2006-01-02 15:04:05，按 Asia/Shanghai 业务时区解释"},
				}), `{"id":"push_001","app_id":"app_001","title":"版本更新提醒","content":"请升级到 3.2.0","data":"{\"version\":\"3.2.0\"}","type":"notification","target_type":"all","target_value":"","status":"pending","scheduled_at":"2026-04-21T12:00:00Z","sent_at":null,"total_count":0,"success_count":0,"fail_count":0,"read_count":0,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/cloud/pushes/:id/send", "立即发送云推送", "对待发送状态的推送执行实际下发", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"推送成功","target_count":128}`),
				endpoint("POST", "/api/v1/cloud/pushes/:id/cancel", "取消云推送", "将待发送推送标记为已取消", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已取消"}`),
				endpoint("POST", "/api/v1/cloud/pushes/:id/retry", "重试云推送", "将失败或已取消的推送重新置为待发送", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已重新加入发送队列"}`),
				endpoint("DELETE", "/api/v1/cloud/pushes/:id", "删除云推送", "删除指定推送任务", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-cloud-storage",
			"name": "管理端云文件",
			"desc": "管理后台 `/api/v1/cloud/storage` 的真实接口，用于同步和维护云文件索引",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/cloud/storage", "获取云文件列表", "按指定应用、分类和关键字检索云文件索引", true, mergeParams(adminAuthHeader, requiredAppIDQueryParam, categoryQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"file_001","app_id":"app_001","name":"logo.png","path":"apps/app_001/assets/logo.png","url":"/storage/apps/app_001/assets/logo.png","type":"image/png","size":18243,"hash":"b1946ac92492d2347c6235b4d2611184","category":"image","is_public":true,"download_count":6,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/cloud/storage/stats", "获取云文件统计", "返回指定应用的云文件总数和总占用大小", true, mergeParams(adminAuthHeader, requiredAppIDQueryParam), `{"total_count":42,"total_size":10485760}`),
				endpoint("PUT", "/api/v1/cloud/storage/:id", "更新云文件信息", "更新云文件展示名称或分类", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的文件名称"},
					{"name": "category", "type": "string", "required": false, "desc": "新的分类"},
				}), `{"id":"file_001","app_id":"app_001","name":"brand-logo.png","path":"apps/app_001/assets/logo.png","url":"/storage/apps/app_001/assets/logo.png","type":"image/png","size":18243,"hash":"b1946ac92492d2347c6235b4d2611184","category":"image","is_public":true,"download_count":6,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/cloud/storage/sync", "同步云文件索引", "扫描指定应用的存储目录并同步新增或缺失的文件记录", true, mergeParams(adminAuthHeader, requiredAppIDQueryParam), `{"success":true,"message":"同步完成","synced_at":"2026-04-21T10:20:00Z","files_added":3,"files_removed":1}`),
				endpoint("DELETE", "/api/v1/cloud/storage/:id", "删除云文件", "删除云文件记录并尝试移除实际文件", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-products",
			"name": "管理端商品",
			"desc": "管理后台 `/api/v1/market/products` 的真实接口，用于维护销售商品",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/market/products", "获取商品列表", "按应用、状态、商品类型和关键字检索商品", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, typeQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"prod_001","app_id":"app_001","name":"月卡","description":"30 天时长商品","type":"time","price":30,"original_price":45,"time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"stock":-1,"sold":18,"status":"active","sort_order":10,"max_quantity_per_order":1,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}]}`),
				endpoint("GET", "/api/v1/market/products/stats", "获取商品统计", "返回商品总数、启用数、停用数和售罄数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":12,"active":8,"inactive":2,"soldout":2}`),
				endpoint("GET", apiDocsMarketProductDetailPath, "获取单个商品", "根据商品 ID 获取商品详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"prod_001","app_id":"app_001","name":"月卡","description":"30 天时长商品","type":"time","price":30,"original_price":45,"time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"stock":-1,"sold":18,"status":"active","sort_order":10,"max_quantity_per_order":1,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("POST", "/api/v1/market/products", "创建商品", "创建销售商品，未传 status 时默认 active，stock=0 时会按无限库存处理为 -1", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "name", "type": "string", "required": true, "desc": "商品名称"},
					{"name": "description", "type": "string", "required": false, "desc": "商品说明"},
					{"name": "type", "type": "string", "required": true, "desc": "商品类型，支持 time/points/combo/unbind"},
					{"name": "price", "type": "number", "required": false, "desc": "销售价"},
					{"name": "original_price", "type": "number", "required": false, "desc": "原价"},
					{"name": "time_value", "type": "number", "required": false, "desc": "购买后增加的时长"},
					{"name": "points_value", "type": "number", "required": false, "desc": "购买后增加的点数"},
					{"name": "is_permanent", "type": "boolean", "required": false, "desc": "仅时长卡可为 true；为 true 时保存永久权益并将时长归零"},
					{"name": "is_unlimited_points", "type": "boolean", "required": false, "desc": "仅点数卡可为 true；为 true 时保存无限点数权益并将点数归零"},
					{"name": "card_usage_type", "type": "string", "required": false, "desc": "生成卡用途，支持 login/recharge/unbind；默认 login"},
					{"name": "unbind_quota", "type": "number", "required": false, "desc": "换绑卡可用次数；换绑商品必须为正数"},
					{"name": "stock", "type": "number", "required": false, "desc": "库存，-1 表示无限"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 active/inactive/soldout"},
					{"name": "sort_order", "type": "number", "required": false, "desc": "排序值"},
					{"name": "max_quantity_per_order", "type": "number", "required": false, "desc": "单笔最大购买数量，最小为 1"},
				}), `{"id":"prod_001","app_id":"app_001","name":"月卡","description":"30 天时长商品","type":"time","price":30,"original_price":45,"time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"stock":-1,"sold":0,"status":"active","sort_order":10,"max_quantity_per_order":1,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("PUT", "/api/v1/market/products/:id", "更新商品", "局部更新商品字段", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的商品名称"},
					{"name": "description", "type": "string", "required": false, "desc": "新的商品说明"},
					{"name": "type", "type": "string", "required": false, "desc": "新的商品类型"},
					{"name": "price", "type": "number", "required": false, "desc": "新的销售价"},
					{"name": "original_price", "type": "number", "required": false, "desc": "新的原价"},
					{"name": "time_value", "type": "number", "required": false, "desc": "新的时长值"},
					{"name": "points_value", "type": "number", "required": false, "desc": "新的点数值"},
					{"name": "is_permanent", "type": "boolean", "required": false, "desc": "仅时长卡可为 true；为 true 时保存永久权益并将时长归零"},
					{"name": "is_unlimited_points", "type": "boolean", "required": false, "desc": "仅点数卡可为 true；为 true 时保存无限点数权益并将点数归零"},
					{"name": "card_usage_type", "type": "string", "required": false, "desc": "新的生成卡用途"},
					{"name": "unbind_quota", "type": "number", "required": false, "desc": "新的换绑次数"},
					{"name": "stock", "type": "number", "required": false, "desc": "新的库存"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
					{"name": "sort_order", "type": "number", "required": false, "desc": "新的排序值"},
					{"name": "max_quantity_per_order", "type": "number", "required": false, "desc": "新的单笔最大购买数量"},
				}), `{"id":"prod_001","app_id":"app_001","name":"季卡","description":"90 天时长商品","type":"time","price":88,"original_price":128,"time_value":90,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"stock":-1,"sold":18,"status":"active","sort_order":5,"max_quantity_per_order":1,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z"}`),
				endpoint("PUT", "/api/v1/market/products/:id/status", "更新商品状态", "仅更新商品状态字段", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "status", "type": "string", "required": true, "desc": "目标状态，支持 active/inactive/soldout"},
				}), apiDocsStatusUpdateSuccessResponse),
				endpoint("DELETE", apiDocsMarketProductDetailPath, "删除商品", "删除指定商品", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-orders",
			"name": "管理端订单",
			"desc": "管理后台 `/api/v1/market/orders` 的真实接口，用于订单查询、非退款状态流转、退款申请、人工对账和手动发货",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/market/orders", "获取订单列表", "按应用、状态、支付方式、关键字和日期范围检索订单", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, paymentMethodQueryParam, keywordQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"id":"order_001","app_id":"app_001","order_no":"ORD202604211000000001","user_id":"user_001","username":"alice","product_id":"prod_001","product_name":"月卡","product_type":"time","time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"quantity":1,"unit_price":30,"total_amount":30,"discount_amount":0,"payment_method":"wechat","payment_no":"wx_001","status":"delivered","paid_at":"2026-04-21T10:05:00Z","delivered_at":"2026-04-21T10:06:00Z","completed_at":null,"refunded_at":null,"cancelled_at":null,"source":"shop","ip":"127.0.0.1","remark":"","admin_remark":"","agent_id":null,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:06:00Z","is_shop_order":true,"fulfillment":{"status":"delivered","review_reason":"","card_id":"card_001","delivered_at":"2026-04-21T10:06:00Z"},"receipt":{"status":"verified"},"notifications":{"delivery":"sent"}}]}`),
				endpoint("GET", "/api/v1/market/orders/stats", "获取订单统计", "返回订单状态分布以及累计/今日金额统计", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":32,"pending":4,"paid":6,"completed":18,"refunded":2,"cancelled":2,"total_amount":12880,"today_amount":880,"today_count":6}`),
				endpoint("GET", apiDocsMarketOrderDetailPath, "获取单个订单", "根据订单 ID 获取订单详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"order_001","app_id":"app_001","order_no":"ORD202604211000000001","user_id":"user_001","username":"alice","product_id":"prod_001","product_name":"月卡","product_type":"time","time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"quantity":1,"unit_price":30,"total_amount":30,"discount_amount":0,"payment_method":"wechat","payment_no":"wx_001","status":"delivered","paid_at":"2026-04-21T10:05:00Z","delivered_at":"2026-04-21T10:06:00Z","completed_at":null,"refunded_at":null,"cancelled_at":null,"source":"shop","ip":"127.0.0.1","remark":"","admin_remark":"","agent_id":null,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:06:00Z","is_shop_order":true,"fulfillment":{"status":"delivered","review_reason":"","card_id":"card_001","delivered_at":"2026-04-21T10:06:00Z"},"receipt":{"status":"verified"},"notifications":{"delivery":"sent"}}`),
				endpoint("POST", "/api/v1/market/orders", "创建订单", "管理员手动创建 pending 订单；若传 product_id 会自动补全商品信息，后续付款和履约必须使用受控状态流转", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "user_id", "type": "string", "required": false, "desc": "关联用户 ID"},
					{"name": "username", "type": "string", "required": false, "desc": "用户名；传 user_id 时可自动补全"},
					{"name": "product_id", "type": "string", "required": false, "desc": "商品 ID；传入时完整制卡快照以商品为准"},
					{"name": "product_name", "type": "string", "required": false, "desc": "商品名称"},
					{"name": "product_type", "type": "string", "required": false, "desc": "商品类型"},
					{"name": "time_value", "type": "number", "required": false, "desc": "时长值"},
					{"name": "points_value", "type": "number", "required": false, "desc": "点数值"},
					{"name": "is_permanent", "type": "boolean", "required": false, "desc": "仅未关联商品的时长订单可为 true；关联商品时以商品快照为准"},
					{"name": "is_unlimited_points", "type": "boolean", "required": false, "desc": "仅未关联商品的点数订单可为 true；关联商品时以商品快照为准并将点数归零"},
					{"name": "card_usage_type", "type": "string", "required": false, "desc": "生成卡用途；关联商品时以商品快照为准"},
					{"name": "unbind_quota", "type": "number", "required": false, "desc": "换绑次数；关联商品时以商品快照为准"},
					{"name": "quantity", "type": "number", "required": false, "desc": "购买数量，默认 1"},
					{"name": "unit_price", "type": "number", "required": false, "desc": "单价"},
					{"name": "total_amount", "type": "number", "required": false, "desc": "总价，默认按单价乘数量"},
					{"name": "payment_method", "type": "string", "required": false, "desc": "支付方式"},
					{"name": "status", "type": "string", "required": false, "desc": "只能为 pending；省略时默认为 pending，不能在创建时写入付款、发货、完成或退款状态"},
					{"name": "source", "type": "string", "required": false, "desc": "来源，默认 admin"},
					{"name": "remark", "type": "string", "required": false, "desc": "订单备注"},
				}), `{"id":"order_001","app_id":"app_001","order_no":"ORD202604211000000001","user_id":"user_001","username":"alice","product_id":"prod_001","product_name":"月卡","product_type":"time","time_value":30,"points_value":0,"is_permanent":false,"is_unlimited_points":false,"quantity":1,"unit_price":30,"total_amount":30,"discount_amount":0,"payment_method":"wechat","payment_no":"","status":"pending","paid_at":null,"delivered_at":null,"completed_at":null,"refunded_at":null,"cancelled_at":null,"source":"admin","ip":"127.0.0.1","remark":"","admin_remark":"","agent_id":null,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("PUT", "/api/v1/market/orders/:id/status", "更新订单状态", "按后端允许的非退款状态流转更新订单状态；退款相关状态必须使用退款工作流", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "status", "type": "string", "required": true, "desc": "目标状态，如 paid/delivered/completed/cancelled；不支持 refunding/refunded/refund_failed"},
					{"name": "admin_remark", "type": "string", "required": false, "desc": "管理员备注"},
				}), apiDocsStatusUpdateSuccessResponse),
				endpoint("POST", "/api/v1/market/orders/:id/refund", "申请退款", "应用开启退款且订单可退款时创建唯一退款记录并进入 refunding；不会直接完成退款", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "amount", "type": "number", "required": false, "desc": "退款金额，省略或为 0 时使用订单总额"},
					{"name": "currency", "type": "string", "required": false, "desc": "规范三位币种；商城订单必须与订单快照一致"},
					{"name": "amount_minor", "type": "number", "required": false, "desc": "规范整数最小单位；商城订单必须等于订单实付总额"},
					{"name": "reason", "type": "string", "required": true, "desc": "退款原因"},
				}), `{"message":"退款申请已提交","refund":{"status":"pending"}}`),
				endpoint("POST", "/api/v1/market/orders/:id/refund/reconcile", "人工退款对账", "使用外部结算参考和原因完成退款；要求已有退款记录，不调用通用状态接口", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "refund_id", "type": "string", "required": true, "desc": "退款记录 ID"},
					{"name": "external_reference", "type": "string", "required": true, "desc": "脱敏外部结算参考"},
					{"name": "reason", "type": "string", "required": true, "desc": "人工对账原因"},
				}), `{"message":"退款对账已完成","refund":{"status":"success"}}`),
				endpoint("PUT", "/api/v1/market/orders/:id/remark", "更新订单备注", "更新订单的管理员备注字段", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "admin_remark", "type": "string", "required": false, "desc": "备注内容"},
				}), `{"message":"备注更新成功"}`),
				endpoint("POST", "/api/v1/market/orders/:id/receipt/reconcile", "核对商城付款收据", "仅对待核对的商城付款收据向支付渠道重新获取证据；管理端不能直接提交 paid 或 rejected 结果", true, mergeParams(adminAuthHeader, idPathParam), `{"result":{"order_no":"ORD202604211000000001","local_status":"pending"}}`),
				endpoint("POST", "/api/v1/market/orders/:id/deliver", "订单发货", "对满足条件的订单执行发货", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"发货成功"}`),
				endpoint("POST", "/api/v1/market/orders/:id/notifications/resend", "重发商城订单通知", "为已交付或退款终态订单创建新的邮件投递代；不支持重发找回验证码", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "event_type", "type": "string", "required": true, "desc": "order.delivered、order.refunded 或 order.refund_failed"},
				}), `{"delivery":{"event_type":"order.delivered","status":"pending"}}`),
				endpoint("DELETE", apiDocsMarketOrderDetailPath, "删除订单", "仅允许删除待支付或已取消的订单", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-payment-channels",
			"name": "管理端支付渠道",
			"desc": "管理后台 `/api/v1/payment/channels` 的真实接口，用于维护支付渠道、证书和健康状态",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/payment/channels", "获取支付渠道列表", "按状态和渠道类型检索支付渠道", true, mergeParams(adminAuthHeader, statusQueryParam, typeQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"chan_001","name":"微信支付","code":"wxpay","type":"online","icon":"wechat","remark":"主渠道","config":"{\"mch_id\":\"1900000109\"}","fee_rate":0.38,"fixed_fee":0,"min_amount":1,"max_amount":5000,"status":"active","sort_order":10,"health_status":"healthy","last_health_check":"2026-04-21T10:00:00Z","health_message":"连接正常","latency_ms":320,"total_amount":12880,"total_count":216,"created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/payment/channels/reconciliation-cases", "获取支付渠道待对账项", "返回历史订单中尚未明确渠道归属的待对账项", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"items":[{"id":"case_001","order_id":"order_001","order_no":"ORD202604211000000001","app_id":"app_001","payment_method":"wxpay","reason":"ambiguous","status":"pending","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}]}`),
				endpoint("GET", "/api/v1/payment/channels/:id", "获取单个支付渠道", "根据渠道 ID 获取完整配置", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"chan_001","name":"微信支付","code":"wxpay","type":"online","icon":"wechat","remark":"主渠道","config":"{\"mch_id\":\"1900000109\"}","fee_rate":0.38,"fixed_fee":0,"min_amount":1,"max_amount":5000,"status":"active","sort_order":10,"health_status":"healthy","last_health_check":"2026-04-21T10:00:00Z","health_message":"连接正常","latency_ms":320,"total_amount":12880,"total_count":216,"created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/payment/channels", "创建支付渠道", "创建新的支付渠道，未传 status 时默认为 active", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "name", "type": "string", "required": true, "desc": "渠道显示名称"},
					{"name": "code", "type": "string", "required": true, "desc": "渠道代码，如 alipay/wxpay/card/manual"},
					{"name": "type", "type": "string", "required": true, "desc": "渠道类型，如 online/offline/card"},
					{"name": "icon", "type": "string", "required": false, "desc": "图标标识或地址"},
					{"name": "remark", "type": "string", "required": false, "desc": "备注"},
					{"name": "config", "type": "string", "required": false, "desc": "渠道配置 JSON 字符串"},
					{"name": "fee_rate", "type": "number", "required": false, "desc": "手续费率"},
					{"name": "fixed_fee", "type": "number", "required": false, "desc": "固定手续费"},
					{"name": "min_amount", "type": "number", "required": false, "desc": "最小支付金额"},
					{"name": "max_amount", "type": "number", "required": false, "desc": "最大支付金额，0 表示不限"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 active/inactive/testing"},
					{"name": "sort_order", "type": "number", "required": false, "desc": "排序值"},
				}), `{"id":"chan_001","name":"微信支付","code":"wxpay","type":"online","icon":"wechat","remark":"主渠道","config":"{\"mch_id\":\"1900000109\"}","fee_rate":0.38,"fixed_fee":0,"min_amount":1,"max_amount":5000,"status":"active","sort_order":10,"health_status":"unknown","last_health_check":null,"health_message":"","latency_ms":0,"total_amount":0,"total_count":0,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/payment/channels/:id", "更新支付渠道", "局部更新支付渠道配置", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的渠道名称"},
					{"name": "code", "type": "string", "required": false, "desc": "新的渠道代码"},
					{"name": "type", "type": "string", "required": false, "desc": "新的渠道类型"},
					{"name": "icon", "type": "string", "required": false, "desc": "新的图标"},
					{"name": "remark", "type": "string", "required": false, "desc": "新的备注"},
					{"name": "config", "type": "string", "required": false, "desc": "新的配置 JSON"},
					{"name": "fee_rate", "type": "number", "required": false, "desc": "新的手续费率"},
					{"name": "fixed_fee", "type": "number", "required": false, "desc": "新的固定手续费"},
					{"name": "min_amount", "type": "number", "required": false, "desc": "新的最小支付金额"},
					{"name": "max_amount", "type": "number", "required": false, "desc": "新的最大支付金额"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
					{"name": "sort_order", "type": "number", "required": false, "desc": "新的排序值"},
				}), `{"id":"chan_001","name":"微信支付","code":"wxpay","type":"online","icon":"wechat","remark":"主渠道","config":"{\"mch_id\":\"1900000109\"}","fee_rate":0.38,"fixed_fee":0,"min_amount":1,"max_amount":5000,"status":"active","sort_order":1,"health_status":"healthy","last_health_check":"2026-04-21T10:00:00Z","health_message":"连接正常","latency_ms":320,"total_amount":12880,"total_count":216,"created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:10:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/payment/channels/sort", "更新支付渠道排序", "批量更新支付渠道排序值", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "orders", "type": "array", "required": true, "desc": "排序数组，元素含 id 和 sort_order"},
				}), `{"message":"排序更新成功"}`),
				endpoint("POST", "/api/v1/payment/channels/reconciliation-cases/resolve", "处理支付渠道待对账项", "为历史订单明确选择所属支付渠道并完成对账", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "order_id", "type": "string", "required": true, "desc": "待对账订单 ID"},
					{"name": "channel_id", "type": "string", "required": true, "desc": "确认归属的启用支付渠道 ID"},
				}), `{"message":"对账成功"}`),
				endpoint("POST", "/api/v1/payment/channels/:id/test", "测试支付渠道", "校验渠道配置并尝试探测连通性", true, mergeParams(adminAuthHeader, idPathParam), `{"success":true,"channel_name":"微信支付","channel_type":"online","channel_code":"wxpay","latency_ms":320,"message":"微信支付网关连接正常","tested_at":"2026-04-21T10:12:00Z"}`),
				endpoint("GET", "/api/v1/payment/channels/:id/certs", "获取渠道证书状态", "查看支付渠道的平台证书状态；非微信渠道直接视为有效", true, mergeParams(adminAuthHeader, idPathParam), `{"channel_id":"chan_001","channel_name":"微信支付","certs":[{"serial_no":"6F1A2B3C","effective_at":"2026-04-01 00:00:00","expire_at":"2026-07-01 00:00:00","is_expired":false,"days_until_expiry":71,"downloaded_at":"2026-04-21 10:00:00"}],"has_valid_cert":true}`),
				endpoint("POST", "/api/v1/payment/channels/:id/certs/refresh", "刷新渠道证书", "同步刷新并持久化微信支付平台证书", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"证书刷新成功"}`),
				endpoint("GET", "/api/v1/payment/channels/:id/health", "检查渠道健康状态", "执行单个渠道的健康检查并返回结果", true, mergeParams(adminAuthHeader, idPathParam), `{"channel_id":"chan_001","channel_name":"微信支付","channel_code":"wxpay","status":"healthy","message":"连接正常","latency_ms":320,"checked_at":"2026-04-21T10:12:00Z"}`),
				endpoint("DELETE", "/api/v1/payment/channels/:id", "删除支付渠道", "删除指定支付渠道", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-promotions",
			"name": "管理端促销活动",
			"desc": "管理后台 `/api/v1/promotions` 的真实接口，用于维护促销活动",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/promotions", "获取促销活动列表", "按应用、状态、活动类型和关键字检索促销活动", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, typeQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"channel_id":"promo_001","app_id":"app_001","name":"开服首充","description":"首充赠送 7 天","banner":"https://example.com/banner.png","type":"gift","discount_type":"","discount_value":0,"gift_time":7,"gift_points":0,"min_purchase":30,"max_usage_total":0,"max_usage_user":1,"apply_to_products":"[\"prod_001\"]","apply_to_users":"all","start_at":"2026-04-21T00:00:00Z","end_at":"2026-05-01T00:00:00Z","status":"active","usage_count":18,"total_saving":540,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/promotions/stats", "获取促销活动统计", "返回促销活动总数、进行中、已结束和草稿数量", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":6,"active":2,"ended":1,"draft":3}`),
				endpoint("GET", "/api/v1/promotions/:id", "获取单个促销活动", "根据活动 ID 获取促销活动详情", true, mergeParams(adminAuthHeader, idPathParam), `{"channel_id":"promo_001","app_id":"app_001","name":"开服首充","description":"首充赠送 7 天","banner":"https://example.com/banner.png","type":"gift","discount_type":"","discount_value":0,"gift_time":7,"gift_points":0,"min_purchase":30,"max_usage_total":0,"max_usage_user":1,"apply_to_products":"[\"prod_001\"]","apply_to_users":"all","start_at":"2026-04-21T00:00:00Z","end_at":"2026-05-01T00:00:00Z","status":"active","usage_count":18,"total_saving":540,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/promotions", "创建促销活动", "创建新的促销活动，未传 status 时默认为 draft", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": false, "desc": "归属应用 ID，空表示全局活动"},
					{"name": "name", "type": "string", "required": true, "desc": "活动名称"},
					{"name": "description", "type": "string", "required": false, "desc": "活动说明"},
					{"name": "banner", "type": "string", "required": false, "desc": "活动 Banner 地址"},
					{"name": "type", "type": "string", "required": true, "desc": "活动类型，支持 discount/gift/coupon/bundle"},
					{"name": "discount_type", "type": "string", "required": false, "desc": "折扣类型，如 percent/fixed"},
					{"name": "discount_value", "type": "number", "required": false, "desc": "折扣值"},
					{"name": "gift_time", "type": "number", "required": false, "desc": "赠送时长"},
					{"name": "gift_points", "type": "number", "required": false, "desc": "赠送点数"},
					{"name": "min_purchase", "type": "number", "required": false, "desc": "最低消费金额"},
					{"name": "max_usage_total", "type": "number", "required": false, "desc": "总使用次数限制"},
					{"name": "max_usage_user", "type": "number", "required": false, "desc": "单用户使用次数限制"},
					{"name": "apply_to_products", "type": "string", "required": false, "desc": "适用商品 ID 列表 JSON"},
					{"name": "apply_to_users", "type": "string", "required": false, "desc": "适用用户范围，如 all/new/vip"},
					{"name": "start_at", "type": "string", "required": false, "desc": "开始时间字符串"},
					{"name": "end_at", "type": "string", "required": false, "desc": "结束时间字符串"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 draft/active/paused/ended"},
				}), `{"channel_id":"promo_001","app_id":"app_001","name":"开服首充","description":"首充赠送 7 天","banner":"https://example.com/banner.png","type":"gift","discount_type":"","discount_value":0,"gift_time":7,"gift_points":0,"min_purchase":30,"max_usage_total":0,"max_usage_user":1,"apply_to_products":"[\"prod_001\"]","apply_to_users":"all","start_at":null,"end_at":null,"status":"draft","usage_count":0,"total_saving":0,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/promotions/:id", "更新促销活动", "局部更新促销活动字段", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的活动名称"},
					{"name": "description", "type": "string", "required": false, "desc": "新的活动说明"},
					{"name": "banner", "type": "string", "required": false, "desc": "新的 Banner 地址"},
					{"name": "type", "type": "string", "required": false, "desc": "新的活动类型"},
					{"name": "discount_type", "type": "string", "required": false, "desc": "新的折扣类型"},
					{"name": "discount_value", "type": "number", "required": false, "desc": "新的折扣值"},
					{"name": "gift_time", "type": "number", "required": false, "desc": "新的赠送时长"},
					{"name": "gift_points", "type": "number", "required": false, "desc": "新的赠送点数"},
					{"name": "min_purchase", "type": "number", "required": false, "desc": "新的最低消费金额"},
					{"name": "max_usage_total", "type": "number", "required": false, "desc": "新的总使用次数限制"},
					{"name": "max_usage_user", "type": "number", "required": false, "desc": "新的单用户使用次数限制"},
					{"name": "apply_to_products", "type": "string", "required": false, "desc": "新的适用商品 JSON"},
					{"name": "apply_to_users", "type": "string", "required": false, "desc": "新的适用用户范围"},
					{"name": "start_at", "type": "string", "required": false, "desc": "新的开始时间"},
					{"name": "end_at", "type": "string", "required": false, "desc": "新的结束时间"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
				}), `{"channel_id":"promo_001","app_id":"app_001","name":"开服首充","description":"首充赠送 7 天","banner":"https://example.com/banner.png","type":"gift","discount_type":"","discount_value":0,"gift_time":7,"gift_points":0,"min_purchase":30,"max_usage_total":0,"max_usage_user":1,"apply_to_products":"[\"prod_001\"]","apply_to_users":"all","start_at":"2026-04-21T00:00:00Z","end_at":"2026-05-01T00:00:00Z","status":"active","usage_count":18,"total_saving":540,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/promotions/:id/status", "更新促销活动状态", "仅更新促销活动状态", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "status", "type": "string", "required": true, "desc": "目标状态，支持 draft/active/paused/ended"},
				}), apiDocsStatusUpdateSuccessResponse),
				endpoint("DELETE", "/api/v1/promotions/:id", "删除促销活动", "删除指定促销活动", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-agents",
			"name": "管理端代理商",
			"desc": "管理后台 `/api/v1/agents` 的真实接口，用于维护代理商资料、状态和余额",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/agents", "获取代理商列表", "按状态、等级和关键字检索代理商", true, mergeParams(adminAuthHeader, statusQueryParam, levelQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"agent_001","name":"华东总代","contact":"张三","phone":"13800000000","email":"agent@example.com","level":"gold","status":"active","discount_rate":85,"balance":5200,"total_sales":18800,"total_orders":36,"commission_rate":12,"authorized_apps":["app_001"],"last_active_at":"2026-04-21T10:00:00Z","user_id":"admin_001","username":"east-agent","remark":"主渠道代理","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z"}]}`),
				endpoint("GET", "/api/v1/agents/stats", "获取代理商统计", "返回代理商总数、状态分布和累计销售额", true, mergeParams(adminAuthHeader), `{"total":8,"active":5,"inactive":1,"pending":2,"total_sales":36800}`),
				endpoint("GET", "/api/v1/agents/ledger", "获取代理流水", "按应用、代理商、类型和关键字检索代理商余额金额流水", true, mergeParams(adminAuthHeader, appIDQueryParam, agentIDQueryParam, []gin.H{
					{"name": "type", "type": "query", "required": false, "desc": "流水类型，支持 recharge/consume/compensate/admin"},
					{"name": "keyword", "type": "query", "required": false, "desc": "搜索代理商、流水关联 ID 或备注"},
					{"name": "start_date", "type": "query", "required": false, "desc": "开始日期 YYYY-MM-DD"},
					{"name": "end_date", "type": "query", "required": false, "desc": "结束日期 YYYY-MM-DD"},
					{"name": "page", "type": "query", "required": false, "desc": "页码"},
					{"name": "page_size", "type": "query", "required": false, "desc": "每页数量"},
				}), `{"total":1,"items":[{"log_id":"ledger_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","license_user_id":"agent_001","username":"华东总代","type":"consume","time_change":0,"points_change":0,"money_change":-255,"before_time":0,"before_points":0,"before_money":5200,"after_time":0,"after_points":0,"after_money":4945,"related_type":"agent_supply_order","related_id":"SUP202604211000000001","remark":"代理自助创建供货订单","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/agents/:id", "获取单个代理商", "根据代理商 ID 获取详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"agent_001","name":"华东总代","contact":"张三","phone":"13800000000","email":"agent@example.com","level":"gold","status":"active","discount_rate":85,"balance":5200,"total_sales":18800,"total_orders":36,"commission_rate":12,"authorized_apps":["app_001"],"last_active_at":"2026-04-21T10:00:00Z","user_id":"admin_001","username":"east-agent","remark":"主渠道代理","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("POST", "/api/v1/agents", "创建代理商", "创建代理商并初始化登录账号，未传 level 时默认 bronze，未传 status 时默认 pending", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "name", "type": "string", "required": true, "desc": "代理商名称"},
					{"name": "contact", "type": "string", "required": false, "desc": "联系人"},
					{"name": "phone", "type": "string", "required": false, "desc": "联系电话"},
					{"name": "email", "type": "string", "required": false, "desc": "邮箱"},
					{"name": "level", "type": "string", "required": false, "desc": "等级，支持 gold/silver/bronze"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，支持 active/inactive/pending"},
					{"name": "discount", "type": "number", "required": false, "desc": "折扣率 0-100"},
					{"name": "commission_rate", "type": "number", "required": false, "desc": "佣金率 0-100"},
					{"name": "authorized_apps", "type": "array", "required": false, "desc": "授权应用 ID 列表"},
					{"name": "username", "type": "string", "required": true, "desc": "代理登录账号"},
					{"name": "password", "type": "string", "required": true, "desc": "代理登录密码，需满足账户密码规则"},
					{"name": "remark", "type": "string", "required": false, "desc": "备注"},
				}), `{"id":"agent_001","name":"华东总代","contact":"张三","phone":"13800000000","email":"agent@example.com","level":"gold","status":"pending","discount_rate":85,"balance":0,"total_sales":0,"total_orders":0,"commission_rate":12,"authorized_apps":["app_001"],"last_active_at":null,"user_id":"admin_001","username":"east-agent","remark":"主渠道代理","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("PUT", "/api/v1/agents/:id", "更新代理商", "局部更新代理商资料、授权应用和登录信息", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "新的代理商名称"},
					{"name": "contact", "type": "string", "required": false, "desc": "新的联系人"},
					{"name": "phone", "type": "string", "required": false, "desc": "新的联系电话"},
					{"name": "email", "type": "string", "required": false, "desc": "新的邮箱"},
					{"name": "level", "type": "string", "required": false, "desc": "新的等级"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
					{"name": "discount", "type": "number", "required": false, "desc": "新的折扣率 0-100"},
					{"name": "commission_rate", "type": "number", "required": false, "desc": "新的佣金率 0-100"},
					{"name": "authorized_apps", "type": "array", "required": false, "desc": "新的授权应用 ID 列表"},
					{"name": "username", "type": "string", "required": false, "desc": "新的登录账号"},
					{"name": "password", "type": "string", "required": false, "desc": "新的登录密码，需满足账户密码规则"},
					{"name": "remark", "type": "string", "required": false, "desc": "新的备注"},
				}), `{"id":"agent_001","name":"华东总代","contact":"李四","phone":"13800000000","email":"agent@example.com","level":"gold","status":"active","discount_rate":82,"balance":5200,"total_sales":18800,"total_orders":36,"commission_rate":12,"authorized_apps":["app_001","app_002"],"last_active_at":"2026-04-21T10:00:00Z","user_id":"admin_001","username":"east-agent","remark":"核心代理","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:15:00Z"}`),
				endpoint("PUT", "/api/v1/agents/:id/status", "更新代理商状态", "仅更新代理商状态", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "status", "type": "string", "required": true, "desc": "目标状态，支持 active/inactive/pending"},
				}), apiDocsStatusUpdateSuccessResponse),
				endpoint("POST", "/api/v1/agents/:id/recharge", "代理商充值", "为代理商余额充值并记录余额变动", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "amount", "type": "number", "required": true, "desc": "充值金额，必须大于 0"},
					{"name": "remark", "type": "string", "required": false, "desc": "充值备注"},
				}), `{"message":"充值成功","old_balance":5000,"amount":200,"new_balance":5200}`),
				endpoint("DELETE", "/api/v1/agents/:id", "删除代理商", "删除代理商及其关联的供货订单、审计记录、卡密和部分日志数据", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-supply-orders",
			"name": "管理端供货订单",
			"desc": "管理后台 `/api/v1/agents/supply` 的真实接口，用于代理商供货、提卡和重试处理",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/agents/supply", "获取供货订单列表", "按应用、代理商、状态和关键字检索供货订单", true, mergeParams(adminAuthHeader, appIDQueryParam, agentIDQueryParam, statusQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":1,"order_no":"SUP202604211000000001","app_id":"app_001","agent_id":"agent_001","agent_name":"华东总代","product_id":"prod_001","product_name":"月卡","product_type":"time","quantity":10,"unit_price":25.5,"total_price":255,"status":"completed","cards":["ABCD-EFGH-IJKL-MNOP"],"completed_at":"2026-04-21T10:10:00Z","remark":"月度补货","admin_remark":"","user_id":"admin_001","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z"}]}`),
				endpoint("GET", "/api/v1/agents/supply/stats", "获取供货订单统计", "返回供货订单状态分布和累计完成金额", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":16,"pending":2,"processing":1,"completed":11,"failed":2,"total_amount":6880}`),
				endpoint("GET", "/api/v1/agents/supply/:id", "获取单个供货订单", "根据供货订单 ID 获取详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":1,"order_no":"SUP202604211000000001","app_id":"app_001","agent_id":"agent_001","agent_name":"华东总代","product_id":"prod_001","product_name":"月卡","product_type":"time","quantity":10,"unit_price":25.5,"total_price":255,"status":"completed","cards":["ABCD-EFGH-IJKL-MNOP"],"completed_at":"2026-04-21T10:10:00Z","remark":"月度补货","admin_remark":"","user_id":"admin_001","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:10:00Z"}`),
				endpoint("POST", "/api/v1/agents/supply", "创建供货订单", "创建代理商供货订单并先扣减代理商余额", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "agent_id", "type": "string", "required": true, "desc": "代理商 ID"},
					{"name": "product_id", "type": "string", "required": true, "desc": "同应用有效商品 ID，创建时冻结制卡快照"},
					{"name": "product_name", "type": "string", "required": false, "desc": "商品名称"},
					{"name": "product_type", "type": "string", "required": false, "desc": "商品类型"},
					{"name": "quantity", "type": "number", "required": true, "desc": "数量，最小 1"},
					{"name": "unit_price", "type": "number", "required": false, "desc": "单价；为空时会按商品价格结合代理折扣计算"},
					{"name": "remark", "type": "string", "required": false, "desc": "订单备注"},
				}), `{"id":1,"order_no":"SUP202604211000000001","app_id":"app_001","agent_id":"agent_001","agent_name":"华东总代","product_id":"prod_001","product_name":"月卡","product_type":"time","quantity":10,"unit_price":25.5,"total_price":255,"status":"pending","cards":[],"completed_at":null,"remark":"月度补货","admin_remark":"","user_id":"admin_001","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("POST", "/api/v1/agents/supply/:id/process", "处理供货订单", "将待处理供货订单转为处理中并生成卡密和审计记录", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"处理成功","cards":["ABCD-EFGH-IJKL-MNOP","QRST-UVWX-YZ12-3456"],"count":2}`),
				endpoint("POST", "/api/v1/agents/supply/:id/snapshot", "修复供货快照", "为快照待核对的供货订单选择同应用有效商品并一次性冻结制卡快照", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "product_id", "type": "string", "required": true, "desc": "用于冻结快照的同应用有效商品 ID"},
				}), `{"id":1,"order_no":"SUP202604211000000001","snapshot_status":"ready","snapshot_source":"admin_product"}`),
				endpoint("POST", "/api/v1/agents/supply/:id/cancel", "取消供货订单", "取消待处理供货订单并退还代理商余额", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"订单已取消，余额已退还"}`),
				endpoint("POST", "/api/v1/agents/supply/:id/retry", "重试供货订单", "将失败供货订单重新置为待处理", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已重新加入处理队列"}`),
				endpoint("DELETE", "/api/v1/agents/supply/:id", "删除供货订单", "仅允许删除待处理或失败的供货订单", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-agent-audit",
			"name": "管理端代理审计",
			"desc": "管理后台 `/api/v1/agents/audit` 的真实接口，用于追踪代理商提卡和使用情况",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/agents/audit", "获取审计记录列表", "按应用、代理商、状态、关键字和日期范围检索代理审计记录", true, mergeParams(adminAuthHeader, appIDQueryParam, agentIDQueryParam, statusQueryParam, keywordQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"id":"audit_001","card_id":"card_001","card_code":"ABCD-EFGH-IJKL-MNOP","app_id":"app_001","agent_id":"agent_001","agent_name":"华东总代","product_name":"月卡","supply_order_id":"1","supply_order":"SUP202604211000000001","fetch_time":"2026-04-21T10:05:00Z","use_time":"2026-04-21T10:20:00Z","use_user":"alice","status":"used","user_id":"admin_001","created_at":"2026-04-21T10:05:00Z","updated_at":"2026-04-21T10:20:00Z"}]}`),
				endpoint("GET", "/api/v1/agents/audit/stats", "获取审计记录统计", "返回审计记录总数、未使用、已使用和已过期数量", true, mergeParams(adminAuthHeader, appIDQueryParam, agentIDQueryParam), `{"total":120,"unused":48,"used":65,"expired":7}`),
				endpoint("GET", "/api/v1/agents/audit/:id", "获取单个审计记录", "根据审计记录 ID 获取详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"audit_001","card_id":"card_001","card_code":"ABCD-EFGH-IJKL-MNOP","app_id":"app_001","agent_id":"agent_001","agent_name":"华东总代","product_name":"月卡","supply_order_id":"1","supply_order":"SUP202604211000000001","fetch_time":"2026-04-21T10:05:00Z","use_time":"2026-04-21T10:20:00Z","use_user":"alice","status":"used","user_id":"admin_001","created_at":"2026-04-21T10:05:00Z","updated_at":"2026-04-21T10:20:00Z"}`),
				endpoint("POST", "/api/v1/agents/audit/sync", "同步审计记录状态", "从卡密实际状态同步代理审计记录状态", true, mergeParams(adminAuthHeader), `{"message":"同步完成","updated":18}`),
				endpoint("GET", "/api/v1/agents/audit/export", "导出审计记录", "导出最多 10000 条筛选后的代理审计记录简化数据；卡密字段为脱敏值，truncated 表示仍有匹配记录未导出", true, mergeParams(adminAuthHeader, appIDQueryParam, agentIDQueryParam, statusQueryParam), `{"count":2,"limit":10000,"truncated":false,"records":[{"card_code":"ABCD****MNOP","agent_name":"华东总代","product_name":"月卡","fetch_time":"2026-04-21 10:05:00","status":"used","use_user":"alice"}]}`),
			},
		},
		{
			"id":   "admin-sessions",
			"name": "管理端会话监控",
			"desc": "管理后台 `/api/v1/sessions` 的真实接口，用于查看在线状态、踢会话和清理离线数据",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/sessions", "获取会话列表", "按应用、在线状态和关键字检索会话", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, keywordQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"sess_001","app_id":"app_001","user_id":"user_001","device_id":"DEVICE001","device_info":"Windows 11","ip":"127.0.0.1","user_agent":"HexLM Client","last_heartbeat_at":"2026-04-21T10:20:00Z","status":"online","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:20:00Z","username":"alice"}]}`),
				endpoint("GET", "/api/v1/sessions/stats", "获取会话统计", "返回会话总数、在线数、离线数和当日峰值占位数据", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":28,"online":9,"offline":19,"peak_today":9}`),
				endpoint("POST", "/api/v1/sessions/:id/kick", "踢出单个会话", "根据会话 ID 强制踢出一个会话", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已踢出"}`),
				endpoint("POST", "/api/v1/sessions/kick-user", "踢出用户所有会话", "根据授权用户主键踢出其所有会话", true, mergeParams(adminAuthHeader, userIDBodyParam), `{"message":"已踢出","count":3}`),
				endpoint("POST", "/api/v1/sessions/clean", "清理离线会话", "清理 7 天前的离线会话，支持按应用限定范围", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"message":"清理完成","deleted":15}`),
			},
		},
		{
			"id":   "admin-operation-logs",
			"name": "管理端操作日志",
			"desc": "管理后台 `/api/v1/logs/operation` 的真实接口，用于查询后台操作轨迹",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/logs/operation", "获取操作日志", "按应用、模块、动作和日期范围检索后台操作日志", true, mergeParams(adminAuthHeader, appIDQueryParam, moduleQueryParam, actionQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"log_id":"log_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","user_id":"admin_001","module":"agent","action":"create","target_id":"agent_001","detail":"创建代理商: east-agent","ip":"127.0.0.1","user_agent":"Mozilla/5.0","success":true,"error":""}]}`),
			},
		},
		{
			"id":   "admin-script-error-logs",
			"name": "管理端脚本错误日志",
			"desc": "管理后台 `/api/v1/logs/script-errors` 的真实接口，用于排查客户端上报错误",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/logs/script-errors", "获取脚本错误日志", "按应用、级别、模块、关键字和日期范围检索客户端错误日志", true, mergeParams(adminAuthHeader, appIDQueryParam, levelQueryParam, moduleQueryParam, keywordQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"id":1,"created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z","app_id":"app_001","user_id":"admin_001","license_user_id":"user_001","username":"alice","session_id":"sess_001","device_id":"DEVICE001","device_info":"Windows 11","client_version":"3.2.0","ip":"127.0.0.1","user_agent":"HexLM Client","level":"error","module":"runtime","error_code":"RUNTIME_001","message":"脚本执行失败","stack":"stack trace","file_name":"main.js","line_no":18,"column_no":4,"extra_data":"{}"}]}`),
				endpoint("GET", "/api/v1/logs/script-errors/stats", "获取脚本错误统计", "返回错误总数、级别分布、今日数量和受影响用户数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":88,"error_count":52,"fatal_count":6,"warn_count":30,"today_count":12,"affected_users":9}`),
			},
		},
		{
			"id":   "admin-activation-logs",
			"name": "管理端激活日志",
			"desc": "管理后台 `/api/v1/logs/activation` 的真实接口，用于查看卡密使用和充值记录",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/logs/activation", "获取激活日志", "按应用、卡密类型、来源、关键字和日期范围检索激活日志", true, mergeParams(adminAuthHeader, appIDQueryParam, []gin.H{
					{"name": "card_type", "type": "query", "required": false, "desc": "按卡密类型过滤"},
					{"name": "source", "type": "query", "required": false, "desc": "按来源过滤，如 client/admin/agent"},
				}, keywordQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"log_id":"act_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","card_id":"card_001","card_code":"ABCD-EFGH-IJKL-MNOP","card_type":"time","license_user_id":"user_001","username":"alice","time_value":30,"points_value":0,"before_time":0,"before_points":0,"after_time":30,"after_points":0,"source":"client","ip":"127.0.0.1","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/logs/activation/stats", "获取激活日志统计", "返回激活总数、累计充值时长/点数和今日数量", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":320,"total_time":4680,"total_points":1800,"today_count":16}`),
			},
		},
		{
			"id":   "admin-balance-logs",
			"name": "管理端余额日志",
			"desc": "管理后台 `/api/v1/logs/balance` 的真实接口，用于查看余额、点数和金额变动",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/logs/balance", "获取余额变动记录", "按应用、授权用户、类型和日期范围检索余额日志", true, mergeParams(adminAuthHeader, appIDQueryParam, []gin.H{
					{"name": "license_user_id", "type": "query", "required": false, "desc": "按授权用户 ID 过滤"},
					{"name": "type", "type": "query", "required": false, "desc": "按变动类型过滤，如 recharge/consume/deduct/compensate/expire/admin"},
				}, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"log_id":"bal_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","license_user_id":"user_001","username":"alice","type":"recharge","time_change":30,"points_change":0,"money_change":0,"before_time":0,"before_points":0,"before_money":0,"after_time":30,"after_points":0,"after_money":0,"related_type":"order","related_id":"order_001","remark":"订单充值","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/logs/balance/stats", "获取余额变动统计", "返回余额日志总量、收入/支出和今日数量", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":420,"total_time_in":5600,"total_time_out":320,"total_points_in":2400,"total_points_out":180,"today_count":20}`),
			},
		},
		{
			"id":   "admin-unbind-logs",
			"name": "管理端解绑记录",
			"desc": "管理后台 `/api/v1/logs/unbind` 的真实接口，用于审批换机申请和查看解绑轨迹",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/logs/unbind", "获取解绑记录", "按应用、关键字、方式和日期范围检索解绑记录", true, mergeParams(adminAuthHeader, appIDQueryParam, keywordQueryParam, methodQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"unbind_log_id":"unbind_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","license_user_id":"user_001","username":"alice","old_device_id":"OLD-DEVICE","old_device_type":"desktop","new_device_id":"NEW-DEVICE","new_device_type":"desktop","method":"admin","reason":"更换电脑","status":"pending","processed_at":null,"processed_by":"","cost":0,"ip":"127.0.0.1","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/logs/unbind/stats", "获取解绑记录统计", "返回解绑总数、按方式统计和今日数量", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":42,"admin_count":18,"user_count":20,"system_count":4,"today_count":3}`),
				endpoint("PUT", "/api/v1/logs/unbind/:id/approve", "批准解绑申请", "批准待处理的换机申请并清除用户绑定设备", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已批准"}`),
				endpoint("PUT", "/api/v1/logs/unbind/:id/reject", "拒绝解绑申请", "拒绝待处理的换机申请", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已拒绝"}`),
			},
		},
		{
			"id":   "admin-announcements",
			"name": "管理端公告",
			"desc": "管理后台 `/api/v1/announcements` 的真实接口，用于维护公告和定时任务",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/announcements", "获取公告列表", "按应用、状态和公告类型检索公告", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, typeQueryParam, pagingQueryParams), `{"total":1,"items":[{"id":"ann_001","app_id":"app_001","title":"系统维护通知","content":"今晚 23:00 进行维护","type":"popup","priority":10,"status":"published","published_at":"2026-04-21T10:00:00Z","expires_at":"2026-04-22T00:00:00Z","pinned":true,"target_users":"all","target_version":"","view_count":128,"trigger_type":"login","trigger_value":0,"idle_minutes":0,"category":"user","user_id":"admin_001","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z"}]}`),
				endpoint("GET", "/api/v1/announcements/:id", "获取单个公告", "根据公告 ID 获取公告详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"ann_001","app_id":"app_001","title":"系统维护通知","content":"今晚 23:00 进行维护","type":"popup","priority":10,"status":"published","published_at":"2026-04-21T10:00:00Z","expires_at":"2026-04-22T00:00:00Z","pinned":true,"target_users":"all","target_version":"","view_count":128,"trigger_type":"login","trigger_value":0,"idle_minutes":0,"category":"user","user_id":"admin_001","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("POST", "/api/v1/announcements", "创建公告", "创建公告，未传 type 时默认 popup，未传 status 时默认 draft，未传 target_users 时默认 all", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "title", "type": "string", "required": true, "desc": "公告标题"},
					{"name": "content", "type": "string", "required": false, "desc": "公告内容"},
					{"name": "type", "type": "string", "required": false, "desc": "公告类型，如 popup/banner"},
					{"name": "priority", "type": "number", "required": false, "desc": "优先级，越大越靠前"},
					{"name": "status", "type": "string", "required": false, "desc": "状态，如 draft/published/archived"},
					{"name": "expires_at", "type": "string", "required": false, "desc": "过期时间，支持 RFC3339 或 2006-01-02 15:04:05"},
					{"name": "pinned", "type": "boolean", "required": false, "desc": "是否置顶"},
					{"name": "target_users", "type": "string", "required": false, "desc": "目标用户，如 all/online/vip/version"},
					{"name": "target_version", "type": "string", "required": false, "desc": "目标版本"},
					{"name": "trigger_type", "type": "string", "required": false, "desc": "触发方式，如 login/idle/days"},
					{"name": "trigger_value", "type": "number", "required": false, "desc": "触发值"},
					{"name": "idle_minutes", "type": "number", "required": false, "desc": "空闲分钟数"},
				}), `{"id":"ann_001","app_id":"app_001","title":"系统维护通知","content":"今晚 23:00 进行维护","type":"popup","priority":10,"status":"draft","published_at":null,"expires_at":"2026-04-22T00:00:00Z","pinned":true,"target_users":"all","target_version":"","view_count":0,"trigger_type":"login","trigger_value":0,"idle_minutes":0,"category":"user","user_id":"admin_001","created_at":"2026-04-21T10:00:00Z","updated_at":"2026-04-21T10:00:00Z"}`),
				endpoint("PUT", "/api/v1/announcements/:id", "更新公告", "局部更新公告字段；首次更新为 published 时会自动写入 published_at", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "title", "type": "string", "required": false, "desc": "新的标题"},
					{"name": "content", "type": "string", "required": false, "desc": "新的内容"},
					{"name": "type", "type": "string", "required": false, "desc": "新的公告类型"},
					{"name": "priority", "type": "number", "required": false, "desc": "新的优先级"},
					{"name": "status", "type": "string", "required": false, "desc": "新的状态"},
					{"name": "expires_at", "type": "string", "required": false, "desc": "新的过期时间"},
					{"name": "pinned", "type": "boolean", "required": false, "desc": "是否置顶"},
					{"name": "target_users", "type": "string", "required": false, "desc": "新的目标用户"},
					{"name": "target_version", "type": "string", "required": false, "desc": "新的目标版本"},
					{"name": "trigger_type", "type": "string", "required": false, "desc": "新的触发方式"},
					{"name": "trigger_value", "type": "number", "required": false, "desc": "新的触发值"},
					{"name": "idle_minutes", "type": "number", "required": false, "desc": "新的空闲分钟数"},
				}), `{"id":"ann_001","app_id":"app_001","title":"系统维护通知","content":"今晚 23:00 进行维护","type":"popup","priority":20,"status":"published","published_at":"2026-04-21T10:10:00Z","expires_at":"2026-04-22T00:00:00Z","pinned":true,"target_users":"all","target_version":"","view_count":128,"trigger_type":"login","trigger_value":0,"idle_minutes":0,"category":"user","user_id":"admin_001","created_at":"2026-04-21T09:00:00Z","updated_at":"2026-04-21T10:10:00Z"}`),
				endpoint("POST", "/api/v1/announcements/:id/publish", "发布公告", "将公告状态直接更新为 published 并写入发布时间", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"发布成功"}`),
				endpoint("DELETE", "/api/v1/announcements/:id", "删除公告", "删除指定公告", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
				endpoint("POST", "/api/v1/announcements/tasks", "创建公告任务", "创建定时公告任务，默认状态为 pending", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "title", "type": "string", "required": true, "desc": "任务标题"},
					{"name": "content", "type": "string", "required": false, "desc": "任务内容"},
					{"name": "type", "type": "string", "required": false, "desc": "公告类型，默认 popup"},
					{"name": "target", "type": "string", "required": false, "desc": "目标用户，默认 all"},
					{"name": "target_version", "type": "string", "required": false, "desc": "目标版本"},
					{"name": "scheduled_at", "type": "string", "required": true, "desc": "计划时间，支持 2006-01-02T15:04 或 2006-01-02 15:04:05"},
				}), `{"id":"task_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","title":"版本上线公告","content":"3.2.0 已发布","type":"popup","target":"all","target_version":"","scheduled_at":"2026-04-21T20:00:00Z","status":"pending","progress":0,"sent_count":0,"read_count":0,"fail_reason":"","user_id":"admin_001"}`),
				endpoint("POST", "/api/v1/announcements/tasks/:id/:action", "更新公告任务状态", "对公告任务执行 pause 或 resume", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "id", "type": "path", "required": true, "desc": "任务 ID"},
					{"name": "action", "type": "path", "required": true, "desc": "操作，仅支持 pause 或 resume"},
				}), `{"message":"已暂停"}`),
				endpoint("POST", "/api/v1/announcements/tasks/:id/retry", "重试公告任务", "将失败的公告任务重新置为 pending", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已重新加入队列"}`),
				endpoint("POST", "/api/v1/announcements/tasks/:id/send", "立即发送公告任务", "立即发送待处理或已暂停的公告任务", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"发送成功","target_count":256}`),
				endpoint("DELETE", "/api/v1/announcements/tasks/:id", "删除公告任务", "删除指定公告任务", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-system",
			"name": "管理端系统状态",
			"desc": "管理后台系统信息、安全配置、更新日志与接口文档导出",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/openapi.yaml", "导出 OpenAPI 文档", "导出基于现有接口文档元数据生成的 OpenAPI 3.0 YAML 文档", true, mergeParams(adminAuthHeader), `{"openapi":"3.0.3","info":{"title":"HexLM API","version":"3.3.0"},"paths":{"/public/client/config":{"get":{"summary":"获取客户端配置"}}}}`),
				endpoint("GET", "/api/v1/system/status", "获取系统状态", "返回服务状态、系统指标和最近事件", true, mergeParams(adminAuthHeader), `{"services":[{"id":"api","name":"API 服务","status":"operational","latency":12,"uptime":"1天2时","uptime_seconds":93600,"start_time":"2026-04-20 08:00:00"}],"metrics":[{"id":"cpu","name":"CPU","value":22.5,"used":"22.5%","total":"8 核心","max":100,"unit":"%"}],"incidents":[]}`),
				endpointWithSchema("GET", "/api/v1/system/metrics", "获取系统指标", "返回 CPU、内存、磁盘与数据库连接池及心跳诊断指标", true, mergeParams(adminAuthHeader), `{"metrics":[{"id":"cpu","name":"CPU","value":22.5,"used":"22.5%","total":"8 核心","max":100,"unit":"%"}],"database":{"available":true,"database_type":"sqlite","wait_count":0,"wait_duration_ms":0,"sqlite_lock_conflicts":0},"heartbeat_diagnostics":{"total":0,"by_stage":{"client_auth":0},"by_reason":{"timestamp":0,"persistence_enqueued":0,"persistence_queue_full":0,"persistence_flush_success":0,"persistence_flush_error":0,"persistence_flush_cancelled":0,"persistence_flush_dropped":0}}}`, []gin.H{
					schemaField("metrics", "array", true, schemaField("id", "string", true), schemaField("name", "string", true), schemaField("value", "number", true), schemaField("used", "string", true), schemaField("total", "string", true), schemaField("max", "number", true), schemaField("unit", "string", true)),
					schemaField("database", "object", true, schemaField("available", "boolean", true), schemaField("database_type", "string", true), schemaField("wait_count", "number", true), schemaField("wait_duration_ms", "number", true), schemaField("sqlite_lock_conflicts", "number", true)),
					schemaField("heartbeat_diagnostics", "object", true,
						schemaField("total", "number", true),
						schemaField("by_stage", "object", true, schemaField("client_auth", "number", false)),
						schemaField("by_reason", "object", true, schemaField("timestamp", "number", false), schemaField("persistence_enqueued", "number", false), schemaField("persistence_queue_full", "number", false), schemaField("persistence_flush_success", "number", false), schemaField("persistence_flush_error", "number", false), schemaField("persistence_flush_cancelled", "number", false), schemaField("persistence_flush_dropped", "number", false)),
					),
				}),
				endpoint("GET", "/api/v1/system/services", "获取服务状态", "返回系统服务状态和最近事件", true, mergeParams(adminAuthHeader), `{"services":[{"id":"db","name":"数据库","status":"operational","latency":4,"uptime":"1天2时","uptime_seconds":93600,"start_time":"2026-04-20 08:00:00"}],"incidents":[]}`),
				endpoint("GET", "/api/v1/system/about", "获取系统关于信息", "返回系统版本、技术栈和相关链接", true, mergeParams(adminAuthHeader), `{"system_info":{"name":"HexLM","version":"3.2.0","build_date":"2025-01-15","build_number":"20250115.001","license":"Enterprise","environment":"Development","go_version":"go1.25.0","platform":"windows/amd64"},"features":[{"icon":"Shield","title":"安全授权","desc":"多重加密保护，防破解防盗用"}],"tech_stack":[{"name":"Vue","version":"3.5.24","category":"前端框架"}],"team_members":[{"name":"技术团队","role":"核心开发与维护"}],"links":[{"icon":"FileText","title":"使用文档","url":"/docs/api","desc":"完整的接入和使用指南"}]}`),
				endpointWithSchema("GET", "/api/v1/system/accounts", "获取后台账户列表", "返回账户管理页面使用的后台账户列表、权限状态和头像元数据", true, mergeParams(adminAuthHeader), `{"total":1,"items":[{"id":"admin","username":"admin","display_name":"系统管理员","email":"admin@hexlm.local","role":"super_admin","status":"enabled","email_state":"verified","active_sessions":1,"created_at":"2026-07-01T10:18:00Z","last_login_at":"2026-07-05T01:48:00Z","last_changed_at":"2026-07-04T23:16:00Z","two_factor_enabled":false,"password_state":"正常","failed_login_count":0,"locked_reason":"无","last_success_login":"2026-07-05 01:48","last_failed_login":"无","note":"","avatar":{"seed":"admin","color":"#2563eb","initials":"A"}}]}`, []gin.H{
					schemaField("total", "number", true),
					schemaField("items", "array", true,
						schemaField("id", "string", true),
						schemaField("username", "string", true),
						schemaField("display_name", "string", true),
						schemaField("email", "string", true),
						schemaField("role", "string", true),
						schemaField("status", "string", true),
						schemaField("email_state", "string", true),
						schemaField("active_sessions", "number", true),
						schemaField("created_at", "string", true),
						schemaField("last_login_at", "string", false),
						schemaField("last_changed_at", "string", true),
						schemaField("two_factor_enabled", "boolean", true),
						schemaField("password_state", "string", true),
						schemaField("failed_login_count", "number", true),
						schemaField("locked_reason", "string", true),
						schemaField("last_success_login", "string", true),
						schemaField("last_failed_login", "string", true),
						schemaField("note", "string", true),
						schemaField("avatar", "object", true,
							schemaField("seed", "string", true),
							schemaField("color", "string", true),
							schemaField("initials", "string", true),
						),
					),
				}),
				endpoint("GET", "/api/v1/system/accounts/:id", "获取后台账户详情", "根据账户 ID 返回账户管理抽屉使用的账户详情", true, mergeParams(adminAuthHeader, idPathParam), `{"id":"admin","username":"admin","display_name":"系统管理员","email":"admin@hexlm.local","role":"super_admin","status":"enabled","email_state":"verified","active_sessions":1,"created_at":"2026-07-01T10:18:00Z","last_login_at":"2026-07-05T01:48:00Z","last_changed_at":"2026-07-04T23:16:00Z","two_factor_enabled":false,"password_state":"正常","failed_login_count":0,"locked_reason":"无","last_success_login":"2026-07-05 01:48","last_failed_login":"无","note":"","force_password_change":false,"last_login_ip":"127.0.0.1","last_failed_login_ip":"","locked_at":null,"password_changed_at":"2026-07-01T10:18:00Z","avatar":{"seed":"admin","color":"#2563eb","initials":"A"}}`),
				docsMCPTokenEndpoint("GET", "/api/v1/system/accounts/:id/mcp-tokens", "获取账户 MCP Token", "仅 super-admin 可读取账户的 MCP Token 安全元数据；响应不会包含 Token 明文或哈希", true, mergeParams(adminAuthHeader, idPathParam), `{"total":1,"items":[{"id":"mcp_token_001","owner_user_id":"admin","name":"生产自动化","prefix":"hlm_mcp_a1b2","permission_level":"operations","expires_at":"2026-11-18T00:00:00Z","revoked_at":null,"last_used_at":"2026-08-20T01:30:00Z","created_at":"2026-08-20T01:00:00Z"}]}`),
				docsMCPTokenEndpoint("POST", "/api/v1/system/accounts/:id/mcp-tokens", "创建账户 MCP Token", "仅 super-admin 可创建账户 MCP Token。Token 明文仅在本次成功响应中返回一次，之后只能读取安全元数据", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": true, "desc": "Token 名称，最多 80 个字符"},
					{"name": "permission_level", "type": "string", "required": true, "desc": "权限级别，支持 read_only 或 operations"},
					{"name": "expires_at", "type": "string", "required": true, "desc": "到期时间，必须晚于当前时间，RFC 3339 格式"},
				}), `{"token":"hlm_mcp_example_not_real","metadata":{"id":"mcp_token_001","owner_user_id":"admin","name":"生产自动化","prefix":"hlm_mcp_a1b2","permission_level":"operations","expires_at":"2026-11-18T00:00:00Z","revoked_at":null,"last_used_at":null,"created_at":"2026-08-20T01:00:00Z"}}`),
				docsMCPTokenEndpoint("DELETE", "/api/v1/system/accounts/:id/mcp-tokens/:token_id", "撤销账户 MCP Token", "仅 super-admin 可不可逆撤销指定账户的 MCP Token；响应不会包含 Token 明文或哈希", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "token_id", "type": "path", "required": true, "desc": "MCP Token ID"},
				}), `{"id":"mcp_token_001","owner_user_id":"admin","name":"生产自动化","prefix":"hlm_mcp_a1b2","permission_level":"operations","expires_at":"2026-11-18T00:00:00Z","revoked_at":"2026-08-20T02:00:00Z","last_used_at":"2026-08-20T01:30:00Z","created_at":"2026-08-20T01:00:00Z"}`),
				endpoint("POST", "/api/v1/system/accounts", "创建后台账户", "仅 super-admin 可创建账户管理中的后台账户，并写入账户操作日志", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "username", "type": "string", "required": true, "desc": "登录用户名"},
					{"name": "password", "type": "string", "required": true, "desc": "初始密码，需满足账户密码规则"},
					{"name": "display_name", "type": "string", "required": false, "desc": "显示名，留空时按用户名生成"},
					{"name": "email", "type": "string", "required": false, "desc": "账户邮箱"},
					{"name": "role", "type": "string", "required": false, "desc": "权限角色，支持 super_admin/admin/auditor/readonly_ops"},
					{"name": "status", "type": "string", "required": false, "desc": "账户状态，支持 enabled/disabled/locked/pending"},
					{"name": "note", "type": "string", "required": false, "desc": "备注"},
				}), `{"id":"admin_002","username":"operator","display_name":"运维账户","email":"ops@example.test","role":"admin","status":"enabled","email_state":"verified","active_sessions":0,"created_at":"2026-07-06T01:00:00Z","last_login_at":null,"last_changed_at":"2026-07-06T01:00:00Z","two_factor_enabled":false,"password_state":"正常","failed_login_count":0,"locked_reason":"无","last_success_login":"无","last_failed_login":"无","note":"值班账户","avatar":{"seed":"admin_002","color":"#0891b2","initials":"O"}}`),
				endpoint("PUT", "/api/v1/system/accounts/:id", "更新后台账户", "仅 super-admin 可更新账户基础信息、角色、状态和备注，并写入账户操作日志", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "display_name", "type": "string", "required": false, "desc": "显示名"},
					{"name": "email", "type": "string", "required": false, "desc": "账户邮箱"},
					{"name": "role", "type": "string", "required": false, "desc": "权限角色，支持 super_admin/admin/auditor/readonly_ops"},
					{"name": "status", "type": "string", "required": false, "desc": "账户状态，支持 enabled/disabled/locked/pending"},
					{"name": "note", "type": "string", "required": false, "desc": "备注"},
				}), `{"id":"admin_002","username":"operator","display_name":"运维账户","email":"ops@example.test","role":"admin","status":"locked","email_state":"verified","active_sessions":0,"created_at":"2026-07-06T01:00:00Z","last_login_at":null,"last_changed_at":"2026-07-06T01:10:00Z","two_factor_enabled":false,"password_state":"正常","failed_login_count":0,"locked_reason":"无","last_success_login":"无","last_failed_login":"无","note":"临时锁定","avatar":{"seed":"admin_002","color":"#0891b2","initials":"O"}}`),
				endpoint("DELETE", "/api/v1/system/accounts/:id", "删除后台账户", "仅 super-admin 可软删除指定后台账户；不能删除当前账户或最后一个可登录 super-admin", true, mergeParams(adminAuthHeader, idPathParam), apiDocsSuccessResponse),
				endpoint("POST", "/api/v1/system/accounts/:id/reset-password", "重置后台账户密码", "仅 super-admin 可为指定后台账户设置新密码，并清除失败登录计数", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "new_password", "type": "string", "required": true, "desc": "新密码，需满足账户密码规则"},
				}), apiDocsSuccessResponse),
				endpoint("POST", "/api/v1/system/accounts/:id/force-password-change", "设置强制改密", "仅 super-admin 可开启或关闭指定后台账户下次登录后的强制改密标记", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "force", "type": "boolean", "required": true, "desc": "是否强制改密"},
				}), apiDocsSuccessResponse),
				endpoint("POST", "/api/v1/system/accounts/:id/unlock", "解锁后台账户", "仅 super-admin 可将锁定账户恢复为 enabled，并清除失败登录计数和锁定原因", true, mergeParams(adminAuthHeader, idPathParam), apiDocsSuccessResponse),
				endpoint("POST", "/api/v1/system/accounts/:id/send-verification-email", "发送账户邮箱验证", "仅 super-admin 可尝试向账户邮箱发送验证邮件；当前未接入时返回明确错误", true, mergeParams(adminAuthHeader, idPathParam), apiDocsSuccessResponse),
				endpoint("GET", "/api/v1/system/accounts/:id/audit", "获取后台账户审计", "返回指定后台账户最近的敏感操作日志", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "limit", "type": "query", "required": false, "desc": "返回条数，范围 1-50，默认 10"},
				}), `{"total":1,"items":[{"log_id":"log_001","created_at":"2026-07-06T01:12:00Z","app_id":"","user_id":"admin","module":"account","action":"update","target_id":"admin_002","detail":"更新账户: operator","ip":"127.0.0.1","user_agent":"Mozilla/5.0","success":true,"error":""}]}`),
				endpoint("GET", "/api/v1/system/accounts/:id/sessions", "获取后台账户会话", "返回指定后台账户关联的会话记录", true, mergeParams(adminAuthHeader, idPathParam), `{"total":1,"items":[{"id":"session_001","app_id":"admin","device_id":"DEVICE001","device_info":"Windows 11","ip":"127.0.0.1","user_agent":"Mozilla/5.0","status":"online","created_at":"2026-07-06T01:00:00Z","updated_at":"2026-07-06T01:10:00Z","last_heartbeat_at":"2026-07-06T01:10:00Z"}]}`),
				endpoint("POST", "/api/v1/system/accounts/:id/sessions/revoke", "撤销后台账户会话", "仅 super-admin 可将指定后台账户的在线会话全部置为离线", true, mergeParams(adminAuthHeader, idPathParam), `{"success":true,"revoked":1}`),
				endpoint("POST", "/api/v1/system/accounts/:id/sessions/:session_id/revoke", "撤销后台账户单个会话", "仅 super-admin 可将指定后台账户的一条在线会话置为离线", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "session_id", "type": "path", "required": true, "desc": "会话 ID"},
				}), apiDocsSuccessResponse),
				endpoint("GET", "/api/v1/system/security", "获取安全中心状态", "返回 JWT、验证码和验证场景配置状态", true, mergeParams(adminAuthHeader), `{"jwt":{"version":3,"secret_preview":"abc***xyz","access_token_expire":7200,"refresh_token_expire":604800},"captcha":{"enabled":true,"complexity":"medium","lock_enabled":true,"userip_window_seconds":300,"userip_max_fails":5,"userip_lock_seconds":600,"ip_window_seconds":300,"ip_max_fails":20,"ip_lock_seconds":600,"registration_ip_daily_limit":0},"challenges":{"email_enabled":true,"sms_enabled":false,"scenes":["login","reset_pwd"]}}`),
				endpoint("PUT", "/api/v1/system/security", "更新安全中心配置", "更新验证场景、图形验证码和锁定策略", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "scenes", "type": "array", "required": false, "desc": "启用的验证场景列表"},
					{"name": "captcha_enabled", "type": "boolean", "required": false, "desc": "是否启用图形验证码"},
					{"name": "captcha_complexity", "type": "string", "required": false, "desc": "验证码复杂度，支持 low/medium/high"},
					{"name": "captcha_lock_enabled", "type": "boolean", "required": false, "desc": "是否启用登录失败锁定"},
					{"name": "captcha_lock_userip_window_seconds", "type": "number", "required": false, "desc": "用户名+IP 失败窗口秒数"},
					{"name": "captcha_lock_userip_max_fails", "type": "number", "required": false, "desc": "用户名+IP 最大失败次数"},
					{"name": "captcha_lock_userip_lock_seconds", "type": "number", "required": false, "desc": "用户名+IP 锁定秒数"},
					{"name": "captcha_lock_ip_window_seconds", "type": "number", "required": false, "desc": "IP 失败窗口秒数"},
					{"name": "captcha_lock_ip_max_fails", "type": "number", "required": false, "desc": "IP 最大失败次数"},
					{"name": "captcha_lock_ip_lock_seconds", "type": "number", "required": false, "desc": "IP 锁定秒数"},
					{"name": "registration_ip_daily_limit", "type": "number", "required": false, "desc": "单个 IP 每日成功注册上限，0 表示不限制"},
				}), `{"message":"安全中心配置已保存"}`),
				endpoint("POST", "/api/v1/system/security/jwt", "执行 JWT 操作", "执行 rotate 或 invalidate 操作更新 JWT 状态", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "action", "type": "string", "required": true, "desc": "动作，仅支持 rotate 或 invalidate"},
				}), `{"message":"操作成功","version":4}`),
				endpoint("POST", "/api/v1/system/security/app-keys/reencrypt", "应用密钥重加密", "先 dry-run 检查 apps 表密文字段可解密性，再确认执行重新封装应用密钥密文", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "dry_run", "type": "boolean", "required": true, "desc": "是否仅检查不写回"},
					{"name": "confirm", "type": "boolean", "required": false, "desc": "执行写回时必须为 true"},
				}), `{"dry_run":true,"total_apps":2,"checked_apps":2,"reencrypted_apps":0,"skipped_apps":0,"total_fields":12,"checked_fields":12,"reencrypted_fields":0,"failed_fields":0,"failures":[]}`),
				endpoint("GET", "/api/v1/system/webhooks", "获取网络钩子渠道", "分页获取系统级网络钩子渠道列表，敏感配置会脱敏返回", true, mergeParams(adminAuthHeader, pagingQueryParams, []gin.H{
					{"name": "provider", "type": "query", "required": false, "desc": "渠道类型，如 telegram/dingtalk/wecom/feishu/discord/bark/slack/teams/matrix/generic"},
					{"name": "status", "type": "query", "required": false, "desc": "渠道状态，如 active/inactive"},
					{"name": "enabled", "type": "query", "required": false, "desc": "是否启用"},
				}), `{"total":1,"items":[{"channel_id":"wh_001","name":"运维告警","provider":"dingtalk","enabled":true,"status":"active","min_level":"warning","event_types":"[\"system.alert\"]","config":"{\"webhook_url\":\"https://****\"}","sort_order":0}]}`),
				endpoint("POST", "/api/v1/system/webhooks", "创建网络钩子渠道", "创建系统级网络钩子渠道，支持通用 Webhook、Telegram、Bark、Discord、钉钉、企业微信、飞书、Slack、Microsoft Teams 和 Matrix", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "name", "type": "string", "required": true, "desc": "渠道名称"},
					{"name": "provider", "type": "string", "required": true, "desc": "渠道类型"},
					{"name": "enabled", "type": "boolean", "required": false, "desc": "是否启用，默认 true"},
					{"name": "status", "type": "string", "required": false, "desc": "渠道状态，默认 active"},
					{"name": "min_level", "type": "string", "required": false, "desc": "最低通知级别，支持 info/warning/critical"},
					{"name": "event_types", "type": "array", "required": false, "desc": "订阅事件类型列表"},
					{"name": "config", "type": "object", "required": false, "desc": "渠道配置，敏感字段保存后脱敏返回"},
					{"name": "description", "type": "string", "required": false, "desc": "备注说明"},
				}), `{"channel_id":"wh_001","name":"运维告警","provider":"dingtalk","enabled":true,"status":"active","min_level":"warning","config":"{\"webhook_url\":\"https://****\"}"}`),
				endpoint("GET", "/api/v1/system/webhooks/:id", "获取网络钩子渠道详情", "获取单个系统级网络钩子渠道详情，敏感配置会脱敏返回", true, mergeParams(adminAuthHeader, idPathParam), `{"channel_id":"wh_001","name":"运维告警","provider":"dingtalk","enabled":true,"status":"active","min_level":"warning"}`),
				endpoint("PUT", "/api/v1/system/webhooks/:id", "更新网络钩子渠道", "更新系统级网络钩子渠道；传回脱敏占位的敏感配置会保留原值", true, mergeParams(adminAuthHeader, idPathParam, []gin.H{
					{"name": "name", "type": "string", "required": false, "desc": "渠道名称"},
					{"name": "provider", "type": "string", "required": false, "desc": "渠道类型"},
					{"name": "enabled", "type": "boolean", "required": false, "desc": "是否启用"},
					{"name": "status", "type": "string", "required": false, "desc": "渠道状态"},
					{"name": "min_level", "type": "string", "required": false, "desc": "最低通知级别"},
					{"name": "event_types", "type": "array", "required": false, "desc": "订阅事件类型列表"},
					{"name": "config", "type": "object", "required": false, "desc": "渠道配置"},
					{"name": "description", "type": "string", "required": false, "desc": "备注说明"},
				}), `{"channel_id":"wh_001","name":"运维告警","provider":"dingtalk","enabled":false,"status":"active","min_level":"warning"}`),
				endpoint("POST", "/api/v1/system/webhooks/sort", "更新网络钩子渠道排序", "批量保存系统级网络钩子渠道在左侧列表中的显示顺序", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "orders", "type": "array", "required": true, "desc": "排序数组，元素含 id 和 sort_order"},
				}), `{"message":"排序更新成功"}`),
				endpoint("POST", "/api/v1/system/webhooks/:id/test", "测试网络钩子渠道", "向指定网络钩子渠道发送一条测试消息并记录投递结果", true, mergeParams(adminAuthHeader, idPathParam), `{"success":true,"status_code":200,"request":"POST https://example.test/webhook","response_body":"{\"ok\":true}"}`),
				endpoint("DELETE", "/api/v1/system/webhooks/:id", "删除网络钩子渠道", "删除指定系统级网络钩子渠道", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
				endpoint("GET", "/api/v1/system/webhook-deliveries", "获取网络钩子投递日志", "分页获取系统级网络钩子投递日志", true, mergeParams(adminAuthHeader, pagingQueryParams, []gin.H{
					{"name": "channel_id", "type": "query", "required": false, "desc": "渠道 ID"},
					{"name": "status", "type": "query", "required": false, "desc": "投递状态，如 pending/processing/success/failed/retrying"},
					{"name": "level", "type": "query", "required": false, "desc": "通知级别"},
					{"name": "event_type", "type": "query", "required": false, "desc": "事件类型"},
				}), `{"total":1,"items":[{"delivery_id":"del_001","created_at":"2026-07-06T10:00:00Z","updated_at":"2026-07-06T10:01:00Z","channel_id":"wh_001","event_type":"system.alert","level":"critical","status":"failed","attempts":3,"next_retry_at":null,"sent_at":null,"request_summary":"POST https://example.test/webhook","response_status":504,"response_body_excerpt":"timeout","error_message":"timeout"}]}`),
				endpoint("POST", "/api/v1/system/webhook-deliveries/:id/replay", "重放失败的网络钩子投递", "保留原失败记录，并创建一条新的待投递记录；仅 failed 状态可重放", true, mergeParams(adminAuthHeader, idPathParam), `{"delivery_id":"del_replay_001","channel_id":"wh_001","event_type":"system.alert","level":"critical","status":"pending","attempts":0}`),
				endpoint("DELETE", "/api/v1/system/webhook-deliveries", "删除网络钩子投递日志", "按渠道清空系统级网络钩子投递日志", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "channel_id", "type": "query", "required": true, "desc": "渠道 ID"},
				}), `{"message":"删除成功","deleted":1}`),
				endpoint("GET", apiDocsSystemChangelogPath, "获取系统更新日志", "分页获取系统更新日志列表及全量统计", true, mergeParams(adminAuthHeader, pagingQueryParams), `{"items":[{"id":"chg_001","version":"3.2.0","date":"2026-04-21","tag":"stable","changes":[{"type":"added","content":"补充接口文档"}]}],"total":12,"page":1,"page_size":10,"stats":{"total":12,"feature":20,"fix":31,"improve":15}}`),
				endpoint("POST", apiDocsSystemChangelogPath, "创建系统更新日志", "在启用 changelog.manage 时创建一条更新日志", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "version", "type": "string", "required": true, "desc": "版本号"},
					{"name": "date", "type": "string", "required": true, "desc": "发布日期"},
					{"name": "tag", "type": "string", "required": false, "desc": "标签，如 stable/beta"},
					{"name": "changes", "type": "array", "required": true, "desc": "变更项列表"},
				}), `{"message":"发布成功","id":"chg_001"}`),
				endpoint("DELETE", "/api/v1/system/changelog/:id", "删除系统更新日志", "在启用 changelog.manage 时删除一条更新日志", true, mergeParams(adminAuthHeader, idPathParam), apiDocsDeleteSuccessResponse),
				endpoint("GET", "/api/v1/system/debug", "获取系统调试信息", "返回平台、进程、内存和磁盘等调试信息", true, mergeParams(adminAuthHeader), `{"platform":"windows","arch":"amd64","isWindows":true,"pid":12345,"numCPU":8,"cachedCPU":22.5,"goroutine":36,"memory":{"total_bytes":34359738368,"used_bytes":21045339750,"available":"12.4 GB","used_gb":19.6,"total_gb":32,"percent":61.2,"used_percent":61.2},"disk":{"path":"C:\\\\","used_gb":128.4,"total_gb":512,"percent":25.1},"process_memory_mb":128.5}`),
				endpoint("GET", "/api/v1/system/debug-mode", "获取更新日志编辑状态", "返回当前是否允许编辑系统更新日志", true, mergeParams(adminAuthHeader), `{"debug":true,"enabled":true}`),
				endpoint("GET", "/api/v1/system/configs", "获取系统配置", "按类别获取系统配置，敏感字段会脱敏返回", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "category", "type": "query", "required": false, "desc": "配置类别，如 email/sms/general"},
				}), `{"email.smtp_host":{"value":"smtp.example.com","category":"email","encrypted":false},"email.password":{"value":"ab****yz","category":"email","encrypted":true}}`),
				endpoint("PUT", "/api/v1/system/configs/:category", "更新系统配置", "批量更新指定类别的系统配置", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "category", "type": "path", "required": true, "desc": "配置类别，仅支持 email 或 sms"},
					{"name": "configs", "type": "object", "required": true, "desc": "配置键值对"},
				}), `{"message":"配置已保存"}`),
				endpoint("POST", "/api/v1/system/configs/test-email", "测试邮件配置", "使用当前邮件配置向指定邮箱发送测试邮件", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "to", "type": "string", "required": true, "desc": "测试接收邮箱"},
				}), `{"message":"测试邮件已发送"}`),
				endpoint("POST", "/api/v1/system/configs/test-sms", "测试短信配置", "使用当前短信配置向指定手机号发送测试短信", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "phone", "type": "string", "required": true, "desc": "测试手机号"},
				}), `{"message":"测试短信已发送"}`),
				endpoint("GET", "/api/v1/system/error-code-mappings", "获取状态码映射", "获取指定应用的状态码映射表", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"app_id":"app_001","mappings":{"100":5342,"109":6451}}`),
				endpoint("POST", "/api/v1/system/error-code-mappings", "保存单个状态码映射", "创建或更新一个状态码映射", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "应用 ID"},
					{"name": "original_code", "type": "number", "required": true, "desc": "原始状态码"},
					{"name": "mapped_code", "type": "number", "required": true, "desc": "映射后的状态码"},
				}), `{"message":"保存成功","mapping":{"app_id":"app_001","original_code":100,"mapped_code":5342}}`),
				endpoint("POST", "/api/v1/system/error-code-mappings/batch", "批量保存状态码映射", "批量写入指定应用的状态码映射表", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "应用 ID"},
					{"name": "mappings", "type": "object", "required": true, "desc": "映射字典，key 为原始状态码字符串，value 为映射状态码"},
				}), `{"message":"批量保存成功"}`),
				endpoint("POST", "/api/v1/system/error-code-mappings/generate", "生成随机状态码映射", "为指定应用生成一套随机不重复的状态码映射", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"message":"随机映射生成成功","app_id":"app_001","mappings":{"100":5342,"101":6451}}`),
				endpoint("DELETE", "/api/v1/system/error-code-mappings", "删除状态码映射", "删除指定应用中的一个状态码映射", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "query", "required": true, "desc": "应用 ID"},
					{"name": "original_code", "type": "query", "required": true, "desc": "原始状态码"},
				}), apiDocsDeleteSuccessResponse),
			},
		},
		{
			"id":   "admin-compensations",
			"name": "管理端补偿记录",
			"desc": "管理后台 `/api/v1/compensations` 的真实接口，用于创建补偿和查看补偿统计",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/compensations", "获取补偿记录", "按应用、状态、关键字和日期范围检索补偿记录", true, mergeParams(adminAuthHeader, appIDQueryParam, statusQueryParam, keywordQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"record_id":"comp_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","license_user_id":"user_001","username":"alice","type":"time","time_value":30,"points_value":0,"reason":"服务中断补偿","status":"approved","processed_at":"2026-04-21T10:05:00Z","operator_id":"admin_001","operator_name":"admin","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/compensations/stats", "获取补偿统计", "返回补偿总数、待审核/已通过/已拒绝数量，以及已通过补偿的累计时长、点数和受益用户数", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total":42,"pending":5,"approved":34,"rejected":3,"total_time":960,"total_points":1200,"today_count":3,"user_count":18}`),
				endpoint("POST", "/api/v1/compensations", "创建补偿", "创建待审核的补偿记录，待批准后再执行余额补偿", true, mergeParams(adminAuthHeader, []gin.H{
					{"name": "app_id", "type": "string", "required": true, "desc": "归属应用 ID"},
					{"name": "license_user_id", "type": "string", "required": true, "desc": "授权用户 ID"},
					{"name": "type", "type": "string", "required": false, "desc": "补偿类型，如 time 或 points"},
					{"name": "time_value", "type": "number", "required": false, "desc": "补偿时长"},
					{"name": "points_value", "type": "number", "required": false, "desc": "补偿点数"},
					{"name": "reason", "type": "string", "required": true, "desc": "补偿原因"},
				}), `{"record_id":"comp_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","license_user_id":"user_001","username":"alice","type":"time","time_value":30,"points_value":0,"reason":"服务中断补偿","status":"pending","processed_at":null,"operator_id":"admin_001","operator_name":"admin","user_id":"admin_001"}`),
				endpoint("PUT", "/api/v1/compensations/:id/approve", "批准补偿", "批准待处理补偿并执行一次余额补偿", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已批准"}`),
				endpoint("PUT", "/api/v1/compensations/:id/reject", "拒绝补偿", "拒绝待处理补偿记录", true, mergeParams(adminAuthHeader, idPathParam), `{"message":"已拒绝"}`),
			},
		},
		{
			"id":   "admin-sales",
			"name": "管理端销售流水",
			"desc": "管理后台 `/api/v1/sales` 的真实接口，用于查看销售流水和收入统计",
			"endpoints": []gin.H{
				endpoint("GET", "/api/v1/sales", "获取销售流水", "按应用、订单类型、支付方式和日期范围检索销售流水", true, mergeParams(adminAuthHeader, appIDQueryParam, []gin.H{
					{"name": "order_type", "type": "query", "required": false, "desc": "按订单类型过滤，如 product/card/agent"},
				}, paymentMethodQueryParam, dateRangeQueryParams, pagingQueryParams), `{"total":1,"items":[{"record_id":"sale_001","created_at":"2026-04-21T10:00:00Z","app_id":"app_001","order_id":"order_001","order_no":"ORD202604211000000001","order_type":"product","amount":30,"cost":12,"profit":18,"commission_rate":10,"commission":3,"payment_method":"wechat","payment_channel":"wxpay","paid_at":"2026-04-21T10:05:00Z","buyer_type":"user","buyer_id":"user_001","buyer_name":"alice","status":"completed","user_id":"admin_001"}]}`),
				endpoint("GET", "/api/v1/sales/stats", "获取销售统计", "返回销售总笔数、总金额、总利润、总佣金和今日数据", true, mergeParams(adminAuthHeader, appIDQueryParam), `{"total_count":320,"total_amount":188800,"total_profit":92200,"total_commission":16800,"today_count":12,"today_amount":1880}`),
			},
		},
	}

	// 状态码说明（分组）
	for _, group := range apiGroups {
		groupID, _ := group["id"].(string)
		if strings.HasPrefix(groupID, "admin-") {
			group["scope"] = "admin"
		} else {
			group["scope"] = "client"
		}
	}

	errorCodeGroups := []gin.H{
		{
			"group": "通用状态码",
			"range": "100-199",
			"codes": []gin.H{
				{"code": 100, "message": "成功"},
				{"code": 101, "message": "参数错误"},
				{"code": 102, "message": "系统错误"},
				{"code": 103, "message": "资源不存在"},
				{"code": 104, "message": "无权限访问"},
				{"code": 105, "message": "资源冲突"},
				{"code": 106, "message": "签名验证失败"},
				{"code": 107, "message": "应用不存在或已禁用"},
				{"code": 108, "message": "应用认证失败"},
				{"code": 109, "message": "请求过于频繁"},
				{"code": 110, "message": "版本不存在"},
				{"code": 111, "message": "版本已停用"},
				{"code": 112, "message": "请求已被使用"},
				{"code": 113, "message": "时间戳已过期"},
				{"code": 114, "message": "请求体过大"},
			},
		},
		{
			"group": "认证相关",
			"range": "200-299",
			"codes": []gin.H{
				{"code": 200, "message": "用户未登录"},
				{"code": 201, "message": "用户名或密码错误"},
				{"code": 202, "message": "旧密码不正确"},
				{"code": 203, "message": "账号已被锁定"},
				{"code": 204, "message": "账号已被禁用"},
				{"code": 205, "message": "登录已过期"},
				{"code": 206, "message": "无效的登录凭证"},
				{"code": 207, "message": "会话无效或已过期"},
				{"code": 208, "message": "账号已过期"},
				{"code": 209, "message": "注册功能已关闭"},
				{"code": 210, "message": "登录方式未启用"},
				{"code": 211, "message": "今日重置次数已达上限"},
				{"code": 212, "message": "无可用的验证方式"},
			},
		},
		{
			"group": "设备相关",
			"range": "300-399",
			"codes": []gin.H{
				{"code": 300, "message": "设备已被封禁"},
				{"code": 301, "message": "设备检查失败"},
				{"code": 302, "message": "设备数量超限"},
				{"code": 303, "message": "设备已被绑定"},
				{"code": 304, "message": "设备不匹配"},
				{"code": 305, "message": "未绑定设备"},
			},
		},
		{
			"group": "账号相关",
			"range": "400-499",
			"codes": []gin.H{
				{"code": 400, "message": "账号不存在"},
				{"code": 401, "message": "账号已存在"},
				{"code": 402, "message": "邮箱已注册"},
				{"code": 403, "message": "手机号已注册"},
				{"code": 404, "message": "邮箱/手机不存在"},
				{"code": 405, "message": "不能转赠给自己"},
				{"code": 406, "message": "用户不存在"},
				{"code": 407, "message": "未绑定邮箱"},
				{"code": 408, "message": "未绑定手机号"},
				{"code": 409, "message": "转赠对象不存在"},
				{"code": 410, "message": "转赠对象已被封禁"},
			},
		},
		{
			"group": "卡密相关",
			"range": "500-599",
			"codes": []gin.H{
				{"code": 500, "message": "卡密不存在"},
				{"code": 501, "message": "卡密已使用"},
				{"code": 502, "message": "卡密已过期"},
				{"code": 503, "message": "卡密类型不匹配"},
				{"code": 504, "message": "卡密无效"},
				{"code": 505, "message": "卡密不支持充值"},
			},
		},
		{
			"group": "验证码相关",
			"range": "600-699",
			"codes": []gin.H{
				{"code": 600, "message": "验证码错误"},
				{"code": 601, "message": "验证码已过期"},
				{"code": 602, "message": "验证码发送过于频繁"},
				{"code": 603, "message": "重置令牌无效"},
				{"code": 604, "message": "重置令牌已过期"},
				{"code": 605, "message": "今日验证码次数已达上限"},
				{"code": 606, "message": "密保答案错误"},
				{"code": 607, "message": "当前场景未启用验证码"},
				{"code": 608, "message": "邮箱格式不正确"},
				{"code": 609, "message": "手机号格式不正确"},
				{"code": 610, "message": "邮箱验证码未启用"},
				{"code": 611, "message": "短信验证码未启用"},
			},
		},
		{
			"group": "订单相关",
			"range": "700-749",
			"codes": []gin.H{
				{"code": 700, "message": "订单不存在"},
				{"code": 701, "message": "订单已过期"},
				{"code": 702, "message": "订单已支付"},
				{"code": 703, "message": "订单已取消"},
				{"code": 704, "message": "支付失败"},
				{"code": 705, "message": "退款失败"},
			},
		},
		{
			"group": "支付限额相关",
			"range": "750-799",
			"codes": []gin.H{
				{"code": 750, "message": "支付金额低于最小限额"},
				{"code": 751, "message": "支付金额超过单笔限额"},
				{"code": 752, "message": "已超过每日支付限额"},
				{"code": 753, "message": "支付渠道已达每日限额"},
			},
		},
		{
			"group": "业务逻辑",
			"range": "800-899",
			"codes": []gin.H{
				{"code": 800, "message": "余额不足"},
				{"code": 801, "message": "试用次数已达上限"},
				{"code": 802, "message": "充值失败"},
				{"code": 803, "message": "发货失败"},
				{"code": 804, "message": "解绑次数已用完"},
				{"code": 805, "message": "存储配额已用完"},
				{"code": 806, "message": "数据不存在"},
				{"code": 807, "message": "转赠失败"},
				{"code": 808, "message": "扣费失败"},
				{"code": 809, "message": "解绑失败"},
				{"code": 810, "message": "操作过于频繁"},
				{"code": 811, "message": "验证失败"},
				{"code": 812, "message": "发送失败"},
				{"code": 813, "message": "数据超出大小限制"},
				{"code": 814, "message": "账号名称不存在"},
				{"code": 815, "message": "请提供密保答案"},
				{"code": 816, "message": "重置码错误或已过期"},
				{"code": 817, "message": "不支持的验证方式"},
				{"code": 818, "message": "邮箱/手机不存在"},
			},
		},
		{
			"group": "系统配置",
			"range": "900-999",
			"codes": []gin.H{
				{"code": 900, "message": "系统初始化失败"},
				{"code": 901, "message": "配置不一致"},
				{"code": 902, "message": "系统维护中"},
				{"code": 903, "message": "版本过低，需要更新"},
				{"code": 904, "message": "版本配置不一致"},
				{"code": 905, "message": "配置不存在"},
			},
		},
	}
	// 请求头说明
	headers := []gin.H{
		{"name": "Authorization", "required": false, "desc": "管理后台接口使用 Bearer Token，例如 Authorization: Bearer <token>"},
		{"name": "X-App-ID", "required": true, "desc": "应用 ID，除后台管理接口外的客户端请求都需要提供"},
		{"name": "X-Client-Protocol", "required": false, "desc": "客户端协议版本；v2 使用认证 framing，未提供时按兼容 v1 处理"},
		{"name": "X-Timestamp", "required": true, "desc": "Unix 时间戳（秒），用于时效校验"},
		{"name": "X-Nonce", "required": true, "desc": "随机数，用于防重放：配置接口使用数据库摘要实现跨实例保护；其他客户端认证接口使用共享缓存/Redis，未配置时仅提供单实例内存兜底"},
		{"name": "X-Sign", "required": "conditional", "desc": "请求签名；lightweight/static/dynamic 模式使用 active X-Version-ID 对应的 version_key 计算"},
		{"name": "X-Pre-Sign", "required": false, "desc": "预签名，部分加密模式下用于快速拒绝非法请求"},
		{"name": "X-Session-Token", "required": false, "desc": "会话令牌；需要登录态的接口必须提供"},
		{"name": "X-Key-Lifecycle", "required": false, "desc": "动态加密模式下可选，request 或 session"},
	}

	// 签名算法说明
	signAlgorithm := gin.H{
		"name": "Blake3",
		"steps": []string{
			"1. 读取请求路径原文，如 /client/login",
			"2. 取请求体原文（明文模式跳过签名）",
			"3. v1 按 path + body + X-Timestamp + X-Nonce + VersionKey 顺序拼接；v2 使用带长度前缀的字段编码并绑定协议版本",
			"4. v1 对拼接结果执行 Blake3 哈希；v2 对 canonical 字段编码执行 HMAC-SHA256",
			"5. 将结果转为小写十六进制字符串，放入 X-Sign",
		},
		"example": "v1: blake3_hex('/client/login' + request_body + timestamp + nonce + version_key); v2: hmac_sha256_hex(version_key, length_prefixed(protocol, path, body, timestamp, nonce))",
	}

	return gin.H{
		"groups":         apiGroups,
		"error_codes":    errorCodeGroups,
		"headers":        headers,
		"sign_algorithm": signAlgorithm,
	}
}

// GetApiDocs 获取接口文档
func GetApiDocs(c *gin.Context) {
	body, err := publicAPIDocsSnapshot.get(BuildApiDocs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "接口文档生成失败"})
		return
	}

	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}
