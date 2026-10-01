package services

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDashboardTest(t *testing.T) (*gorm.DB, *OrganizationService, *models.App) {
	t.Helper()
	db, orgs, app := setupOrganizationTest(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.OperationLog{}))
	return db, orgs, app
}

func TestTheSeatPanelSumsDecisionsByDay(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupDashboardTest(t)
	lab := openOrg(t, orgs, "Lab", 3)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	chain := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	longAgo := now.AddDate(0, 0, -40)
	for _, row := range []models.SeatLog{
		{Outcome: models.SeatGranted, Repeat: 1, OccurredAt: now},
		{Outcome: models.SeatUnassigned, Repeat: 4, OccurredAt: now},
		{Outcome: models.SeatPoolFull, Repeat: 2, OccurredAt: yesterday},
		{Outcome: models.SeatGranted, Repeat: 1, OccurredAt: longAgo},
	} {
		row.SeatLogID, row.OrganizationID, row.AppID, row.ChainID, row.LastAt = uuid.NewString(), lab.OrganizationID, lab.AppID, &chain, &row.OccurredAt
		require.NoError(t, db.Create(&row).Error)
	}
	session := seated(lab, shared, chain)
	session.CreatedAt, session.LastSeenAt, session.ExpiresAt, session.HardExpiresAt = now, now, now.Add(time.Hour), now.Add(time.Hour)
	_, err := termsession.Default().CreateSeated(session, lab.SeatCap, now)
	require.NoError(t, err)

	usage, err := orgs.SeatUsage(orgTestLine, lab.OrganizationID, now)
	require.NoError(t, err)
	require.Len(t, usage.Days, 30)
	today := usage.Days[29]
	require.Equal(t, biztime.ToBizDateStr(now), today.Date)
	require.EqualValues(t, 1, today.Granted)
	require.EqualValues(t, 4, today.Unassigned, "merged refusals count every time")
	require.EqualValues(t, 2, usage.Days[28].PoolFull)
	require.EqualValues(t, 4, usage.RefusedToday)
	require.Equal(t, 1, usage.InUse)
	require.Equal(t, 3, usage.SeatCap)
	var older int64
	for _, day := range usage.Days {
		older += day.Granted
	}
	require.EqualValues(t, 1, older, "decisions past thirty days stay out of the chart")
}

func TestTheTrailsNameMachinesAndWhoActed(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupDashboardTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	require.NoError(t, db.Create(&models.User{UserID: "owner-id", Username: "the_owner", PasswordHash: "x", Role: models.UserRoleAdmin}).Error)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	first := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)
	require.NoError(t, db.Model(&models.ReissueCredential{}).Where("chain_id = ?", first).Update("device_label", "Front desk").Error)
	second := registerMachine(t, db, app, lab, shared, "pc-2", identityTestNow.Add(time.Minute))
	_, err := orgs.Grant(orgTestLine, lab.OrganizationID, first, "owner-id", identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.Ungrant(orgTestLine, lab.OrganizationID, first, identityTestNow.Add(time.Hour)))
	require.NoError(t, orgs.DropChain(orgTestLine, lab.OrganizationID, second, identityTestNow.Add(2*time.Hour)))

	grants, total, err := orgs.SeatTrail(orgTestLine, lab.OrganizationID, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "the_owner", grants[0].GrantedBy)
	require.Equal(t, "Front desk", grants[0].DeviceInfo)
	require.Equal(t, "lab_shared", grants[0].CredentialName)
	require.NotNil(t, grants[0].RevokedAt)

	devices, total, err := orgs.DeviceTrail(orgTestLine, lab.OrganizationID, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, second, devices[0].ChainID, "latest first")
	require.NotNil(t, devices[0].RevokedAt, "a dropped machine stays in the trail")
	require.Nil(t, devices[1].RevokedAt)

	other := openOrg(t, orgs, "Office", 1)
	for _, log := range []models.OperationLog{
		{LogID: "l-1", UserID: "owner-id", Module: EnterpriseAuditModule, Action: "grant", TargetID: lab.OrganizationID, Detail: "加入名单", IP: "203.0.113.9", Success: true},
		{LogID: "l-2", UserID: "owner-id", Module: EnterpriseAuditModule, Action: "grant", TargetID: other.OrganizationID, Detail: "别家", Success: true},
		{LogID: "l-3", UserID: "owner-id", Module: "end_user", Action: "hold", TargetID: lab.OrganizationID, Detail: "别的模块", Success: true},
	} {
		require.NoError(t, db.Create(&log).Error)
	}
	page, total, err := orgs.AdminTrailPage(AdminTrailFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID, Keyword: "名单", Page: 1, PageSize: 5})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "加入名单", page[0].Detail)
	_, total, err = orgs.AdminTrailPage(AdminTrailFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID, Keyword: "203.0.113", Page: 1, PageSize: 5})
	require.NoError(t, err)
	require.Zero(t, total, "the search never looks at addresses")

	trail, err := orgs.AdminTrail(orgTestLine, lab.OrganizationID, 10)
	require.NoError(t, err)
	require.Len(t, trail, 1)
	require.Equal(t, "the_owner", trail[0].OperatorName)
	require.Equal(t, "加入名单", trail[0].Detail)

	export, err := orgs.ExportShared(orgTestLine, lab.OrganizationID, shared, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "lab_shared", export.Credential.UserName)
	require.False(t, export.Credential.HasCardNumber)
	require.Len(t, export.Devices, 2)
	require.Len(t, export.SeatGrants, 1)
	require.Equal(t, "Front desk", export.SeatGrants[0].DeviceInfo)
	_, err = orgs.ExportShared(orgTestLine, other.OrganizationID, shared, identityTestNow)
	require.ErrorIs(t, err, ErrSharedCredentialNotFound)
}
