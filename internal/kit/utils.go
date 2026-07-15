package kit

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hexlm/config"
	"io"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cloudflare/circl/kem/mlkem/mlkem768"
	"golang.org/x/crypto/curve25519"
)

var (
	appIDSeed    = randomUint32()
	appIDCounter atomic.Uint32
	randomReader io.Reader = rand.Reader
)

// GenerateAppID 生成格式为 {prefix}-XXXX-XXXX 的 ID
// 前缀由配置文件的 app.id_prefix 配置项决定
func GenerateAppID() string {
	value := permuteAppIDValue(appIDCounter.Add(1))
	part1 := fmt.Sprintf("%04x", value>>16)
	part2 := fmt.Sprintf("%04x", value&0xffff)
	prefix := GetAppIDPrefix()
	return fmt.Sprintf("%s-%s-%s", prefix, part1, part2)
}

func randomUint32() uint32 {
	var b [4]byte
	if _, err := io.ReadFull(randomReader, b[:]); err == nil {
		return binary.BigEndian.Uint32(b[:])
	}
	// This fallback is used only when the system random source has failed.
	// Hashing preserves a stable 32-bit derivation without a narrowing cast.
	sum := sha256.Sum256([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)))
	return binary.BigEndian.Uint32(sum[:4])
}

func randomBytes(length int) ([]byte, error) {
	b := make([]byte, length)
	if _, err := io.ReadFull(randomReader, b); err != nil {
		return nil, err
	}
	return b, nil
}

func permuteAppIDValue(counter uint32) uint32 {
	x := counter + appIDSeed
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}

// GenerateUserID 生成用户 ID（格式为 USR-XXXXXXXX-XXXX）
func GenerateUserID() (string, error) {
	b, err := randomBytes(6)
	if err != nil {
		return "", err
	}
	part1 := hex.EncodeToString(b[0:4])
	part2 := hex.EncodeToString(b[4:6])
	return fmt.Sprintf("USR-%s-%s", part1, part2), nil
}

// GenerateSessionID 生成会话 ID（格式为 SES-XXXXXXXX-XXXX）
func GenerateSessionID() (string, error) {
	b, err := randomBytes(6)
	if err != nil {
		return "", err
	}
	part1 := hex.EncodeToString(b[0:4])
	part2 := hex.EncodeToString(b[4:6])
	return fmt.Sprintf("SES-%s-%s", part1, part2), nil
}

// GenerateSecretKey 生成 32 字节 (64 hex chars) 的随机密钥
// 用于高效模式(AES-128-GCM)和混淆模式(XChaCha20-Poly1305)
func GenerateSecretKey() (string, error) {
	b, err := randomBytes(32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateMLKEM768Keys 生成 MLKEM-768 密钥对 (NIST FIPS 203 后量子密钥封装)
// 返回: 公钥(Base64), 私钥(Base64), 错误
func GenerateMLKEM768Keys() (string, string, error) {
	// 生成 MLKEM-768 密钥对
	publicKey, privateKey, err := mlkem768.GenerateKeyPair(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("生成 MLKEM-768 密钥失败: %w", err)
	}

	// 序列化为字节
	pubBytes, err := publicKey.MarshalBinary()
	if err != nil {
		return "", "", fmt.Errorf("序列化 MLKEM 公钥失败: %w", err)
	}

	privBytes, err := privateKey.MarshalBinary()
	if err != nil {
		return "", "", fmt.Errorf("序列化 MLKEM 私钥失败: %w", err)
	}

	// 转为 Base64 存储
	pubB64 := base64.StdEncoding.EncodeToString(pubBytes)
	privB64 := base64.StdEncoding.EncodeToString(privBytes)

	return pubB64, privB64, nil
}

// GenerateEd25519Keys 生成 Ed25519 签名密钥对
// 返回: 公钥(Base64), 私钥(Base64), 错误
func GenerateEd25519Keys() (string, string, error) {
	// 生成 Ed25519 密钥对
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("生成 Ed25519 密钥失败: %w", err)
	}

	// 转为 Base64 存储
	pubB64 := base64.StdEncoding.EncodeToString(publicKey)
	privB64 := base64.StdEncoding.EncodeToString(privateKey)

	return pubB64, privB64, nil
}

// GenerateX25519Keys 生成 X25519 密钥交换密钥对
// 用于高效模式和混淆模式的 ECDH 密钥协商
// 返回: 公钥(Base64), 私钥(Base64), 错误
func GenerateX25519Keys() (string, string, error) {
	// 生成 X25519 私钥（32字节随机数）
	privateKey := make([]byte, curve25519.ScalarSize)
	if _, err := io.ReadFull(randomReader, privateKey); err != nil {
		return "", "", fmt.Errorf("生成 X25519 私钥失败: %w", err)
	}

	// 曲线25519需要特殊处理私钥
	// 参考: https://cr.yp.to/ecdh.html
	privateKey[0] &= 248
	privateKey[31] &= 127
	privateKey[31] |= 64

	// 计算公钥
	publicKey, err := curve25519.X25519(privateKey, curve25519.Basepoint)
	if err != nil {
		return "", "", fmt.Errorf("计算 X25519 公钥失败: %w", err)
	}

	// 转为 Base64 存储
	pubB64 := base64.StdEncoding.EncodeToString(publicKey)
	privB64 := base64.StdEncoding.EncodeToString(privateKey)

	return pubB64, privB64, nil
}

// X25519ComputeSharedSecret 计算 X25519 共享密钥
// 用于客户端和服务端之间的密钥协商
func X25519ComputeSharedSecret(privateKey, publicKey []byte) ([]byte, error) {
	sharedSecret, err := curve25519.X25519(privateKey, publicKey)
	if err != nil {
		return nil, fmt.Errorf("计算共享密钥失败: %w", err)
	}
	return sharedSecret, nil
}

// GenerateBatchNo 生成批次号
func GenerateBatchNo() (string, error) {
	timestamp := time.Now().Format("20060102150405")
	b, err := randomBytes(4)
	if err != nil {
		return "", err
	}
	part := hex.EncodeToString(b)
	return fmt.Sprintf("BATCH-%s-%s", timestamp, part), nil
}

// GenerateCardCode 生成卡密代码
func GenerateCardCode() (string, error) {
	b, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateSessionToken 生成会话令牌
func GenerateSessionToken() (string, error) {
	b, err := randomBytes(32)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// ============ 以下为旧函数，保留兼容性 ============

// GenerateRSAKeys 生成 RSA 2048 密钥对 (已弃用，保留兼容)
// Deprecated: 请使用 GenerateMLKEM768Keys 和 GenerateEd25519Keys
func GenerateRSAKeys() (string, string, error) {
	// 为了向后兼容，直接调用新函数
	return GenerateEd25519Keys()
}

// SanitizeSearchKeyword 清理搜索关键字，防止 SQL 注入和性能问题
// 移除 SQL 通配符（% 和 _），限制长度，防止用户输入特殊字符导致匹配所有记录
// 返回空字符串表示关键字无效（太短或被清理后为空）
func SanitizeSearchKeyword(keyword string) string {
	// 移除 SQL 通配符
	keyword = strings.ReplaceAll(keyword, "%", "")
	keyword = strings.ReplaceAll(keyword, "_", "")
	// 移除可能的空白字符
	keyword = strings.TrimSpace(keyword)
	// 限制长度，防止过长的搜索关键字
	if len(keyword) > 50 {
		keyword = keyword[:50]
	}
	// 性能优化：关键字太短不进行搜索，避免全表扫描
	// 至少需要 2 个字符才能进行搜索
	if len(keyword) < 2 {
		return ""
	}
	return keyword
}

// GetAppIDPrefix 获取应用 ID 前缀
// ⚠️ 配置提示：修改此配置后，需要手动删除数据库中的 apps 记录
// 💡 用途：允许自定义应用 ID 前缀，避免与其他系统冲突
func GetAppIDPrefix() string {
	return config.GetAppIDPrefix()
}
