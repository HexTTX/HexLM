/******************************************************************************
 *  File: sdk/go/xlm/client.go
 *  Description: xlm module for client, providing HeartbeatCallback and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-28
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package xlm

import (
	cryptorand "crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"
)

type HeartbeatCallback func(result int, status *HeartbeatStatus, errInfo *ErrorInfo)

type XlmClient struct {
	cfg         XlmConfig
	signKey     KeyStore
	versionKey  KeyStore
	consultKey  KeyStore
	sessionTok  KeyStore
	resetTok    KeyStore
	encMode     string
	lastErr     ErrorInfo
	nonceReader io.Reader

	hbStop     chan struct{}
	hbThread   *sync.WaitGroup
	hbCb       HeartbeatCallback
	hbFails    int
	hbInterval int
	hbMu       sync.Mutex

	configMu       sync.Mutex
	configInFlight bool
	configDone     chan struct{}
	configResult   int
	stateMu        sync.RWMutex
}

const (
	maxCloudListEntries             = 10000
	errRequestNonceGenerationFailed = "request nonce generation failed"
)

func cloudStoragePath(key string) string {
	return "/client/storage/" + url.PathEscape(key)
}

func NewClient(cfg XlmConfig) *XlmClient {
	enc := cfg.EncryptionMode
	if enc == "" {
		enc = "plain"
	}
	c := &XlmClient{
		cfg:         cfg,
		encMode:     enc,
		hbStop:      make(chan struct{}),
		hbInterval:  30,
		nonceReader: cryptorand.Reader,
	}
	c.signKey.Set(cfg.SignKey)
	c.versionKey.Set(cfg.VersionKey)
	c.consultKey.Set(cfg.ConsultKey)
	return c
}

func (c *XlmClient) setErr(r int, cat, msg string, hs, ac int) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	c.lastErr = ErrorInfo{Result: r, Category: cat, Message: msg, HttpStatus: hs, ApiCode: ac}
}

func (c *XlmClient) LastError() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.lastErr.Message
}
func (c *XlmClient) lastError() ErrorInfo {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.lastErr
}
func (c *XlmClient) encryptionMode() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.encMode
}
func (c *XlmClient) setEncryptionMode(mode string) {
	c.stateMu.Lock()
	c.encMode = mode
	c.stateMu.Unlock()
}
func (c *XlmClient) IsLoggedIn() bool { return !c.sessionTok.Empty() }
func (c *XlmClient) ts() string       { return fmt.Sprintf("%d", time.Now().Unix()) }
func (c *XlmClient) nonce() (string, error) {
	return uuid4(c.nonceReader)
}

func responseHeader(headers map[string]string, name string) string {
	if value := headers[name]; value != "" {
		return value
	}
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

func (c *XlmClient) hdrs(path, body string, ns bool, ts, nonce, responsePubKey string) map[string]string {
	encMode := c.encryptionMode()
	h := map[string]string{
		"Content-Type":      "application/json",
		"X-App-ID":          c.cfg.AppId,
		"X-Timestamp":       ts,
		"X-Nonce":           nonce,
		"X-Encryption-Mode": encMode,
		"X-Client-Protocol": clientProtocolV2,
	}
	if c.cfg.DeviceId != "" {
		h["X-Device-ID"] = c.cfg.DeviceId
	}
	if c.cfg.ClientVersion != "" {
		h["X-Version-ID"] = c.cfg.ClientVersion
	}
	if responsePubKey != "" {
		h["X-Response-Pub-Key"] = responsePubKey
	}
	if modeRequiresSign(encMode) && !c.versionKey.Empty() {
		signBody := body
		if responsePubKey != "" {
			signBody = responsePubKey
		}
		h["X-Sign"] = calcSignV2(path, signBody, ts, nonce, c.versionKey.Get())
	}
	if encMode == "dynamic" {
		h["X-Key-Lifecycle"] = "request"
	}
	if ns && !c.sessionTok.Empty() {
		h["X-Session-Token"] = c.sessionTok.Get()
	}
	return h
}

func (c *XlmClient) send(method, path, body string, ns bool) (int, string) {
	if ns && c.sessionTok.Empty() {
		c.setErr(ResultErrorState, "state", "no session", 0, 0)
		return ResultErrorState, ""
	}
	ts := c.ts()
	nonce, err := c.nonce()
	if err != nil {
		c.setErr(ResultErrorHttp, "crypto", errRequestNonceGenerationFailed, 0, 0)
		return ResultErrorHttp, ""
	}
	encMode := c.encryptionMode()
	reqBody := body
	var responsePriv []byte

	if body != "" {
		switch encMode {
		case "lightweight":
			if vk := c.versionKey.Get(); vk == "" {
				c.setErr(ResultErrorInvalidArgument, "crypto", "vk required", 0, 0)
				return ResultErrorInvalidArgument, ""
			} else if ok, enc, err := lightweightEncryptV2(body, vk, c.cfg.AppId, ts); ok {
				reqBody = enc
			} else {
				c.setErr(ResultErrorInvalidArgument, "crypto", err, 0, 0)
				return ResultErrorInvalidArgument, ""
			}
		case "static", "dynamic":
			ck := c.consultKey.Get()
			if ck == "" {
				c.setErr(ResultErrorInvalidArgument, "crypto", "ck required", 0, 0)
				return ResultErrorInvalidArgument, ""
			}
			ctx := staticContext
			if encMode == "dynamic" {
				ctx = dynamicContext
			}
			if ok, enc, pk, err := x25519EncryptV2(body, ck, c.cfg.AppId, ts, ctx); ok {
				reqBody = enc
				responsePriv = pk
			} else {
				c.setErr(ResultErrorInvalidArgument, "crypto", err, 0, 0)
				return ResultErrorInvalidArgument, ""
			}
		}
	}

	responsePubKey := ""
	if (method == "GET" || method == "DELETE") && (encMode == "static" || encMode == "dynamic") {
		priv, pub, err := x25519KeyPair()
		if err != "" {
			c.setErr(ResultErrorInvalidArgument, "crypto", err, 0, 0)
			return ResultErrorInvalidArgument, ""
		}
		responsePriv = priv
		responsePubKey = pub
	}

	hdrs := c.hdrs(path, body, ns, ts, nonce, responsePubKey)
	var resp httpResponse
	switch method {
	case "GET":
		resp = getJson(c.cfg.BaseUrl, path, hdrs, c.cfg.TimeoutMs)
	case "DELETE":
		resp = deleteJson(c.cfg.BaseUrl, path, hdrs, c.cfg.TimeoutMs)
	default:
		resp = postJson(c.cfg.BaseUrl, path, reqBody, hdrs, c.cfg.TimeoutMs)
	}
	if resp.StatusCode == 0 {
		c.setErr(ResultErrorHttp, "network", resp.Body, 0, 0)
		return ResultErrorHttp, ""
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.setErr(ResultErrorHttp, "http", resp.Body, resp.StatusCode, 0)
		return ResultErrorHttp, ""
	}
	rbody := resp.Body
	responseTs := responseHeader(resp.Headers, "X-Timestamp")
	if responseTs == "" {
		responseTs = ts
	}

	if rbody != "" && (encMode == "lightweight" || responsePriv != nil) {
		ctx := staticContext
		if encMode == "dynamic" {
			ctx = dynamicContext
		}
		if encMode == "lightweight" {
			if vk := c.versionKey.Get(); vk != "" {
				if ok, dec, _ := lightweightDecryptV2(rbody, vk, c.cfg.AppId, responseTs); ok {
					rbody = dec
				} else {
					c.setErr(ResultErrorJson, "crypto", "lightweight response decrypt failed", 0, 0)
					return ResultErrorJson, ""
				}
			}
		} else if encMode == "static" || encMode == "dynamic" {
			if ok, dec, _ := x25519DecryptV2(rbody, responsePriv, c.consultKey.Get(), c.cfg.AppId, responseTs, ctx); ok {
				rbody = dec
			} else {
				c.setErr(ResultErrorJson, "crypto", "encrypted response decrypt failed", 0, 0)
				return ResultErrorJson, ""
			}
		}
	}

	if sig := resp.Headers["X-Response-Sign"]; sig != "" && !c.signKey.Empty() {
		if hmacSha256Hex(c.signKey.Get(), rbody) != sig {
			c.setErr(ResultErrorJson, "crypto", "response signature mismatch", 0, 0)
			return ResultErrorJson, ""
		}
	}
	return ResultOk, rbody
}

func (c *XlmClient) checkCode(resp string) int {
	code := jsonGetInt(resp, "code", -1)
	if code != 100 {
		c.setErr(ResultErrorApi, "api", jsonGetString(resp, "message"), 0, code)
		return ResultErrorApi
	}
	return ResultOk
}

func (c *XlmClient) GetConfig() int {
	c.configMu.Lock()
	if c.configInFlight {
		done := c.configDone
		c.configMu.Unlock()
		<-done
		c.configMu.Lock()
		result := c.configResult
		c.configMu.Unlock()
		return result
	}
	c.configInFlight = true
	c.configDone = make(chan struct{})
	done := c.configDone
	c.configMu.Unlock()

	result := c.fetchConfig()

	c.configMu.Lock()
	c.configResult = result
	c.configInFlight = false
	close(done)
	c.configMu.Unlock()
	return result
}

func (c *XlmClient) fetchConfig() int {
	ts := c.ts()
	nonce, err := c.nonce()
	if err != nil {
		c.setErr(ResultErrorHttp, "crypto", errRequestNonceGenerationFailed, 0, 0)
		return ResultErrorHttp
	}
	h := map[string]string{"X-App-ID": c.cfg.AppId, "X-Timestamp": ts, "X-Nonce": nonce}
	if c.cfg.DeviceId != "" {
		h["X-Device-ID"] = c.cfg.DeviceId
	}
	if c.cfg.ClientVersion != "" {
		h["X-Version-ID"] = c.cfg.ClientVersion
	}
	resp := getJson(c.cfg.BaseUrl, "/public/client/config", h, c.cfg.TimeoutMs)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.setErr(ResultErrorHttp, "http", resp.Body, resp.StatusCode, 0)
		return ResultErrorHttp
	}
	if r := c.checkCode(resp.Body); r != ResultOk {
		return r
	}
	if e := jsonGetString(resp.Body, "data.encryption_mode"); e != "" {
		c.setEncryptionMode(e)
	}
	if ck := jsonGetString(resp.Body, "data.consult_key"); ck != "" {
		c.consultKey.Set(ck)
	}
	if sk := jsonGetString(resp.Body, "data.sign_key"); sk != "" {
		c.signKey.Set(sk)
	}
	if vk := jsonGetString(resp.Body, "data.version_key"); vk != "" {
		c.versionKey.Set(vk)
	}
	return ResultOk
}

func (c *XlmClient) Register(r RegisterRequest) int {
	if r.Username == "" || r.Password == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	body := jsonBuild(map[string]string{"username": r.Username, "password": r.Password})
	r2, _ := c.send("POST", "/client/register", body, false)
	return r2
}

func (c *XlmClient) ChangePassword(r ChangePasswordRequest) int {
	if r.Username == "" || r.OldPassword == "" || r.NewPassword == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	body := jsonBuild(map[string]string{"username": r.Username, "old_password": r.OldPassword, "new_password": r.NewPassword})
	r2, _ := c.send("POST", "/client/change-password", body, false)
	return r2
}

func (c *XlmClient) ResetRequest(r ResetRequestInput) int {
	if r.Username == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	r2, _ := c.send("POST", "/client/reset/request", jsonBuild(map[string]string{"username": r.Username}), false)
	return r2
}

func (c *XlmClient) VerifyReset(r VerifyResetInput) int {
	if r.Username == "" || r.Method == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	r2, resp := c.send("POST", "/client/reset/verify", jsonBuild(map[string]string{"username": r.Username, "method": r.Method}), false)
	if r2 == ResultOk {
		if t := jsonGetString(resp, "data.reset_token"); t != "" {
			c.resetTok.Set(t)
		}
	}
	return r2
}

func (c *XlmClient) SetPassword(r SetPasswordInput) int {
	if r.Username == "" || r.ResetToken == "" || r.NewPassword == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	body := jsonBuild(map[string]string{"username": r.Username, "reset_token": r.ResetToken, "new_password": r.NewPassword})
	r2, _ := c.send("POST", "/client/reset/password", body, false)
	return r2
}

func (c *XlmClient) ResetPassword(username string) int {
	if username == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	return c.ResetRequest(ResetRequestInput{Username: username})
}

func (c *XlmClient) LoginAccount(r LoginRequest) (int, Balance) {
	if r.Username == "" || r.Password == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument, Balance{}
	}
	body := jsonBuild(map[string]string{"authCode": r.Username, "password": r.Password, "device_id": c.cfg.DeviceId})
	r2, resp := c.send("POST", "/client/login", body, false)
	if r2 != ResultOk {
		return r2, Balance{}
	}
	if r2 = c.checkCode(resp); r2 != ResultOk {
		return r2, Balance{}
	}
	t := jsonGetString(resp, "data.token")
	if t == "" {
		c.setErr(ResultErrorJson, "json", "no token", 0, 0)
		return ResultErrorJson, Balance{}
	}
	c.sessionTok.Set(t)
	balance := Balance{
		BalanceTime:       jsonGetInt(resp, "data.balance_time"),
		BalancePoints:     jsonGetInt(resp, "data.balance_points"),
		HeartbeatInterval: jsonGetInt(resp, "data.heartbeat_interval", jsonGetInt(resp, "data.next_heartbeat")),
	}
	if balance.HeartbeatInterval > 0 {
		c.hbMu.Lock()
		c.hbInterval = balance.HeartbeatInterval
		c.hbMu.Unlock()
	}
	return ResultOk, balance
}

func (c *XlmClient) Authorize(r AuthorizeRequest) (int, AccessDecision) {
	d := AccessDecision{}
	if r.Action != "run" && r.Action != "feature" {
		c.setErr(ResultErrorInvalidArgument, "argument", "invalid action", 0, 0)
		return ResultErrorInvalidArgument, d
	}
	bodyMap := map[string]interface{}{"action": r.Action}
	if r.Action == "feature" {
		if r.FeatureCode == "" {
			c.setErr(ResultErrorInvalidArgument, "argument", "feature_code required", 0, 0)
			return ResultErrorInvalidArgument, d
		}
		q := r.Quantity
		if q <= 0 {
			q = 1
		}
		bodyMap["feature_code"] = r.FeatureCode
		bodyMap["quantity"] = q
	}
	if r.Reason != "" {
		bodyMap["reason"] = r.Reason
	}
	body := jsonBuild(bodyMap)
	r2, resp := c.send("POST", "/client/access/decision", body, true)
	if r2 != ResultOk {
		return r2, d
	}
	if r2 = c.checkCode(resp); r2 != ResultOk {
		return r2, d
	}
	d.Allowed = jsonGetBool(resp, "data.allowed")
	d.Reason = jsonGetString(resp, "data.reason")
	d.Message = jsonGetString(resp, "data.message")
	d.Action = jsonGetString(resp, "data.action")
	d.BillingMode = jsonGetString(resp, "data.billing_mode")
	d.BalanceTime = jsonGetInt(resp, "data.balance_time")
	d.BalancePoints = jsonGetInt(resp, "data.balance_points")
	d.SessionStatus = jsonGetString(resp, "data.session_status")
	d.FeatureCode = jsonGetString(resp, "data.feature_code")
	d.Quantity = jsonGetInt(resp, "data.quantity", 1)
	d.ServerTime = jsonGetInt64(resp, "data.server_time")
	return ResultOk, d
}

func (c *XlmClient) Ping() int {
	ts := c.ts()
	nonce, err := c.nonce()
	if err != nil {
		c.setErr(ResultErrorHttp, "crypto", errRequestNonceGenerationFailed, 0, 0)
		return ResultErrorHttp
	}
	h := map[string]string{"X-App-ID": c.cfg.AppId, "X-Timestamp": ts, "X-Nonce": nonce}
	resp := getJson(c.cfg.BaseUrl, "/ping", h, c.cfg.TimeoutMs)
	if resp.StatusCode != 200 {
		c.setErr(ResultErrorHttp, "http", "ping failed", resp.StatusCode, 0)
		return ResultErrorHttp
	}
	return ResultOk
}

func (c *XlmClient) Heartbeat() (int, HeartbeatStatus) {
	r2, resp := c.send("POST", "/client/heartbeat", "{}", true)
	if r2 != ResultOk {
		return r2, HeartbeatStatus{}
	}
	if r2 = c.checkCode(resp); r2 != ResultOk {
		return r2, HeartbeatStatus{}
	}
	status := HeartbeatStatus{
		ServerTime:    jsonGetInt64(resp, "data.server_time"),
		SessionStatus: jsonGetString(resp, "data.session_status"),
		NextHeartbeat: jsonGetInt(resp, "data.next_heartbeat"),
	}
	if status.NextHeartbeat > 0 {
		c.hbMu.Lock()
		c.hbInterval = status.NextHeartbeat
		c.hbMu.Unlock()
	}
	return ResultOk, status
}

func (c *XlmClient) SetHeartbeatCallback(cb HeartbeatCallback) int {
	c.hbMu.Lock()
	c.hbCb = cb
	c.hbMu.Unlock()
	return ResultOk
}

func (c *XlmClient) StartHeartbeat() int {
	c.hbMu.Lock()
	if c.hbThread != nil {
		c.hbMu.Unlock()
		c.setErr(ResultErrorState, "state", "heartbeat running", 0, 0)
		return ResultErrorState
	}
	c.hbStop = make(chan struct{})
	stop := c.hbStop
	c.hbFails = 0
	worker := &sync.WaitGroup{}
	worker.Add(1)
	c.hbThread = worker
	c.hbMu.Unlock()

	go func(wg *sync.WaitGroup, stop <-chan struct{}) {
		defer wg.Done()
		for {
			r2, status := c.Heartbeat()
			c.hbMu.Lock()
			if r2 == ResultOk {
				c.hbFails = 0
			} else {
				c.hbFails++
			}
			cb := c.hbCb
			c.hbMu.Unlock()
			if cb != nil {
				var heartbeatStatus *HeartbeatStatus
				if r2 == ResultOk {
					heartbeatStatus = &status
				}
				var ei *ErrorInfo
				if r2 != ResultOk {
					lastErr := c.lastError()
					ei = &lastErr
				}
				cb(r2, heartbeatStatus, ei)
			}

			c.hbMu.Lock()
			delay := c.hbInterval
			if delay <= 0 {
				delay = 30
			}
			if c.hbFails >= 3 {
				delay *= 4
			} else if c.hbFails >= 2 {
				delay *= 2
			}
			c.hbMu.Unlock()
			select {
			case <-time.After(time.Duration(delay) * time.Second):
			case <-stop:
				return
			}
		}
	}(worker, stop)
	return ResultOk
}

func (c *XlmClient) StopHeartbeat() {
	c.hbMu.Lock()
	select {
	case <-c.hbStop:
	default:
		close(c.hbStop)
	}
	worker := c.hbThread
	c.hbThread = nil
	c.hbMu.Unlock()
	if worker != nil {
		worker.Wait()
	}
}

func (c *XlmClient) IsHeartbeatRunning() bool {
	c.hbMu.Lock()
	defer c.hbMu.Unlock()
	return c.hbThread != nil
}

func (c *XlmClient) RechargeCard(cardCode string) (int, Balance) {
	if cardCode == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument, Balance{}
	}
	r2, _ := c.send("POST", "/client/recharge", jsonBuild(map[string]string{"cardCode": cardCode}), true)
	return r2, Balance{}
}

func (c *XlmClient) UnbindDevice() int {
	r2, _ := c.send("POST", "/client/unbind", "{}", true)
	return r2
}

func (c *XlmClient) Logout() int {
	c.StopHeartbeat()
	r2, _ := c.send("POST", "/client/logout", "{}", true)
	if r2 == ResultOk {
		c.sessionTok.Clear()
	}
	return r2
}

func (c *XlmClient) DeductPoints(points int, reason string) (int, Balance) {
	if points <= 0 {
		c.setErr(ResultErrorInvalidArgument, "argument", "positive", 0, 0)
		return ResultErrorInvalidArgument, Balance{}
	}
	r2, resp := c.send("POST", "/client/deduct",
		jsonBuild(map[string]interface{}{"points": points, "reason": reason}), true)
	if r2 != ResultOk {
		return r2, Balance{}
	}
	if r2 = c.checkCode(resp); r2 != ResultOk {
		return r2, Balance{}
	}
	return ResultOk, Balance{
		BalanceTime:       jsonGetInt(resp, "data.balance_time"),
		BalancePoints:     jsonGetInt(resp, "data.balance_points"),
		HeartbeatInterval: jsonGetInt(resp, "data.heartbeat_interval", jsonGetInt(resp, "data.next_heartbeat")),
	}
}

func (c *XlmClient) CloudSave(key, value string) int {
	if key == "" || value == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	r2, _ := c.send("POST", "/client/storage",
		jsonBuild(map[string]string{"key": key, "value": value}), true)
	return r2
}

func (c *XlmClient) CloudRead(key string) (int, string) {
	if key == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument, ""
	}
	r2, resp := c.send("GET", cloudStoragePath(key), "{}", true)
	if r2 != ResultOk {
		return r2, ""
	}
	return ResultOk, jsonGetString(resp, "data.value")
}

func (c *XlmClient) CloudList() (int, []CloudEntry) {
	r2, resp := c.send("GET", "/client/storage", "{}", true)
	if r2 != ResultOk {
		return r2, nil
	}
	var payload struct {
		Code int `json:"code"`
		Data struct {
			Total int          `json:"total"`
			Items []CloudEntry `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(resp), &payload); err != nil {
		c.setErr(ResultErrorJson, "json", "invalid cloud list response", 0, 0)
		return ResultErrorJson, nil
	}
	if payload.Code != 100 {
		return c.checkCode(resp), nil
	}
	if payload.Data.Total < 0 || payload.Data.Total > maxCloudListEntries || payload.Data.Total != len(payload.Data.Items) {
		c.setErr(ResultErrorJson, "json", "invalid cloud list count", 0, 0)
		return ResultErrorJson, nil
	}
	return ResultOk, payload.Data.Items
}

func (c *XlmClient) CloudDel(key string) int {
	if key == "" {
		c.setErr(ResultErrorInvalidArgument, "argument", "required", 0, 0)
		return ResultErrorInvalidArgument
	}
	r2, _ := c.send("DELETE", cloudStoragePath(key), "{}", true)
	return r2
}

func (c *XlmClient) ClearSession() int {
	c.sessionTok.Clear()
	return ResultOk
}

func uuid4(reader io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(reader, b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
