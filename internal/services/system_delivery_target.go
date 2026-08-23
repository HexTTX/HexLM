/******************************************************************************
 *  File: internal/services/system_delivery_target.go
 *  Description: Business service for system / delivery, providing systemDeliveryRoundTripper
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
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
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
)

var ErrUnsafeSystemDeliveryTarget = errors.New("unsafe system delivery target")

var systemDeliveryLookupIPAddr = net.DefaultResolver.LookupIPAddr
var systemDeliveryDialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext

// ValidateSystemDeliveryConfig rejects unsafe final email and SMS delivery targets before persistence.
func ValidateSystemDeliveryConfig(category string, values map[string]string) error {
	switch category {
	case "email":
		if err := ValidateSystemDeliverySMTPHost(values[models.ConfigEmailSMTPHost]); err != nil {
			return err
		}
		return ValidateSystemDeliverySMTPPort(values[models.ConfigEmailSMTPPort])
	case "sms":
		provider := values[models.ConfigSMSProvider]
		if provider != models.SMSProviderTencent && provider != models.SMSProviderJuhe {
			return nil
		}
		_, err := NormalizeSystemDeliverySMSEndpoint(provider, values[models.ConfigSMSEndpoint])
		return err
	default:
		return nil
	}
}

// ValidateSystemDeliverySMTPHost validates the static SMTP host form without relying on DNS.
func ValidateSystemDeliverySMTPHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil
	}
	if strings.Contains(host, "://") || strings.ContainsAny(host, "/@?#") {
		return newUnsafeSystemDeliveryTargetError("invalid SMTP host")
	}

	normalized := strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if strings.Contains(normalized, ":") {
		if _, err := netip.ParseAddr(normalized); err != nil {
			return newUnsafeSystemDeliveryTargetError("SMTP host must not contain a port")
		}
	}
	if isUnsafeSystemDeliveryHost(normalized) {
		return newUnsafeSystemDeliveryTargetError("unsafe SMTP host")
	}
	return nil
}

// ValidateSystemDeliverySMTPPort validates an optional SMTP port.
func ValidateSystemDeliverySMTPPort(port string) error {
	port = strings.TrimSpace(port)
	if port == "" {
		return nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return newUnsafeSystemDeliveryTargetError("invalid SMTP port")
	}
	return nil
}

// NormalizeSystemDeliverySMSEndpoint returns a safe HTTPS endpoint for a configurable SMS provider.
func NormalizeSystemDeliverySMSEndpoint(provider, endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", nil
	}
	if provider == models.SMSProviderTencent && !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	parsed, err := validateSystemDeliveryHTTPSURL(endpoint)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func resolveSystemDeliveryTargetHost(ctx context.Context, host string) ([]net.IPAddr, error) {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if isUnsafeSystemDeliveryHost(host) {
		return nil, newUnsafeSystemDeliveryTargetError("unsafe delivery host")
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return []net.IPAddr{{IP: net.IP(address.AsSlice())}}, nil
	}

	addresses, err := systemDeliveryLookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve system delivery host: %w", err)
	}
	if len(addresses) == 0 {
		return nil, newUnsafeSystemDeliveryTargetError("delivery host resolved without addresses")
	}
	for _, address := range addresses {
		if isUnsafeSystemDeliveryIP(address.IP) {
			return nil, newUnsafeSystemDeliveryTargetError("delivery host resolved to unsafe address")
		}
	}
	return addresses, nil
}

// DialSystemDeliveryContext validates the connection target immediately before dialing.
func DialSystemDeliveryContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := resolveSystemDeliveryTargetHost(ctx, host)
	if err != nil {
		return nil, err
	}

	var lastDialError error
	for _, resolved := range addresses {
		connection, err := systemDeliveryDialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
		if err == nil {
			return connection, nil
		}
		lastDialError = err
	}
	return nil, lastDialError
}

// NewSafeSystemDeliveryHTTPClient creates an HTTP client that validates request URLs,
// runtime DNS results, and redirect targets before a request can reach a delivery endpoint.
func NewSafeSystemDeliveryHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = DialSystemDeliveryContext
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: systemDeliveryRoundTripper{
			base: transport,
		},
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			_, err := validateSystemDeliveryHTTPSURL(request.URL.String())
			return err
		},
	}
}

type systemDeliveryRoundTripper struct {
	base http.RoundTripper
}

func (transport systemDeliveryRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	if _, err := validateSystemDeliveryHTTPSURL(request.URL.String()); err != nil {
		return nil, err
	}
	return transport.base.RoundTrip(request)
}

func validateSystemDeliveryHTTPSURL(raw string) (*url.URL, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return nil, newUnsafeSystemDeliveryTargetError("invalid HTTPS delivery endpoint")
	}
	if isUnsafeSystemDeliveryHost(parsed.Hostname()) {
		return nil, newUnsafeSystemDeliveryTargetError("unsafe delivery endpoint")
	}
	return parsed, nil
}

func isUnsafeSystemDeliveryHost(host string) bool {
	host = strings.TrimSuffix(strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]"), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return isUnsafeSystemDeliveryIP(net.IP(address.AsSlice()))
	}
	return false
}

func isUnsafeSystemDeliveryIP(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	address = address.Unmap()
	if address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() || address.IsMulticast() || address.IsUnspecified() {
		return true
	}
	return netip.MustParsePrefix("100.64.0.0/10").Contains(address)
}

func newUnsafeSystemDeliveryTargetError(reason string) error {
	return fmt.Errorf("%w: %s", ErrUnsafeSystemDeliveryTarget, reason)
}
