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
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if err := validateWebhookTargetHost(ctx, host); err != nil {
			return nil, err
		}
		return dialer.DialContext(ctx, network, address)
	}
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			return validateWebhookTargetURL(req.URL.String())
		},
	}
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
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return newWebhookTargetError(webhookDispatchErrorKindTargetUnsupportedScheme, "unsafe webhook target: unsupported scheme")
	}
	if parsed.User != nil {
		return newWebhookTargetError(webhookDispatchErrorKindTargetUserInfo, "unsafe webhook target: user info is not allowed")
	}
	if isUnsafeWebhookHost(parsed.Hostname()) {
		return newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
	}
	return nil
}

func validateWebhookTargetHost(ctx context.Context, host string) error {
	if isUnsafeWebhookHost(host) {
		return newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return newWebhookDispatchError(webhookDispatchErrorKindDNS, err)
	}
	if len(addresses) == 0 {
		return newWebhookTargetError(webhookDispatchErrorKindTargetNoResolvedAddress, "unsafe webhook target: no resolved address")
	}
	for _, address := range addresses {
		if isUnsafeWebhookIP(address.IP) {
			return newWebhookTargetError(webhookDispatchErrorKindTargetPrivateAddress, "unsafe webhook target: private address")
		}
	}
	return nil
}

func isUnsafeWebhookHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return isUnsafeWebhookIP(net.IP(address.AsSlice()))
	}
	return false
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
