package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var linkNow = time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)

type linkFixture struct {
	db      *gorm.DB
	service *StoreLinkService
	app     *models.App
}

func setupStoreLinks(t *testing.T) *linkFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Agent{}, &models.StoreLink{}, &models.OperationLog{}, &models.AgentTerms{}))
	app := &models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊", Status: "active", MarketEnabled: true}
	require.NoError(t, db.Create(app).Error)
	for _, agent := range []models.Agent{
		{AgentID: "agent-zhang", UserID: "owner-1", Name: "张三", Status: models.AgentStatusActive, Username: "zhang"},
		{AgentID: "agent-li", UserID: "owner-1", Name: "李四", Status: models.AgentStatusActive, Username: "li"},
		{AgentID: "agent-off", UserID: "owner-1", Name: "停用", Status: models.AgentStatusInactive, Username: "off"},
		{AgentID: "agent-other", UserID: "owner-2", Name: "别家", Status: models.AgentStatusActive, Username: "other"},
	} {
		require.NoError(t, db.Create(&agent).Error)
	}
	return &linkFixture{db: db, service: NewStoreLinkService(db), app: app}
}

func (f *linkFixture) link(t *testing.T, storeID string) models.StoreLink {
	t.Helper()
	var link models.StoreLink
	require.NoError(t, f.db.First(&link, "store_id = ?", storeID).Error)
	return link
}

func TestStoreLinksListTheOwnerFirstAndOpenForEnabledAgentsOnly(t *testing.T) {
	f := setupStoreLinks(t)
	list, err := f.service.List(f.app, linkNow)
	require.NoError(t, err)
	require.Len(t, list.Items, 1, "the owner's link opens with the first look")
	owner := list.Items[0]
	require.Empty(t, owner.AgentID)
	require.Regexp(t, `^st[1-9A-HJ-NP-Za-km-z]{16}$`, owner.StoreID)
	require.Equal(t, "/store/"+owner.StoreID, owner.URL, "without a public base URL the address is the path")
	// Names sort by code point: 张 comes before 李.
	require.Equal(t, []StoreLinkAgent{{AgentID: "agent-zhang", Name: "张三"}, {AgentID: "agent-li", Name: "李四"}}, list.Unlinked)
	require.True(t, list.StoreEnabled)

	opened, err := f.service.Open(f.app, "agent-zhang", linkNow)
	require.NoError(t, err)
	require.Equal(t, "张三", opened.AgentName)
	_, err = f.service.Open(f.app, "agent-zhang", linkNow)
	require.ErrorIs(t, err, ErrStoreLinkConflict, "one current link per agent")
	for _, agentID := range []string{"agent-off", "agent-other", "agent-missing"} {
		_, err = f.service.Open(f.app, agentID, linkNow)
		require.ErrorIs(t, err, ErrStoreLinkInvalid, agentID)
	}

	list, err = f.service.List(f.app, linkNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, []string{owner.StoreID, opened.StoreID}, []string{list.Items[0].StoreID, list.Items[1].StoreID})
	require.Equal(t, []StoreLinkAgent{{AgentID: "agent-li", Name: "李四"}}, list.Unlinked)
}

func TestRotatingALinkRetiresTheOldOneWhichMovesToTheNew(t *testing.T) {
	f := setupStoreLinks(t)
	opened, err := f.service.Open(f.app, "agent-zhang", linkNow)
	require.NoError(t, err)

	rotated, err := f.service.Rotate(f.app, opened.StoreID, linkNow.Add(time.Hour))
	require.NoError(t, err)
	require.NotEqual(t, opened.StoreID, rotated.StoreID)
	require.Equal(t, "agent-zhang", rotated.AgentID)
	require.Equal(t, models.StoreLinkRetired, f.link(t, opened.StoreID).Status)
	require.Nil(t, f.link(t, opened.StoreID).ActiveKey)

	target, err := f.service.Resolve(opened.StoreID)
	require.NoError(t, err)
	require.Equal(t, rotated.StoreID, target.RedirectTo, "a retired link answers with its owner's current one")
	target, err = f.service.Resolve(rotated.StoreID)
	require.NoError(t, err)
	require.Empty(t, target.RedirectTo)

	_, err = f.service.Rotate(f.app, opened.StoreID, linkNow)
	require.ErrorIs(t, err, ErrStoreLinkConflict, "a retired link cannot be replaced again")
	_, err = f.service.Rotate(f.app, "stNoSuchLink000001", linkNow)
	require.ErrorIs(t, err, ErrStoreLinkNotFound)
	_, err = f.service.Resolve("stNoSuchLink000001")
	require.ErrorIs(t, err, ErrStoreLinkNotFound)

	// Rotating twice never brings an old address back.
	again, err := f.service.Rotate(f.app, rotated.StoreID, linkNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.NotContains(t, []string{opened.StoreID, rotated.StoreID}, again.StoreID)
	target, err = f.service.Resolve(opened.StoreID)
	require.NoError(t, err)
	require.Equal(t, again.StoreID, target.RedirectTo)
}

func TestTakenBackLinksMoveToTheOwnersLink(t *testing.T) {
	f := setupStoreLinks(t)
	list, err := f.service.List(f.app, linkNow)
	require.NoError(t, err)
	owner := list.Items[0]
	_, err = f.service.Retire(f.app, owner.StoreID)
	require.ErrorIs(t, err, ErrStoreLinkInvalid, "the owner's link is only replaced")

	opened, err := f.service.Open(f.app, "agent-zhang", linkNow)
	require.NoError(t, err)
	retired, err := f.service.Retire(f.app, opened.StoreID)
	require.NoError(t, err)
	require.Equal(t, "张三", retired.AgentName, "the log names whose link it was")
	_, err = f.service.Retire(f.app, opened.StoreID)
	require.ErrorIs(t, err, ErrStoreLinkConflict)
	target, err := f.service.Resolve(opened.StoreID)
	require.NoError(t, err)
	require.Equal(t, owner.StoreID, target.RedirectTo, "with no link left, the agent's address goes to the owner")

	reopened, err := f.service.Open(f.app, "agent-zhang", linkNow.Add(time.Hour))
	require.NoError(t, err, "a taken-back agent can be given a new link")
	require.NotEqual(t, opened.StoreID, reopened.StoreID)
}

func TestDisablingOrDeletingAnAgentTakesBackHisLinks(t *testing.T) {
	f := setupStoreLinks(t)
	zhang, err := f.service.Open(f.app, "agent-zhang", linkNow)
	require.NoError(t, err)
	li, err := f.service.Open(f.app, "agent-li", linkNow)
	require.NoError(t, err)
	agents := NewAdminAgentService(f.db)

	var agent models.Agent
	require.NoError(t, f.db.First(&agent, "agent_id = ?", "agent-zhang").Error)
	require.NoError(t, agents.UpdateAgentStatus(&agent, models.AgentStatusInactive))
	require.Equal(t, models.StoreLinkRetired, f.link(t, zhang.StoreID).Status)

	var deleted models.Agent
	require.NoError(t, f.db.First(&deleted, "agent_id = ?", "agent-li").Error)
	require.NoError(t, agents.DeleteAgentCascade(&deleted))
	require.Equal(t, models.StoreLinkRetired, f.link(t, li.StoreID).Status)
	list, err := f.service.List(f.app, linkNow)
	require.NoError(t, err)
	require.Len(t, list.Items, 1, "only the owner's link is left")
}

func TestEnsureOwnerLinksGivesOlderLinesTheirFirstLink(t *testing.T) {
	f := setupStoreLinks(t)
	require.NoError(t, f.db.Create(&models.App{AppID: "line-2", UserID: "owner-1", Name: "记账本", Status: "active"}).Error)
	opened, err := f.service.EnsureOwnerLinks(linkNow)
	require.NoError(t, err)
	require.Equal(t, 2, opened)
	opened, err = f.service.EnsureOwnerLinks(linkNow)
	require.NoError(t, err)
	require.Zero(t, opened, "a line with its link is left alone")

	require.NoError(t, f.db.Delete(&models.App{}, "app_id = ?", "line-2").Error)
	ids, err := f.service.OwnerStoreIDs([]string{"line-2"}, linkNow)
	require.NoError(t, err)
	_, err = f.service.Resolve(ids["line-2"])
	require.ErrorIs(t, err, ErrStoreLinkNotFound, "a deleted line's store is gone")
}
