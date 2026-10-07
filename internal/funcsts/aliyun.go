// Package funcsts trades a cloud vendor account for temporary credentials limited to one cloud
// function. Only Aliyun is built: AssumeRole on its fixed STS endpoint, signed by hand with the
// RPC signature (HMAC-SHA1 over the sorted, percent-encoded query) instead of pulling in an SDK.
package funcsts

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- Aliyun's RPC signature is defined as HMAC-SHA1
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AliyunEndpoint is Aliyun's STS endpoint. It is fixed, never configured by an owner.
const AliyunEndpoint = "https://sts.aliyuncs.com" // #nosec G101 -- a public endpoint address

const maxAnswer = 64 << 10

// ErrUnreachable means STS could not be reached or failed on its side.
var ErrUnreachable = errors.New("vendor STS unreachable")

// RefusedError is STS answering no, with its own code and message, which the console shows the
// owner as they are.
type RefusedError struct {
	Code    string
	Message string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("vendor STS refused: %s %s", e.Code, e.Message)
}

// Credential is what the client calls the function with.
type Credential struct {
	AccessKeyID     string
	AccessKeySecret string
	SecurityToken   string
	Expiration      time.Time
}

// Request is one AssumeRole: the account to sign in as, the role, a session name, an optional
// inline policy narrowing the role, and the life of the credential.
type Request struct {
	KeyID       string
	Secret      string
	RoleArn     string
	SessionName string
	Policy      string
	Duration    time.Duration
}

// Client calls STS through the given HTTP client.
//
// Concurrency: Safe for concurrent use.
type Client struct {
	http     *http.Client
	endpoint string
	now      func() time.Time
	nonce    func() string
}

// NewClient builds a client of Aliyun's STS.
func NewClient(httpClient *http.Client) *Client {
	return &Client{http: httpClient, endpoint: AliyunEndpoint, now: time.Now, nonce: randomNonce}
}

// WithEndpoint points the client somewhere else, for tests.
func (c *Client) WithEndpoint(endpoint string) *Client {
	c.endpoint = endpoint
	return c
}

func randomNonce() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// percentEncode is the encoding of Aliyun's RPC signature: RFC 3986 unreserved characters stay,
// everything else is %XX, spaces included.
func percentEncode(value string) string {
	encoded := url.QueryEscape(value)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")
	return strings.ReplaceAll(encoded, "%7E", "~")
}

// Sign returns the signature of an RPC request: HMAC-SHA1 with the secret and "&" over the method,
// the encoded "/" and the encoded, sorted query.
func Sign(method string, params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, percentEncode(key)+"="+percentEncode(params[key]))
	}
	toSign := method + "&" + percentEncode("/") + "&" + percentEncode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(toSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// AssumeRole trades the account for a credential of the role.
func (c *Client) AssumeRole(ctx context.Context, req Request) (*Credential, error) {
	params := map[string]string{
		"Action": "AssumeRole", "Version": "2015-04-01", "Format": "JSON",
		"AccessKeyId": req.KeyID, "SignatureMethod": "HMAC-SHA1", "SignatureVersion": "1.0",
		"SignatureNonce": c.nonce(), "Timestamp": c.now().UTC().Format("2006-01-02T15:04:05Z"),
		"RoleArn": req.RoleArn, "RoleSessionName": req.SessionName,
		"DurationSeconds": strconv.Itoa(int(req.Duration / time.Second)),
	}
	if req.Policy != "" {
		params["Policy"] = req.Policy
	}
	params["Signature"] = Sign(http.MethodPost, params, req.Secret)
	form := url.Values{}
	for key, value := range params {
		form.Set(key, value)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	var answer struct {
		Code        string `json:"Code"`
		Message     string `json:"Message"`
		Credentials struct {
			AccessKeyID     string `json:"AccessKeyId"`
			AccessKeySecret string `json:"AccessKeySecret"`
			SecurityToken   string `json:"SecurityToken"`
			Expiration      string `json:"Expiration"`
		} `json:"Credentials"`
	}
	decodeErr := json.Unmarshal(body, &answer)
	if response.StatusCode >= 500 && answer.Code == "" {
		return nil, fmt.Errorf("%w: HTTP %d", ErrUnreachable, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK || answer.Code != "" {
		if answer.Code == "" {
			answer.Code = "HTTP" + strconv.Itoa(response.StatusCode)
		}
		return nil, &RefusedError{Code: answer.Code, Message: answer.Message}
	}
	if decodeErr != nil || answer.Credentials.AccessKeyID == "" || answer.Credentials.SecurityToken == "" {
		return nil, &RefusedError{Code: "UnreadableAnswer", Message: "STS answered without a credential"}
	}
	expiration, err := time.Parse(time.RFC3339, answer.Credentials.Expiration)
	if err != nil {
		return nil, &RefusedError{Code: "UnreadableAnswer", Message: "STS answered an unreadable expiration"}
	}
	return &Credential{
		AccessKeyID: answer.Credentials.AccessKeyID, AccessKeySecret: answer.Credentials.AccessKeySecret,
		SecurityToken: answer.Credentials.SecurityToken, Expiration: expiration,
	}, nil
}

// InvokePolicy is the inline policy that narrows a role to invoking one function.
func InvokePolicy(region, accountID, functionName string) string {
	resource := fmt.Sprintf("acs:fc:%s:%s:functions/%s", region, accountID, functionName)
	policy, _ := json.Marshal(map[string]any{
		"Version": "1",
		"Statement": []map[string]any{{
			"Effect": "Allow", "Action": []string{"fc:InvokeFunction"}, "Resource": []string{resource, resource + "/*"},
		}},
	})
	return string(policy)
}
