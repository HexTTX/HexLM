/******************************************************************************
 *  File: sdk/go/xlm/transport.go
 *  Description: xlm module for transport, providing httpResponse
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
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout      = 15 * time.Second
	maxHTTPResponseBodySize = 4 << 20
)

type httpResponse struct {
	StatusCode int
	Body       string
	Headers    map[string]string
}

func httpRequest(method, baseUrl, path, body string, headers map[string]string, timeoutMs int) httpResponse {
	url := strings.TrimRight(baseUrl, "/") + path
	var reqBody io.Reader
	if body != "" {
		reqBody = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return httpResponse{StatusCode: 0, Body: err.Error()}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	timeout := defaultHTTPTimeout
	if timeoutMs > 0 {
		timeout = time.Duration(timeoutMs) * time.Millisecond
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return httpResponse{StatusCode: 0, Body: err.Error()}
	}
	defer resp.Body.Close()
	respBody, err := readBoundedResponseBody(resp.Body)
	if err != nil {
		return httpResponse{StatusCode: 0, Body: fmt.Sprintf("response body read failed: %v", err)}
	}
	if len(respBody) > maxHTTPResponseBodySize {
		return httpResponse{StatusCode: 0, Body: "response body exceeds maximum size"}
	}
	hdrs := map[string]string{}
	for k := range resp.Header {
		hdrs[k] = resp.Header.Get(k)
	}
	return httpResponse{
		StatusCode: resp.StatusCode,
		Body:       string(respBody),
		Headers:    hdrs,
	}
}

func readBoundedResponseBody(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxHTTPResponseBodySize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxHTTPResponseBodySize {
		return nil, fmt.Errorf("response body exceeds maximum size")
	}
	return data, nil
}

func postJson(baseUrl, path, body string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("POST", baseUrl, path, body, headers, timeoutMs)
}

func getJson(baseUrl, path string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("GET", baseUrl, path, "", headers, timeoutMs)
}

func deleteJson(baseUrl, path string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("DELETE", baseUrl, path, "", headers, timeoutMs)
}
