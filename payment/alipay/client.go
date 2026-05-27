package alipay

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"time"

	"hexmlm/payment"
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
	// 添加公共参数
	params["app_id"] = c.appID
	params["format"] = "JSON"
	params["charset"] = "utf-8"
	params["sign_type"] = "RSA2"
	params["timestamp"] = time.Now().Format("2006-01-02 15:04:05")
	params["version"] = "1.0"

	// 签名
	sign := c.sign(params, privateKey)
	params["sign"] = sign

	// 构建请求
	formData := url.Values{}
	for k, v := range params {
		formData.Set(k, v)
	}

	// 发送请求
	resp, err := c.httpClient.PostForm(c.gatewayURL, formData)
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeRequestFailed, "request failed", err)
	}
	defer resp.Body.Close()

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
	// 添加公共参数
	params["app_id"] = c.appID
	params["format"] = "JSON"
	params["charset"] = "utf-8"
	params["sign_type"] = "RSA2"
	params["timestamp"] = time.Now().Format("2006-01-02 15:04:05")
	params["version"] = "1.0"

	// 签名
	sign := c.sign(params, privateKey)
	params["sign"] = sign

	// 构建URL
	values := url.Values{}
	for k, v := range params {
		values.Set(k, v)
	}

	return c.gatewayURL + "?" + values.Encode(), nil
}

// sign 对参数进行签名
func (c *Client) sign(params map[string]string, key interface{}) string {
	// 获取签名字符串
	var keys []string
	for k := range params {
		if params[k] != "" && k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// var parts []string
	// for _, k := range keys {
	// 	parts = append(parts, k+"="+params[k])
	// }
	// signStr := strings.Join(parts, "&")

	// 这里简化处理，实际需要RSA签名
	// 调用者应该提供签名方法
	return ""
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
			var f float64
			fmt.Sscanf(val, "%f", &f)
			return f
		}
	}
	return 0
}

// getInt 从 map 中获取整数
func getInt(m map[string]interface{}, key string) int {
	return int(getFloat(m, key))
}
