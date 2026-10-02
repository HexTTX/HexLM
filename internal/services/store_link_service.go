package services

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrStoreLinkNotFound is returned for a StoreID that does not exist or belongs to another line.
	ErrStoreLinkNotFound = errors.New("store link not found")
	// ErrStoreLinkConflict is returned when the link changed meanwhile: an agent who already has
	// one, or a link retired since it was listed.
	ErrStoreLinkConflict = errors.New("store link changed meanwhile")
	// ErrStoreLinkInvalid is returned for an agent who is not the owner's or not enabled, and for
	// taking back the owner's own link.
	ErrStoreLinkInvalid = errors.New("store link request invalid")
)

// StoreLinkView is one current link of a line as the console shows it. AgentID and AgentName are
// empty on the owner's own link.
type StoreLinkView struct {
	StoreID   string    `json:"store_id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

// StoreLinkAgent is an enabled agent of the owner who has no link on the line yet.
type StoreLinkAgent struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
}

// StoreLinkList is the links page of one line: the owner's link first, then the agents' links,
// and the enabled agents still without one.
type StoreLinkList struct {
	Items        []StoreLinkView  `json:"items"`
	Unlinked     []StoreLinkAgent `json:"unlinked_agents"`
	StoreEnabled bool             `json:"store_enabled"`
}

// StoreTarget is what a store address resolves to: the current link, or, for a retired one, the
// StoreID it moved to.
type StoreTarget struct {
	Link       *models.StoreLink
	RedirectTo string
}

// StoreLinkService keeps the StoreIDs of lines: the owner's link, the agents' links, replacing
// and taking back links, and resolving a public store address.
type StoreLinkService struct {
	db *gorm.DB
}

// NewStoreLinkService creates the service. A DB may be injected for tests.
func NewStoreLinkService(db ...*gorm.DB) *StoreLinkService {
	return &StoreLinkService{db: selectServiceDB(db...)}
}

// StoreURL is the public address of a StoreID; without a public base URL it is the path alone and
// the console puts its own origin in front.
func StoreURL(storeID string) string {
	return config.GetAppPublicBaseURL() + "/store/" + storeID
}

func newStoreLink(appID string, agentID *string, now time.Time) models.StoreLink {
	key := models.StoreLinkActiveKey(appID, agentID)
	return models.StoreLink{
		StoreID: kit.NewProtocolID(models.StoreLinkIDPrefix), AppID: appID, AgentID: agentID,
		Status: models.StoreLinkActive, ActiveKey: &key, CreatedAt: now,
	}
}

// ensureOwnerLink gives a line its owner link when it has none. Creating a line calls it in the
// same transaction; two callers racing both end up with the one link the unique index let in.
func ensureOwnerLink(tx *gorm.DB, appID string, now time.Time) (*models.StoreLink, error) {
	var link models.StoreLink
	err := tx.Where("active_key = ?", models.StoreLinkActiveKey(appID, nil)).Take(&link).Error
	if err == nil {
		return &link, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	link = newStoreLink(appID, nil, now)
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 1 {
		return &link, nil
	}
	if err := tx.Where("active_key = ?", models.StoreLinkActiveKey(appID, nil)).Take(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// EnsureOwnerLinks gives every line without an owner link its first one; startup runs it so lines
// made before store links existed get theirs.
func (s *StoreLinkService) EnsureOwnerLinks(now time.Time) (int, error) {
	var appIDs []string
	if err := s.db.Model(&models.App{}).
		Where("app_id NOT IN (?)", s.db.Model(&models.StoreLink{}).Select("app_id").
			Where("agent_id IS NULL AND status = ?", models.StoreLinkActive)).
		Pluck("app_id", &appIDs).Error; err != nil {
		return 0, err
	}
	for _, appID := range appIDs {
		if _, err := ensureOwnerLink(s.db, appID, now); err != nil {
			return 0, err
		}
	}
	return len(appIDs), nil
}

// OwnerStoreIDs returns the owner's current StoreID of each line, creating it where missing.
func (s *StoreLinkService) OwnerStoreIDs(appIDs []string, now time.Time) (map[string]string, error) {
	ids := make(map[string]string, len(appIDs))
	if len(appIDs) == 0 {
		return ids, nil
	}
	var links []models.StoreLink
	if err := s.db.Where("app_id IN ? AND agent_id IS NULL AND status = ?", appIDs, models.StoreLinkActive).Find(&links).Error; err != nil {
		return nil, err
	}
	for _, link := range links {
		ids[link.AppID] = link.StoreID
	}
	for _, appID := range appIDs {
		if ids[appID] != "" {
			continue
		}
		link, err := ensureOwnerLink(s.db, appID, now)
		if err != nil {
			return nil, err
		}
		ids[appID] = link.StoreID
	}
	return ids, nil
}

// List returns the links page of an owned line.
func (s *StoreLinkService) List(app *models.App, now time.Time) (*StoreLinkList, error) {
	owner, err := ensureOwnerLink(s.db, app.AppID, now)
	if err != nil {
		return nil, err
	}
	var links []models.StoreLink
	if err := s.db.Where("app_id = ? AND agent_id IS NOT NULL AND status = ?", app.AppID, models.StoreLinkActive).
		Order("created_at, store_id").Find(&links).Error; err != nil {
		return nil, err
	}
	var agents []models.Agent
	if err := s.db.Select("agent_id", "name").Where("user_id = ? AND status = ?", app.UserID, models.AgentStatusActive).
		Find(&agents).Error; err != nil {
		return nil, err
	}
	names := make(map[string]string, len(agents))
	for _, agent := range agents {
		names[agent.AgentID] = agent.Name
	}
	list := &StoreLinkList{Items: []StoreLinkView{storeLinkView(*owner, "")}, Unlinked: []StoreLinkAgent{}, StoreEnabled: app.MarketEnabled}
	linked := make(map[string]bool, len(links))
	for _, link := range links {
		name, enabled := names[*link.AgentID]
		if !enabled {
			continue
		}
		linked[*link.AgentID] = true
		list.Items = append(list.Items, storeLinkView(link, name))
	}
	for _, agent := range agents {
		if !linked[agent.AgentID] {
			list.Unlinked = append(list.Unlinked, StoreLinkAgent{AgentID: agent.AgentID, Name: agent.Name})
		}
	}
	slices.SortStableFunc(list.Unlinked, func(a, b StoreLinkAgent) int { return cmp.Compare(a.Name, b.Name) })
	return list, nil
}

func storeLinkView(link models.StoreLink, agentName string) StoreLinkView {
	view := StoreLinkView{StoreID: link.StoreID, AgentName: agentName, URL: StoreURL(link.StoreID), CreatedAt: link.CreatedAt}
	if link.AgentID != nil {
		view.AgentID = *link.AgentID
	}
	return view
}

// Open gives an enabled agent of the owner a link on the line.
func (s *StoreLinkService) Open(app *models.App, agentID string, now time.Time) (*StoreLinkView, error) {
	var agent models.Agent
	err := s.db.Where("agent_id = ? AND user_id = ? AND status = ?", agentID, app.UserID, models.AgentStatusActive).Take(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreLinkInvalid
	}
	if err != nil {
		return nil, err
	}
	link := newStoreLink(app.AppID, &agent.AgentID, now)
	result := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&link)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrStoreLinkConflict
	}
	view := storeLinkView(link, agent.Name)
	return &view, nil
}

// Rotate retires a current link of the line and gives its owner a new one in one transaction; the
// old link keeps answering with a 301 to the new.
func (s *StoreLinkService) Rotate(app *models.App, storeID string, now time.Time) (*StoreLinkView, error) {
	var view StoreLinkView
	err := s.db.Transaction(func(tx *gorm.DB) error {
		link, err := retireStoreLink(tx, app.AppID, storeID)
		if err != nil {
			return err
		}
		next := newStoreLink(app.AppID, link.AgentID, now)
		if err := tx.Create(&next).Error; err != nil {
			return err
		}
		name := ""
		if next.AgentID != nil {
			if err := tx.Model(&models.Agent{}).Where("agent_id = ?", *next.AgentID).Pluck("name", &name).Error; err != nil {
				return err
			}
		}
		view = storeLinkView(next, name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &view, nil
}

// Retire takes back an agent's link on the line and returns it with the agent's name. The owner's
// own link can only be replaced.
func (s *StoreLinkService) Retire(app *models.App, storeID string) (*StoreLinkView, error) {
	var link models.StoreLink
	err := s.db.Where("store_id = ? AND app_id = ?", storeID, app.AppID).Take(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	if link.AgentID == nil {
		return nil, ErrStoreLinkInvalid
	}
	if _, err := retireStoreLink(s.db, app.AppID, storeID); err != nil {
		return nil, err
	}
	name := ""
	if err := s.db.Model(&models.Agent{}).Where("agent_id = ?", *link.AgentID).Pluck("name", &name).Error; err != nil {
		return nil, err
	}
	view := storeLinkView(link, name)
	return &view, nil
}

// retireStoreLink moves one current link of a line to Retired with a conditional update, so a
// link changed meanwhile is reported instead of retired twice.
func retireStoreLink(tx *gorm.DB, appID, storeID string) (*models.StoreLink, error) {
	var link models.StoreLink
	err := tx.Where("store_id = ? AND app_id = ?", storeID, appID).Take(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	result := tx.Model(&models.StoreLink{}).Where("store_id = ? AND status = ?", storeID, models.StoreLinkActive).
		Updates(map[string]any{"status": models.StoreLinkRetired, "active_key": nil})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrStoreLinkConflict
	}
	return &link, nil
}

// retireAgentStoreLinks takes back every current link of an agent, on every line; disabling or
// deleting the agent calls it.
func retireAgentStoreLinks(tx *gorm.DB, agentID string) error {
	return tx.Model(&models.StoreLink{}).Where("agent_id = ? AND status = ?", agentID, models.StoreLinkActive).
		Updates(map[string]any{"status": models.StoreLinkRetired, "active_key": nil}).Error
}

// Resolve answers a public store address. A current link of a live line is the store itself; a
// retired one moves to its owner's current link, or to the line owner's when the agent has none
// left; anything else is not found.
func (s *StoreLinkService) Resolve(storeID string) (*StoreTarget, error) {
	var link models.StoreLink
	err := s.db.Where("store_id = ?", storeID).Take(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	var lines int64
	if err := s.db.Model(&models.App{}).Where("app_id = ?", link.AppID).Count(&lines).Error; err != nil {
		return nil, err
	}
	if lines == 0 {
		return nil, ErrStoreLinkNotFound
	}
	if link.Status == models.StoreLinkActive {
		return &StoreTarget{Link: &link}, nil
	}
	keys := []string{models.StoreLinkActiveKey(link.AppID, link.AgentID)}
	if link.AgentID != nil {
		keys = append(keys, models.StoreLinkActiveKey(link.AppID, nil))
	}
	for _, key := range keys {
		var current models.StoreLink
		err := s.db.Where("active_key = ?", key).Take(&current).Error
		if err == nil {
			return &StoreTarget{Link: &current, RedirectTo: current.StoreID}, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return nil, ErrStoreLinkNotFound
}
