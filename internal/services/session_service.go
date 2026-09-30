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

// Session statuses: a session whose last heartbeat is older than the online window has lost
// contact and stays listed until it expires.
const (
	SessionStatusOnline = "online"
	SessionStatusLost   = "lost"
)

// SessionService reads terminal sessions for the admin console and disconnects devices. The
// sessions live in the terminal session store; the database answers who owns which line, what
// an identity and a version are called, and holds the device chains.
type SessionService struct {
	db *gorm.DB
}

// NewSessionService creates a session service; tests may inject the DB.
func NewSessionService(db ...*gorm.DB) *SessionService {
	return &SessionService{db: selectServiceDB(db...)}
}

// AdminSessionFilters narrows the admin session list.
type AdminSessionFilters struct {
	AppID     string
	VersionID string
	// Keyword matches part of the user name or the IP.
	Keyword string
}

// AdminSession is one row of the admin session list: one session, that is one device of an
// identity.
type AdminSession struct {
	ID              string          `json:"id"`
	AppID           string          `json:"app_id"`
	User            IdentitySummary `json:"user"`
	VersionID       string          `json:"version_id"`
	VersionNumber   string          `json:"version_number"`
	DeviceID        string          `json:"device_id"`
	DeviceInfo      string          `json:"device_info"`
	IP              string          `json:"ip"`
	Location        string          `json:"location"`
	Carrier         string          `json:"carrier"`
	Status          string          `json:"status"`
	LastHeartbeatAt time.Time       `json:"last_heartbeat_at"`
	ExpiresAt       time.Time       `json:"expires_at"`
	CreatedAt       time.Time       `json:"created_at"`
}

// AdminSessionListResult is one page of the admin session list. Total counts sessions and
// OnlineUsers the identities with a live heartbeat, both over the whole filtered list.
type AdminSessionListResult struct {
	Total       int64
	OnlineUsers int64
	Items       []AdminSession
}

func adminSessionOnlineCutoff(now time.Time) time.Time {
	return core.SessionOnlineCutoff(now)
}

// sessionStatus reads a live session as online while its last heartbeat is inside the window.
func sessionStatus(session termsession.Session, cutoff time.Time) string {
	if session.LastSeenAt.After(cutoff) {
		return SessionStatusOnline
	}
	return SessionStatusLost
}

// ListAdminSessions lists the sessions on the lines the administrator owns, one row per session,
// most recent heartbeat first.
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

	sessions := termsession.Default().List(termsession.Match{AppIDs: appIDs, VersionID: filters.VersionID}, now)
	endUserIDs := make([]string, 0, len(sessions))
	for _, session := range sessions {
		endUserIDs = append(endUserIDs, session.EndUserID)
	}
	identities, err := loadIdentitySummaries(s.db, endUserIDs)
	if err != nil {
		return nil, err
	}

	cutoff := adminSessionOnlineCutoff(now)
	keyword := strings.ToLower(kit.SanitizeSearchKeyword(filters.Keyword))
	rows := make([]AdminSession, 0, len(sessions))
	online := map[string]struct{}{}
	for _, session := range sessions {
		row := AdminSession{
			ID: session.SessionID, AppID: session.AppID, User: IdentitySummary{ID: session.EndUserID},
			VersionID: session.VersionID, DeviceID: session.DeviceID, DeviceInfo: session.DeviceInfo, IP: session.IP,
			Status: sessionStatus(session, cutoff), LastHeartbeatAt: session.LastSeenAt, ExpiresAt: session.ExpiresAt,
			CreatedAt: session.CreatedAt,
		}
		if identity := identities[session.EndUserID]; identity != nil {
			row.User = *identity
		}
		if keyword != "" && !strings.Contains(row.IP, keyword) &&
			(row.User.UserName == nil || !strings.Contains(strings.ToLower(*row.User.UserName), keyword)) {
			continue
		}
		if row.Status == SessionStatusOnline {
			online[row.AppID+"\x00"+row.User.ID] = struct{}{}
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
	result.OnlineUsers = int64(len(online))
	start := min((page-1)*pageSize, len(rows))
	end := min(start+pageSize, len(rows))
	result.Items = rows[start:end]
	if err := s.fillVersionNumbers(result.Items); err != nil {
		return nil, err
	}
	for i := range result.Items {
		metadata := ResolveIPDisplayMetadata(result.Items[i].IP)
		result.Items[i].Location, result.Items[i].Carrier = metadata.Location, metadata.Carrier
	}
	return result, nil
}

// fillVersionNumbers names the version of each row; a deleted version keeps only its ID.
func (s *SessionService) fillVersionNumbers(rows []AdminSession) error {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.VersionID != "" {
			ids = append(ids, row.VersionID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var versions []models.Version
	if err := s.db.Select("version_id", "version_number").Where("version_id IN ?", ids).Find(&versions).Error; err != nil {
		return err
	}
	numbers := make(map[string]string, len(versions))
	for _, version := range versions {
		numbers[version.VersionID] = version.VersionNumber
	}
	for i := range rows {
		rows[i].VersionNumber = numbers[rows[i].VersionID]
	}
	return nil
}

// GetSession returns a live session; an unknown or ended one is termsession.ErrNotFound.
func (s *SessionService) GetSession(sessionID string, now time.Time) (*termsession.Session, error) {
	session, err := termsession.Default().Get(sessionID, now)
	if err != nil {
		return nil, termsession.ErrNotFound
	}
	return &session, nil
}

// DisconnectSession disconnects the device a session runs on: it revokes the session's device
// chain, then ends the session. The terminal cannot rebuild the session from that chain and has
// to authenticate again, the device slot frees up, and the identity's other devices carry on.
// It returns the session as it was, or termsession.ErrNotFound.
func (s *SessionService) DisconnectSession(sessionID string, now time.Time) (*termsession.Session, error) {
	session, err := termsession.Default().Get(sessionID, now)
	if err != nil {
		return nil, termsession.ErrNotFound
	}
	// The chain goes first: were the session ended first and the revocation failed, the terminal
	// would just rebuild it.
	if err := NewDeviceChainService(s.db).RevokeChain(session.ChainID, now); err != nil {
		return nil, err
	}
	termsession.Default().End(termsession.Match{AppIDs: []string{session.AppID}, ChainID: session.ChainID}, termsession.EndDisconnected, now)
	return &session, nil
}

// EndIdentitySessions ends every session of an identity on a line for reason and returns how
// many it ended.
func (s *SessionService) EndIdentitySessions(endUserID, appID string, reason termsession.EndReason) (int64, error) {
	ended := termsession.Default().End(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, reason, time.Now())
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
