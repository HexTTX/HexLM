package funcsts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSignFollowsTheDocumentedExample(t *testing.T) {
	// Aliyun's documentation signs this request to OLeaidS1JvxuMvnyHOwuJ+uX5qY=.
	params := map[string]string{
		"AccessKeyId": "testid", "Action": "DescribeRegions", "Format": "XML", "SignatureMethod": "HMAC-SHA1",
		"SignatureNonce": "3ee8c1b8-83d3-44af-a94f-4e0ad82fd6cf", "SignatureVersion": "1.0",
		"Timestamp": "2016-02-23T12:46:24Z", "Version": "2014-05-26",
	}
	require.Equal(t, "OLeaidS1JvxuMvnyHOwuJ+uX5qY=", Sign(http.MethodGet, params, "testsecret"))
}

// fakeSTS checks the signature like Aliyun does and answers with the handler's choice.
func fakeSTS(t *testing.T, answer func(w http.ResponseWriter, form map[string]string)) *httptest.Server {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		form := map[string]string{}
		for key := range r.PostForm {
			form[key] = r.PostForm.Get(key)
		}
		signature := form["Signature"]
		delete(form, "Signature")
		if signature != Sign(http.MethodPost, form, "s3cret") {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"Code": "SignatureDoesNotMatch", "Message": "bad signature"})
			return
		}
		answer(w, form)
	}))
	t.Cleanup(server.Close)
	return server
}

func request(secret string) Request {
	return Request{
		KeyID: "LTAI5tTest", Secret: secret, RoleArn: "acs:ram::1234567890:role/hexlm-fc", SessionName: "hexlm-render",
		Policy: InvokePolicy("cn-hangzhou", "1234567890", "render-pdf"), Duration: 15 * time.Minute,
	}
}

func TestAssumeRoleReturnsTheCredential(t *testing.T) {
	expires := time.Date(2026, 10, 7, 8, 15, 0, 0, time.UTC)
	var seen map[string]string
	server := fakeSTS(t, func(w http.ResponseWriter, form map[string]string) {
		seen = form
		_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r1", "Credentials": map[string]string{
			"AccessKeyId": "STS.abc", "AccessKeySecret": "tmp-secret", "SecurityToken": "token", "Expiration": expires.Format(time.RFC3339),
		}})
	})
	client := NewClient(server.Client()).WithEndpoint(server.URL)
	credential, err := client.AssumeRole(context.Background(), request("s3cret"))
	require.NoError(t, err)
	require.Equal(t, &Credential{AccessKeyID: "STS.abc", AccessKeySecret: "tmp-secret", SecurityToken: "token", Expiration: expires}, credential)
	require.Equal(t, "AssumeRole", seen["Action"])
	require.Equal(t, "900", seen["DurationSeconds"])
	require.Equal(t, "hexlm-render", seen["RoleSessionName"])
	var policy struct {
		Statement []struct {
			Action   []string
			Resource []string
		}
	}
	require.NoError(t, json.Unmarshal([]byte(seen["Policy"]), &policy))
	require.Equal(t, []string{"fc:InvokeFunction"}, policy.Statement[0].Action)
	require.Equal(t, "acs:fc:cn-hangzhou:1234567890:functions/render-pdf", policy.Statement[0].Resource[0])
}

func TestAssumeRoleTellsARefusalFromAnOutage(t *testing.T) {
	refusing := fakeSTS(t, func(w http.ResponseWriter, _ map[string]string) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"Code": "NoPermission", "Message": "You are not authorized to do this action."})
	})
	_, err := NewClient(refusing.Client()).WithEndpoint(refusing.URL).AssumeRole(context.Background(), request("s3cret"))
	var refused *RefusedError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "NoPermission", refused.Code)

	// A wrong secret fails the signature, which STS refuses like any other request.
	_, err = NewClient(refusing.Client()).WithEndpoint(refusing.URL).AssumeRole(context.Background(), request("wrong"))
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "SignatureDoesNotMatch", refused.Code)

	failing := fakeSTS(t, func(w http.ResponseWriter, _ map[string]string) { w.WriteHeader(http.StatusServiceUnavailable) })
	_, err = NewClient(failing.Client()).WithEndpoint(failing.URL).AssumeRole(context.Background(), request("s3cret"))
	require.ErrorIs(t, err, ErrUnreachable)

	gone := fakeSTS(t, func(http.ResponseWriter, map[string]string) {})
	url, httpClient := gone.URL, gone.Client()
	gone.Close()
	_, err = NewClient(httpClient).WithEndpoint(url).AssumeRole(context.Background(), request("s3cret"))
	require.ErrorIs(t, err, ErrUnreachable)
	require.False(t, errors.As(err, &refused))
}
