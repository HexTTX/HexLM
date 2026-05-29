package alipay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClientBuildPayURLAddsCommonParameters(t *testing.T) {
	client := NewClient("app-id", "https://gateway.example/pay")

	payURL, err := client.BuildPayURL(map[string]string{
		"method":      "alipay.trade.wap.pay",
		"return_url":  "https://return.example",
		"biz_content": `{"subject":"Order"}`,
	}, nil)
	require.NoError(t, err)

	parsed, err := url.Parse(payURL)
	require.NoError(t, err)
	query := parsed.Query()
	require.Equal(t, "https", parsed.Scheme)
	require.Equal(t, "gateway.example", parsed.Host)
	require.Equal(t, "/pay", parsed.Path)
	require.Equal(t, "app-id", query.Get("app_id"))
	require.Equal(t, "JSON", query.Get("format"))
	require.Equal(t, "utf-8", query.Get("charset"))
	require.Equal(t, "RSA2", query.Get("sign_type"))
	require.Equal(t, "1.0", query.Get("version"))
	require.Equal(t, "alipay.trade.wap.pay", query.Get("method"))
	require.Contains(t, query, "timestamp")
	require.Contains(t, query, "sign")
}

func TestClientExecutePostsCommonParametersAndDecodesResponse(t *testing.T) {
	var received url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		received = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"alipay_trade_query_response": map[string]any{
				"code": "10000",
			},
		}))
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL)
	response, err := client.Execute(map[string]string{
		"method":      "alipay.trade.query",
		"biz_content": `{"out_trade_no":"ORDER-1"}`,
	}, nil)
	require.NoError(t, err)

	require.Equal(t, "app-id", received.Get("app_id"))
	require.Equal(t, "JSON", received.Get("format"))
	require.Equal(t, "RSA2", received.Get("sign_type"))
	require.Equal(t, "alipay.trade.query", received.Get("method"))
	require.Contains(t, received, "timestamp")
	require.Contains(t, received, "sign")
	require.Contains(t, response.Data, "alipay_trade_query_response")
}

func TestClientExecuteRejectsInvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{bad-json"))
	}))
	defer server.Close()

	client := NewClient("app-id", server.URL)
	_, err := client.Execute(map[string]string{"method": "alipay.trade.query"}, nil)

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to parse response")
}
