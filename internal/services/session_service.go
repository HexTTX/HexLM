package services

import (
	"sort"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"gorm.io/gorm"
)

// Session list statuses: a session whose last heartbeat is older than the online window reads
// as offline until it expires.
const (
	SessionStatusOnline  = "online"
	SessionStatusOffline = "offline"
)

// SessionService reads and ends terminal sessions for the admin console. The sessions live in
// the terminal session store; the database only answers who owns which line and what an
// identity is called.
type SessionService struct {
	db *gorm.DB
}

// NewSessionService creates a session service; tests may inject the DB.
func NewSessionService(db ...*gorm.DB) *SessionService {
	return &SessionService{db: selectServiceDB(db...)}
}

// AdminSessionFilters narrows the admin session list.
type AdminSessionFilters struct {
	AppID   string
	Status  string
	Keyword string
}

// AdminSession is one row of the admin session list.
type AdminSession struct {
	ID              string    `json:"id"`
	AppID           string    `json:"app_id"`
	UserID          string    `json:"user_id"`
	Username        string    `json:"username"`
	VersionID       string    `json:"version_id"`
	DeviceID        string    `json:"device_id"`
	DeviceInfo      string    `json:"device_info"`
	IP              string    `json:"ip"`
	Location        string    `json:"location"`
	Carrier         string    `json:"carrier"`
	Status          string    `json:"status"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at"`
	CreatedAt       time.Time `json:"created_at"`
}

// AdminSessionListResult is one page of the admin session list.
type AdminSessionListResult struct {
	Total int64
	Items []AdminSession
}

func adminSessionOnlineCutoff(now time.Time) time.Time {
	return core.SessionOnlineCutoff(now)
}

// sessionStatus reads a live session as online while its last heartbeat is inside the window.
func sessionStatus(session termsession.Session, cutoff time.Time) string {
	if session.LastSeenAt.After(cutoff) {
		return SessionStatusOnline
	}
	return SessionStatusOffline
}

// ListAdminSessions lists the sessions on the lines the administrator owns, one row per
// identity with its most recent session, most recent heartbeat first.
func (s *SessionService) ListAdminSessions(userID string, filters AdminSessionFilters, page, pageSize int, now time.Time) (*AdminSessionListResult, error) {
	if now.IsZero() {
		now = time.Now()
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	appIDs, err := s.adminSessionAppIDs(userID, filters.AppID)
	if err != nil {
		return nil, err
	}
	result := &AdminSessionListResult{Items: []AdminSession{}}
	if len(appIDs) == 0 {
		return result, nil
	}

	latest := map[string]termsession.Session{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: appIDs}, now) {
		key := session.AppID + "\x00" + session.EndUserID
		if current, ok := latest[key]; !ok || session.LastSeenAt.After(current.LastSeenAt) {
			latest[key] = session
		}
	}
	endUserIDs := make([]string, 0, len(latest))
	for _, session := range latest {
		endUserIDs = append(endUserIDs, session.EndUserID)
	}
	usernames, err := s.usernames(endUserIDs)
	if err != nil {
		return nil, err
	}

	cutoff := adminSessionOnlineCutoff(now)
	keyword := strings.ToLower(kit.SanitizeSearchKeyword(filters.Keyword))
	rows := make([]AdminSession, 0, len(latest))
	for _, session := range latest {
		row := AdminSession{
			ID: session.SessionID, AppID: session.AppID, UserID: session.EndUserID, Username: usernames[session.EndUserID],
			VersionID: session.VersionID, DeviceID: session.DeviceID, DeviceInfo: session.DeviceInfo, IP: session.IP,
			Status: sessionStatus(session, cutoff), LastHeartbeatAt: session.LastSeenAt, CreatedAt: session.CreatedAt,
		}
		if filters.Status != "" && filters.Status != row.Status {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(row.Username), keyword) &&
			!strings.Contains(strings.ToLower(row.DeviceID), keyword) && !strings.Contains(row.IP, keyword) {
			continue
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].LastHeartbeatAt.Equal(rows[j].LastHeartbeatAt) {
			return rows[i].LastHeartbeatAt.After(rows[j].LastHeartbeatAt)
		}
		return rows[i].ID < rows[j].ID
	})
	result.Total = int64(len(rows))
	start := min((page-1)*pageSize, len(rows))
	end := min(start+pageSize, len(rows))
	result.Items = rows[start:end]
	for i := range result.Items {
		metadata := ResolveIPDisplayMetadata(result.Items[i].IP)
		result.Items[i].Location, result.Items[i].Carrier = metadata.Location, metadata.Carrier
	}
	return result, nil
}

// usernames maps identities to the user name of their account credential; other login methods
// have none.
func (s *SessionService) usernames(endUserIDs []string) (map[string]string, error) {
	names := map[string]string{}
	if len(endUserIDs) == 0 {
		return names, nil
	}
	type row struct {
		EndUserID string
		UserName  *string
	}
	var rows []row
	if err := s.db.Model(&models.Credential{}).Select("end_user_id, user_name").
		Where("end_user_id IN ?", endUserIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.UserName != nil {
			names[r.EndUserID] = *r.UserName
		}
	}
	return names, nil
}

// GetSession returns a live session; an unknown or ended one is termsession.ErrNotFound.
func (s *SessionService) GetSession(sessionID string, now time.Time) (*termsession.Session, error) {
	session, err := termsession.Default().Get(sessionID, now)
	if err != nil {
		return nil, termsession.ErrNotFound
	}
	return &session, nil
}

// KickSession ends one session; the terminal is told it was kicked.
func (s *SessionService) KickSession(sessionID string, now time.Time) bool {
	return termsession.Default().EndOne(sessionID, termsession.EndKicked, now)
}

// KickUserSessions ends every session of an identity on a line and returns how many it ended.
func (s *SessionService) KickUserSessions(endUserID, appID string) (int64, error) {
	ended := termsession.Default().End(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, termsession.EndKicked, time.Now())
	return int64(ended), nil
}

// EndUserSessions lists the sessions of an identity, most recent heartbeat first.
func EndUserSessions(appID, endUserID string, now time.Time) []termsession.Session {
	sessions := termsession.Default().List(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, now)
	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].LastSeenAt.Equal(sessions[j].LastSeenAt) {
			return sessions[i].LastSeenAt.After(sessions[j].LastSeenAt)
		}
		return sessions[i].SessionID < sessions[j].SessionID
	})
	return sessions
}

// OnlineEndUsers returns, per line, the identities with a session whose last heartbeat is inside
// the online window.
func OnlineEndUsers(appIDs []string, now time.Time) map[string]map[string]struct{} {
	online := map[string]map[string]struct{}{}
	cutoff := core.SessionOnlineCutoff(now)
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: appIDs}, now) {
		if !session.LastSeenAt.After(cutoff) {
			continue
		}
		if online[session.AppID] == nil {
			online[session.AppID] = map[string]struct{}{}
		}
		online[session.AppID][session.EndUserID] = struct{}{}
	}
	return online
}

// CountOnlineSessions counts, per line, the sessions whose last heartbeat is inside the online
// window. A nil appIDs counts every line.
func CountOnlineSessions(appIDs []string, now time.Time) map[string]int64 {
	counts := map[string]int64{}
	cutoff := core.SessionOnlineCutoff(now)
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: appIDs}, now) {
		if session.LastSeenAt.After(cutoff) {
			counts[session.AppID]++
		}
	}
	return counts
}

func (s *SessionService) adminSessionAppIDs(userID, appID string) ([]string, error) {
	if appID != "" {
		var ownedAppID string
		if err := s.db.Model(&models.App{}).
			Where(serviceAppUserScope, appID, userID).
			Pluck("app_id", &ownedAppID).Error; err != nil {
			return nil, err
		}
		if ownedAppID == "" {
			return []string{}, nil
		}
		return []string{ownedAppID}, nil
	}

	var appIDs []string
	err := s.db.Model(&models.App{}).Where(serviceUserIDScope, userID).Pluck("app_id", &appIDs).Error
	return appIDs, err
}
