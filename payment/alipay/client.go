package alipay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"hexlm/payment"
)

// Client 支付宝客户端
type Client struct {
	appID      string
	gatewayURL string
	httpClient *http.Client
}

// NewClient 创建客户端
func NewClient(appID, gatewayURL string) *Client {
	return &Client{
		appID:      appID,
		gatewayURL: gatewayURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Execute 执行API请求
func (c *Client) Execute(params map[string]string, privateKey interface{}) (*Response, error) {
	requestParams, err := c.prepareRequestParams(params, privateKey)
	if err != nil {
		return nil, err
	}

	// 构建请求
	formData := url.Values{}
	for k, v := range requestParams {
		formData.Set(k, v)
	}

	// 发送请求
	resp, err := c.httpClient.PostForm(c.gatewayURL, formData)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request failed", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to read response", err)
	}

	// 解析响应
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "failed to parse response", err)
	}

	return &Response{Data: result}, nil
}

// BuildPayURL 构建支付URL
func (c *Client) BuildPayURL(params map[string]string, privateKey interface{}) (string, error) {
	requestParams, err := c.prepareRequestParams(params, privateKey)
	if err != nil {
		return "", err
	}

	// 构建URL
	values := url.Values{}
	for k, v := range requestParams {
		values.Set(k, v)
	}

	return c.gatewayURL + "?" + values.Encode(), nil
}

func (c *Client) prepareRequestParams(params map[string]string, privateKey interface{}) (map[string]string, error) {
	if params == nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request parameters are required")
	}

	requestParams := make(map[string]string, len(params)+7)
	for k, v := range params {
		requestParams[k] = v
	}

	// 添加公共参数
	requestParams["app_id"] = c.appID
	requestParams["format"] = "JSON"
	requestParams["charset"] = "utf-8"
	requestParams["sign_type"] = "RSA2"
	requestParams["timestamp"] = time.Now().Format("2006-01-02 15:04:05")
	requestParams["version"] = "1.0"

	// 签名
	sign, err := c.sign(requestParams, privateKey)
	if err != nil {
		return nil, err
	}
	requestParams["sign"] = sign

	return requestParams, nil
}

// sign 对参数进行 RSA2 签名
func (c *Client) sign(params map[string]string, key interface{}) (string, error) {
	privateKey, ok := key.(*rsa.PrivateKey)
	if !ok || privateKey == nil {
		return "", payment.NewPaymentError(payment.ErrCodeSignFailed, "invalid RSA private key")
	}

	// 获取签名字符串
	var keys []string
	for k := range params {
		if params[k] != "" && k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	signStr := strings.Join(parts, "&")

	hashed := sha256.Sum256([]byte(signStr))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return "", payment.NewPaymentError(payment.ErrCodeSignFailed, "failed to sign request", err)
	}

	return base64.StdEncoding.EncodeToString(signature), nil
}

// Response 响应结构
type Response struct {
	Data map[string]interface{}
}

// getString 从 map 中获取字符串
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// getFloat 从 map 中获取浮点数
func getFloat(m map[string]interface{}, key string) float64 {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case float64:
			return val
		case float32:
			return float64(val)
		case int:
			return float64(val)
		case int64:
			return float64(val)
		case string:
			if f, err := strconv.ParseFloat(val, 64); err == nil {
				return f
			}
		}
	}
	return 0
}
