package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupOrgAdminTest(t *testing.T) (*gorm.DB, *OrganizationService, *models.Organization) {
	t.Helper()
	db, orgs, _ := setupOrganizationTest(t)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}, &models.Session{}, &models.OperationLog{}))
	return db, orgs, openOrg(t, orgs, "Lab", 2)
}

func TestEnterpriseAdminAccountsAreMadeWithAGeneratedPassword(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, lab := setupOrgAdminTest(t)
	require.NoError(t, db.Create(&models.User{Username: "owner", PasswordHash: "x", Role: models.UserRoleAdmin}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-1", Username: "seller", PasswordHash: "x", UserID: "owner"}).Error)

	admin, password, err := orgs.CreateAdmin(orgTestLine, lab.OrganizationID, " lab_admin ", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "lab_admin", admin.Username)
	require.Equal(t, models.AdminAccountStatusEnabled, admin.Status)
	require.Len(t, password, 12)
	var stored models.User
	require.NoError(t, db.Take(&stored, "user_id = ?", admin.ID).Error)
	require.Equal(t, models.UserRoleOrgAdmin, stored.Role)
	require.Equal(t, lab.OrganizationID, *stored.OrganizationID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(password)))

	for name, want := range map[string]error{
		"lab_admin": ErrOrgAdminNameTaken, "owner": ErrOrgAdminNameTaken, "seller": ErrOrgAdminNameTaken,
		"x": ErrOrgAdminNameInvalid, "two words": ErrOrgAdminNameInvalid,
	} {
		_, _, err := orgs.CreateAdmin(orgTestLine, lab.OrganizationID, name, identityTestNow)
		require.ErrorIs(t, err, want, name)
	}
	_, _, err = orgs.CreateAdmin(orgTestLine, "missing", "nobody", identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNotFound)

	admins, err := orgs.Admins(orgTestLine, lab.OrganizationID)
	require.NoError(t, err)
	require.Len(t, admins, 1)

	// The system account page never sees them.
	listed, err := NewAdminAccountService(db).ListAccounts(AdminAccountListFilters{})
	require.NoError(t, err)
	require.EqualValues(t, 1, listed.Total)
	require.Equal(t, "owner", listed.Items[0].Username)
	_, err = NewAdminAccountService(db).GetAccount(admin.ID)
	require.ErrorIs(t, err, ErrAdminAccountNotFound)

	// They sign in through the same page as the owner and land on their own portal.
	result, loginErr := NewAuthService(db).ValidateLoginWithContext("lab_admin", password, "127.0.0.1")
	require.Nil(t, loginErr)
	require.Equal(t, models.UserRoleOrgAdmin, result.Role)
	require.Equal(t, admin.ID, result.UserID)
}

func TestEnterpriseAdminAccountsCanBeResetStoppedAndDeleted(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, lab := setupOrgAdminTest(t)
	office := openOrg(t, orgs, "Office", 1)
	admin, first, err := orgs.CreateAdmin(orgTestLine, lab.OrganizationID, "lab_admin", identityTestNow)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{SessionID: "console-1", AppID: models.AdminConsoleAppID, UserID: admin.ID, SessionToken: "token-1", Status: models.SessionStatusOnline}).Error)
	sessionStatus := func() string {
		var session models.Session
		require.NoError(t, db.Take(&session, "session_id = ?", "console-1").Error)
		return session.Status
	}

	second, err := orgs.ResetAdminPassword(orgTestLine, lab.OrganizationID, admin.ID, identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	var stored models.User
	require.NoError(t, db.Take(&stored, "user_id = ?", admin.ID).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(second)))
	require.Equal(t, models.SessionStatusOffline, sessionStatus(), "a reset signs the account out")
	_, err = orgs.ResetAdminPassword(orgTestLine, office.OrganizationID, admin.ID, identityTestNow)
	require.ErrorIs(t, err, ErrOrgAdminNotFound, "another organization does not own it")

	require.NoError(t, orgs.SetAdminStatus(orgTestLine, lab.OrganizationID, admin.ID, models.AdminAccountStatusDisabled, identityTestNow))
	admins, err := orgs.Admins(orgTestLine, lab.OrganizationID)
	require.NoError(t, err)
	require.Equal(t, models.AdminAccountStatusDisabled, admins[0].Status)
	require.NoError(t, orgs.SetAdminStatus(orgTestLine, lab.OrganizationID, admin.ID, models.AdminAccountStatusEnabled, identityTestNow))
	require.ErrorIs(t, orgs.SetAdminStatus(orgTestLine, lab.OrganizationID, admin.ID, "locked", identityTestNow), ErrOrgAdminStatus)

	require.NoError(t, orgs.DeleteAdmin(orgTestLine, lab.OrganizationID, admin.ID))
	admins, err = orgs.Admins(orgTestLine, lab.OrganizationID)
	require.NoError(t, err)
	require.Empty(t, admins)
	_, _, err = orgs.CreateAdmin(orgTestLine, lab.OrganizationID, "lab_admin", identityTestNow)
	require.ErrorIs(t, err, ErrOrgAdminNameTaken, "a deleted account keeps its name")

	// Deleting the organization takes its remaining admins along.
	other, _, err := orgs.CreateAdmin(orgTestLine, lab.OrganizationID, "lab_second", identityTestNow)
	require.NoError(t, err)
	_, _, err = orgs.SetStatus(orgTestLine, lab.OrganizationID, models.OrgStatusDisabled, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.Delete(orgTestLine, lab.OrganizationID, identityTestNow))
	var remaining int64
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", other.ID).Count(&remaining).Error)
	require.Zero(t, remaining)
}
