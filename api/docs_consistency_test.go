/******************************************************************************
 *  File: api/docs_consistency_test.go
 *  Description: Unit tests for docs_consistency module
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
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type apiDocsResponse struct {
	Groups     []apiDocsGroup          `json:"groups"`
	ErrorCodes []apiDocsErrorCodeGroup `json:"error_codes"`
}

type apiDocsGroup struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Desc      string            `json:"desc"`
	Endpoints []apiDocsEndpoint `json:"endpoints"`
}

type apiDocsEndpoint struct {
	Method              string                         `json:"method"`
	Path                string                         `json:"path"`
	Name                string                         `json:"name"`
	Desc                string                         `json:"desc"`
	Auth                bool                           `json:"auth"`
	AuthProfile         string                         `json:"auth_profile"`
	SessionRequirement  string                         `json:"session_requirement"`
	RequestPayloadMode  string                         `json:"request_payload_mode"`
	ResponsePayloadMode string                         `json:"response_payload_mode"`
	Params              []apiDocsParam                 `json:"params"`
	Response            json.RawMessage                `json:"response"`
	ResponseSchema      []apiDocsResponseSchemaField   `json:"response_schema"`
	Workflow            apiDocsEndpointWorkflow        `json:"workflow"`
	ErrorGuidance       []apiDocsEndpointErrorGuidance `json:"error_guidance"`
	Examples            apiDocsEndpointExamples        `json:"examples"`
	Lifecycle           apiDocsEndpointLifecycle       `json:"lifecycle"`
}

type apiDocsEndpointWorkflow struct {
	Previous []apiDocsEndpointWorkflowLink `json:"previous"`
	Next     []apiDocsEndpointWorkflowLink `json:"next"`
}

type apiDocsEndpointWorkflowLink struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

type apiDocsEndpointErrorGuidance struct {
	Code      int    `json:"code"`
	Condition string `json:"condition"`
	Action    string `json:"action"`
}

type apiDocsEndpointExamples struct {
	Request     string `json:"request"`
	Success     string `json:"success"`
	Failure     string `json:"failure"`
	FailureCode int    `json:"failure_code"`
}

type apiDocsEndpointLifecycle struct {
	Since              string `json:"since"`
	Deprecated         bool   `json:"deprecated"`
	DeprecationMessage string `json:"deprecation_message"`
	ReplacementPath    string `json:"replacement_path"`
}

type apiDocsErrorCodeGroup struct {
	Group string             `json:"group"`
	Range string             `json:"range"`
	Codes []apiDocsErrorCode `json:"codes"`
}

type apiDocsErrorCode struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type apiDocsParam struct {
	Name        string                `json:"name"`
	Type        string                `json:"type"`
	Required    bool                  `json:"required"`
	Location    string                `json:"location"`
	Schema      string                `json:"schema"`
	Requirement string                `json:"requirement"`
	Desc        string                `json:"desc"`
	Help        string                `json:"help"`
	Constraint  apiDocFieldConstraint `json:"constraint"`
}

type apiDocsResponseSchemaField struct {
	Name       string                       `json:"name"`
	Type       string                       `json:"type"`
	Required   bool                         `json:"required"`
	Desc       string                       `json:"desc"`
	Help       string                       `json:"help"`
	Constraint apiDocFieldConstraint        `json:"constraint"`
	Fields     []apiDocsResponseSchemaField `json:"fields"`
}

var documentedHTTPMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}

func assertApiDocsGroup(t *testing.T, group apiDocsGroup, groupIDs map[string]bool) {
	t.Helper()
	require.NotEmpty(t, strings.TrimSpace(group.ID), "接口文档分组缺少 id")
	require.False(t, groupIDs[group.ID], "接口文档存在重复分组 id: %s", group.ID)
	groupIDs[group.ID] = true
	require.NotEmpty(t, strings.TrimSpace(group.Name), "接口文档分组 %q 缺少 name", group.ID)
	require.NotEmpty(t, strings.TrimSpace(group.Desc), "接口文档分组 %q 缺少 desc", group.ID)
	require.NotEmpty(t, group.Endpoints, "接口文档分组 %q 缺少 endpoints", group.ID)
	for _, endpoint := range group.Endpoints {
		assertApiDocsEndpoint(t, endpoint)
	}
}

func assertApiDocsEndpoint(t *testing.T, endpoint apiDocsEndpoint) {
	t.Helper()
	routeKey := endpoint.Method + " " + endpoint.Path
	require.NotEmpty(t, strings.TrimSpace(endpoint.Name), "接口文档 %s 缺少 name", routeKey)
	require.NotEmpty(t, strings.TrimSpace(endpoint.Desc), "接口文档 %s 缺少 desc", routeKey)
	require.Contains(t, documentedHTTPMethods, endpoint.Method, "接口文档 %s method 不合法", routeKey)
	require.True(t, strings.HasPrefix(endpoint.Path, "/"), "接口文档 %s path 必须以 / 开头", routeKey)
	require.NotEmpty(t, endpoint.Response, "接口文档 %s 缺少响应示例", routeKey)
	require.NotEmpty(t, endpoint.ResponseSchema, "接口文档 %s 缺少 response_schema", routeKey)
	responseExample := apiDocsResponseExampleString(t, endpoint)
	require.True(t, json.Valid([]byte(responseExample)), "接口文档 %s 响应示例字符串不是合法 JSON: %s", routeKey, responseExample)
	for _, param := range endpoint.Params {
		assertApiDocsParam(t, routeKey, param)
	}
	requireResponseSchemaDescriptions(t, endpoint.ResponseSchema, "")
}

func assertApiDocsParam(t *testing.T, routeKey string, param apiDocsParam) {
	t.Helper()
	require.NotEmpty(t, strings.TrimSpace(param.Name), "接口文档 %s 存在空参数名", routeKey)
	require.NotEmpty(t, strings.TrimSpace(param.Type), "接口文档 %s 参数 %q 缺少 type", routeKey, param.Name)
	require.Contains(t, allowedApiDocsParamTypes(), param.Type, "接口文档 %s 参数 %q type 不合法", routeKey, param.Name)
	require.Contains(t, []string{"header", "query", "path", "body"}, param.Location, "接口文档 %s 参数 %q location 不合法", routeKey, param.Name)
	require.Contains(t, allowedApiDocsResponseSchemaTypes(), param.Schema, "接口文档 %s 参数 %q schema 不合法", routeKey, param.Name)
	require.Contains(t, []string{"required", "conditional", "optional"}, param.Requirement, "接口文档 %s 参数 %q requirement 不合法", routeKey, param.Name)
	require.NotEmpty(t, strings.TrimSpace(param.Desc), "接口文档 %s 参数 %q 缺少 desc", routeKey, param.Name)
	require.NotEmpty(t, strings.TrimSpace(param.Help), "接口文档 %s 参数 %q 缺少问号帮助", routeKey, param.Name)
}

func TestApiDocsMatchRegisteredRoutes(t *testing.T) {
	t.Parallel()

	documentedRoutes := documentedApiRoutes(t)
	registeredRoutes := registeredApiRoutes(t)

	require.Equal(t, registeredRoutes, documentedRoutes, "接口文档与真实路由不一致")
}

func TestApiDocsContentIsUsable(t *testing.T) {
	t.Parallel()

	resp := loadApiDocsResponse(t)
	require.NotEmpty(t, resp.Groups, "接口文档至少应包含一个分组")

	groupIDs := make(map[string]bool)
	for _, group := range resp.Groups {
		assertApiDocsGroup(t, group, groupIDs)
	}
}

func TestClientBootstrapDocumentationMetadata(t *testing.T) {
	t.Parallel()

	resp := loadApiDocsResponse(t)
	var bootstrap *apiDocsEndpoint
	for _, group := range resp.Groups {
		for index := range group.Endpoints {
			endpoint := &group.Endpoints[index]
			if endpoint.Method == http.MethodGet && endpoint.Path == "/public/client/config" {
				bootstrap = endpoint
				break
			}
		}
	}

	require.NotNil(t, bootstrap, "接口文档缺少获取应用配置")
	require.Equal(t, "client_bootstrap", bootstrap.AuthProfile)
	require.Equal(t, "none", bootstrap.SessionRequirement)
	require.Equal(t, "plain", bootstrap.RequestPayloadMode)
	require.Equal(t, "plain", bootstrap.ResponsePayloadMode)
	require.Len(t, bootstrap.Params, 5)
	for _, param := range bootstrap.Params {
		require.Equal(t, "header", param.Location, "配置接口参数 %s 必须声明为 header", param.Name)
		require.Equal(t, "string", param.Schema, "配置接口参数 %s 必须声明 schema", param.Name)
		require.Equal(t, "required", param.Requirement, "配置接口参数 %s 必须声明为必填", param.Name)
		require.NotEmpty(t, param.Help, "配置接口参数 %s 必须声明帮助说明", param.Name)
	}
	requireResponseSchemaDescriptions(t, bootstrap.ResponseSchema, "")
}

func TestNonceDocumentationDistinguishesConfigAndClientAuthProtection(t *testing.T) {
	bootstrap := findDocumentedApiEndpoint(t, http.MethodGet, "/public/client/config")
	configNonce := requireApiDocsParam(t, bootstrap, "X-Nonce")
	require.Contains(t, configNonce.Help, "数据库")
	require.Contains(t, configNonce.Help, "跨实例")

	docs, err := loadEmbeddedAPIDocs()
	require.NoError(t, err)
	headers := toGinHList(docs["headers"])
	require.NotEmpty(t, headers)
	for _, header := range headers {
		if header["name"] != "X-Nonce" {
			continue
		}
		description, ok := header["desc"].(string)
		require.True(t, ok)
		require.Contains(t, description, "配置接口")
		require.Contains(t, description, "数据库")
		require.Contains(t, description, "其他客户端认证接口")
		require.Contains(t, description, "Redis")
		return
	}
	t.Fatal("全局接口文档缺少 X-Nonce")
}

func TestCloudStorageDocumentationRequiresApplicationScope(t *testing.T) {
	t.Parallel()

	for _, endpoint := range []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/api/v1/cloud/storage"},
		{method: http.MethodGet, path: "/api/v1/cloud/storage/stats"},
		{method: http.MethodPost, path: "/api/v1/cloud/storage/sync"},
	} {
		appID := requireApiDocsParam(t, findDocumentedApiEndpoint(t, endpoint.method, endpoint.path), "app_id")
		require.Equal(t, "required", appID.Requirement, "%s %s must require app_id", endpoint.method, endpoint.path)
	}

	sync := findDocumentedApiEndpoint(t, http.MethodPost, "/api/v1/cloud/storage/sync")
	require.Contains(t, sync.Desc, "指定应用")
}

func TestApiDocsWorkflowLinksReferenceDocumentedEndpoints(t *testing.T) {
	t.Parallel()

	endpoints := documentedApiEndpoints(t)
	byPath := make(map[string]apiDocsEndpoint, len(endpoints))
	for _, endpoint := range endpoints {
		byPath[endpoint.Path] = endpoint
	}

	bootstrap := byPath["/public/client/config"]
	require.Contains(t, bootstrap.Workflow.Next, apiDocsEndpointWorkflowLink{
		Path:  "/client/service/status",
		Name:  "获取服务状态",
		Label: "检查服务可用性",
	})

	for _, endpoint := range endpoints {
		for _, link := range append(endpoint.Workflow.Previous, endpoint.Workflow.Next...) {
			require.NotEmpty(t, strings.TrimSpace(link.Path), "接口文档 %s %s 存在空流程路径", endpoint.Method, endpoint.Path)
			require.NotEqual(t, endpoint.Path, link.Path, "接口文档 %s %s 不应关联自身", endpoint.Method, endpoint.Path)
			require.NotEmpty(t, strings.TrimSpace(link.Label), "接口文档 %s %s 的流程关系 %s 缺少说明", endpoint.Method, endpoint.Path, link.Path)

			target, ok := byPath[link.Path]
			require.True(t, ok, "接口文档 %s %s 的流程关系指向不存在的接口 %s", endpoint.Method, endpoint.Path, link.Path)
			require.Equal(t, target.Name, link.Name, "接口文档 %s %s 的流程关系名称与目标接口不一致", endpoint.Method, endpoint.Path)
		}
	}
}

func TestApiDocsExposeStructuredFieldConstraints(t *testing.T) {
	t.Parallel()

	bootstrapTimestamp := requireApiDocsParam(t, findDocumentedApiEndpoint(t, http.MethodGet, "/public/client/config"), "X-Timestamp")
	require.Equal(t, "unix-seconds", bootstrapTimestamp.Constraint.Format)
	require.Equal(t, "秒", bootstrapTimestamp.Constraint.Unit)

	registerPassword := requireApiDocsParam(t, findDocumentedApiEndpoint(t, http.MethodPost, "/client/register"), "password")
	require.True(t, registerPassword.Constraint.Sensitive)
	require.NotNil(t, registerPassword.Constraint.Minimum)
	require.Equal(t, 8.0, *registerPassword.Constraint.Minimum)
	require.NotNil(t, registerPassword.Constraint.Maximum)
	require.Equal(t, 16.0, *registerPassword.Constraint.Maximum)

	pageSize := requireApiDocsParam(t, findDocumentedApiEndpoint(t, http.MethodGet, "/api/v1/agents"), "page_size")
	require.NotNil(t, pageSize.Constraint.Minimum)
	require.NotNil(t, pageSize.Constraint.Maximum)
	require.Equal(t, 1.0, *pageSize.Constraint.Minimum)
	require.Equal(t, 100.0, *pageSize.Constraint.Maximum)
}

func TestApiDocsExposeEndpointErrorGuidance(t *testing.T) {
	t.Parallel()

	documentedCodes := documentedApiErrorCodes(t)
	login := findDocumentedApiEndpoint(t, http.MethodPost, "/client/login")
	require.Contains(t, login.ErrorGuidance, apiDocsEndpointErrorGuidance{
		Code:      201,
		Condition: "账号或密码不正确",
		Action:    "提示用户核对凭据；连续失败时按响应中的 retry_after 限制重试。",
	})

	recharge := findDocumentedApiEndpoint(t, http.MethodPost, "/client/recharge")
	require.Contains(t, recharge.ErrorGuidance, apiDocsEndpointErrorGuidance{
		Code:      501,
		Condition: "卡密已被使用",
		Action:    "停止充值并提示用户更换卡密；不要重复提交当前卡密。",
	})

	for _, endpoint := range documentedApiEndpoints(t) {
		for _, guidance := range endpoint.ErrorGuidance {
			require.Contains(t, documentedCodes, guidance.Code, "接口文档 %s %s 的错误指引引用了未登记状态码 %d", endpoint.Method, endpoint.Path, guidance.Code)
			require.NotEmpty(t, strings.TrimSpace(guidance.Condition), "接口文档 %s %s 的错误指引 %d 缺少触发条件", endpoint.Method, endpoint.Path, guidance.Code)
			require.NotEmpty(t, strings.TrimSpace(guidance.Action), "接口文档 %s %s 的错误指引 %d 缺少处理建议", endpoint.Method, endpoint.Path, guidance.Code)
		}
	}
}

func TestApiDocsExposeExecutableExamples(t *testing.T) {
	t.Parallel()

	login := findDocumentedApiEndpoint(t, http.MethodPost, "/client/login")
	require.JSONEq(t, `{"authCode":"demo_user","password":"DemoPass123","device_id":"DEVICE-001","client_version":"1.0.0"}`, login.Examples.Request)
	require.JSONEq(t, `{"code":100,"message":"登录成功","data":{"token":"SESSION_TOKEN","is_permanent":false,"is_unlimited_points":false}}`, login.Examples.Success)
	require.Equal(t, 201, login.Examples.FailureCode)
	require.JSONEq(t, `{"code":201,"message":"用户名或密码错误","data":{"captcha_required":true}}`, login.Examples.Failure)

	for _, endpoint := range documentedApiEndpoints(t) {
		examples := endpoint.Examples
		if examples.Success == "" && examples.Failure == "" && examples.Request == "" {
			continue
		}
		require.NotEmpty(t, strings.TrimSpace(examples.Success), "接口文档 %s %s 的示例缺少成功响应", endpoint.Method, endpoint.Path)
		require.NotEmpty(t, strings.TrimSpace(examples.Failure), "接口文档 %s %s 的示例缺少业务拒绝响应", endpoint.Method, endpoint.Path)
		require.NotZero(t, examples.FailureCode, "接口文档 %s %s 的示例缺少业务拒绝状态码", endpoint.Method, endpoint.Path)
		require.True(t, json.Valid([]byte(examples.Success)), "接口文档 %s %s 的成功响应示例不是 JSON", endpoint.Method, endpoint.Path)
		require.True(t, json.Valid([]byte(examples.Failure)), "接口文档 %s %s 的业务拒绝响应示例不是 JSON", endpoint.Method, endpoint.Path)
		require.Contains(t, documentedApiErrorCodes(t), examples.FailureCode, "接口文档 %s %s 的业务拒绝示例引用了未登记状态码 %d", endpoint.Method, endpoint.Path, examples.FailureCode)
		if examples.Request != "" {
			require.True(t, json.Valid([]byte(examples.Request)), "接口文档 %s %s 的最小请求示例不是 JSON", endpoint.Method, endpoint.Path)
		}
	}
}

func TestApiDocsExposeEndpointLifecycleMetadata(t *testing.T) {
	t.Parallel()

	endpoints := documentedApiEndpoints(t)
	byPath := make(map[string]apiDocsEndpoint, len(endpoints))
	for _, endpoint := range endpoints {
		byPath[endpoint.Path] = endpoint
	}

	status := byPath["/api/v1/system/status"]
	require.Equal(t, "3.4.5", status.Lifecycle.Since)
	require.True(t, status.Lifecycle.Deprecated)
	require.Equal(t, "/api/v1/system/services", status.Lifecycle.ReplacementPath)
	require.Contains(t, status.Lifecycle.DeprecationMessage, "兼容")

	for _, endpoint := range endpoints {
		lifecycle := endpoint.Lifecycle
		if lifecycle.Since == "" && !lifecycle.Deprecated && lifecycle.DeprecationMessage == "" && lifecycle.ReplacementPath == "" {
			continue
		}
		require.NotEmpty(t, strings.TrimSpace(lifecycle.Since), "接口文档 %s %s 的生命周期信息缺少 since", endpoint.Method, endpoint.Path)
		if lifecycle.Deprecated {
			require.NotEmpty(t, strings.TrimSpace(lifecycle.DeprecationMessage), "接口文档 %s %s 已废弃但缺少说明", endpoint.Method, endpoint.Path)
			require.NotEmpty(t, strings.TrimSpace(lifecycle.ReplacementPath), "接口文档 %s %s 已废弃但缺少替代接口", endpoint.Method, endpoint.Path)
			_, exists := byPath[lifecycle.ReplacementPath]
			require.True(t, exists, "接口文档 %s %s 的替代接口不存在: %s", endpoint.Method, endpoint.Path, lifecycle.ReplacementPath)
		}
	}
}

func requireApiDocsParam(t *testing.T, endpoint apiDocsEndpoint, name string) apiDocsParam {
	t.Helper()
	for _, param := range endpoint.Params {
		if param.Name == name {
			return param
		}
	}
	t.Fatalf("接口文档 %s %s 缺少参数 %s", endpoint.Method, endpoint.Path, name)
	return apiDocsParam{}
}

func TestApiDocsPayloadModesFollowProductionProtocol(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		expectedMode := "plain"
		if strings.HasPrefix(endpoint.Path, "/client/") {
			expectedMode = "encrypted"
		}
		require.Equal(t, expectedMode, endpoint.RequestPayloadMode, "接口文档 %s %s 请求协议标注不正确", endpoint.Method, endpoint.Path)
		require.Equal(t, expectedMode, endpoint.ResponsePayloadMode, "接口文档 %s %s 响应协议标注不正确", endpoint.Method, endpoint.Path)
	}
}

func TestClientVersionDocumentationUsesBusinessFieldDescriptions(t *testing.T) {
	t.Parallel()
	endpoint := findDocumentedApiEndpoint(t, http.MethodGet, "/client/version")
	field := findResponseSchemaField(t, endpoint.ResponseSchema, "data.has_update")
	require.Equal(t, "是否有可用更新", field.Desc)
}

func TestEndpointDocumentationIncludesActionableHelp(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		method       string
		path         string
		fieldPath    string
		expectPhrase string
	}{
		{http.MethodGet, "/client/service/status", "data.app_status", "其他状态应按不可用处理"},
		{http.MethodPost, "/client/device/switch/check", "data.can_switch", "不得调用实际换绑接口"},
		{http.MethodPost, "/client/recharge/preview", "data.confirm_api", "使用原 cardCode 调用该路径完成充值"},
		{http.MethodGet, "/client/auth/capabilities", "data.auth.login_modes", "仅展示服务端允许的登录入口"},
		{http.MethodPost, "/client/reset/verify", "data.reset_token", "不能写入长期存储或日志"},
		{http.MethodGet, "/client/configs/:key", "data.value", "由客户端自行解析"},
		{http.MethodGet, "/client/pushes", "data.items.data", "通常是 JSON 字符串"},
		{http.MethodGet, "/api/shop/products", "products.price", "实际支付单价"},
		{http.MethodPost, "/api/shop/orders", "order_no", "查询支付状态时作为路径参数使用"},
	}

	for _, testCase := range testCases {
		endpoint := findDocumentedApiEndpoint(t, testCase.method, testCase.path)
		field := findResponseSchemaField(t, endpoint.ResponseSchema, testCase.fieldPath)
		require.Contains(t, field.Help, testCase.expectPhrase, "接口文档 %s %s 字段 %s 缺少可操作说明", testCase.method, testCase.path, testCase.fieldPath)
	}
}

func TestStructuredResponseSchemasIncludeProtocolDescriptions(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if len(endpoint.ResponseSchema) == 0 {
			continue
		}

		for _, name := range []string{"code", "message", "data"} {
			for _, field := range endpoint.ResponseSchema {
				if field.Name != name {
					continue
				}
				require.NotEmpty(t, field.Desc, "接口文档 %s %s 协议字段 %s 缺少说明", endpoint.Method, endpoint.Path, name)
				require.NotEmpty(t, field.Help, "接口文档 %s %s 协议字段 %s 缺少帮助说明", endpoint.Method, endpoint.Path, name)
			}
		}
	}
}

func TestClientLoginResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireClientSessionResponseSchemaDescriptions(t, "/client/login")
}

func TestClientTrialLoginResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireClientSessionResponseSchemaDescriptions(t, "/client/trial-login")
}

func TestClientRegistrationResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireClientSessionResponseSchemaDescriptions(t, "/client/register")
}

func TestClientSessionSupportingResponseSchemasIncludeFieldDescriptions(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/client/captcha-config", "/client/captcha", "/client/verify", "/client/user"} {
		requireDocumentedResponseSchemaDescriptions(t, http.MethodGet, path)
	}
}

func TestClientHeartbeatResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, "/client/heartbeat")
}

func TestClientAccessDecisionResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, "/client/access/decision")
}

func TestClientLicenseStatusResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodGet, "/client/license/status")
}

func TestClientAccountCheckResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, "/client/account/check")
}

func TestClientAccountQueryResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, "/client/query/account")
}

func TestClientCardCheckResponseSchemaIncludesFieldDescriptions(t *testing.T) {
	t.Parallel()

	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, "/client/card/check")
}

func requireClientSessionResponseSchemaDescriptions(t *testing.T, path string) {
	t.Helper()
	requireDocumentedResponseSchemaDescriptions(t, http.MethodPost, path)
}

func findDocumentedApiEndpoint(t *testing.T, method, path string) apiDocsEndpoint {
	t.Helper()

	for _, endpoint := range documentedApiEndpoints(t) {
		if endpoint.Method == method && endpoint.Path == path {
			return endpoint
		}
	}

	t.Fatalf("接口文档未包含 %s %s", method, path)
	return apiDocsEndpoint{}
}

func findResponseSchemaField(t *testing.T, fields []apiDocsResponseSchemaField, targetPath string) apiDocsResponseSchemaField {
	t.Helper()

	segments := strings.Split(targetPath, ".")
	currentFields := fields
	for index, segment := range segments {
		found := false
		for _, field := range currentFields {
			if field.Name != segment {
				continue
			}
			if index == len(segments)-1 {
				return field
			}
			currentFields = field.Fields
			found = true
			break
		}
		if !found {
			t.Fatalf("接口文档响应 schema 未包含字段 %s", targetPath)
		}
	}

	t.Fatalf("接口文档响应 schema 未包含字段 %s", targetPath)
	return apiDocsResponseSchemaField{}
}

func requireDocumentedResponseSchemaDescriptions(t *testing.T, method, path string) {
	t.Helper()

	for _, endpoint := range documentedApiEndpoints(t) {
		if endpoint.Method == method && endpoint.Path == path {
			requireResponseSchemaDescriptions(t, endpoint.ResponseSchema, "")
			return
		}
	}

	require.Failf(t, "缺少接口", "接口文档未包含 %s %s", method, path)
}

func requireResponseSchemaDescriptions(t *testing.T, fields []apiDocsResponseSchemaField, prefix string) {
	t.Helper()
	for _, field := range fields {
		fieldPath := field.Name
		if prefix != "" {
			fieldPath = prefix + "." + field.Name
		}
		require.NotEmpty(t, field.Desc, "配置接口响应字段 %s 缺少说明", fieldPath)
		require.NotEmpty(t, field.Help, "配置接口响应字段 %s 缺少帮助说明", fieldPath)
		require.NotContains(t, field.Help, "字段路径：", "接口文档响应字段 %s 仍使用通用路径提示", fieldPath)
		require.False(t, strings.HasPrefix(field.Desc, "当前接口返回的"), "接口文档响应字段 %s 使用了占位说明", fieldPath)
		require.False(t, strings.HasPrefix(field.Desc, "接口返回字段："), "接口文档响应字段 %s 使用了占位说明", fieldPath)
		require.NotEqual(t, field.Name, field.Desc, "接口文档响应字段 %s 尚未提供可读说明", fieldPath)
		if len(field.Fields) > 0 {
			requireResponseSchemaDescriptions(t, field.Fields, fieldPath)
		}
	}
}

func TestApiDocsPathParamsMatchRoutePlaceholders(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		routeKey := endpoint.Method + " " + endpoint.Path
		expected := apiDocsPathParamNames(endpoint.Path)
		actual := make([]string, 0, len(endpoint.Params))

		for _, param := range endpoint.Params {
			if param.Type != "path" {
				continue
			}

			actual = append(actual, param.Name)
			require.True(t, param.Required, "接口文档 %s path 参数 %q 必须标记为 required", routeKey, param.Name)
		}

		require.ElementsMatch(t, expected, actual, "接口文档 %s path 参数必须与路由占位符一致", routeKey)
	}
}

func TestApiDocsParamsAreUnique(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		routeKey := endpoint.Method + " " + endpoint.Path
		seen := make(map[string]bool, len(endpoint.Params))

		for _, param := range endpoint.Params {
			key := param.Type + "\x00" + param.Name
			require.False(t, seen[key], "接口文档 %s 存在重复参数: %s %s", routeKey, param.Type, param.Name)
			seen[key] = true
		}
	}
}

func allowedApiDocsParamTypes() []string {
	return []string{"array", "boolean", "header", "number", "object", "path", "query", "string"}
}

func apiDocsPathParamNames(path string) []string {
	parts := strings.Split(path, "/")
	names := make([]string, 0)
	for _, part := range parts {
		if !strings.HasPrefix(part, ":") {
			continue
		}

		name := strings.TrimPrefix(part, ":")
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func allowedApiDocsResponseSchemaTypes() []string {
	return []string{"array", "boolean", "number", "object", "string"}
}

func assertApiDocsResponseSchemaUsable(t *testing.T, endpoint apiDocsEndpoint, prefix string, schema []apiDocsResponseSchemaField) {
	t.Helper()

	seen := make(map[string]bool, len(schema))
	for _, field := range schema {
		fieldPath := field.Name
		if prefix != "" {
			fieldPath = prefix + "." + field.Name
		}

		require.NotEmpty(t, strings.TrimSpace(field.Name), "接口文档 %s %s response_schema 存在空字段名", endpoint.Method, endpoint.Path)
		require.False(t, seen[field.Name], "接口文档 %s %s response_schema 存在重复字段: %s", endpoint.Method, endpoint.Path, fieldPath)
		seen[field.Name] = true
		require.Contains(t, allowedApiDocsResponseSchemaTypes(), field.Type, "接口文档 %s %s response_schema 字段 %s type 不合法", endpoint.Method, endpoint.Path, fieldPath)

		switch field.Type {
		case "object":
			require.NotEmpty(t, field.Fields, "接口文档 %s %s response_schema 字段 %s 必须声明子字段", endpoint.Method, endpoint.Path, fieldPath)
			assertApiDocsResponseSchemaUsable(t, endpoint, fieldPath, field.Fields)
		case "array":
			if len(field.Fields) > 0 {
				assertApiDocsResponseSchemaUsable(t, endpoint, fieldPath, field.Fields)
			}
		default:
			require.Empty(t, field.Fields, "接口文档 %s %s response_schema 字段 %s 非 object/array 不应声明子字段", endpoint.Method, endpoint.Path, fieldPath)
		}
	}
}

func TestApiDocsErrorCodesMatchPkgMessages(t *testing.T) {
	t.Parallel()

	require.Equal(t, pkgErrorRegistryMessages(t), documentedApiErrorCodes(t), "接口文档错误码字典与错误码注册表不一致")
}

func TestApiDocsResponsesAreObjects(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		apiDocsResponseExample(t, endpoint)
	}
}

func TestApiDocsResponseSchemasAreUsable(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		assertApiDocsResponseSchemaUsable(t, endpoint, "", endpoint.ResponseSchema)
	}
}

func TestApiDocsResponseExamplesMatchSchemas(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if len(endpoint.ResponseSchema) == 0 {
			continue
		}

		response := apiDocsResponseExample(t, endpoint)
		assertApiDocsSchemaFields(t, endpoint, response, "接口文档 schema", "response_schema", "", apiDocsSchemaFieldsFromResponseSchema(endpoint.ResponseSchema))
	}
}

func TestApiDocsResponseSchemasCoverExamples(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if len(endpoint.ResponseSchema) == 0 {
			continue
		}

		response := apiDocsResponseExample(t, endpoint)
		assertApiDocsResponseExampleFieldsCoveredBySchema(t, endpoint, response, "", apiDocsSchemaFieldsFromResponseSchema(endpoint.ResponseSchema))
	}
}

func TestApiDocsResponseSchemaTypesMatchExamples(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if len(endpoint.ResponseSchema) == 0 {
			continue
		}

		response := apiDocsResponseExample(t, endpoint)
		assertApiDocsResponseSchemaTypesMatchExample(t, endpoint, response, "", endpoint.ResponseSchema)
	}
}

func TestApiDocsClientResponsesDeclareSchemas(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if !requiresClientResponseSchema(endpoint.Path) {
			continue
		}

		require.NotEmpty(t, endpoint.ResponseSchema, "接口文档 %s %s 客户端接入响应必须声明 response_schema", endpoint.Method, endpoint.Path)
	}
}

func TestApiDocsClientResponsesUseSuccessCode(t *testing.T) {
	t.Parallel()

	for _, endpoint := range documentedApiEndpoints(t) {
		if !isClientDocumentedEndpoint(endpoint.Path) {
			continue
		}

		response := apiDocsResponseExample(t, endpoint)
		code, exists := response["code"]
		require.True(t, exists, "接口文档 %s %s 客户端响应示例缺少 code", endpoint.Method, endpoint.Path)
		require.EqualValues(t, 100, code, "接口文档 %s %s 客户端成功响应 code 应为 100", endpoint.Method, endpoint.Path)
	}
}

func TestApiDocsNamedResponseFieldsMatchHandlers(t *testing.T) {
	t.Parallel()

	routeHandlers := registeredApiRouteHandlers(t)
	handlerResponses := handlerNamedResponseFields(t)

	for _, endpoint := range documentedApiEndpoints(t) {
		routeKey := endpoint.Method + " " + endpoint.Path
		handlerName, exists := routeHandlers[routeKey]
		require.True(t, exists, "接口文档 %s 没有匹配的真实 handler", routeKey)

		requiredFields := handlerResponses[handlerName]
		if len(requiredFields) == 0 {
			continue
		}

		response := apiDocsResponseCoverage(t, endpoint)
		for field := range requiredFields {
			require.Contains(t, response, field, "接口文档 %s 响应示例缺少 handler %s 返回 DTO 字段 %q", routeKey, handlerName, field)
		}
	}
}

func TestApiDocsNamedResponseHelpersCoverCallResponses(t *testing.T) {
	t.Parallel()

	handlerResponses := handlerNamedResponseNames(t)

	require.Contains(t, handlerResponses["GetApps"], "AppResponseWithStats", "GetApps 通过 make([]AppResponseWithStats, ...) 组装响应变量，应被文档一致性测试识别")
	require.Contains(t, handlerResponses["CreateApp"], "AppResponse", "CreateApp 通过 toAppResponse(...) 返回 AppResponse DTO，应被文档一致性测试识别")
	require.Contains(t, handlerResponses["GetAppInfo"], "AppResponse", "GetAppInfo 通过 toAppResponse(...) 返回 AppResponse DTO，应被文档一致性测试识别")
}

func TestApiDocsNamedResponseSchemaMatchHandlers(t *testing.T) {
	t.Parallel()

	routeHandlers := registeredApiRouteHandlers(t)
	handlerResponses := handlerNamedResponseNames(t)
	responseSchemas := apiResponseSchemas(t)

	for _, endpoint := range documentedApiEndpoints(t) {
		routeKey := endpoint.Method + " " + endpoint.Path
		handlerName, exists := routeHandlers[routeKey]
		require.True(t, exists, "接口文档 %s 没有匹配的真实 handler", routeKey)

		responseNames := handlerResponses[handlerName]
		if len(responseNames) == 0 {
			continue
		}

		response := apiDocsResponseCoverage(t, endpoint)
		for responseName := range responseNames {
			assertApiDocsSchemaFields(t, endpoint, response, handlerName, responseName, "", responseSchemas[responseName])
		}
	}
}

func TestApiDocsStaticGinHResponseFieldsMatchHandlers(t *testing.T) {
	t.Parallel()

	routeHandlers := registeredApiRouteHandlers(t)
	handlerResponses := handlerStaticGinHResponseSchemas(t)

	for _, endpoint := range documentedApiEndpoints(t) {
		routeKey := endpoint.Method + " " + endpoint.Path
		handlerName, exists := routeHandlers[routeKey]
		require.True(t, exists, "接口文档 %s 没有匹配的真实 handler", routeKey)

		schema := handlerResponses[handlerName]
		if len(schema) == 0 {
			continue
		}

		response := apiDocsResponseCoverage(t, endpoint)
		assertApiDocsSchemaFields(t, endpoint, response, handlerName, "静态 gin.H 成功响应", "", schema)
	}
}

func TestApiDocsStaticGinHResponsesCoverNamedResponseSlices(t *testing.T) {
	t.Parallel()

	handlerResponses := handlerStaticGinHResponseSchemas(t)

	requireApiDocsSchemaField(t, handlerResponses["GetShopProducts"], "products", true, "id")
	requireApiDocsSchemaField(t, handlerResponses["GetShopChannels"], "channels", true, "daily_limit")
	requireApiDocsSchemaField(t, handlerResponses["GetShopPromotions"], "promotions", true, "discount_value")
}

func documentedApiRoutes(t *testing.T) map[string]bool {
	t.Helper()

	resp := loadApiDocsResponse(t)

	routes := make(map[string]bool)
	for _, group := range resp.Groups {
		for _, endpoint := range group.Endpoints {
			key := endpoint.Method + " " + endpoint.Path
			if _, exists := routes[key]; exists {
				t.Fatalf("接口文档存在重复路由: %s", key)
			}
			routes[key] = endpoint.Auth
		}
	}

	return routes
}

func documentedApiEndpoints(t *testing.T) []apiDocsEndpoint {
	t.Helper()

	resp := loadApiDocsResponse(t)

	var endpoints []apiDocsEndpoint
	for _, group := range resp.Groups {
		endpoints = append(endpoints, group.Endpoints...)
	}
	require.NotEmpty(t, endpoints, "接口文档缺少 endpoints")
	return endpoints
}

func isClientDocumentedEndpoint(path string) bool {
	if path == "/client/error-mappings" {
		return false
	}
	return strings.HasPrefix(path, "/client/") ||
		path == "/public/client/config"
}

func requiresClientResponseSchema(path string) bool {
	return isClientDocumentedEndpoint(path)
}

func apiDocsResponseExample(t *testing.T, endpoint apiDocsEndpoint) map[string]interface{} {
	t.Helper()

	responseJSON := apiDocsResponseExampleString(t, endpoint)

	var response map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(responseJSON), &response), "接口文档 %s %s 响应示例字符串必须是 JSON object", endpoint.Method, endpoint.Path)
	return response
}

func apiDocsResponseCoverage(t *testing.T, endpoint apiDocsEndpoint) map[string]interface{} {
	t.Helper()

	response := apiDocsResponseExample(t, endpoint)
	if len(endpoint.ResponseSchema) == 0 {
		return response
	}
	return mergeApiDocsResponseCoverage(response, apiDocsResponseSchemaCoverageObject(endpoint.ResponseSchema))
}

func mergeApiDocsResponseCoverage(base, additions map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(base)+len(additions))
	for key, value := range base {
		result[key] = value
	}
	for key, addition := range additions {
		existing, exists := result[key]
		if !exists {
			result[key] = addition
			continue
		}
		result[key] = mergeApiDocsResponseCoverageValue(existing, addition)
	}
	return result
}

func mergeApiDocsResponseCoverageValue(existing, addition interface{}) interface{} {
	existingObject, existingIsObject := existing.(map[string]interface{})
	additionObject, additionIsObject := addition.(map[string]interface{})
	if existingIsObject && additionIsObject {
		return mergeApiDocsResponseCoverage(existingObject, additionObject)
	}

	existingArray, existingIsArray := existing.([]interface{})
	additionArray, additionIsArray := addition.([]interface{})
	if existingIsArray && additionIsArray && len(existingArray) > 0 && len(additionArray) > 0 {
		existingItem, existingItemIsObject := existingArray[0].(map[string]interface{})
		additionItem, additionItemIsObject := additionArray[0].(map[string]interface{})
		if existingItemIsObject && additionItemIsObject {
			merged := append([]interface{}{}, existingArray...)
			merged[0] = mergeApiDocsResponseCoverage(existingItem, additionItem)
			return merged
		}
	}

	return existing
}

func apiDocsResponseSchemaCoverageObject(schema []apiDocsResponseSchemaField) map[string]interface{} {
	result := make(map[string]interface{}, len(schema))
	for _, field := range schema {
		switch field.Type {
		case "object":
			result[field.Name] = apiDocsResponseSchemaCoverageObject(field.Fields)
		case "array":
			result[field.Name] = []interface{}{apiDocsResponseSchemaCoverageObject(field.Fields)}
		default:
			result[field.Name] = true
		}
	}
	return result
}

func apiDocsResponseExampleString(t *testing.T, endpoint apiDocsEndpoint) string {
	t.Helper()

	var responseJSON string
	require.NoError(t, json.Unmarshal(endpoint.Response, &responseJSON), "接口文档 %s %s 响应示例字段必须是 JSON string", endpoint.Method, endpoint.Path)
	require.NotEmpty(t, strings.TrimSpace(responseJSON), "接口文档 %s %s 响应示例不能为空", endpoint.Method, endpoint.Path)
	return responseJSON
}

func documentedApiErrorCodes(t *testing.T) map[int]string {
	t.Helper()

	resp := loadApiDocsResponse(t)
	require.NotEmpty(t, resp.ErrorCodes, "接口文档缺少 error_codes")

	codes := make(map[int]string)
	for _, group := range resp.ErrorCodes {
		require.NotEmpty(t, strings.TrimSpace(group.Group), "错误码分组缺少 group")
		require.NotEmpty(t, strings.TrimSpace(group.Range), "错误码分组 %q 缺少 range", group.Group)
		require.NotEmpty(t, group.Codes, "错误码分组 %q 缺少 codes", group.Group)

		for _, item := range group.Codes {
			require.NotZero(t, item.Code, "错误码分组 %q 存在空 code", group.Group)
			require.NotEmpty(t, strings.TrimSpace(item.Message), "错误码 %d 缺少 message", item.Code)
			if _, exists := codes[item.Code]; exists {
				t.Fatalf("接口文档存在重复错误码: %d", item.Code)
			}
			codes[item.Code] = item.Message
		}
	}

	return codes
}

func pkgErrorRegistryMessages(t *testing.T) map[int]string {
	t.Helper()

	file := parseAPISourceFile(t, pkgErrorsFile(t))

	codes := make(map[int]string)
	ast.Inspect(file, func(n ast.Node) bool {
		decl, ok := n.(*ast.GenDecl)
		if ok && decl.Tok == token.CONST {
			for _, spec := range decl.Specs {
				if valueSpec, ok := spec.(*ast.ValueSpec); ok {
					collectErrorRegistryMessages(t, valueSpec, codes)
				}
			}
		}
		return true
	})

	require.NotEmpty(t, codes, "未从 internal/kit/errors.go 解析到 Code* 错误码常量")
	require.Equal(t, len(codes), len(kit.GetErrorRegistry()), "错误码注册表不能多于或少于 internal/kit/errors.go 的 Code* 常量")
	return codes
}

func collectErrorRegistryMessages(t *testing.T, values *ast.ValueSpec, codes map[int]string) {
	for index, name := range values.Names {
		if !strings.HasPrefix(name.Name, "Code") {
			continue
		}
		code := parseErrorCodeConstant(t, values, index, name.Name)
		if _, exists := codes[code]; exists {
			t.Fatalf("internal/kit/errors.go 存在重复错误码: %d", code)
		}
		codes[code] = validateErrorRegistryDefinition(t, name.Name, code)
	}
}

func parseErrorCodeConstant(t *testing.T, values *ast.ValueSpec, index int, name string) int {
	require.Less(t, index, len(values.Values), "错误码常量 %s 必须显式声明数值", name)
	lit, ok := values.Values[index].(*ast.BasicLit)
	require.True(t, ok, "错误码常量 %s 必须使用字面量数值", name)
	require.Equal(t, token.INT, lit.Kind, "错误码常量 %s 必须使用整数数值", name)
	codeValue, err := strconv.ParseInt(lit.Value, 0, 64)
	require.NoError(t, err, "错误码常量 %s 数值不合法", name)
	return int(codeValue)
}

func validateErrorRegistryDefinition(t *testing.T, name string, code int) string {
	errorCode := kit.ErrorCode(code)
	def, exists := kit.GetErrorDefinition(errorCode)
	require.True(t, exists, "错误码 %s(%d) 缺少注册表定义", name, code)
	require.NotEmpty(t, strings.TrimSpace(def.Key), "错误码 %s(%d) 缺少稳定 key", name, code)
	require.NotEmpty(t, strings.TrimSpace(def.En), "错误码 %s(%d) 缺少英文文案", name, code)
	require.NotEmpty(t, strings.TrimSpace(def.Reason), "错误码 %s(%d) 缺少 reason", name, code)
	require.Equal(t, errorCode, def.Code, "错误码 %s(%d) 注册表 code 不一致", name, code)
	require.Equal(t, kit.ErrorCodeToHTTPStatus(errorCode), def.HTTPStatus, "错误码 %s(%d) 注册表 HTTP 状态不一致", name, code)
	require.Equal(t, kit.GetErrorMessage(errorCode), def.Zh, "错误码 %s(%d) 注册表中文文案必须保持兼容", name, code)
	return def.Zh
}

func handlerNamedResponseFields(t *testing.T) map[string]map[string]bool {
	t.Helper()

	responseStructs := apiResponseStructFields(t)
	responseHelpers := namedResponseHelperNames(t)
	handlerResponses := make(map[string]map[string]bool)
	for _, funcDecl := range apiFuncDecls(t) {
		collectNamedResponseFields(funcDecl, responseStructs, responseHelpers, handlerResponses)
	}
	return handlerResponses
}

func collectNamedResponseFields(funcDecl *ast.FuncDecl, responseStructs map[string]map[string]bool, responseHelpers map[string]string, handlerResponses map[string]map[string]bool) {
	if funcDecl.Body == nil {
		return
	}
	variables := namedResponseVariableNames(funcDecl.Body)
	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		responseName, ok := okJSONNamedResponse(n, variables, responseHelpers)
		if !ok {
			return true
		}
		fields, exists := responseStructs[responseName]
		if !exists {
			return true
		}
		if handlerResponses[funcDecl.Name.Name] == nil {
			handlerResponses[funcDecl.Name.Name] = make(map[string]bool)
		}
		for field := range fields {
			handlerResponses[funcDecl.Name.Name][field] = true
		}
		return true
	})
}

type apiDocsSchemaField struct {
	Name    string
	IsArray bool
	Fields  []apiDocsSchemaField
}

func handlerNamedResponseNames(t *testing.T) map[string]map[string]bool {
	t.Helper()

	responseStructs := apiResponseStructFields(t)
	responseHelpers := namedResponseHelperNames(t)
	handlerResponses := make(map[string]map[string]bool)
	for _, funcDecl := range apiFuncDecls(t) {
		collectNamedResponseNames(funcDecl, responseStructs, responseHelpers, handlerResponses)
	}
	return handlerResponses
}

func collectNamedResponseNames(funcDecl *ast.FuncDecl, responseStructs map[string]map[string]bool, responseHelpers map[string]string, handlerResponses map[string]map[string]bool) {
	if funcDecl.Body == nil {
		return
	}
	variables := namedResponseVariableNames(funcDecl.Body)
	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		responseName, ok := okJSONNamedResponse(n, variables, responseHelpers)
		if !ok {
			return true
		}
		if _, exists := responseStructs[responseName]; !exists {
			return true
		}
		if handlerResponses[funcDecl.Name.Name] == nil {
			handlerResponses[funcDecl.Name.Name] = make(map[string]bool)
		}
		handlerResponses[funcDecl.Name.Name][responseName] = true
		return true
	})
}

func handlerStaticGinHResponseSchemas(t *testing.T) map[string][]apiDocsSchemaField {
	t.Helper()

	responseSchemas := apiResponseSchemas(t)
	helperSchemas := apiGinHHelperSchemas(t, responseSchemas)
	handlerResponses := make(map[string][]apiDocsSchemaField)
	for _, funcDecl := range apiFuncDecls(t) {
		collectStaticGinHResponseSchemas(funcDecl, helperSchemas, responseSchemas, handlerResponses)
	}
	return handlerResponses
}

func collectStaticGinHResponseSchemas(funcDecl *ast.FuncDecl, helperSchemas map[string][]apiDocsSchemaField, responseSchemas map[string][]apiDocsSchemaField, handlerResponses map[string][]apiDocsSchemaField) {
	if funcDecl.Body == nil {
		return
	}
	arrayVariables := staticGinHArrayVariableSchemas(funcDecl.Body, helperSchemas, responseSchemas)
	variables := staticGinHVariableSchemas(funcDecl.Body, helperSchemas, arrayVariables)
	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		schema := staticGinHNodeSchema(n, helperSchemas, variables, arrayVariables)
		if len(schema) > 0 {
			handlerResponses[funcDecl.Name.Name] = mergeApiDocsSchemaFields(handlerResponses[funcDecl.Name.Name], schema)
		}
		return true
	})
}

func staticGinHNodeSchema(node ast.Node, helperSchemas map[string][]apiDocsSchemaField, variables, arrayVariables map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	schema, ok := okJSONStaticGinHSchema(node, helperSchemas, arrayVariables)
	if ok && len(schema) > 0 {
		return schema
	}
	if variableName, ok := okJSONStaticGinHVariable(node); ok {
		if schema = variables[variableName]; len(schema) > 0 {
			return schema
		}
	}
	if helperName, ok := okJSONStaticGinHHelperCall(node); ok {
		return helperSchemas[helperName]
	}
	return nil
}

func apiGinHHelperSchemas(t *testing.T, responseSchemas map[string][]apiDocsSchemaField) map[string][]apiDocsSchemaField {
	t.Helper()

	helperDecls := make([]*ast.FuncDecl, 0)
	for _, funcDecl := range apiFuncDecls(t) {
		if funcDecl.Body != nil && funcReturnsGinH(funcDecl) {
			helperDecls = append(helperDecls, funcDecl)
		}
	}

	helpers := make(map[string][]apiDocsSchemaField)
	for pass := 0; pass < len(helperDecls); pass++ {
		changed := false
		for _, funcDecl := range helperDecls {
			schema := apiGinHHelperReturnSchema(funcDecl, helpers, responseSchemas)
			if len(schema) == 0 {
				continue
			}
			merged := mergeApiDocsSchemaFields(helpers[funcDecl.Name.Name], schema)
			if !reflect.DeepEqual(helpers[funcDecl.Name.Name], merged) {
				helpers[funcDecl.Name.Name] = merged
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return helpers
}

func apiGinHHelperReturnSchema(funcDecl *ast.FuncDecl, helpers map[string][]apiDocsSchemaField, responseSchemas map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	localGinHArrayVariables := staticGinHArrayVariableSchemas(funcDecl.Body, helpers, responseSchemas)
	localGinHVariables := staticGinHVariableSchemas(funcDecl.Body, helpers, localGinHArrayVariables)
	var schema []apiDocsSchemaField

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		returnStmt, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, result := range returnStmt.Results {
			resultSchema := ginHReturnSchema(result, localGinHVariables, helpers, localGinHArrayVariables)
			if len(resultSchema) > 0 {
				schema = mergeApiDocsSchemaFields(schema, resultSchema)
			}
		}
		return true
	})

	return schema
}

func funcReturnsGinH(funcDecl *ast.FuncDecl) bool {
	if funcDecl.Type.Results == nil {
		return false
	}
	for _, result := range funcDecl.Type.Results.List {
		if isGinHType(result.Type) {
			return true
		}
	}
	return false
}

func ginHReturnSchema(expr ast.Expr, variables map[string][]apiDocsSchemaField, helpers map[string][]apiDocsSchemaField, arrayVariables map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	switch value := expr.(type) {
	case *ast.CompositeLit:
		if isGinHType(value.Type) {
			return staticGinHSchemaFromComposite(value, helpers, arrayVariables)
		}
	case *ast.Ident:
		return variables[value.Name]
	case *ast.CallExpr:
		if helperName, ok := ginHHelperCallName(value); ok {
			return helpers[helperName]
		}
	}
	return nil
}

func staticGinHVariableSchemas(body *ast.BlockStmt, helperSchemas map[string][]apiDocsSchemaField, arrayVariables map[string][]apiDocsSchemaField) map[string][]apiDocsSchemaField {
	variables := make(map[string][]apiDocsSchemaField)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			collectStaticGinHAssignments(node, variables, helperSchemas, arrayVariables)
		case *ast.ValueSpec:
			collectStaticGinHValues(node, variables, helperSchemas, arrayVariables)
		}
		return true
	})

	return variables
}

func collectStaticGinHAssignments(node *ast.AssignStmt, variables map[string][]apiDocsSchemaField, helperSchemas, arrayVariables map[string][]apiDocsSchemaField) {
	for index, lhs := range node.Lhs {
		if index >= len(node.Rhs) {
			continue
		}
		rhs := node.Rhs[index]
		if variableName, ok := assignedIdentName(lhs); ok {
			variables[variableName] = mergeAssignedGinHVariable(variables[variableName], rhs, helperSchemas, arrayVariables)
			continue
		}
		variableName, fieldName, ok := assignedGinHIndex(lhs)
		if ok {
			variables[variableName] = mergeApiDocsSchemaFields(variables[variableName], []apiDocsSchemaField{{Name: fieldName, IsArray: isArrayGinHValue(rhs, arrayVariables), Fields: staticGinHChildSchema(rhs, helperSchemas, arrayVariables)}})
		}
	}
}

func mergeAssignedGinHVariable(existing []apiDocsSchemaField, rhs ast.Expr, helperSchemas, arrayVariables map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	if composite, ok := rhs.(*ast.CompositeLit); ok && isGinHType(composite.Type) {
		return mergeApiDocsSchemaFields(existing, staticGinHSchemaFromComposite(composite, helperSchemas, arrayVariables))
	}
	if call, ok := rhs.(*ast.CallExpr); ok {
		if helperName, ok := ginHHelperCallName(call); ok {
			return mergeApiDocsSchemaFields(existing, helperSchemas[helperName])
		}
	}
	return existing
}

func collectStaticGinHValues(node *ast.ValueSpec, variables map[string][]apiDocsSchemaField, helperSchemas, arrayVariables map[string][]apiDocsSchemaField) {
	for index, name := range node.Names {
		if index >= len(node.Values) {
			continue
		}
		composite, ok := node.Values[index].(*ast.CompositeLit)
		if ok && isGinHType(composite.Type) {
			variables[name.Name] = mergeApiDocsSchemaFields(variables[name.Name], staticGinHSchemaFromComposite(composite, helperSchemas, arrayVariables))
		}
	}
}

func staticGinHArrayVariableSchemas(body *ast.BlockStmt, helperSchemas map[string][]apiDocsSchemaField, responseSchemas map[string][]apiDocsSchemaField) map[string][]apiDocsSchemaField {
	variables := make(map[string][]apiDocsSchemaField)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			collectStaticGinHArrayAssignments(node, variables, helperSchemas, responseSchemas)
		case *ast.ValueSpec:
			collectStaticGinHArrayValues(node, variables, helperSchemas, responseSchemas)
		}
		return true
	})

	return variables
}

func collectStaticGinHArrayAssignments(node *ast.AssignStmt, variables, helperSchemas, responseSchemas map[string][]apiDocsSchemaField) {
	for index, lhs := range node.Lhs {
		if index >= len(node.Rhs) {
			continue
		}
		rhs := node.Rhs[index]
		if variableName, ok := assignedIdentName(lhs); ok {
			variables[variableName] = mergeStaticGinHArrayAssignment(variables[variableName], rhs, variableName, helperSchemas, responseSchemas)
			continue
		}
		if variableName, ok := assignedGinHArrayIndex(lhs); ok {
			if composite, ok := rhs.(*ast.CompositeLit); ok && isGinHType(composite.Type) {
				variables[variableName] = mergeApiDocsSchemaFields(variables[variableName], staticGinHSchemaFromComposite(composite, helperSchemas, nil))
			}
			continue
		}
		if variableName, fieldName, ok := assignedGinHArrayItemField(lhs); ok {
			variables[variableName] = mergeApiDocsSchemaFields(variables[variableName], []apiDocsSchemaField{{Name: fieldName, IsArray: isArrayGinHValue(rhs, nil), Fields: staticGinHChildSchema(rhs, helperSchemas, nil)}})
		}
	}
}

func mergeStaticGinHArrayAssignment(existing []apiDocsSchemaField, rhs ast.Expr, variableName string, helperSchemas, responseSchemas map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	if composite, ok := rhs.(*ast.CompositeLit); ok {
		if isGinHArrayType(composite.Type) {
			return mergeApiDocsSchemaFields(existing, staticGinHArrayItemSchema(composite, helperSchemas))
		}
		if responseName, ok := namedResponseTypeIdentName(composite.Type); ok {
			return mergeApiDocsSchemaFields(existing, responseSchemas[responseName])
		}
	}
	if call, ok := rhs.(*ast.CallExpr); ok {
		if isMakeGinHArrayCall(call) {
			return mergeApiDocsSchemaFields(existing, nil)
		}
		if responseName, ok := makeNamedResponseSliceName(call); ok {
			return mergeApiDocsSchemaFields(existing, responseSchemas[responseName])
		}
		return mergeApiDocsSchemaFields(existing, appendedGinHArrayItemSchema(call, variableName, helperSchemas))
	}
	return existing
}

func collectStaticGinHArrayValues(node *ast.ValueSpec, variables, helperSchemas, responseSchemas map[string][]apiDocsSchemaField) {
	declaredResponse, hasDeclaredResponse := namedResponseTypeIdentName(node.Type)
	for index, name := range node.Names {
		if hasDeclaredResponse {
			variables[name.Name] = mergeApiDocsSchemaFields(variables[name.Name], responseSchemas[declaredResponse])
		}
		if index >= len(node.Values) {
			continue
		}
		composite, ok := node.Values[index].(*ast.CompositeLit)
		if !ok {
			continue
		}
		if isGinHArrayType(composite.Type) {
			variables[name.Name] = mergeApiDocsSchemaFields(variables[name.Name], staticGinHArrayItemSchema(composite, helperSchemas))
		}
		if responseName, ok := namedResponseTypeIdentName(composite.Type); ok {
			variables[name.Name] = mergeApiDocsSchemaFields(variables[name.Name], responseSchemas[responseName])
		}
	}
}

func appendedGinHArrayItemSchema(call *ast.CallExpr, variableName string, helperSchemas map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	callee, ok := call.Fun.(*ast.Ident)
	if !ok || callee.Name != "append" || len(call.Args) < 2 {
		return nil
	}

	target, ok := call.Args[0].(*ast.Ident)
	if !ok || target.Name != variableName {
		return nil
	}

	var schema []apiDocsSchemaField
	for _, arg := range call.Args[1:] {
		composite, ok := arg.(*ast.CompositeLit)
		if ok && isGinHType(composite.Type) {
			schema = mergeApiDocsSchemaFields(schema, staticGinHSchemaFromComposite(composite, helperSchemas, nil))
		}
	}
	return schema
}

func isMakeGinHArrayCall(call *ast.CallExpr) bool {
	callee, ok := call.Fun.(*ast.Ident)
	if !ok || callee.Name != "make" || len(call.Args) == 0 {
		return false
	}
	return isGinHArrayType(call.Args[0])
}

func makeNamedResponseSliceName(call *ast.CallExpr) (string, bool) {
	callee, ok := call.Fun.(*ast.Ident)
	if !ok || callee.Name != "make" || len(call.Args) == 0 {
		return "", false
	}
	return namedResponseTypeIdentName(call.Args[0])
}

func assignedIdentName(expr ast.Expr) (string, bool) {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}

func assignedGinHIndex(expr ast.Expr) (string, string, bool) {
	index, ok := expr.(*ast.IndexExpr)
	if !ok {
		return "", "", false
	}
	ident, ok := index.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	fieldName, ok := stringLiteralValue(index.Index)
	if !ok {
		return "", "", false
	}
	return ident.Name, fieldName, true
}

func assignedGinHArrayIndex(expr ast.Expr) (string, bool) {
	index, ok := expr.(*ast.IndexExpr)
	if !ok {
		return "", false
	}
	ident, ok := index.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}

func assignedGinHArrayItemField(expr ast.Expr) (string, string, bool) {
	fieldIndex, ok := expr.(*ast.IndexExpr)
	if !ok {
		return "", "", false
	}
	fieldName, ok := stringLiteralValue(fieldIndex.Index)
	if !ok {
		return "", "", false
	}
	itemIndex, ok := fieldIndex.X.(*ast.IndexExpr)
	if !ok {
		return "", "", false
	}
	ident, ok := itemIndex.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	return ident.Name, fieldName, true
}

func ginHHelperCallName(call *ast.CallExpr) (string, bool) {
	ident, ok := call.Fun.(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}

func mergeApiDocsSchemaFields(base, additions []apiDocsSchemaField) []apiDocsSchemaField {
	result := append([]apiDocsSchemaField(nil), base...)
	fieldIndexes := make(map[string]int, len(result))
	for index, field := range result {
		fieldIndexes[field.Name] = index
	}

	for _, addition := range additions {
		index, exists := fieldIndexes[addition.Name]
		if !exists {
			result = append(result, addition)
			fieldIndexes[addition.Name] = len(result) - 1
			continue
		}

		result[index].IsArray = result[index].IsArray || addition.IsArray
		result[index].Fields = mergeApiDocsSchemaFields(result[index].Fields, addition.Fields)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

func apiResponseSchemas(t *testing.T) map[string][]apiDocsSchemaField {
	t.Helper()

	responseStructs := apiResponseStructTypes(t)
	schemas := make(map[string][]apiDocsSchemaField)

	for responseName, structType := range responseStructs {
		if !isNamedResponseTypeName(responseName) {
			continue
		}
		schemas[responseName] = apiSchemaFieldsFromStruct(structType, responseStructs, map[string]bool{responseName: true})
	}

	return schemas
}

func apiDocsSchemaFieldsFromResponseSchema(schema []apiDocsResponseSchemaField) []apiDocsSchemaField {
	fields := make([]apiDocsSchemaField, 0, len(schema))
	for _, field := range schema {
		fields = append(fields, apiDocsSchemaField{
			Name:    field.Name,
			IsArray: field.Type == "array",
			Fields:  apiDocsSchemaFieldsFromResponseSchema(field.Fields),
		})
	}
	return fields
}

func okJSONStaticGinHSchema(n ast.Node, helperSchemas map[string][]apiDocsSchemaField, arrayVariables map[string][]apiDocsSchemaField) ([]apiDocsSchemaField, bool) {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) < 2 {
		return nil, false
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "JSON" {
		return nil, false
	}

	statusOK, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || statusOK.Sel.Name != "StatusOK" {
		return nil, false
	}

	composite, ok := call.Args[1].(*ast.CompositeLit)
	if !ok || !isGinHType(composite.Type) {
		return nil, false
	}

	return staticGinHSchemaFromComposite(composite, helperSchemas, arrayVariables), true
}

func okJSONStaticGinHVariable(n ast.Node) (string, bool) {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) < 2 {
		return "", false
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "JSON" {
		return "", false
	}

	statusOK, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || statusOK.Sel.Name != "StatusOK" {
		return "", false
	}

	ident, ok := call.Args[1].(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}

func okJSONStaticGinHHelperCall(n ast.Node) (string, bool) {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) < 2 {
		return "", false
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "JSON" {
		return "", false
	}

	statusOK, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || statusOK.Sel.Name != "StatusOK" {
		return "", false
	}

	responseCall, ok := call.Args[1].(*ast.CallExpr)
	if !ok {
		return "", false
	}
	return ginHHelperCallName(responseCall)
}

func staticGinHSchemaFromComposite(composite *ast.CompositeLit, helperSchemas map[string][]apiDocsSchemaField, arrayVariables map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	fields := make([]apiDocsSchemaField, 0, len(composite.Elts))
	for _, element := range composite.Elts {
		keyValue, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := stringLiteralValue(keyValue.Key)
		if ok {
			fields = append(fields, apiDocsSchemaField{
				Name:    key,
				IsArray: isArrayGinHValue(keyValue.Value, arrayVariables),
				Fields:  staticGinHChildSchema(keyValue.Value, helperSchemas, arrayVariables),
			})
		}
	}
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Name < fields[j].Name
	})
	return fields
}

func staticGinHChildSchema(expr ast.Expr, helperSchemas map[string][]apiDocsSchemaField, arrayVariables map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	switch value := expr.(type) {
	case *ast.CompositeLit:
		if isGinHType(value.Type) {
			return staticGinHSchemaFromComposite(value, helperSchemas, arrayVariables)
		}

		if !isGinHArrayType(value.Type) {
			return nil
		}

		return staticGinHArrayItemSchema(value, helperSchemas)
	case *ast.CallExpr:
		if helperName, ok := ginHHelperCallName(value); ok {
			return helperSchemas[helperName]
		}
	case *ast.Ident:
		return arrayVariables[value.Name]
	}
	return nil
}

func staticGinHArrayItemSchema(composite *ast.CompositeLit, helperSchemas map[string][]apiDocsSchemaField) []apiDocsSchemaField {
	for _, element := range composite.Elts {
		item, ok := element.(*ast.CompositeLit)
		if ok && isGinHType(item.Type) {
			return staticGinHSchemaFromComposite(item, helperSchemas, nil)
		}
	}
	return nil
}

func isArrayGinHValue(expr ast.Expr, arrayVariables map[string][]apiDocsSchemaField) bool {
	if ident, ok := expr.(*ast.Ident); ok {
		_, exists := arrayVariables[ident.Name]
		return exists
	}
	composite, ok := expr.(*ast.CompositeLit)
	if !ok {
		return false
	}
	return isGinHArrayType(composite.Type)
}

func isGinHType(expr ast.Expr) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "H" {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	return ok && ident.Name == "gin"
}

func isGinHArrayType(expr ast.Expr) bool {
	arrayType, ok := expr.(*ast.ArrayType)
	return ok && isGinHType(arrayType.Elt)
}

func stringLiteralValue(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

func apiResponseStructFields(t *testing.T) map[string]map[string]bool {
	t.Helper()

	responseStructTypes := apiResponseStructTypes(t)
	responseStructs := make(map[string]map[string]bool)
	for responseName, structType := range responseStructTypes {
		if !isNamedResponseTypeName(responseName) {
			continue
		}
		fields := jsonFieldsFromStruct(structType)
		if len(fields) > 0 {
			responseStructs[responseName] = fields
		}
	}
	require.NotEmpty(t, responseStructs, "未从 api 包解析到命名 Response DTO")
	return responseStructs
}

func apiResponseStructTypes(t *testing.T) map[string]*ast.StructType {
	t.Helper()

	responseStructs := make(map[string]*ast.StructType)
	for _, typeSpec := range apiTypeSpecs(t) {
		structType, ok := typeSpec.Type.(*ast.StructType)
		if ok {
			responseStructs[typeSpec.Name.Name] = structType
		}
	}
	require.NotEmpty(t, responseStructs, "未从 api 包解析到命名结构体")
	return responseStructs
}

func namedResponseVariableNames(body *ast.BlockStmt) map[string]string {
	variables := make(map[string]string)

	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			collectNamedResponseAssignments(node, variables)
		case *ast.ValueSpec:
			collectNamedResponseValues(node, variables)
		}
		return true
	})

	return variables
}

func collectNamedResponseAssignments(node *ast.AssignStmt, variables map[string]string) {
	for index, lhs := range node.Lhs {
		if index >= len(node.Rhs) {
			continue
		}
		variableName, ok := assignedIdentName(lhs)
		if !ok {
			continue
		}
		if responseName, ok := namedResponseTypeName(node.Rhs[index]); ok {
			variables[variableName] = responseName
			continue
		}
		if call, ok := node.Rhs[index].(*ast.CallExpr); ok {
			if responseName, ok := makeNamedResponseSliceName(call); ok {
				variables[variableName] = responseName
			}
		}
	}
}

func collectNamedResponseValues(node *ast.ValueSpec, variables map[string]string) {
	declaredResponse, hasDeclaredResponse := namedResponseTypeIdentName(node.Type)
	for index, name := range node.Names {
		if hasDeclaredResponse {
			variables[name.Name] = declaredResponse
		}
		if index < len(node.Values) {
			if responseName, ok := namedResponseTypeName(node.Values[index]); ok {
				variables[name.Name] = responseName
			}
		}
	}
}

func namedResponseHelperNames(t *testing.T) map[string]string {
	t.Helper()

	helpers := make(map[string]string)
	for _, filePath := range apiGoFiles(t) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filePath, nil, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			funcDecl, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			responseName, ok := namedResponseReturnTypeName(funcDecl)
			if ok {
				helpers[funcDecl.Name.Name] = responseName
			}
		}
	}
	return helpers
}

func namedResponseReturnTypeName(funcDecl *ast.FuncDecl) (string, bool) {
	if funcDecl.Type.Results == nil {
		return "", false
	}
	for _, result := range funcDecl.Type.Results.List {
		responseName, ok := namedResponseTypeIdentName(result.Type)
		if ok {
			return responseName, true
		}
	}
	return "", false
}

func okJSONNamedResponse(n ast.Node, variables map[string]string, helpers map[string]string) (string, bool) {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) < 2 {
		return "", false
	}

	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "JSON" {
		return "", false
	}

	statusOK, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || statusOK.Sel.Name != "StatusOK" {
		return "", false
	}

	if responseName, ok := namedResponseTypeName(call.Args[1]); ok {
		return responseName, true
	}

	ident, ok := call.Args[1].(*ast.Ident)
	if ok {
		responseName, exists := variables[ident.Name]
		return responseName, exists
	}

	responseCall, ok := call.Args[1].(*ast.CallExpr)
	if ok {
		helperName, ok := ginHHelperCallName(responseCall)
		if ok {
			responseName, exists := helpers[helperName]
			return responseName, exists
		}
	}

	return "", false
}

func namedResponseTypeName(expr ast.Expr) (string, bool) {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}

	composite, ok := expr.(*ast.CompositeLit)
	if !ok {
		return "", false
	}

	return namedResponseTypeIdentName(composite.Type)
}

func namedResponseTypeIdentName(expr ast.Expr) (string, bool) {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if arrayType, ok := expr.(*ast.ArrayType); ok {
		expr = arrayType.Elt
	}

	ident, ok := expr.(*ast.Ident)
	if !ok || !isNamedResponseTypeName(ident.Name) {
		return "", false
	}
	return ident.Name, true
}

func isNamedResponseTypeName(name string) bool {
	return strings.Contains(name, "Response")
}

func jsonFieldsFromStruct(structType *ast.StructType) map[string]bool {
	fields := make(map[string]bool)
	for _, field := range structType.Fields.List {
		jsonName, ok := jsonFieldName(field)
		if ok {
			fields[jsonName] = true
			continue
		}

		if len(field.Names) == 0 {
			if ident, ok := field.Type.(*ast.Ident); ok {
				fields[lowerCamelJSONName(ident.Name)] = true
			}
			continue
		}
	}
	return fields
}

func jsonFieldName(field *ast.Field) (string, bool) {
	if len(field.Names) == 0 {
		return "", false
	}

	jsonName := lowerCamelJSONName(field.Names[0].Name)
	if field.Tag == nil {
		return jsonName, true
	}

	tagValue, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return jsonName, true
	}
	tagName := strings.Split(reflect.StructTag(tagValue).Get("json"), ",")[0]
	if tagName == "-" {
		return "", false
	}
	if tagName != "" {
		jsonName = tagName
	}
	return jsonName, true
}

func apiSchemaFieldsFromStruct(structType *ast.StructType, knownStructs map[string]*ast.StructType, visiting map[string]bool) []apiDocsSchemaField {
	fields := make([]apiDocsSchemaField, 0, len(structType.Fields.List))
	for _, field := range structType.Fields.List {
		fieldName, ok := jsonFieldName(field)
		if !ok {
			continue
		}
		fields = append(fields, apiDocsSchemaField{
			Name:    fieldName,
			IsArray: isArrayType(field.Type),
			Fields:  apiSchemaChildFields(field.Type, knownStructs, visiting),
		})
	}
	return fields
}

func apiSchemaChildFields(expr ast.Expr, knownStructs map[string]*ast.StructType, visiting map[string]bool) []apiDocsSchemaField {
	switch value := expr.(type) {
	case *ast.StructType:
		return apiSchemaFieldsFromStruct(value, knownStructs, visiting)
	case *ast.ArrayType:
		return apiSchemaChildFields(value.Elt, knownStructs, visiting)
	case *ast.StarExpr:
		return apiSchemaChildFields(value.X, knownStructs, visiting)
	case *ast.Ident:
		structType, exists := knownStructs[value.Name]
		if !exists || visiting[value.Name] {
			return nil
		}
		nextVisiting := copyVisiting(visiting)
		nextVisiting[value.Name] = true
		return apiSchemaFieldsFromStruct(structType, knownStructs, nextVisiting)
	}
	return nil
}

func copyVisiting(input map[string]bool) map[string]bool {
	output := make(map[string]bool, len(input)+1)
	for key, value := range input {
		output[key] = value
	}
	return output
}

func isArrayType(expr ast.Expr) bool {
	_, ok := expr.(*ast.ArrayType)
	return ok
}

func assertApiDocsSchemaFields(t *testing.T, endpoint apiDocsEndpoint, response map[string]interface{}, handlerName, responseName, prefix string, schema []apiDocsSchemaField) {
	t.Helper()

	routeKey := endpoint.Method + " " + endpoint.Path
	for _, field := range schema {
		fieldPath := joinJSONPath(prefix, field.Name)
		value, exists := response[field.Name]
		require.True(t, exists, "接口文档 %s 响应示例缺少 handler %s 返回 DTO %s 的字段 %q", routeKey, handlerName, responseName, fieldPath)

		if len(field.Fields) == 0 {
			continue
		}

		var nestedObject map[string]interface{}
		if field.IsArray {
			items, ok := value.([]interface{})
			require.True(t, ok, "接口文档 %s 响应示例字段 %q 应为数组", routeKey, fieldPath)
			require.NotEmpty(t, items, "接口文档 %s 响应示例字段 %q 至少应提供一个元素以校验数组项结构", routeKey, fieldPath)
			nestedObject, ok = items[0].(map[string]interface{})
			require.True(t, ok, "接口文档 %s 响应示例字段 %q 的首个元素应为 object", routeKey, fieldPath)
		} else {
			var ok bool
			nestedObject, ok = value.(map[string]interface{})
			require.True(t, ok, "接口文档 %s 响应示例字段 %q 应为 object", routeKey, fieldPath)
		}

		assertApiDocsSchemaFields(t, endpoint, nestedObject, handlerName, responseName, fieldPath, field.Fields)
	}
}

func requireApiDocsSchemaField(t *testing.T, schema []apiDocsSchemaField, name string, isArray bool, childName string) {
	t.Helper()

	for _, field := range schema {
		if field.Name != name {
			continue
		}
		require.Equal(t, isArray, field.IsArray, "字段 %s 的数组标记不匹配", name)
		for _, child := range field.Fields {
			if child.Name == childName {
				return
			}
		}
		require.Failf(t, "缺少子字段", "字段 %s 缺少子字段 %s", name, childName)
	}
	require.Failf(t, "缺少字段", "schema 缺少字段 %s", name)
}

func assertApiDocsResponseExampleFieldsCoveredBySchema(t *testing.T, endpoint apiDocsEndpoint, response map[string]interface{}, prefix string, schema []apiDocsSchemaField) {
	t.Helper()

	routeKey := endpoint.Method + " " + endpoint.Path
	schemaByName := make(map[string]apiDocsSchemaField, len(schema))
	for _, field := range schema {
		schemaByName[field.Name] = field
	}

	for name, value := range response {
		fieldPath := name
		if prefix != "" {
			fieldPath = prefix + "." + name
		}

		field, exists := schemaByName[name]
		require.True(t, exists, "接口文档 %s response_schema 缺少响应示例字段 %q", routeKey, fieldPath)
		assertApiDocsResponseExampleValueCoveredBySchema(t, endpoint, value, fieldPath, field)
	}
}

func assertApiDocsResponseExampleValueCoveredBySchema(t *testing.T, endpoint apiDocsEndpoint, value interface{}, fieldPath string, schema apiDocsSchemaField) {
	t.Helper()

	routeKey := endpoint.Method + " " + endpoint.Path
	if schema.IsArray {
		items, ok := value.([]interface{})
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 应为数组", routeKey, fieldPath)
		for index, item := range items {
			objectItem, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			require.NotEmpty(t, schema.Fields, "接口文档 %s response_schema 字段 %q 需要声明数组 object 项字段", routeKey, fieldPath)
			assertApiDocsResponseExampleFieldsCoveredBySchema(t, endpoint, objectItem, fieldPath+"[]["+strconv.Itoa(index)+"]", schema.Fields)
		}
		return
	}

	objectValue, ok := value.(map[string]interface{})
	if !ok {
		return
	}
	require.NotEmpty(t, schema.Fields, "接口文档 %s response_schema 字段 %q 需要声明 object 子字段", routeKey, fieldPath)
	assertApiDocsResponseExampleFieldsCoveredBySchema(t, endpoint, objectValue, fieldPath, schema.Fields)
}

func assertApiDocsResponseSchemaTypesMatchExample(t *testing.T, endpoint apiDocsEndpoint, response map[string]interface{}, prefix string, schema []apiDocsResponseSchemaField) {
	t.Helper()

	routeKey := endpoint.Method + " " + endpoint.Path
	for _, field := range schema {
		fieldPath := joinJSONPath(prefix, field.Name)
		value, exists := response[field.Name]
		if !exists && !field.Required {
			continue
		}
		require.True(t, exists, "接口文档 %s 响应示例缺少 response_schema 字段 %q", routeKey, fieldPath)
		assertApiDocsResponseSchemaValueType(t, endpoint, value, fieldPath, field)
	}
}

func assertApiDocsResponseSchemaValueType(t *testing.T, endpoint apiDocsEndpoint, value interface{}, fieldPath string, schema apiDocsResponseSchemaField) {
	t.Helper()

	routeKey := endpoint.Method + " " + endpoint.Path
	if value == nil {
		return
	}
	switch schema.Type {
	case "array":
		items, ok := value.([]interface{})
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 类型应为 array", routeKey, fieldPath)
		if len(schema.Fields) == 0 {
			return
		}
		require.NotEmpty(t, items, "接口文档 %s 响应示例字段 %q 至少应提供一个元素以校验数组项结构", routeKey, fieldPath)
		for index, item := range items {
			objectItem, ok := item.(map[string]interface{})
			require.True(t, ok, "接口文档 %s 响应示例字段 %q 第 %d 项类型应为 object", routeKey, fieldPath, index)
			assertApiDocsResponseSchemaTypesMatchExample(t, endpoint, objectItem, fieldPath+"[]["+strconv.Itoa(index)+"]", schema.Fields)
		}
	case "boolean":
		_, ok := value.(bool)
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 类型应为 boolean", routeKey, fieldPath)
	case "number":
		_, ok := value.(float64)
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 类型应为 number", routeKey, fieldPath)
	case "object":
		objectValue, ok := value.(map[string]interface{})
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 类型应为 object", routeKey, fieldPath)
		assertApiDocsResponseSchemaTypesMatchExample(t, endpoint, objectValue, fieldPath, schema.Fields)
	case "string":
		_, ok := value.(string)
		require.True(t, ok, "接口文档 %s 响应示例字段 %q 类型应为 string", routeKey, fieldPath)
	default:
		t.Fatalf("接口文档 %s response_schema 字段 %q 类型不合法: %s", routeKey, fieldPath, schema.Type)
	}
}

func joinJSONPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func lowerCamelJSONName(name string) string {
	if name == "" {
		return ""
	}
	return strings.ToLower(name[:1]) + name[1:]
}

func apiGoFiles(t *testing.T) []string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)

	apiDir := filepath.Dir(currentFile)
	entries, err := os.ReadDir(apiDir)
	require.NoError(t, err)

	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		files = append(files, filepath.Join(apiDir, name))
	}
	require.NotEmpty(t, files, "未找到 api 包 Go 文件")
	return files
}

func apiFuncDecls(t *testing.T) []*ast.FuncDecl {
	t.Helper()
	var functions []*ast.FuncDecl
	for _, filePath := range apiGoFiles(t) {
		file, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			if funcDecl, ok := decl.(*ast.FuncDecl); ok {
				functions = append(functions, funcDecl)
			}
		}
	}
	return functions
}

func apiTypeSpecs(t *testing.T) []*ast.TypeSpec {
	t.Helper()
	var types []*ast.TypeSpec
	for _, filePath := range apiGoFiles(t) {
		file, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				if typeSpec, ok := spec.(*ast.TypeSpec); ok {
					types = append(types, typeSpec)
				}
			}
		}
	}
	return types
}

func pkgErrorsFile(t *testing.T) string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)

	return filepath.Join(filepath.Dir(currentFile), "..", "internal", "kit", "errors.go")
}

func loadApiDocsResponse(t *testing.T) apiDocsResponse {
	t.Helper()

	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	GetApiDocs(c)

	require.Equal(t, http.StatusOK, recorder.Code)

	var resp apiDocsResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
	return resp
}

func registeredApiRoutes(t *testing.T) map[string]bool {
	t.Helper()

	routes := make(map[string]bool)
	for _, file := range routeRegistrationFiles(t) {
		collectRoutesFromFile(t, file, routes)
	}
	return routes
}

func registeredApiRouteHandlers(t *testing.T) map[string]string {
	t.Helper()

	routes := make(map[string]string)
	for _, file := range routeRegistrationFiles(t) {
		collectRouteHandlersFromFile(t, file, routes)
	}
	return routes
}

func collectRouteHandlersFromFile(t *testing.T, path string, routes map[string]string) {
	t.Helper()

	file := parseAPISourceFile(t, path)

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		receiver, method, routePath, err, ok := registeredRouteCall(file, call)
		if !ok {
			return true
		}
		require.NoError(t, err)

		routePath, _, include := normalizeClientRoute(receiver, routePath)
		if !include {
			return true
		}

		handlerName, ok := apiHandlerNameFromArgs(call.Args[1:])
		require.True(t, ok, "路由 %s %s 未能解析到 api handler", method, routePath)

		key := method + " " + routePath
		if _, exists := routes[key]; exists {
			t.Fatalf("路由注册存在重复项: %s", key)
		}
		routes[key] = handlerName
		return true
	})
}

func apiHandlerNameFromArgs(args []ast.Expr) (string, bool) {
	for i := len(args) - 1; i >= 0; i-- {
		if handlerName, ok := apiHandlerName(args[i]); ok {
			return handlerName, true
		}
	}
	return "", false
}

func apiHandlerName(expr ast.Expr) (string, bool) {
	switch value := expr.(type) {
	case *ast.Ident:
		return value.Name, true
	case *ast.SelectorExpr:
		if selectorOwner, ok := value.X.(*ast.Ident); ok && selectorOwner.Name == "api" {
			return value.Sel.Name, true
		}
	case *ast.CallExpr:
		return apiHandlerNameFromArgs(value.Args)
	}
	return "", false
}

func routePathFromExpr(file *ast.File, expr ast.Expr) (string, error, bool) {
	var pathLiteral *ast.BasicLit
	switch value := expr.(type) {
	case *ast.BasicLit:
		pathLiteral = value
	case *ast.Ident:
		pathLiteral = routePathConstant(file, value.Name)
	default:
		return "", nil, false
	}
	if pathLiteral == nil || pathLiteral.Kind != token.STRING {
		return "", nil, false
	}
	routePath, err := strconv.Unquote(pathLiteral.Value)
	return routePath, err, true
}

func routePathConstant(file *ast.File, name string) *ast.BasicLit {
	for _, declaration := range file.Decls {
		constGroup, ok := declaration.(*ast.GenDecl)
		if !ok || constGroup.Tok != token.CONST {
			continue
		}
		if literal := routePathConstantFromSpecs(constGroup.Specs, name); literal != nil {
			return literal
		}
	}
	return nil
}

func routePathConstantFromSpecs(specs []ast.Spec, name string) *ast.BasicLit {
	for _, specification := range specs {
		values, ok := specification.(*ast.ValueSpec)
		if !ok {
			continue
		}
		if literal := routePathConstantFromValueSpec(values, name); literal != nil {
			return literal
		}
	}
	return nil
}

func routePathConstantFromValueSpec(values *ast.ValueSpec, name string) *ast.BasicLit {
	for index, identifier := range values.Names {
		if identifier.Name != name || index >= len(values.Values) {
			continue
		}
		literal, ok := values.Values[index].(*ast.BasicLit)
		if ok && literal.Kind == token.STRING {
			return literal
		}
	}
	return nil
}

func collectRoutesFromFile(t *testing.T, path string, routes map[string]bool) {
	t.Helper()

	file := parseAPISourceFile(t, path)

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		receiver, method, routePath, err, ok := registeredRouteCall(file, call)
		if !ok {
			return true
		}
		require.NoError(t, err)

		routePath, auth, include := normalizeClientRoute(receiver, routePath)
		if !include {
			return true
		}

		key := method + " " + routePath
		if _, exists := routes[key]; exists {
			t.Fatalf("路由注册存在重复项: %s", key)
		}
		routes[key] = auth
		return true
	})
}

func parseAPISourceFile(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	require.NoError(t, err)
	return file
}

func registeredRouteCall(file *ast.File, call *ast.CallExpr) (string, string, string, error, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", "", nil, false
	}
	receiver, ok := selector.X.(*ast.Ident)
	if !ok || !isHTTPRouteMethod(selector.Sel.Name) || len(call.Args) == 0 {
		return "", "", "", nil, false
	}
	routePath, err, ok := routePathFromExpr(file, call.Args[0])
	if !ok {
		return "", "", "", nil, false
	}
	return receiver.Name, selector.Sel.Name, routePath, err, true
}

func isHTTPRouteMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete
}

func normalizeClientRoute(receiverName, path string) (string, bool, bool) {
	switch receiverName {
	case "clientPublic":
		return "/client" + path, false, true
	case "clientAuth":
		return "/client" + path, true, true
	case "cloudConfigs":
		return "/api/v1/cloud/configs" + path, true, true
	case "cloudFunctions":
		return "/api/v1/cloud/functions" + path, true, true
	case "cloudPushes":
		return "/api/v1/cloud/pushes" + path, true, true
	case "cloudStorage":
		return "/api/v1/cloud/storage" + path, true, true
	case "products":
		return "/api/v1/market/products" + path, true, true
	case "orders":
		return "/api/v1/market/orders" + path, true, true
	case "paymentChannels":
		return "/api/v1/payment/channels" + path, true, true
	case "promotions":
		return "/api/v1/promotions" + path, true, true
	case "agents":
		return "/api/v1/agents" + path, true, true
	case "supply":
		return "/api/v1/agents/supply" + path, true, true
	case "audit":
		return "/api/v1/agents/audit" + path, true, true
	case "sessions":
		return "/api/v1/sessions" + path, true, true
	case "operationLogs":
		return "/api/v1/logs/operation" + path, true, true
	case "scriptErrorLogs":
		return "/api/v1/logs/script-errors" + path, true, true
	case "activationLogs":
		return "/api/v1/logs/activation" + path, true, true
	case "balanceLogs":
		return "/api/v1/logs/balance" + path, true, true
	case "unbindLogs":
		return "/api/v1/logs/unbind" + path, true, true
	case "announcements":
		return "/api/v1/announcements" + path, true, true
	case "system":
		return "/api/v1/system" + path, true, true
	case "compensations":
		return "/api/v1/compensations" + path, true, true
	case "sales":
		return "/api/v1/sales" + path, true, true
	case "adminAPI":
		if path == "/openapi.yaml" {
			return "/api/v1" + path, true, true
		}
	case "shop":
		return "/api/shop" + path, false, true
	case "r":
		if path == "/public/client/config" {
			return path, false, true
		}
	}

	return "", false, false
}

func routeRegistrationFiles(t *testing.T) []string {
	t.Helper()

	files := append([]string{}, bootstrapRouteFiles(t)...)
	files = append(files, apiGoFiles(t)...)

	// Domain route registration moved into nested packages; include those
	// files explicitly while keeping undocumented agent routes out of scope.
	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	apiDir := filepath.Dir(currentFile)
	files = append(files,
		filepath.Join(apiDir, "client", "routes.go"),
		filepath.Join(apiDir, "cloud", "routes.go"),
		filepath.Join(apiDir, "system", "routes.go"),
	)
	return files
}

// bootstrapRouteFiles 返回所有 routes_*.go 路由注册文件的路径
//
// 路由注册曾经集中在 main.go，现在按业务域拆到
// internal/bootstrap/routes_*.go。这里枚举该目录下所有匹配的文件。
func bootstrapRouteFiles(t *testing.T) []string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)

	bootstrapDir := filepath.Join(filepath.Dir(currentFile), "..", "internal", "bootstrap")
	entries, err := os.ReadDir(bootstrapDir)
	require.NoError(t, err)

	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "routes_") || !strings.HasSuffix(name, ".go") {
			continue
		}
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		files = append(files, filepath.Join(bootstrapDir, name))
	}

	require.NotEmpty(t, files, "未找到 routes_*.go 路由文件，路径: %s", bootstrapDir)
	return files
}
