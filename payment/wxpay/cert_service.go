/******************************************************************************
 *  File: payment/wxpay/cert_service.go
 *  Description: wxpay module for service, providing PlatformCertService and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package wxpay

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"gorm.io/gorm"
)

// PlatformCertService 平台证书服务
type PlatformCertService struct {
	client *http.Client
	db     *gorm.DB
}

// NewPlatformCertService 创建平台证书服务
func NewPlatformCertService(db ...*gorm.DB) *PlatformCertService {
	return &PlatformCertService{
		client: &http.Client{Timeout: 30 * time.Second},
		db:     selectWxpayDB(db...),
	}
}

// DownloadCertificates 下载平台证书
func (s *PlatformCertService) DownloadCertificates(config *payment.WxpayConfig) ([]payment.PlatformCert, error) {
	// 构建请求
	url := "https://api.mch.weixin.qq.com/v3/certificates"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}

	// 签名请求
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	nonce := generateNonce()
	signature := s.signRequest(config, "GET", "/v3/certificates", timestamp, nonce, "")
	if signature == "" {
		return nil, fmt.Errorf("sign certificate request failed")
	}
	authorization := fmt.Sprintf("WECHATPAY2-SHA256-RSA2048 mchid=\"%s\",nonce_str=\"%s\",timestamp=\"%s\",serial_no=\"%s\",signature=\"%s\"",
		config.MchID, nonce, timestamp, config.SerialNo, signature)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", authorization)

	// 发送请求
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	// 解析响应
	var result struct {
		Data []struct {
			SerialNo           string `json:"serial_no"`
			EffectiveTime      string `json:"effective_time"`
			ExpireTime         string `json:"expire_time"`
			EncryptCertificate struct {
				Algorithm      string `json:"algorithm"`
				Ciphertext     string `json:"ciphertext"`
				AssociatedData string `json:"associated_data"`
				Nonce          string `json:"nonce"`
			} `json:"encrypt_certificate"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response failed: %w", err)
	}

	// 解密并解析证书
	var certs []payment.PlatformCert
	for _, item := range result.Data {
		// 解密证书
		certPEM, err := s.decryptCertificate(config.APIV3Key, item.EncryptCertificate.Ciphertext,
			item.EncryptCertificate.AssociatedData, item.EncryptCertificate.Nonce)
		if err != nil {
			kit.SugaredLogger.Warnf("decrypt certificate %s failed: %v", item.SerialNo, err)
			continue
		}

		// 解析时间
		effectiveAt, _ := time.Parse(time.RFC3339, item.EffectiveTime)
		expireAt, _ := time.Parse(time.RFC3339, item.ExpireTime)

		cert := payment.PlatformCert{
			SerialNo:     item.SerialNo,
			Certificate:  certPEM,
			EffectiveAt:  &effectiveAt,
			ExpireAt:     &expireAt,
			DownloadedAt: time.Now(),
		}

		certs = append(certs, cert)
	}

	return certs, nil
}

// signRequest 签名请求
func (s *PlatformCertService) signRequest(config *payment.WxpayConfig, method, path, timestamp, nonce, body string) string {
	// 解析私钥
	privateKey, err := parsePrivateKey(config.PrivateKey)
	if err != nil {
		return ""
	}

	message := fmt.Sprintf("%s\n%s\n%s\n%s\n", method, path, timestamp, nonce)
	if body != "" {
		message += body + "\n"
	}

	hashed := s.hashMessage(message)
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return ""
	}

	return encodeBase64(signature)
}

// decryptCertificate 解密证书
func (s *PlatformCertService) decryptCertificate(apiV3Key, ciphertext, associatedData, nonce string) (string, error) {
	// 使用 AES-256-GCM 解密
	// 这里简化处理，实际需要实现 AES-GCM 解密
	decrypted, err := decryptAESGCM(apiV3Key, ciphertext, associatedData, nonce)
	if err != nil {
		return "", err
	}
	return string(decrypted), nil
}

// hashMessage 计算消息哈希
func (s *PlatformCertService) hashMessage(message string) []byte {
	hashed := sha256.Sum256([]byte(message))
	return hashed[:]
}

// encodeBase64 Base64编码
func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// decryptAESGCM AES-GCM解密
func decryptAESGCM(key, ciphertext, associatedData, nonce string) ([]byte, error) {
	keyBytes := []byte(key)
	cipherBytes, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceBytes := []byte(nonce)
	plaintext, err := gcm.Open(nil, nonceBytes, cipherBytes, []byte(associatedData))
	if err != nil {
		return nil, err
	}

	return plaintext, nil
}

// ParseCertificate 解析证书
func ParseCertificate(certPEM string) (*x509.Certificate, *rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return nil, nil, fmt.Errorf("failed to decode PEM block")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse certificate: %w", err)
	}

	pubKey, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, nil, fmt.Errorf("not an RSA public key")
	}

	return cert, pubKey, nil
}

// ========== 后台任务 ==========

// PlatformCertScheduler 平台证书调度器
type PlatformCertScheduler struct {
	ticker             *time.Ticker
	stopChan           chan struct{}
	stopOnce           sync.Once
	done               chan struct{}
	db                 *gorm.DB
	leaseTTL           time.Duration
	leaseRenewInterval time.Duration
	refreshWork        func()
	leaseValid         atomic.Bool
}

const platformCertSchedulerLeaseTTL = 2 * time.Minute

// globalCertScheduler 全局证书调度器
var (
	globalCertScheduler *PlatformCertScheduler
	certSchedulerMu     sync.Mutex
)

// StartPlatformCertScheduler 启动平台证书调度器
func StartPlatformCertScheduler(db ...*gorm.DB) {
	certSchedulerMu.Lock()
	if globalCertScheduler != nil {
		certSchedulerMu.Unlock()
		kit.SugaredLogger.Warn("platform cert scheduler already running")
		return
	}

	globalCertScheduler = &PlatformCertScheduler{
		ticker:   time.NewTicker(24 * time.Hour), // 每24小时检查一次
		stopChan: make(chan struct{}),
		done:     make(chan struct{}),
		db:       selectWxpayDB(db...),
	}
	scheduler := globalCertScheduler
	certSchedulerMu.Unlock()

	go scheduler.run()
	kit.SugaredLogger.Info("platform cert scheduler started")
}

// StopPlatformCertScheduler 停止平台证书调度器
func StopPlatformCertScheduler() {
	certSchedulerMu.Lock()
	scheduler := globalCertScheduler
	certSchedulerMu.Unlock()
	if scheduler != nil {
		scheduler.stopOnce.Do(func() { close(scheduler.stopChan) })
		kit.SugaredLogger.Info("platform cert scheduler stopped")
	}
}

func WaitPlatformCertScheduler(ctx context.Context) error {
	certSchedulerMu.Lock()
	scheduler := globalCertScheduler
	certSchedulerMu.Unlock()
	if scheduler == nil {
		return nil
	}
	select {
	case <-scheduler.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// run 运行调度器
func (s *PlatformCertScheduler) run() {
	defer func() {
		if r := recover(); r != nil {
			s.handlePanic(r)
		}
		s.ticker.Stop()
		close(s.done)
		certSchedulerMu.Lock()
		if globalCertScheduler == s {
			globalCertScheduler = nil
		}
		certSchedulerMu.Unlock()
	}()

	// 启动时立即执行一次；集群中只有租约 owner 可以下载平台证书。
	s.refreshAllCertsIfLeaseOwner()

	for {
		select {
		case <-s.ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			s.refreshAllCertsIfLeaseOwner()
		case <-s.stopChan:
			return
		}
	}
}

func (s *PlatformCertScheduler) refreshAllCertsIfLeaseOwner() bool {
	ownerID := core.SchedulerLeaseOwnerID()
	ttl := s.platformCertLeaseTTL()
	acquired, err := core.AcquireSchedulerLease(s.db, "wxpay_platform_cert", ownerID, time.Now(), ttl)
	if err != nil {
		kit.SugaredLogger.Warnf("platform cert scheduler lease unavailable: %v", err)
		return false
	}
	if !acquired {
		return false
	}
	s.leaseValid.Store(true)
	renewStop := make(chan struct{})
	renewDone := make(chan struct{})
	go s.renewPlatformCertLease(ownerID, ttl, renewStop, renewDone)
	defer func() {
		close(renewStop)
		<-renewDone
		if err := core.ReleaseSchedulerLease(s.db, "wxpay_platform_cert", ownerID); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("platform cert scheduler lease release failed: %v", err)
		}
	}()
	if s.refreshWork != nil {
		s.refreshWork()
	} else {
		s.refreshAllCerts(ownerID)
	}
	return s.leaseValid.Load()
}

func (s *PlatformCertScheduler) renewPlatformCertLease(ownerID string, ttl time.Duration, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	interval := s.platformCertLeaseRenewInterval(ttl)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := core.RenewSchedulerLease(s.db, "wxpay_platform_cert", ownerID, time.Now(), ttl); err != nil && kit.SugaredLogger != nil {
				kit.SugaredLogger.Warnf("platform cert scheduler lease renewal failed: %v", err)
				s.leaseValid.Store(false)
				return
			}
		case <-stop:
			return
		}
	}
}

func (s *PlatformCertScheduler) platformCertLeaseTTL() time.Duration {
	if s.leaseTTL > 0 {
		return s.leaseTTL
	}
	return platformCertSchedulerLeaseTTL
}

func (s *PlatformCertScheduler) platformCertLeaseRenewInterval(ttl time.Duration) time.Duration {
	if s.leaseRenewInterval > 0 {
		return s.leaseRenewInterval
	}
	return ttl / 3
}

func (s *PlatformCertScheduler) handlePanic(r interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Errorf("platform cert scheduler panicked: %v", r)
	}
	alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
		"scheduler_panic:platform_cert",
		"platform cert scheduler panic",
		fmt.Sprintf("微信支付平台证书刷新调度器 goroutine panic，已停止，证书可能无法自动续刷，需运维介入: %v", r),
		alert.Field{Key: "scheduler", Value: "platform_cert"},
		alert.Field{Key: "panic", Value: fmt.Sprintf("%v", r)},
	)
}

// refreshAllCerts 刷新所有微信支付渠道的证书
func (s *PlatformCertScheduler) refreshAllCerts(ownerID string) {
	var channels []models.PaymentChannel
	if err := s.db.Where("code = ? AND status = ?", "wxpay", models.PaymentChannelStatusActive).Find(&channels).Error; err != nil {
		kit.SugaredLogger.Errorf("failed to find wxpay channels: %v", err)
		return
	}

	if len(channels) == 0 {
		return
	}

	service := NewPlatformCertService(s.db)

	for _, channel := range channels {
		s.refreshChannelCert(ownerID, service, channel)
	}
}

func (s *PlatformCertScheduler) refreshChannelCert(ownerID string, service *PlatformCertService, channel models.PaymentChannel) {
	var config payment.WxpayConfig
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		kit.SugaredLogger.Warnf("failed to parse config for channel %s: %v", channel.ID, err)
		return
	}

	certs, err := service.DownloadCertificates(&config)
	if err != nil {
		kit.SugaredLogger.Warnf("failed to download certs for channel %s: %v", channel.ID, err)
		return
	}

	for _, cert := range certs {
		config.AddOrUpdateCert(cert)
	}
	config.RemoveExpiredCerts()

	configBytes, err := json.Marshal(config) // #nosec G117 -- server-side payment channel configuration must retain APIKey for authenticated certificate refresh
	if err != nil {
		kit.SugaredLogger.Warnf("failed to marshal config for channel %s: %v", channel.ID, err)
		return
	}
	if !s.leaseValid.Load() {
		kit.SugaredLogger.Warnf("skipping certificate update for channel %s after lease loss", channel.ID)
		return
	}

	result := s.db.Model(&models.PaymentChannel{}).
		Where("id = ?", channel.ID).
		Where("EXISTS (SELECT 1 FROM scheduler_leases WHERE task_name = ? AND owner_id = ? AND expires_at > ?)",
			"wxpay_platform_cert", ownerID, time.Now()).
		Update("config", string(configBytes))
	if result.Error != nil {
		kit.SugaredLogger.Warnf("failed to update config for channel %s: %v", channel.ID, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		kit.SugaredLogger.Warnf("skipping certificate update for channel %s after lease loss", channel.ID)
		return
	}

	kit.SugaredLogger.Infof("refreshed %d certs for channel %s", len(certs), channel.ID)
}

// RefreshChannelCert 手动刷新指定渠道的证书
func (s *PlatformCertService) RefreshChannelCert(channelID string) error {
	channel, err := s.findChannel(channelID)
	if err != nil {
		return err
	}

	if channel.Code != "wxpay" && channel.Code != "wechat" {
		return fmt.Errorf("only wxpay channels support cert refresh")
	}

	// 解析配置
	var config payment.WxpayConfig
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	// 下载新证书
	certs, err := s.DownloadCertificates(&config)
	if err != nil {
		return fmt.Errorf("failed to download certs: %w", err)
	}

	// 更新配置
	for _, cert := range certs {
		config.AddOrUpdateCert(cert)
	}
	config.RemoveExpiredCerts()

	// 保存配置
	configBytes, err := json.Marshal(config) // #nosec G117 -- server-side payment channel configuration must retain APIKey for authenticated certificate refresh
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := s.db.Model(&channel).Update("config", string(configBytes)).Error; err != nil {
		return fmt.Errorf("failed to update config: %w", err)
	}

	kit.SugaredLogger.Infof("manually refreshed %d certs for channel %s", len(certs), channel.ID)
	return nil
}

// GetChannelCertStatus 获取渠道证书状态
func (s *PlatformCertService) GetChannelCertStatus(channelID string) ([]payment.CertStatus, error) {
	channel, err := s.findChannel(channelID)
	if err != nil {
		return nil, err
	}

	if channel.Code != "wxpay" {
		return nil, nil // 非微信支付渠道无证书状态
	}

	// 解析配置
	var config payment.WxpayConfig
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return config.GetCertStatus(), nil
}

func (s *PlatformCertService) findChannel(channelID string) (models.PaymentChannel, error) {
	var channel models.PaymentChannel
	if err := s.db.Where("id = ?", channelID).First(&channel).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return channel, fmt.Errorf("channel not found: %w", err)
		}
		if !s.db.Migrator().HasColumn(&models.PaymentChannel{}, "channel_id") {
			return channel, fmt.Errorf("channel not found: %w", err)
		}
		if legacyErr := s.db.Where("channel_id = ?", channelID).First(&channel).Error; legacyErr != nil {
			return channel, fmt.Errorf("channel not found: %w", legacyErr)
		}
	}
	return channel, nil
}
