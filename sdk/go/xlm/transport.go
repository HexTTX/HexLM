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
	"io"
	"net/http"
	"strings"
	"time"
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
	client := &http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return httpResponse{StatusCode: 0, Body: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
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

func postJson(baseUrl, path, body string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("POST", baseUrl, path, body, headers, timeoutMs)
}

func getJson(baseUrl, path string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("GET", baseUrl, path, "", headers, timeoutMs)
}

func deleteJson(baseUrl, path string, headers map[string]string, timeoutMs int) httpResponse {
	return httpRequest("DELETE", baseUrl, path, "", headers, timeoutMs)
}
