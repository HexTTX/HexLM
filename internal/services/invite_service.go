package services

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Invite codes are eight upper-case letters and digits without the ones people mix up: 0, O, 1, I
// and L.
const (
	inviteCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	inviteCodeLength   = 8
	inviteCodeTries    = 8
)

func normalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func newInviteCode() (string, error) {
	var code strings.Builder
	limit := big.NewInt(int64(len(inviteCodeAlphabet)))
	for range inviteCodeLength {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		code.WriteByte(inviteCodeAlphabet[index.Int64()])
	}
	return code.String(), nil
}

// recordInviterInTx remembers whose code a new self sign-up carried. A wrong code, or a line with
// invites off, records nobody and never stops the sign-up.
func recordInviterInTx(tx *gorm.DB, appID, endUserID, code string) error {
	code = normalizeInviteCode(code)
	if len(code) != inviteCodeLength {
		return nil
	}
	policy, err := (&LinePolicyService{db: tx}).GetSignupPolicy(appID)
	if err != nil || !policy.InviteEnabled {
		return err
	}
	var inviter models.EndUser
	err = tx.Select("end_user_id").Where("app_id = ? AND invite_code = ?", appID, code).Take(&inviter).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && inviter.EndUserID == endUserID) {
		return nil
	}
	if err != nil {
		return err
	}
	return tx.Model(&models.EndUser{}).Where("end_user_id = ?", endUserID).Update("invited_by", inviter.EndUserID).Error
}

// inviteRewardItem is the trial card one invite reward mints under the line's settings: minutes on
// a time line, coins on a coin line; nothing when that amount is not set.
func inviteRewardItem(policy models.SignupPolicy, billingMode string) (itemType, itemCode string, ok bool) {
	if TrialGrantKind(billingMode) == GrantCoin {
		if policy.InviteCoin <= 0 {
			return "", "", false
		}
		return models.ItemTypeCoin, fmt.Sprintf("%s:%d", coinTierCustom, policy.InviteCoin), true
	}
	if policy.InviteMinutes <= 0 {
		return "", "", false
	}
	return models.ItemTypeTime, fmt.Sprintf("%s:%d", models.TimeTierCustom, policy.InviteMinutes), true
}

// bizMonthStart is the start of the business month t falls in.
func bizMonthStart(t time.Time) time.Time {
	local := biztime.ToBizTime(t)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, biztime.GetBizLocation())
}

func issuedInvitesSinceInTx(tx *gorm.DB, inviterID string, since time.Time) (int64, error) {
	condition, at := instantCondition(tx, "created_at", ">=", since)
	var issued int64
	err := tx.Model(&models.InviteReward{}).Where("inviter_id = ? AND status = ?", inviterID, models.InviteRewardIssued).
		Where(condition, at).Count(&issued).Error
	return issued, err
}

// rewardInviterInTx rewards the inviter of an identity that just paid.
// Only the first payment counts: the invitee's row is unique, so a later payment, or
// one racing this, writes nothing. A shared device or a full monthly invite cap is recorded
// instead of a card; a line with invites off records nothing.
func rewardInviterInTx(tx *gorm.DB, appID, inviteeID string, now time.Time, triggerPurchaseID ...string) error {
	var invitee models.EndUser
	err := tx.Select("end_user_id", "invited_by").Where("app_id = ? AND end_user_id = ?", appID, inviteeID).Take(&invitee).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && invitee.InvitedBy == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("app_id", "billing_mode").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return err
	}
	var rewarded int64
	if err := tx.Model(&models.InviteReward{}).Where("invitee_id = ?", inviteeID).Count(&rewarded).Error; err != nil || rewarded > 0 {
		return err
	}
	policy, err := (&LinePolicyService{db: tx}).GetSignupPolicy(appID)
	if err != nil {
		return err
	}
	itemType, itemCode, ok := inviteRewardItem(policy, app.BillingMode)
	if !policy.InviteEnabled || !ok {
		return nil
	}
	var triggerID *string
	if len(triggerPurchaseID) > 0 && strings.TrimSpace(triggerPurchaseID[0]) != "" {
		id := strings.TrimSpace(triggerPurchaseID[0])
		triggerID = &id
	} else {
		// In-app fulfillment calls rewardInviterInTx without the optional purchase ID; infer the
		// currently paid in-app order for this invitee so refund clawback can locate it directly.
		var paidPurchase models.Purchase
		if err := tx.Select("purchase_id").
			Where("app_id = ? AND end_user_id = ? AND channel = ? AND amount_minor > 0 AND status IN ?",
				appID, inviteeID, models.PurchaseChannelInApp, []string{models.PurchaseStatusPaid, models.PurchaseStatusFulfilled}).
			Order("paid_at DESC, purchased_at DESC").Take(&paidPurchase).Error; err == nil && paidPurchase.PurchaseID != "" {
			id := paidPurchase.PurchaseID
			triggerID = &id
		}
	}
	reward := models.InviteReward{
		RewardID: uuid.NewString(), AppID: appID, InviterID: *invitee.InvitedBy, InviteeID: inviteeID,
		TriggerPurchaseID: triggerID, CreatedAt: now,
	}
	if reward.Status, err = inviteRewardStatusInTx(tx, appID, reward.InviterID, inviteeID, policy, now); err != nil {
		return err
	}
	created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&reward)
	if created.Error != nil || created.RowsAffected != 1 || reward.Status != models.InviteRewardIssued {
		return created.Error
	}
	inviterID := reward.InviterID
	purchase := models.Purchase{
		AppID: appID, Channel: models.PurchaseChannelInvite, EndUserID: &inviterID, ItemType: itemType, ItemCode: itemCode,
		Quantity: 1, Status: models.PurchaseStatusFulfilled, FulfilledAt: &now,
	}
	PreparePurchase(&purchase, now)
	if err := tx.Create(&purchase).Error; err != nil {
		return err
	}
	if _, err := mintRedeemCodesInTx(tx, MintInput{
		AppID: appID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindTrial, Count: 1,
		ExpiresAt: RedeemDeadline(models.RedeemCodeKindTrial, now), Now: now,
	}); err != nil {
		return err
	}
	return tx.Model(&models.InviteReward{}).Where("reward_id = ?", reward.RewardID).Update("purchase_id", purchase.PurchaseID).Error
}

// inviteRewardStatusInTx decides whether a reward goes out: not when the two ever signed in on one
// device and not past the inviter's monthly cap. Paid referral rewards are decoupled from the
// unpaid trial/signup-gift cap because they require a real payment and have their own monthly cap.
func inviteRewardStatusInTx(tx *gorm.DB, appID, inviterID, inviteeID string, policy models.SignupPolicy, now time.Time) (string, error) {
	var shared int64
	inviteeDevices := tx.Model(&models.ReissueCredential{}).Select("device_id").Where("end_user_id = ?", inviteeID)
	if err := tx.Model(&models.ReissueCredential{}).Where("end_user_id = ? AND device_id IN (?)", inviterID, inviteeDevices).
		Count(&shared).Error; err != nil {
		return "", err
	}
	if shared > 0 {
		return models.InviteRewardSameDevice, nil
	}
	issued, err := issuedInvitesSinceInTx(tx, inviterID, bizMonthStart(now))
	if err != nil {
		return "", err
	}
	if issued >= int64(max(policy.InviteMonthlyCap, 1)) {
		return models.InviteRewardMonthFull, nil
	}
	return models.InviteRewardIssued, nil
}

// rewardInviterForCardInTx rewards the inviter of whoever redeemed a paid store card; trial cards
// and cards of console or wholesale orders are not payments the invite counts.
func rewardInviterForCardInTx(tx *gorm.DB, card *models.RedeemCode, endUserID string, now time.Time) error {
	if card.Kind != models.RedeemCodeKindPaid || card.PurchaseID == "" {
		return nil
	}
	var invitee models.EndUser
	err := tx.Select("invited_by").Where("end_user_id = ?", endUserID).Take(&invitee).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && invitee.InvitedBy == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	var purchase models.Purchase
	err = tx.Select("purchase_id", "channel", "amount_minor").Where("purchase_id = ?", card.PurchaseID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if purchase.Channel != models.PurchaseChannelStore || purchase.AmountMinor <= 0 {
		return nil
	}
	return rewardInviterInTx(tx, card.AppID, endUserID, now, purchase.PurchaseID)
}

// InviteInfo is what the client's "my invites" shows: the identity's code, how many signed up with
// it, how many rewards went out and how many did not, how many the month still allows, and the
// reward cards not yet redeemed or expired. Enabled is false on a line with invites off and for an
// enterprise identity, and the rest is empty then.
type InviteInfo struct {
	Enabled   bool
	Code      string
	Invited   int64
	Rewarded  int64
	Skipped   int64
	MonthLeft int64
	Cards     []string
}

// InviteService serves invites to signed-in identities and their counts to the console.
type InviteService struct {
	db *gorm.DB
}

// NewInviteService creates the service. A DB may be injected for tests.
func NewInviteService(db ...*gorm.DB) *InviteService {
	return &InviteService{db: selectServiceDB(db...)}
}

// Info reads the identity's invites, making its code the first time.
func (s *InviteService) Info(identity *Identity, now time.Time) (*InviteInfo, error) {
	info := &InviteInfo{Cards: []string{}}
	appID, endUserID := identity.EndUser.AppID, identity.EndUser.EndUserID
	if identity.Credential.OrganizationID != nil {
		return info, nil
	}
	policy, err := (&LinePolicyService{db: s.db}).GetSignupPolicy(appID)
	if err != nil || !policy.InviteEnabled {
		return info, err
	}
	if info.Code, err = s.codeOf(appID, endUserID); err != nil {
		return nil, err
	}
	info.Enabled = true
	if err := s.db.Model(&models.EndUser{}).Where("app_id = ? AND invited_by = ?", appID, endUserID).Count(&info.Invited).Error; err != nil {
		return nil, err
	}
	var rewards []models.InviteReward
	if err := s.db.Where("inviter_id = ?", endUserID).Find(&rewards).Error; err != nil {
		return nil, err
	}
	purchaseIDs := []string{}
	for _, reward := range rewards {
		if reward.Status != models.InviteRewardIssued {
			info.Skipped++
			continue
		}
		info.Rewarded++
		if reward.PurchaseID != nil {
			purchaseIDs = append(purchaseIDs, *reward.PurchaseID)
		}
	}
	issued, err := issuedInvitesSinceInTx(s.db, endUserID, bizMonthStart(now))
	if err != nil {
		return nil, err
	}
	info.MonthLeft = max(int64(max(policy.InviteMonthlyCap, 1))-issued, 0)
	if len(purchaseIDs) > 0 {
		codes, err := NewRedeemCodeService(nil, s.db).LiveCodesByPurchase(appID, purchaseIDs, now)
		if err != nil {
			return nil, err
		}
		for _, purchaseID := range purchaseIDs {
			info.Cards = append(info.Cards, codes[purchaseID]...)
		}
	}
	return info, nil
}

// codeOf returns the identity's invite code, making one when it has none. A code another identity
// of the line took a moment ago is tried again with a new one.
func (s *InviteService) codeOf(appID, endUserID string) (string, error) {
	for range inviteCodeTries {
		var endUser models.EndUser
		if err := s.db.Select("end_user_id", "invite_code").Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&endUser).Error; err != nil {
			return "", err
		}
		if endUser.InviteCode != nil && *endUser.InviteCode != "" {
			return *endUser.InviteCode, nil
		}
		code, err := newInviteCode()
		if err != nil {
			return "", err
		}
		var taken int64
		if err := s.db.Model(&models.EndUser{}).Where("app_id = ? AND invite_code = ?", appID, code).Count(&taken).Error; err != nil {
			return "", err
		}
		if taken > 0 {
			continue
		}
		// A unique-key clash with a code written in between is tried again; the read above then
		// also picks up a code a concurrent call gave this identity.
		_ = s.db.Model(&models.EndUser{}).Where("end_user_id = ? AND invite_code IS NULL", endUserID).Update("invite_code", code).Error
	}
	return "", errors.New("no free invite code")
}

// InviteCounts is what the owner's user page shows about invites: who invited the identity, and how
// many it invited and how many rewards went out.
type InviteCounts struct {
	InvitedBy *EndUserListItem `json:"invited_by"`
	Invited   int64            `json:"invited"`
	Rewarded  int64            `json:"rewarded"`
}

// InvitesOf reads an identity's invites for the owner's user page.
func (s *EndUserAdminService) InvitesOf(appID, endUserID string, now time.Time) (*InviteCounts, error) {
	var endUser models.EndUser
	if err := s.db.Select("end_user_id", "invited_by").Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&endUser).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrEndUserNotFound
		}
		return nil, err
	}
	counts := &InviteCounts{}
	if endUser.InvitedBy != nil {
		items, err := s.ItemsByIDs(appID, []string{*endUser.InvitedBy}, now)
		if err != nil {
			return nil, err
		}
		if item, ok := items[*endUser.InvitedBy]; ok {
			counts.InvitedBy = &item
		}
	}
	if err := s.db.Model(&models.EndUser{}).Where("app_id = ? AND invited_by = ?", appID, endUserID).Count(&counts.Invited).Error; err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.InviteReward{}).Where("inviter_id = ? AND status = ?", endUserID, models.InviteRewardIssued).
		Count(&counts.Rewarded).Error; err != nil {
		return nil, err
	}
	return counts, nil
}
