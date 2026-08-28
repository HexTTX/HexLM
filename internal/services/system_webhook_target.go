/******************************************************************************
 *  File: internal/services/system_webhook_target.go
 *  Description: Business service for system / webhook, exposing ValidateSystemWebhookOutboundConfig
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"hexlm/database/models"
)

var systemWebhookLookupIPAddr = net.DefaultResolver.LookupIPAddr
var systemWebhookDialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext

// ValidateSystemWebhookOutboundConfig rejects explicit unsafe targets before a channel is saved.
func ValidateSystemWebhookOutboundConfig(provider string, config map[string]interface{}) error {
	for _, target := range systemWebhookOutboundTargets(provider, config) {
		if err := validateWebhookTargetURL(target); err != nil {
			return err
		}
	}
	return nil
}

func newSafeSystemWebhookHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// A webhook endpoint must never inherit HTTP(S)_PROXY from the process
	// environment: the proxy is outside the target validation boundary.
	transport.Proxy = nil
	transport.DialContext = dialSystemWebhookContext
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			return validateWebhookTargetURL(req.URL.String())
		},
	}
}

// dialSystemWebhookContext validates DNS results once and dials one of those
// exact addresses. Resolving again in net.Dialer would re-open a DNS rebinding
// window between validation and the connection.
func dialSystemWebhookContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := resolveWebhookTargetHost(ctx, host)
	if err != nil {
		return nil, err
	}
	var lastDialError error
	for _, resolved := range addresses {
		connection, dialErr := systemWebhookDialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastDialError = dialErr
	}
	return nil, lastDialError
}

func systemWebhookOutboundTargets(provider string, config map[string]interface{}) []string {
	switch provider {
	case models.WebhookProviderGeneric:
		return []string{firstConfigString(config, "url", "webhook_url")}
	case models.WebhookProviderTelegram:
		return []string{firstConfigString(config, "api_base")}
	case models.WebhookProviderBark:
		return []string{firstConfigString(config, "server_url", "bark_url")}
	case models.WebhookProviderMatrix:
		return []string{firstConfigString(config, "homeserver_url", "server_url")}
	case models.WebhookProviderDiscord:
		return []string{firstConfigString(config, "webhook_url", "url"), firstConfigString(config, "api_base")}
	case models.WebhookProviderDingTalk, models.WebhookProviderWeCom, models.WebhookProviderFeishu,
		models.WebhookProviderSlack, models.WebhookProviderTeams:
		return []string{firstConfigString(config, "webhook_url", "url")}
	default:
		return nil
	}
}

func validateWebhookTargetURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return newWebhookTargetError(webhookDispatchErrorKindTargetInvalidURL, "unsafe webhook target: invalid URL")
	}
	return validateParsedWebhookTarget(parsed)
}

func validateParsedWebhookTarget(target *url.URL) error {
	if !isSupportedWebhookScheme(target.Scheme) {
		return newWebhookTargetError(webhookDispatchErrorKindTargetUnsupportedScheme, "unsafe webhook target: unsupported scheme")
	}
	if target.User != nil {
		return newWebhookTargetError(webhookDispatchErrorKindTargetUserInfo, "unsafe webhook target: user info is not allowed")
	}
	if isUnsafeWebhookHost(target.Hostname()) {
		return newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
	}
	return nil
}

func isSupportedWebhookScheme(scheme string) bool {
	return scheme == "https" || scheme == "http"
}

func resolveWebhookTargetHost(ctx context.Context, host string) ([]net.IPAddr, error) {
	host = strings.TrimSuffix(strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]"), ".")
	if isUnsafeWebhookHost(host) {
		return nil, newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return []net.IPAddr{{IP: net.IP(address.AsSlice())}}, nil
	}
	addresses, err := systemWebhookLookupIPAddr(ctx, host)
	if err != nil {
		return nil, newWebhookDispatchError(webhookDispatchErrorKindDNS, err)
	}
	if len(addresses) == 0 {
		return nil, newWebhookTargetError(webhookDispatchErrorKindTargetNoResolvedAddress, "unsafe webhook target: no resolved address")
	}
	for _, address := range addresses {
		if isUnsafeWebhookIP(address.IP) {
			return nil, newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
		}
	}
	return addresses, nil
}

func isUnsafeWebhookHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if isLocalhostWebhookHost(host) {
		return true
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return isUnsafeWebhookIP(net.IP(address.AsSlice()))
	}
	return false
}

func isLocalhostWebhookHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func isUnsafeWebhookIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	address = address.Unmap()
	if address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() || address.IsMulticast() || address.IsUnspecified() {
		return true
	}
	sharedAddressSpace := netip.MustParsePrefix("100.64.0.0/10")
	return sharedAddressSpace.Contains(address)
}
