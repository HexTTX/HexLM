/******************************************************************************
 *  File: internal/kit/utils.go
 *  Description: Shared utilities for utils, exposing GenerateAppID, GenerateUserID, GenerateSessionID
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

package kit

import (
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
	"unicode/utf8"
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

// GenerateSessionToken 生成会话令牌
func GenerateSessionToken() (string, error) {
	b, err := randomBytes(32)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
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
	// 限制长度，防止过长的搜索关键字（按字符数截断，避免截断多字节字符）
	if runes := []rune(keyword); len(runes) > 50 {
		keyword = string(runes[:50])
	}
	// 性能优化：关键字太短不进行搜索，避免全表扫描
	// 至少需要 2 个字符才能进行搜索
	if utf8.RuneCountInString(keyword) < 2 {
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
