package services

import (
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

	"gorm.io/gorm"
)

// ErrDeviceNotBound is a device chain that is not a live chain of the identity.
var ErrDeviceNotBound = errors.New("device is not bound to the identity")

// SessionStatusOffline is a bound device with no session on it.
const SessionStatusOffline = "offline"

// EndUserDevice is one device an identity has bound: a live device chain, with the session on it
// when there is one.
type EndUserDevice struct {
	ChainID    string    `json:"chain_id"`
	DeviceID   string    `json:"device_id"`
	DeviceInfo string    `json:"device_info"`
	BoundAt    time.Time `json:"bound_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	// Status is online or lost as the session monitor reads it, or offline without a session.
	Status           string     `json:"status"`
	IP               string     `json:"ip"`
	Location         string     `json:"location"`
	Carrier          string     `json:"carrier"`
	LastHeartbeatAt  *time.Time `json:"last_heartbeat_at"`
	SessionExpiresAt *time.Time `json:"session_expires_at"`
}

// EndUserDeviceSummary is where the identity stands with its device slots and free switches.
type EndUserDeviceSummary struct {
	Bound int `json:"bound"`
	// Quota is nil for enterprise identities, which the device quota does not bind.
	Quota *int `json:"quota"`
	// FreeUsed and FreeQuota are nil when the line only sells switches.
	FreeUsed  *int `json:"free_used"`
	FreeQuota *int `json:"free_quota"`
	// NextFreeAt is set while the switch interval holds the next free switch back.
	NextFreeAt *time.Time `json:"next_free_at"`
}

// EndUserDevices lists the bound devices of an identity, earliest bound first, with a summary.
type EndUserDevices struct {
	Items   []EndUserDevice      `json:"items"`
	Summary EndUserDeviceSummary `json:"summary"`
}

// Devices lists the devices the identity has bound, earliest bound first: the first is the one a
// switch would take the slot of when the quota is full. Quotas include the edition in effect.
func (s *EndUserAdminService) Devices(appID, endUserID string, now time.Time) (*EndUserDevices, error) {
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	app, err := LoadTerminalApp(s.db, appID)
	if err != nil {
		return nil, err
	}
	chains, err := NewDeviceChainService(s.db).LiveChains(endUserID, now)
	if err != nil {
		return nil, err
	}
	rights, err := NewLinePolicyService(s.db).TerminalRightsFor(app, identity, now)
	if err != nil {
		return nil, err
	}

	sessions := map[string]termsession.Session{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID}, now) {
		sessions[session.ChainID] = session
	}
	cutoff := adminSessionOnlineCutoff(now)
	devices := &EndUserDevices{Items: make([]EndUserDevice, 0, len(chains))}
	for _, chain := range chains {
		device := EndUserDevice{
			ChainID: chain.ChainID, DeviceID: chain.DeviceID, BoundAt: chain.CreatedAt, ExpiresAt: chain.ExpiresAt,
			Status: SessionStatusOffline,
		}
		if session, ok := sessions[chain.ChainID]; ok {
			metadata := ResolveIPDisplayMetadata(session.IP)
			lastSeen, expires := session.LastSeenAt, session.ExpiresAt
			device.DeviceInfo, device.Status = session.DeviceInfo, sessionStatus(session, cutoff)
			device.IP, device.Location, device.Carrier = session.IP, metadata.Location, metadata.Carrier
			device.LastHeartbeatAt, device.SessionExpiresAt = &lastSeen, &expires
		}
		devices.Items = append(devices.Items, device)
	}

	devices.Summary.Bound = len(chains)
	if identity.Credential.OrganizationID == nil {
		quota := app.DeviceQuota + rights.DeviceBonus
		devices.Summary.Quota = &quota
		if app.RebindStrategy != RebindStrategyPaid {
			free := FreeSwitchesAt(app, &identity.Entitlement, rights.RebindBonus, now)
			devices.Summary.FreeUsed, devices.Summary.FreeQuota = &free.Used, &free.Quota
			if !free.NextAt.IsZero() {
				devices.Summary.NextFreeAt = &free.NextAt
			}
		}
	}
	return devices, nil
}

// UnbindDevice revokes one live device chain of the identity on the owner's behalf and ends the
// session on it. The slot frees at once and no free switch is used: the next device signs in
// below the quota.
func (s *EndUserAdminService) UnbindDevice(appID, endUserID, chainID string, now time.Time) error {
	var chain models.ReissueCredential
	err := s.db.Where("chain_id = ? AND app_id = ? AND end_user_id = ? AND revoked_at IS NULL AND expires_at > ?", chainID, appID, endUserID, now).
		Take(&chain).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrDeviceNotBound
	}
	if err != nil {
		return err
	}
	// The chain goes first, so a failure never leaves a session that could rebuild itself.
	if err := NewDeviceChainService(s.db).RevokeChain(chain.ChainID, now); err != nil {
		return err
	}
	termsession.Default().End(termsession.Match{AppIDs: []string{appID}, ChainID: chain.ChainID}, termsession.EndDisconnected, now)
	return nil
}
