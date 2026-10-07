// Package funcststest runs a stand-in for Aliyun's STS over TLS: it checks the signature like the
// real one, answers AssumeRole with a credential, and can be told to refuse or fail.
package funcststest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"hexlm/internal/funcsts"
)

// STS is the stand-in. Secret is the AccessKey Secret it expects requests signed with.
type STS struct {
	Server *httptest.Server
	Secret string

	mu sync.Mutex
	// Calls are the AssumeRole requests it answered or refused, form fields without the signature.
	Calls []map[string]string
	// Refuse, when set, is the Code it refuses every request with.
	Refuse string
	// Down makes it answer 503.
	Down bool
	// Life is how long the credentials it hands out last; 15 minutes when zero.
	Life time.Duration
	now  func() time.Time
}

// New starts the stand-in; the test closes it at cleanup.
func New(t testing.TB, secret string) *STS {
	t.Helper()
	sts := &STS{Secret: secret, now: time.Now}
	sts.Server = httptest.NewTLSServer(http.HandlerFunc(sts.serve))
	t.Cleanup(sts.Server.Close)
	return sts
}

// Client is an STS client pointed at the stand-in.
func (s *STS) Client() *funcsts.Client {
	return funcsts.NewClient(s.Server.Client()).WithEndpoint(s.Server.URL)
}

// CallCount is how many requests reached it.
func (s *STS) CallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.Calls)
}

// Set changes how it answers.
func (s *STS) Set(refuse string, down bool) {
	s.mu.Lock()
	s.Refuse, s.Down = refuse, down
	s.mu.Unlock()
}

func (s *STS) serve(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	form := map[string]string{}
	for key := range r.PostForm {
		form[key] = r.PostForm.Get(key)
	}
	signature := form["Signature"]
	delete(form, "Signature")
	s.mu.Lock()
	s.Calls = append(s.Calls, form)
	refuse, down, life := s.Refuse, s.Down, s.Life
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case down:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case signature != funcsts.Sign(http.MethodPost, form, s.Secret):
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"Code": "SignatureDoesNotMatch", "Message": "The request signature does not conform to Aliyun standards."})
		return
	case refuse != "":
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"Code": refuse, "Message": "You are not authorized to do this action."})
		return
	}
	if life == 0 {
		life = 15 * time.Minute
	}
	n := len(s.Calls)
	_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": fmt.Sprintf("req-%d", n), "Credentials": map[string]string{
		"AccessKeyId": fmt.Sprintf("STS.key-%d", n), "AccessKeySecret": fmt.Sprintf("tmp-secret-%d", n),
		"SecurityToken": fmt.Sprintf("token-%d", n), "Expiration": s.now().Add(life).UTC().Format(time.RFC3339),
	}})
}
