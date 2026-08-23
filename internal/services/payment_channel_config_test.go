/******************************************************************************
 *  File: internal/services/payment_channel_config_test.go
 *  Description: Unit tests for payment_channel_config module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMaskPaymentChannelConfigUsesExactSecretFields(t *testing.T) {
	masked := MaskPaymentChannelConfig(`{"api_key":"api-secret","private_key":"private-secret","certificate":"cert-secret","monkey":"monkey-value","tokenized_amount":"tokenized-value","private_mode":"private-mode","merchant_id":"merchant-id"}`)

	var config map[string]string
	require.NoError(t, json.Unmarshal([]byte(masked), &config))
	require.Equal(t, maskSecretValue("api-secret"), config["api_key"])
	require.Equal(t, maskSecretValue("private-secret"), config["private_key"])
	require.Equal(t, maskSecretValue("cert-secret"), config["certificate"])
	require.Equal(t, "monkey-value", config["monkey"])
	require.Equal(t, "tokenized-value", config["tokenized_amount"])
	require.Equal(t, "private-mode", config["private_mode"])
	require.Equal(t, "merchant-id", config["merchant_id"])
}

func TestMaskPaymentChannelConfigMasksNestedAndAliasedCredentialFields(t *testing.T) {
	masked := MaskPaymentChannelConfig(`{"credentials":{"api_key":"nested-api","access_token":"nested-token"},"credential_sets":[{"wechat_api_key":"wechat-api","alipay_private_key":"alipay-private","unionpay_md5_key":"unionpay-md5","serial_no":"serial"}],"platform_certs":[{"certificate":"platform-cert","serial_no":"platform-serial"}]}`)

	var config map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(masked), &config))
	require.Equal(t, maskSecretValue("nested-api"), config["credentials"].(map[string]interface{})["api_key"])
	require.Equal(t, maskSecretValue("nested-token"), config["credentials"].(map[string]interface{})["access_token"])
	credentialSet := config["credential_sets"].([]interface{})[0].(map[string]interface{})
	require.Equal(t, maskSecretValue("wechat-api"), credentialSet["wechat_api_key"])
	require.Equal(t, maskSecretValue("alipay-private"), credentialSet["alipay_private_key"])
	require.Equal(t, maskSecretValue("unionpay-md5"), credentialSet["unionpay_md5_key"])
	require.Equal(t, "serial", credentialSet["serial_no"])
	platformCert := config["platform_certs"].([]interface{})[0].(map[string]interface{})
	require.Equal(t, maskSecretValue("platform-cert"), platformCert["certificate"])
	require.Equal(t, "platform-serial", platformCert["serial_no"])
}

func TestMaskPaymentChannelConfigMasksNonStringSecrets(t *testing.T) {
	masked := MaskPaymentChannelConfig(`{"api_key":12345,"password":true,"credentials":{"private_key":{"value":"secret"}}}`)
	var config map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(masked), &config))
	require.NotEqual(t, float64(12345), config["api_key"])
	require.NotEqual(t, true, config["password"])
	credentials := config["credentials"].(map[string]interface{})
	require.NotEqual(t, map[string]interface{}{"value": "secret"}, credentials["private_key"])
}

func TestMergePaymentChannelConfigTreatsOnlyKnownSecretsAsMasked(t *testing.T) {
	current := `{"api_key":"api-original","monkey":"monkey-original","private_mode":"mode-original","legacy":"preserve"}`
	incoming := `{"api_key":"ap****al","monkey":"mo****al","private_mode":"pr****al"}`

	merged := mergePaymentChannelConfig(current, incoming)
	var config map[string]string
	require.NoError(t, json.Unmarshal([]byte(merged), &config))
	require.Equal(t, "api-original", config["api_key"])
	require.Equal(t, "mo****al", config["monkey"])
	require.Equal(t, "pr****al", config["private_mode"])
	require.Equal(t, "preserve", config["legacy"])
}
