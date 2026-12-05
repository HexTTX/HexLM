package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/funcsts"
	"hexlm/internal/funcsts/funcststest"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const funcTestLine = "line-func"

func setupFuncTest(t *testing.T) (*gorm.DB, *FuncService, *funcststest.STS) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{}, &models.Pricing{},
		&models.FuncAccount{}, &models.FuncCredential{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: funcTestLine, UserID: "owner", Name: "Line", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.EditionBase{AppID: funcTestLine, FeatCodes: "pdf"}).Error)
	sts := funcststest.New(t, "s3cret-value")
	t.Cleanup(UseFuncSTS(sts.Client()))
	return db, NewFuncService(db), sts
}

func saveTestAccount(t *testing.T, funcs *FuncService, now time.Time) {
	t.Helper()
	_, err := funcs.SaveAccount(funcTestLine, FuncAccountInput{KeyID: "LTAI5tAbCdEfGh8Q2", Secret: "s3cret-value", RoleArn: "acs:ram::1234567890:role/hexlm-fc"}, "owner", now)
	require.NoError(t, err)
}

func TestFuncAccountIsKeptWithTheSecretSealed(t *testing.T) {
	db, funcs, _ := setupFuncTest(t)
	now := time.Now()
	for _, bad := range []FuncAccountInput{
		{KeyID: "LTAI", Secret: "s", RoleArn: "acs:ram::1234567890:role/r"},
		{KeyID: "LTAI5tAbCdEfGh", Secret: "s", RoleArn: "arn:aws:iam::1:role/r"},
		{KeyID: "LTAI5tAbCdEfGh", Secret: "has space", RoleArn: "acs:ram::1234567890:role/r"},
		{KeyID: "LTAI5tAbCdEfGh", RoleArn: "acs:ram::1234567890:role/r"},
	} {
		_, err := funcs.SaveAccount(funcTestLine, bad, "owner", now)
		require.ErrorIs(t, err, ErrFuncAccountInvalid, bad)
	}
	saveTestAccount(t, funcs, now)
	overview, err := funcs.Overview(funcTestLine)
	require.NoError(t, err)
	require.Equal(t, &FuncAccountView{
		Provider: models.FuncProviderAliyun, KeyIDMasked: "LTAI5t****8Q2", SecretTail: "alue", RoleArn: "acs:ram::1234567890:role/hexlm-fc",
		UpdatedAt: overview.Account.UpdatedAt,
	}, overview.Account)
	require.Equal(t, 100, overview.MaxFunctions)
	var row models.FuncAccount
	require.NoError(t, db.Take(&row).Error)
	require.NotContains(t, row.VendorKey, "s3cret-value", "the secret is stored sealed")

	// Saving without a secret keeps it; rotating replaces only it.
	view, err := funcs.SaveAccount(funcTestLine, FuncAccountInput{KeyID: "LTAI5tAbCdEfGh8Q2", RoleArn: "acs:ram::1234567890:role/other"}, "owner", now)
	require.NoError(t, err)
	require.Equal(t, "alue", view.SecretTail)
	view, err = funcs.RotateSecret(funcTestLine, "n3w-secret", "owner", now)
	require.NoError(t, err)
	require.Equal(t, "cret", view.SecretTail)
	require.Equal(t, "acs:ram::1234567890:role/other", view.RoleArn)
}

func TestFunctionsSitUnderTheAccount(t *testing.T) {
	_, funcs, _ := setupFuncTest(t)
	now := time.Now()
	input := FuncInput{FunctionID: "render-pdf", Region: "cn-hangzhou", FunctionName: "render_pdf"}
	_, err := funcs.CreateFunction(funcTestLine, input, now)
	require.ErrorIs(t, err, ErrFuncAccountMissing, "a function needs the account first")
	saveTestAccount(t, funcs, now)

	created, err := funcs.CreateFunction(funcTestLine, input, now)
	require.NoError(t, err)
	_, err = funcs.CreateFunction(funcTestLine, input, now)
	require.ErrorIs(t, err, ErrFuncIDTaken)
	for _, bad := range []FuncInput{
		{FunctionID: "has space", Region: "cn-hangzhou", FunctionName: "f"},
		{FunctionID: "f2", Region: "Hangzhou", FunctionName: "f"},
		{FunctionID: "f3", Region: "cn-hangzhou", FunctionName: "9starts-with-digit"},
	} {
		_, err := funcs.CreateFunction(funcTestLine, bad, now)
		require.ErrorIs(t, err, ErrFuncInvalid, bad)
	}
	_, err = funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: "ocr", Region: "cn-shanghai", FunctionName: "ocr", RequiredFeat: "nope"}, now)
	require.ErrorIs(t, err, ErrCloudFeatureUnknown)
	locked, err := funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: "ocr", Region: "cn-shanghai", FunctionName: "ocr", RequiredFeat: "pdf"}, now)
	require.NoError(t, err)
	require.Equal(t, "pdf", locked.RequiredFeat)

	updated, err := funcs.UpdateFunction(funcTestLine, created.ID, FuncInput{FunctionID: "ignored", Region: "cn-beijing", FunctionName: "render_v2"}, now)
	require.NoError(t, err)
	require.Equal(t, "render-pdf", updated.FunctionID, "the identifier never changes")
	require.Equal(t, "cn-beijing", updated.Region)

	deleted, err := funcs.DeleteFunction(funcTestLine, created.ID)
	require.NoError(t, err)
	require.Equal(t, "render-pdf", deleted.FunctionID)
	_, err = funcs.DeleteFunction(funcTestLine, created.ID)
	require.ErrorIs(t, err, ErrFuncNotFound)
}

func allHeld(string) (bool, error) { return true, nil }

func TestTicketsAreSharedUntilTheyNearTheirEnd(t *testing.T) {
	_, funcs, sts := setupFuncTest(t)
	now := time.Now()
	saveTestAccount(t, funcs, now)
	_, err := funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: "render-pdf", Region: "cn-hangzhou", FunctionName: "render_pdf"}, now)
	require.NoError(t, err)

	first, err := funcs.Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now)
	require.NoError(t, err)
	require.Equal(t, models.FuncProviderAliyun, first.Provider)
	require.Equal(t, "https://1234567890.cn-hangzhou.fc.aliyuncs.com", first.Endpoint)
	require.Equal(t, "render_pdf", first.FunctionName)
	require.Equal(t, 1, sts.CallCount())
	call := sts.Calls[0]
	require.Equal(t, "900", call["DurationSeconds"])
	require.Equal(t, "hexlm-render-pdf", call["RoleSessionName"])
	require.Equal(t, "acs:ram::1234567890:role/hexlm-fc", call["RoleArn"])
	var policy struct{ Statement []struct{ Resource []string } }
	require.NoError(t, json.Unmarshal([]byte(call["Policy"]), &policy))
	require.Equal(t, "acs:fc:cn-hangzhou:1234567890:functions/render_pdf", policy.Statement[0].Resource[0])

	second, err := funcs.Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now.Add(9*time.Minute))
	require.NoError(t, err)
	require.Equal(t, first.Credential, second.Credential, "everyone shares one credential")
	require.Equal(t, 1, sts.CallCount())

	// Less than five minutes left: a new one is traded.
	third, err := funcs.Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now.Add(11*time.Minute))
	require.NoError(t, err)
	require.NotEqual(t, first.Credential.AccessKeyID, third.Credential.AccessKeyID)
	require.Equal(t, 2, sts.CallCount())

	// Changing the account retires what was cached.
	_, err = funcs.RotateSecret(funcTestLine, "s3cret-value", "owner", now.Add(12*time.Minute))
	require.NoError(t, err)
	_, err = funcs.Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now.Add(12*time.Minute))
	require.NoError(t, err)
	require.Equal(t, 3, sts.CallCount())
}

func TestTicketsAreRefusedForLocksMissingFunctionsAndTheVendor(t *testing.T) {
	db, funcs, sts := setupFuncTest(t)
	now := time.Now()
	_, err := funcs.Ticket(context.Background(), funcTestLine, "nothing", allHeld, now)
	require.ErrorIs(t, err, ErrFuncNotFound)
	saveTestAccount(t, funcs, now)
	locked, err := funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: "ocr", Region: "cn-shanghai", FunctionName: "ocr", RequiredFeat: "pdf"}, now)
	require.NoError(t, err)

	_, err = funcs.Ticket(context.Background(), funcTestLine, "ocr", func(string) (bool, error) { return false, nil }, now)
	require.ErrorIs(t, err, ErrCloudFeatureLocked)
	require.Zero(t, sts.CallCount(), "the lock is checked before anything is traded")

	sts.Set("NoPermission", false)
	_, err = funcs.Ticket(context.Background(), funcTestLine, "ocr", allHeld, now)
	var refused *funcsts.RefusedError
	require.ErrorAs(t, err, &refused)
	var row models.FuncCredential
	require.NoError(t, db.Where("id = ?", locked.ID).Take(&row).Error)
	require.Contains(t, row.LastFailure, "NoPermission")
	require.NotNil(t, row.LastFailedAt)

	sts.Set("", true)
	_, err = funcs.Ticket(context.Background(), funcTestLine, "ocr", allHeld, now)
	require.ErrorIs(t, err, ErrFuncUnreachable)

	// Editing the function clears the failure it had.
	updated, err := funcs.UpdateFunction(funcTestLine, locked.ID, FuncInput{Region: "cn-shanghai", FunctionName: "ocr2", RequiredFeat: "pdf"}, now)
	require.NoError(t, err)
	require.Empty(t, updated.LastFailure)
	require.Nil(t, updated.LastFailedAt)
}

func TestTestingTheAccountReportsTheVendorsAnswer(t *testing.T) {
	_, funcs, sts := setupFuncTest(t)
	now := time.Now()
	_, err := funcs.TestAccount(context.Background(), funcTestLine)
	require.ErrorIs(t, err, ErrFuncAccountMissing)
	saveTestAccount(t, funcs, now)
	expires, err := funcs.TestAccount(context.Background(), funcTestLine)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), expires, time.Minute)
	require.Empty(t, sts.Calls[0]["Policy"], "a test is not narrowed to a function")

	_, err = funcs.RotateSecret(funcTestLine, "wrong-secret", "owner", now)
	require.NoError(t, err)
	_, err = funcs.TestAccount(context.Background(), funcTestLine)
	var refused *funcsts.RefusedError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "SignatureDoesNotMatch", refused.Code)
}

func TestCreateFunctionLocksAccountRowAndHoldsCapUnderConcurrency(t *testing.T) {
	db, funcs, _ := setupFuncTest(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	useCloudLimits(t, func(cfg *config.Config) {
		cfg.FuncTicket.MaxFunctions = 2
	})
	now := time.Now()
	saveTestAccount(t, funcs, now)
	locks := recordUpdateLocks(t, db)

	outcomes := runConcurrently(5, func(i int) error {
		_, err := funcs.CreateFunction(funcTestLine, FuncInput{
			FunctionID: fmt.Sprintf("fn-%d", i), Region: "cn-hangzhou", FunctionName: fmt.Sprintf("fn_%d", i),
		}, now)
		return err
	})
	require.Equal(t, 2, outcomes[nil])
	require.Equal(t, 3, outcomes[ErrFuncLimit])
	require.Contains(t, locks(), (models.FuncAccount{}).TableName())
}

func TestTicketCapsRoleSessionNameAt64CharsForLongFunctionIDs(t *testing.T) {
	_, funcs, sts := setupFuncTest(t)
	now := time.Now()
	saveTestAccount(t, funcs, now)

	prefix := strings.Repeat("a", 58)
	longA := prefix + "111111"
	longB := prefix + "222222"
	require.Len(t, longA, 64)
	require.Len(t, longB, 64)

	_, err := funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: longA, Region: "cn-hangzhou", FunctionName: "fn_a"}, now)
	require.NoError(t, err)
	_, err = funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: longB, Region: "cn-hangzhou", FunctionName: "fn_b"}, now)
	require.NoError(t, err)

	_, err = funcs.Ticket(context.Background(), funcTestLine, longA, allHeld, now)
	require.NoError(t, err)
	_, err = funcs.Ticket(context.Background(), funcTestLine, longB, allHeld, now)
	require.NoError(t, err)

	require.Equal(t, 2, sts.CallCount())
	sessionA := sts.Calls[0]["RoleSessionName"]
	sessionB := sts.Calls[1]["RoleSessionName"]
	require.LessOrEqual(t, len(sessionA), 64)
	require.LessOrEqual(t, len(sessionB), 64)
	require.True(t, strings.HasPrefix(sessionA, "hexlm-"))
	require.NotEqual(t, sessionA, sessionB, "distinct 64-char function IDs must get distinct STS session names")
}
