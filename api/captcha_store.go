package api

import (
	"time"

	"hexlm/database/core"
)

// loginCaptchaTTL matches the cookie that carries the captcha id.
const loginCaptchaTTL = 5 * time.Minute

// sharedCaptchaStore keeps admin login captchas in the shared cache, so a captcha drawn on one
// instance can be answered on another. A captcha that cannot be read fails, like a wrong answer.
type sharedCaptchaStore struct{}

func loginCaptchaKey(id string) string {
	return "login:captcha:" + id
}

func (sharedCaptchaStore) Set(id, value string) error {
	return core.CacheSet(loginCaptchaKey(id), value, loginCaptchaTTL)
}

func (sharedCaptchaStore) Get(id string, clear bool) string {
	var value string
	if err := core.CacheGet(loginCaptchaKey(id), &value); err != nil {
		return ""
	}
	if clear {
		_ = core.CacheDelete(loginCaptchaKey(id))
	}
	return value
}

func (s sharedCaptchaStore) Verify(id, answer string, clear bool) bool {
	value := s.Get(id, clear)
	return value != "" && value == answer
}
