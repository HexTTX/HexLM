/******************************************************************************
 *  File: internal/services/system_delivery_target_test.go
 *  Description: Unit tests for system_delivery_target module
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
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDialSystemDeliveryContextDialsValidatedResolvedIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
	}{
		{name: "IPv4", ip: "8.8.8.8"},
		{name: "IPv6", ip: "2001:4860:4860::8888"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalLookupIPAddr := systemDeliveryLookupIPAddr
			originalDialContext := systemDeliveryDialContext
			t.Cleanup(func() {
				systemDeliveryLookupIPAddr = originalLookupIPAddr
				systemDeliveryDialContext = originalDialContext
			})

			resolvedIP := net.ParseIP(tt.ip)
			require.NotNil(t, resolvedIP)
			systemDeliveryLookupIPAddr = func(_ context.Context, host string) ([]net.IPAddr, error) {
				require.Equal(t, "smtp.example.test", host)
				return []net.IPAddr{{IP: resolvedIP}}, nil
			}

			dialError := errors.New("stop after dial address capture")
			var dialedAddress string
			systemDeliveryDialContext = func(_ context.Context, network, address string) (net.Conn, error) {
				require.Equal(t, "tcp", network)
				dialedAddress = address
				return nil, dialError
			}

			_, err := DialSystemDeliveryContext(context.Background(), "tcp", "smtp.example.test:587")
			require.ErrorIs(t, err, dialError)
			require.Equal(t, net.JoinHostPort(tt.ip, "587"), dialedAddress)
			require.NotEqual(t, "smtp.example.test:587", dialedAddress)
		})
	}
}

func TestDialSystemDeliveryContextFallsBackAcrossValidatedResolvedIPs(t *testing.T) {
	originalLookupIPAddr := systemDeliveryLookupIPAddr
	originalDialContext := systemDeliveryDialContext
	t.Cleanup(func() {
		systemDeliveryLookupIPAddr = originalLookupIPAddr
		systemDeliveryDialContext = originalDialContext
	})

	systemDeliveryLookupIPAddr = func(_ context.Context, host string) ([]net.IPAddr, error) {
		require.Equal(t, "smtp.example.test", host)
		return []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("2001:4860:4860::8888")},
		}, nil
	}

	firstDialError := errors.New("first resolved address failed")
	connection, peer := net.Pipe()
	t.Cleanup(func() {
		require.NoError(t, connection.Close())
		require.NoError(t, peer.Close())
	})
	var dialedAddresses []string
	systemDeliveryDialContext = func(_ context.Context, network, address string) (net.Conn, error) {
		require.Equal(t, "tcp", network)
		dialedAddresses = append(dialedAddresses, address)
		if len(dialedAddresses) == 1 {
			return nil, firstDialError
		}
		return connection, nil
	}

	actualConnection, err := DialSystemDeliveryContext(context.Background(), "tcp", "smtp.example.test:587")
	require.NoError(t, err)
	require.Equal(t, connection, actualConnection)
	require.Equal(t, []string{
		"8.8.8.8:587",
		"[2001:4860:4860::8888]:587",
	}, dialedAddresses)
	for _, address := range dialedAddresses {
		require.NotContains(t, address, "smtp.example.test")
	}
}

func TestNewSafeSystemDeliveryHTTPClientDisablesEnvironmentProxy(t *testing.T) {
	client := NewSafeSystemDeliveryHTTPClient()

	wrappedTransport, ok := client.Transport.(systemDeliveryRoundTripper)
	require.True(t, ok)
	transport, ok := wrappedTransport.base.(*http.Transport)
	require.True(t, ok)
	require.Nil(t, transport.Proxy)
}

func TestValidateSystemDeliverySMTPHostRejectsLocalhostDNSRootDot(t *testing.T) {
	err := ValidateSystemDeliverySMTPHost("localhost.")
	require.ErrorIs(t, err, ErrUnsafeSystemDeliveryTarget)
}

func TestValidateSystemDeliveryHTTPSURLRejectsUnsafeHostsWithDNSRootDot(t *testing.T) {
	for _, rawURL := range []string{
		"https://localhost./",
		"https://127.0.0.1./",
	} {
		t.Run(rawURL, func(t *testing.T) {
			_, err := validateSystemDeliveryHTTPSURL(rawURL)
			require.ErrorIs(t, err, ErrUnsafeSystemDeliveryTarget)
		})
	}
}

func TestNewSafeSystemWebhookHTTPClientDisablesEnvironmentProxy(t *testing.T) {
	client := newSafeSystemWebhookHTTPClient()
	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	require.Nil(t, transport.Proxy)
}

func TestDialSystemWebhookContextDialsValidatedResolvedIP(t *testing.T) {
	originalLookup := systemWebhookLookupIPAddr
	originalDial := systemWebhookDialContext
	t.Cleanup(func() {
		systemWebhookLookupIPAddr = originalLookup
		systemWebhookDialContext = originalDial
	})

	systemWebhookLookupIPAddr = func(_ context.Context, host string) ([]net.IPAddr, error) {
		require.Equal(t, "webhook.example.test", host)
		return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
	}
	dialError := errors.New("stop after address capture")
	var dialedAddress string
	systemWebhookDialContext = func(_ context.Context, network, address string) (net.Conn, error) {
		require.Equal(t, "tcp", network)
		dialedAddress = address
		return nil, dialError
	}

	_, err := dialSystemWebhookContext(context.Background(), "tcp", "webhook.example.test:443")
	require.ErrorIs(t, err, dialError)
	require.Equal(t, "8.8.8.8:443", dialedAddress)
}
