package mcp

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const maxMCPContactRunes = 128

var (
	ErrToolCreateUserInvalidArguments = errors.New("MCP create_user requires app_id and at least one of user_name, email or phone")
	ErrToolCreateUserConflict         = errors.New("MCP user name, email or phone is already taken on this line")
	ErrToolCreateUserUnavailable      = errors.New("MCP create_user is temporarily unavailable")
	ErrToolPasswordPolicy             = errors.New("MCP password must be 8-16 characters with ASCII upper case, lower case and digits")
)

type createUserArguments struct {
	AppID    string
	UserName string
	Email    string
	Phone    string
	Password string
}

type createUserResult struct {
	User *services.EndUserProfile `json:"user"`
	// Password is set only when the server made it up; it is shown this once.
	Password string `json:"password,omitempty"`
}

func createUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_user",
		Description: "新建账号（不带权益；不传口令时由服务端生成，只在返回里给一次）",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id"},
			"properties": map[string]any{
				"app_id":    map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"user_name": map[string]any{"type": "string", "maxLength": 64},
				"email":     map[string]any{"type": "string", "maxLength": maxMCPContactRunes},
				"phone":     map[string]any{"type": "string", "maxLength": maxMCPContactRunes},
				"password":  map[string]any{"type": "string", "minLength": 8, "maxLength": 16},
			},
		},
		Handler:      createUserHandler,
		Role:         ToolRoleAdmin,
		Scope:        ToolScopeGlobal,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "end_user.create",
	}
}

// createUserHandler creates an account identity on one of the owner's lines, the same as the
// console's 新建账号: no entitlement comes with it.
func createUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCreateUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if ctx.Err() != nil {
		return toolErrorResult(ErrToolCreateUserUnavailable), nil
	}
	if _, err := resolveMCPScope(ctx, invocation, arguments.AppID); err != nil {
		logUnexpectedScopeError("MCP 新建账号失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolCreateUserUnavailable)), nil
	}
	generated := ""
	if arguments.Password == "" {
		if generated, err = kit.GenerateAccountPassword(); err != nil {
			logMCPFailure("MCP 生成账号口令失败", invocation, err)
			return toolErrorResult(ErrToolCreateUserUnavailable), nil
		}
		arguments.Password = generated
	}
	now := time.Now()
	identity, err := mcpProvider().Identity().WithContext(ctx).CreateEndUser(services.CreateEndUserInput{
		AppID: arguments.AppID, Mode: models.EndUserModeAccount, UserName: arguments.UserName,
		Email: arguments.Email, Phone: arguments.Phone, Password: arguments.Password, Now: now,
	})
	if err != nil {
		if refusal := credentialRefusal(err); refusal != nil {
			return toolErrorResult(refusal), nil
		}
		logMCPFailure("MCP 新建账号失败", invocation, err, zap.String("app_id", arguments.AppID))
		return toolErrorResult(ErrToolCreateUserUnavailable), nil
	}
	endUserID := identity.EndUser.EndUserID
	recordMCPOperation(ctx, invocation, arguments.AppID, "end_user", "create", endUserID, "新建账号")
	profile, err := mcpProvider().EndUserAdmin().WithContext(ctx).Profile(arguments.AppID, endUserID, now)
	if err != nil {
		logMCPFailure("MCP 读取新建账号失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(ErrToolCreateUserUnavailable), nil
	}
	return jsonToolResult(createUserResult{User: profile, Password: generated}, ErrToolCreateUserUnavailable), nil
}

// credentialRefusal turns the identity service's refusals of a credential into the tool errors
// the caller sees; any other error is unexpected and returns nil.
func credentialRefusal(err error) error {
	switch {
	case errors.Is(err, services.ErrUserNameTaken), errors.Is(err, services.ErrEmailTaken), errors.Is(err, services.ErrPhoneTaken):
		return ErrToolCreateUserConflict
	case errors.Is(err, services.ErrUserNameInvalid), errors.Is(err, services.ErrCredentialIncomplete), errors.Is(err, kit.ErrContactInvalid):
		return ErrToolCreateUserInvalidArguments
	case err != nil && err.Error() == kit.AccountPasswordPolicyDescription:
		return ErrToolPasswordPolicy
	default:
		return nil
	}
}

func parseCreateUserArguments(request *mcpgo.CallToolRequest) (createUserArguments, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "app_id", "user_name", "email", "phone", "password") {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	var arguments createUserArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "user_name", &arguments.UserName) ||
		!decodeMCPOptionalString(raw, "email", &arguments.Email) ||
		!decodeMCPOptionalString(raw, "phone", &arguments.Phone) ||
		!decodeMCPOptionalString(raw, "password", &arguments.Password) {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.UserName = strings.TrimSpace(arguments.UserName)
	arguments.Email = strings.TrimSpace(arguments.Email)
	arguments.Phone = strings.TrimSpace(arguments.Phone)
	if arguments.AppID == "" || utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Email) > maxMCPContactRunes || utf8.RuneCountInString(arguments.Phone) > maxMCPContactRunes ||
		(arguments.UserName == "" && arguments.Email == "" && arguments.Phone == "") {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	if arguments.Password != "" && kit.ValidateAccountPassword(arguments.Password) != nil {
		return createUserArguments{}, ErrToolPasswordPolicy
	}
	return arguments, nil
}
