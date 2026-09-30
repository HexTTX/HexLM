// Package devseed fills a freshly installed development database with sample data, so the admin
// pages have something to show: two software lines with products, end-user identities in every
// entitlement state, card batches, shop orders, an agent with a wholesale order, terminal
// sessions and notices. Everything goes through the same services the admin API uses.
package devseed

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termcrypto"

	"gorm.io/gorm"
)

var (
	// ErrLinesExist refuses to seed a database that already has software lines.
	ErrLinesExist = errors.New("demo data needs a database without software lines")
	// ErrNoOwner refuses to seed a database that has no administrator to own the data.
	ErrNoOwner = errors.New("demo data needs an installed administrator")
)

// DemoAgentUsername is the login of the sample agent.
const DemoAgentUsername = "testagent"

// DemoDogSeed is the Ed25519 seed of the sample hardware key with serial, so a test client can
// sign as that dog: SHA-256 of "hexlm demo dog " and the serial. Sample data only.
func DemoDogSeed(serial string) []byte {
	sum := sha256.Sum256([]byte("hexlm demo dog " + serial))
	return sum[:]
}

// DemoDogPublicKey is the public key of the sample dog with serial, as the owner would register it.
func DemoDogPublicKey(serial string) string {
	public, _ := ed25519.NewKeyFromSeed(DemoDogSeed(serial)).Public().(ed25519.PublicKey)
	return hex.EncodeToString(public)
}

const day = 24 * time.Hour

// Options tunes a seed run. AgentPassword is the sample agent's login password; when it is
// empty the agent gets a random password that is never shown, so it signs in only after the
// owner resets it.
type Options struct {
	AgentPassword string
	Now           time.Time
}

// Summary counts what a run created.
type Summary struct {
	Owner                  string
	Lines                  int
	Products               int
	Versions               int
	Identities             int
	CardBatches            int
	ShopOrders             int
	AgentPasswordGenerated bool
}

type seeder struct {
	ctx          context.Context
	db           *gorm.DB
	now          time.Time
	owner        models.User
	summary      Summary
	identities   *services.IdentityService
	entitlements *services.EntitlementService
	redeemer     *services.RedeemCodeService
	trials       *services.TrialCardService
}

// line is one seeded software line and its products by short name.
type line struct {
	app      models.App
	products map[string]*models.Product
}

// Run seeds db, which must be installed and hold no software line yet.
func Run(ctx context.Context, db *gorm.DB, opts Options) (*Summary, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	s := &seeder{
		ctx:          ctx,
		db:           db,
		now:          now,
		identities:   services.NewIdentityService(db),
		entitlements: services.NewEntitlementService(db),
		redeemer:     services.NewRedeemCodeService(services.NewOrderGrantResolver(db), db),
		trials:       services.NewTrialCardService(db),
	}
	if err := s.checkEmpty(); err != nil {
		return nil, err
	}
	if err := s.loadOwner(); err != nil {
		return nil, err
	}

	timeLine, err := s.createLine("绘图工坊", "示例：按时计费的桌面工具", models.BillingModeTime, "account,card,hardkey", []services.AdminProductCreateInput{
		{Name: "周卡", Type: models.ProductTypeTime, Price: 9.9, TimeValue: 7 * 24 * 60},
		{Name: "月卡", Type: models.ProductTypeTime, Price: 29.9, OriginalPrice: 39.9, TimeValue: 30 * 24 * 60},
		{Name: "年卡", Type: models.ProductTypeTime, Price: 199, OriginalPrice: 299, TimeValue: 365 * 24 * 60},
		{Name: "永久", Type: models.ProductTypeTime, Price: 399, IsPermanent: true},
	})
	if err != nil {
		return nil, err
	}
	coinLine, err := s.createLine("译文助手", "示例：按点计费的翻译插件", models.BillingModePoints, "account,card", []services.AdminProductCreateInput{
		{Name: "128 点", Type: models.ProductTypePoints, Price: 12, PointsValue: 128},
		{Name: "512 点", Type: models.ProductTypePoints, Price: 39, PointsValue: 512},
		{Name: "1024 点", Type: models.ProductTypePoints, Price: 69, OriginalPrice: 88, PointsValue: 1024},
	})
	if err != nil {
		return nil, err
	}
	if err := s.configureLines(timeLine, coinLine); err != nil {
		return nil, err
	}
	if err := s.seedVersions(timeLine, coinLine); err != nil {
		return nil, err
	}
	agentCards, err := s.seedAgent(timeLine, opts.AgentPassword)
	if err != nil {
		return nil, err
	}
	if err := s.seedTimeLine(timeLine, agentCards); err != nil {
		return nil, err
	}
	if err := s.seedCoinLine(coinLine); err != nil {
		return nil, err
	}
	return &s.summary, nil
}

func (s *seeder) checkEmpty() error {
	var lines int64
	if err := s.db.Model(&models.App{}).Count(&lines).Error; err != nil {
		return err
	}
	if lines > 0 {
		return ErrLinesExist
	}
	return nil
}

// loadOwner picks the earliest administrator, which on a fresh install is the one the
// installer created.
func (s *seeder) loadOwner() error {
	err := s.db.Where("role IN ?", []string{models.UserRoleSuperAdmin, models.UserRoleAdmin}).
		Order("created_at ASC").First(&s.owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNoOwner
	}
	if err != nil {
		return err
	}
	s.summary.Owner = s.owner.Username
	return nil
}

func (s *seeder) createLine(name, description, billingMode, loginMode string, products []services.AdminProductCreateInput) (*line, error) {
	app := models.App{
		Name: name, Description: description, AppID: kit.GenerateAppID(), UserID: s.owner.UserID,
		Status: "active", LoginMode: loginMode, BillingMode: billingMode,
		MarketEnabled: true, PromotionEnabled: true, AgentEnabled: true, CloudEnabled: true,
		OAuthSignup: models.OAuthSignupBindOnly,
	}
	if loginModeHasHardkey(loginMode) {
		// Hardware-key lines get the default offline grace, as the line page gives them.
		app.GraceWindowSeconds = 3 * 86400
	}
	if err := services.NewAdminAppService(s.db).CreateApp(&app); err != nil {
		return nil, fmt.Errorf("create line %s: %w", name, err)
	}
	s.summary.Lines++

	created := &line{app: app, products: map[string]*models.Product{}}
	productService := services.NewAdminProductService(s.db)
	for i, input := range products {
		input.AppID = app.AppID
		input.Stock = 999
		input.Status = models.ProductStatusActive
		input.SortOrder = i + 1
		input.MaxQuantityPerOrder = 1
		product, err := productService.CreateProduct(input)
		if err != nil {
			return nil, fmt.Errorf("create product %s: %w", input.Name, err)
		}
		created.products[input.Name] = product
		s.summary.Products++
	}
	return created, nil
}

func loginModeHasHardkey(loginMode string) bool {
	return loginMode == "account,card,hardkey"
}

// seedVersions publishes a short release history: the timed line has an old revoked build and
// two live ones, the coin line a single build.
func (s *seeder) seedVersions(timeLine, coinLine *line) error {
	versions := services.NewVersionService(s.db)
	releases := []struct {
		line    *line
		input   services.PublishVersionInput
		ago     time.Duration
		revoked bool
	}{
		{timeLine, services.PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 100, Title: "首个版本"}, 90 * day, true},
		{timeLine, services.PublishVersionInput{VersionNumber: "1.1.0", VersionCode: 110, Title: "画布性能优化", Notes: "大画布缩放更流畅；修复导出 PNG 偶发空白。"}, 30 * day, false},
		{timeLine, services.PublishVersionInput{VersionNumber: "1.2.0", VersionCode: 120, Platform: "windows", Title: "新增图层分组"}, 3 * day, false},
		{coinLine, services.PublishVersionInput{VersionNumber: "2.0.0", VersionCode: 200, Title: "插件首发"}, 60 * day, false},
	}
	for _, release := range releases {
		version, err := versions.PublishVersion(release.line.app.AppID, release.input, s.now.Add(-release.ago))
		if err != nil {
			return fmt.Errorf("publish version %s: %w", release.input.VersionNumber, err)
		}
		if release.revoked {
			if _, _, err := versions.RevokeVersion(version.VersionID, s.now); err != nil {
				return fmt.Errorf("revoke version %s: %w", release.input.VersionNumber, err)
			}
		}
		s.summary.Versions++
	}
	return nil
}

// configureLines opens sign-up with a gift on the timed line and posts the notices.
func (s *seeder) configureLines(timeLine, coinLine *line) error {
	_, err := services.NewLinePolicyService(s.db).SaveSignupSettings(services.LineSignupSettings{
		OAuthSignup: models.OAuthSignupFull,
		SignupPolicy: models.SignupPolicy{
			AppID: timeLine.app.AppID, SignupMode: models.SignupModeMixed, ScanIssuers: "wechat,qq",
			AccountKinds: "email,phone", IdlePurgeDays: 365, AgreementURL: "https://example.com/terms",
			GiftEnabled: true, GiftMinutes: 60, UpdatedBy: s.owner.UserID,
		},
	})
	if err != nil {
		return fmt.Errorf("save sign-up settings: %w", err)
	}
	if _, err := services.NewShopAnnouncementService(s.db).SaveShopAnnouncement(models.ShopAnnouncement{
		AppID: timeLine.app.AppID, Enabled: true, Title: "新版上线",
		Content: "绘图工坊 2.1 已上线，年卡限时八折。购买后请在订单页复制卡号，到软件里兑换。",
	}); err != nil {
		return fmt.Errorf("save shop notice: %w", err)
	}

	published := s.now.Add(-day)
	notices := []models.Announcement{
		{AppID: timeLine.app.AppID, Title: "2.1 版本更新", Content: "新增图层分组与导出预设，修复了高分屏下的缩放问题。",
			Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished, PublishedAt: &published, TargetUsers: "all"},
		{AppID: timeLine.app.AppID, Title: "国庆活动预告", Content: "十月一日起年卡八折，活动详情以商城公告为准。",
			Type: models.AnnouncementTypeBanner, Status: models.AnnouncementStatusDraft, TargetUsers: "all"},
		{AppID: coinLine.app.AppID, Title: "术语库上线", Content: "现在可以导入自己的术语表，翻译时优先采用。",
			Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished, PublishedAt: &published, TargetUsers: "all"},
	}
	for i := range notices {
		notices[i].UserID = s.owner.UserID
		if err := s.db.Create(&notices[i]).Error; err != nil {
			return fmt.Errorf("create notice: %w", err)
		}
	}
	return nil
}

// seedAgent creates the sample agent with a processed wholesale order, a pending one and a trial
// batch of its own. It returns the card numbers the agent can hand out.
func (s *seeder) seedAgent(timeLine *line, password string) ([]string, error) {
	if password == "" {
		password = randomHex(16)
		s.summary.AgentPasswordGenerated = true
	}
	hash, err := kit.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash agent password: %w", err)
	}
	agent := models.Agent{
		UserID: s.owner.UserID, Name: "星河数码", Contact: "周经理", Phone: "13800020001",
		Email: "agent@example.com", Level: "silver", Status: "active", DiscountRate: 80, CommissionRate: 5,
		AuthorizedApps: models.StringArray{timeLine.app.AppID},
		GrantedCfg:     models.StringArray{models.AgentGrantUserPwdReset, models.AgentGrantDogSwap},
		Username:       DemoAgentUsername, PasswordHash: string(hash), Remark: "示例游商",
	}
	agentService := services.NewAdminAgentService(s.db)
	if err := agentService.CreateAgent(&agent); err != nil {
		return nil, fmt.Errorf("create agent: %w", err)
	}
	if _, err := agentService.RechargeAgent(&agent, s.owner.UserID, 500, "示例预存"); err != nil {
		return nil, fmt.Errorf("recharge agent: %w", err)
	}

	supply := services.NewAdminSupplyOrderService(s.db)
	month := timeLine.products["月卡"]
	processed, err := supply.CreateSupplyOrder(s.owner.UserID, services.AdminCreateSupplyOrderInput{
		AppID: timeLine.app.AppID, AgentID: agent.AgentID, ProductID: month.ProductID, ProductName: month.Name,
		ProductType: month.Type, Quantity: 5, UnitPrice: 23.9, Remark: "首批进卡",
	})
	if err != nil {
		return nil, fmt.Errorf("create supply order: %w", err)
	}
	if _, err := supply.ProcessSupplyOrder(processed, s.now); err != nil {
		return nil, fmt.Errorf("process supply order: %w", err)
	}
	week := timeLine.products["周卡"]
	if _, err := supply.CreateSupplyOrder(s.owner.UserID, services.AdminCreateSupplyOrderInput{
		AppID: timeLine.app.AppID, AgentID: agent.AgentID, ProductID: week.ProductID, ProductName: week.Name,
		ProductType: week.Type, Quantity: 3, UnitPrice: 7.9, Remark: "补货，待处理",
	}); err != nil {
		return nil, fmt.Errorf("create pending supply order: %w", err)
	}

	var wholesale models.Order
	if err := s.db.Where("app_id = ? AND order_no = ? AND source = ?", timeLine.app.AppID, processed.OrderNo, models.OrderSourceWholesale).
		First(&wholesale).Error; err != nil {
		return nil, fmt.Errorf("find wholesale order: %w", err)
	}
	cards, err := s.cardsOf(wholesale.OrderID)
	if err != nil {
		return nil, err
	}
	s.summary.CardBatches++

	issue, err := s.trials.Issue(services.IssueTrialCardsInput{
		AppID: timeLine.app.AppID, ItemCode: models.TimeTierDays, Count: 3, Remark: "门店体验",
		AgentID: agent.AgentID, OperatorID: agent.AgentID, OperatorName: agent.Name, OperatorType: models.UserRoleAgent, Now: s.now,
	})
	if err != nil {
		return nil, fmt.Errorf("issue agent trial cards: %w", err)
	}
	s.summary.CardBatches++
	return append(cards, issue.Cards[0].Code), nil
}

// seedTimeLine builds the timed line's identities: accounts that bought each product, one per
// entitlement state, one-card and hardware-key users, and the agent's customers.
func (s *seeder) seedTimeLine(l *line, agentCards []string) error {
	appID := l.app.AppID
	promo, err := s.issueTrial(appID, "Time-Cstm:4320", 6, "新品推广", s.now)
	if err != nil {
		return err
	}
	lapsed, err := s.issueTrial(appID, models.TimeTierMonth, 2, "老用户回访", s.now.Add(-45*day))
	if err != nil {
		return err
	}
	shortWeek, err := s.issueTrial(appID, models.TimeTierWeek, 1, "限时体验", s.now.Add(-6*day))
	if err != nil {
		return err
	}
	if _, err := s.redeemer.RevokeByCode(appID, promo[5], s.now); err != nil {
		return fmt.Errorf("revoke promo card: %w", err)
	}

	paid := func(product string, ago time.Duration, method string) (string, error) {
		return s.paidShopOrder(l, product, s.now.Add(-ago), method)
	}
	accounts := []struct {
		name, email, phone string
		card               func() (string, error)
		redeemAt           time.Time
	}{
		{"lin_xiao", "lin.xiao@example.com", "+8613800010001", func() (string, error) { return paid("月卡", 2*day, models.PaymentMethodAlipay) }, s.now},
		{"zhou_min", "zhou.min@example.com", "", func() (string, error) { return paid("年卡", 6*day, models.PaymentMethodWechat) }, s.now},
		{"wang_lei", "", "+8613800010003", func() (string, error) { return paid("永久", 3*day, models.PaymentMethodAlipay) }, s.now},
		{"sun_hao", "sun.hao@example.com", "", func() (string, error) { return paid("月卡", 4*day, models.PaymentMethodWechat) }, s.now},
		{"chen_yu", "chen.yu@example.com", "", func() (string, error) { return lapsed[0], nil }, s.now.Add(-44 * day)},
		{"zhao_qing", "", "+8613800010006", func() (string, error) { return shortWeek[0], nil }, s.now.Add(-6 * day)},
		{"li_na", "li.na@example.com", "", func() (string, error) { return promo[0], nil }, s.now},
	}
	ids := map[string]string{}
	for _, account := range accounts {
		code, err := account.card()
		if err != nil {
			return err
		}
		identity, err := s.createIdentity(services.CreateEndUserInput{
			AppID: appID, Mode: models.EndUserModeAccount, UserName: account.name, Password: "Demo@2026",
			Email: account.email, Phone: account.phone, Now: account.redeemAt,
		})
		if err != nil {
			return err
		}
		if err := s.redeem(appID, code, identity.EndUser.EndUserID, account.redeemAt); err != nil {
			return err
		}
		ids[account.name] = identity.EndUser.EndUserID
	}
	// A week-long freeze card pauses sun_hao's time; li_na is held by the owner.
	if _, err := s.entitlements.ApplyGrant(appID, ids["sun_hao"], services.Grant{Kind: services.GrantFreeze, Seconds: int64((7 * day).Seconds())}, s.now); err != nil {
		return fmt.Errorf("pause sun_hao: %w", err)
	}
	if _, err := services.NewEnforcementService(s.db).Hold(appID, ids["li_na"], s.now); err != nil {
		return fmt.Errorf("hold li_na: %w", err)
	}

	cardUsers := []struct {
		name, code string
	}{
		{"card-promo", promo[1]},
		{"card-agent-month", agentCards[0]},
		{"card-agent-trial", agentCards[len(agentCards)-1]},
	}
	for _, cardUser := range cardUsers {
		identity, err := s.createIdentity(services.CreateEndUserInput{AppID: appID, Mode: models.EndUserModeOneCard, CardCode: cardUser.code, Now: s.now})
		if err != nil {
			return err
		}
		if err := s.redeem(appID, cardUser.code, identity.EndUser.EndUserID, s.now); err != nil {
			return err
		}
		ids[cardUser.name] = identity.EndUser.EndUserID
	}

	yearCard, err := paid("年卡", 5*day, models.PaymentMethodAlipay)
	if err != nil {
		return err
	}
	dogs := []struct {
		name, serial, code string
	}{
		{"dog-1", "HK-3A7F-0001", yearCard},
		{"dog-2", "HK-3A7F-0002", agentCards[1]},
	}
	for _, dog := range dogs {
		identity, err := s.createIdentity(services.CreateEndUserInput{
			AppID: appID, Mode: models.EndUserModeHardKey,
			DogSerial: dog.serial, DogID: DemoDogPublicKey(dog.serial), DogKeyVer: termcrypto.DogKeyEd25519, Now: s.now,
		})
		if err != nil {
			return err
		}
		if err := s.redeem(appID, dog.code, identity.EndUser.EndUserID, s.now); err != nil {
			return err
		}
		ids[dog.name] = identity.EndUser.EndUserID
	}

	// A bought card still waiting to be redeemed, an unpaid order and a closed one.
	if _, err := paid("周卡", day, models.PaymentMethodWechat); err != nil {
		return err
	}
	if err := s.openShopOrder(l, "月卡", models.OrderStatusPending, s.now.Add(-10*time.Minute)); err != nil {
		return err
	}
	if err := s.openShopOrder(l, "周卡", models.OrderStatusCancelled, s.now.Add(-3*day)); err != nil {
		return err
	}

	return s.markSeen(appID, map[string]bool{
		ids["lin_xiao"]: true, ids["wang_lei"]: true, ids["dog-1"]: true, ids["card-agent-month"]: true, ids["zhou_min"]: false,
	})
}

// seedCoinLine builds the coin line's identities: buyers who spent part or all of their coins,
// third-party identities on free coins and a one-card user.
func (s *seeder) seedCoinLine(l *line) error {
	appID := l.app.AppID
	free, err := s.issueTrial(appID, "Coin-Cstm:50", 4, "上线赠点", s.now)
	if err != nil {
		return err
	}
	paid := func(product string, ago time.Duration) (string, error) {
		return s.paidShopOrder(l, product, s.now.Add(-ago), models.PaymentMethodAlipay)
	}
	buyers := []struct {
		name, email string
		product     string
		ago         time.Duration
		spend       []int64
	}{
		{"fang_yi", "fang.yi@example.com", "1024 点", 2 * day, []int64{12, 30, 8}},
		{"gu_chen", "gu.chen@example.com", "512 点", 5 * day, []int64{20}},
		{"he_jia", "he.jia@example.com", "128 点", day, []int64{128}},
	}
	ids := map[string]string{}
	for _, buyer := range buyers {
		code, err := paid(buyer.product, buyer.ago)
		if err != nil {
			return err
		}
		identity, err := s.createIdentity(services.CreateEndUserInput{
			AppID: appID, Mode: models.EndUserModeAccount, UserName: buyer.name, Password: "Demo@2026", Email: buyer.email, Now: s.now,
		})
		if err != nil {
			return err
		}
		if err := s.redeem(appID, code, identity.EndUser.EndUserID, s.now); err != nil {
			return err
		}
		for _, amount := range buyer.spend {
			if _, err := s.entitlements.DeductCoins(services.CoinDeductInput{
				AppID: appID, EndUserID: identity.EndUser.EndUserID, OpID: "demo-" + randomHex(8), Amount: amount, Now: s.now,
			}); err != nil {
				return fmt.Errorf("spend coins of %s: %w", buyer.name, err)
			}
		}
		ids[buyer.name] = identity.EndUser.EndUserID
	}
	for i, name := range []string{"oauth-1", "oauth-2"} {
		identity, err := s.createIdentity(services.CreateEndUserInput{AppID: appID, Mode: models.EndUserModeOAuthID, Now: s.now})
		if err != nil {
			return err
		}
		if err := s.redeem(appID, free[i], identity.EndUser.EndUserID, s.now); err != nil {
			return err
		}
		ids[name] = identity.EndUser.EndUserID
	}
	code, err := paid("128 点", 12*time.Hour)
	if err != nil {
		return err
	}
	identity, err := s.createIdentity(services.CreateEndUserInput{AppID: appID, Mode: models.EndUserModeOneCard, CardCode: code, Now: s.now})
	if err != nil {
		return err
	}
	if err := s.redeem(appID, code, identity.EndUser.EndUserID, s.now); err != nil {
		return err
	}

	return s.markSeen(appID, map[string]bool{ids["fang_yi"]: true, ids["oauth-2"]: true, ids["gu_chen"]: false})
}

func (s *seeder) createIdentity(input services.CreateEndUserInput) (*services.Identity, error) {
	identity, err := s.identities.CreateEndUser(input)
	if err != nil {
		return nil, fmt.Errorf("create %s identity %s: %w", input.Mode, input.UserName, err)
	}
	s.summary.Identities++
	return identity, nil
}

func (s *seeder) redeem(appID, code, endUserID string, at time.Time) error {
	if _, err := s.redeemer.Redeem(services.RedeemInput{AppID: appID, Code: code, EndUserID: endUserID, Now: at}); err != nil {
		return fmt.Errorf("redeem card for %s: %w", endUserID, err)
	}
	return nil
}

// issueTrial issues an owner's trial batch as if at the given moment, and returns its numbers.
func (s *seeder) issueTrial(appID, itemCode string, count int, remark string, at time.Time) ([]string, error) {
	issue, err := s.trials.Issue(services.IssueTrialCardsInput{
		AppID: appID, ItemCode: itemCode, Count: count, Remark: remark,
		OperatorID: s.owner.UserID, OperatorName: s.owner.Username, OperatorType: "admin", Now: at,
	})
	if err != nil {
		return nil, fmt.Errorf("issue trial batch %s: %w", remark, err)
	}
	s.summary.CardBatches++
	codes := make([]string, 0, len(issue.Cards))
	for _, card := range issue.Cards {
		codes = append(codes, card.Code)
	}
	return codes, nil
}

// paidShopOrder records a shop order paid at the given moment and delivers it the way the
// fulfillment worker does. It returns the number of the card it issued.
func (s *seeder) paidShopOrder(l *line, productName string, paidAt time.Time, method string) (string, error) {
	order := s.shopOrder(l, productName, paidAt)
	order.Status = models.OrderStatusPaid
	order.PaymentMethod = method
	order.PaymentInitStatus = "ready"
	order.PaymentNo = "DEMO" + randomHex(10)
	order.PaidAt = &paidAt
	paidAtMS := paidAt.UTC().UnixMilli()
	order.PaidAtUnixMS = &paidAtMS
	if err := s.db.Create(order).Error; err != nil {
		return "", fmt.Errorf("create shop order: %w", err)
	}
	if err := s.db.Create(&models.OrderFulfillment{
		AppID: order.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: models.OrderFulfillmentStatusPending,
	}).Error; err != nil {
		return "", fmt.Errorf("create fulfillment: %w", err)
	}
	if err := services.NewShopCardFulfillmentService(s.db).DeliverOrder(s.ctx, order.OrderID, ""); err != nil {
		return "", fmt.Errorf("deliver shop order: %w", err)
	}
	s.summary.ShopOrders++
	s.summary.CardBatches++
	cards, err := s.cardsOf(order.OrderID)
	if err != nil {
		return "", err
	}
	return cards[0], nil
}

// openShopOrder records an unpaid or closed shop order that never issued a card.
func (s *seeder) openShopOrder(l *line, productName, status string, at time.Time) error {
	order := s.shopOrder(l, productName, at)
	order.Status = status
	order.PaymentMethod = models.PaymentMethodAlipay
	order.PaymentInitStatus = "ready"
	if status == models.OrderStatusCancelled {
		order.PaymentInitStatus = "closed"
		order.CancelledAt = &at
	}
	if err := s.db.Create(order).Error; err != nil {
		return fmt.Errorf("create %s shop order: %w", status, err)
	}
	s.summary.ShopOrders++
	return nil
}

func (s *seeder) shopOrder(l *line, productName string, at time.Time) *models.Order {
	product := l.products[productName]
	amount := services.NewAmountFromYuan(product.Price)
	expiresAt := at.Add(30 * time.Minute)
	return &models.Order{
		AppID: l.app.AppID, ProductID: product.ProductID, ProductName: product.Name, ProductType: product.Type,
		TimeValue: product.TimeValue, PointsValue: product.PointsValue, IsPermanent: product.IsPermanent,
		CardUsageType: product.CardUsageType, Quantity: 1, UnitPrice: product.Price, TotalAmount: product.Price,
		TotalAmountMinor: amount.Fen(), Currency: "CNY", Source: "shop", ShopContractVersion: 1,
		ExpiresAt: &expiresAt, IP: "127.0.0.1", CreatedAt: at, UpdatedAt: at,
	}
}

// cardsOf derives the numbers of the cards a purchase issued, in minting order.
func (s *seeder) cardsOf(purchaseID string) ([]string, error) {
	var cards []models.RedeemCode
	if err := s.db.Where("purchase_id = ?", purchaseID).Order("created_at, redeem_code_id").Find(&cards).Error; err != nil {
		return nil, fmt.Errorf("list cards of %s: %w", purchaseID, err)
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("purchase %s issued no card", purchaseID)
	}
	codes := make([]string, 0, len(cards))
	for _, card := range cards {
		code, err := kit.DeriveCardCode(card.RedeemCodeID)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

// markSeen sets when identities last authenticated: today for those marked true, yesterday for
// the rest, so the dashboards have activity to show. Terminal sessions live only in the running
// server's memory, so a seed run cannot open any.
func (s *seeder) markSeen(appID string, today map[string]bool) error {
	for endUserID, recent := range today {
		seen := s.now.Add(-2 * time.Hour)
		if !recent {
			seen = s.now.Add(-day)
		}
		if err := s.identities.TouchLastSeen(appID, endUserID, seen); err != nil {
			return fmt.Errorf("touch last seen: %w", err)
		}
	}
	return nil
}

func randomHex(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("read random bytes: %v", err))
	}
	return hex.EncodeToString(buf)
}
