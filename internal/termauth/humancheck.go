package termauth

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"hexlm/internal/kit"

	"github.com/mojocn/base64Captcha"
)

// humanCheckTTL is how long a question of the human check can be answered.
const humanCheckTTL = 5 * time.Minute

// errHumanCheckDown reports that questions cannot be kept, so none can be asked or answered.
var errHumanCheckDown = errors.New("human check store unavailable")

// HumanCheck asks and checks the questions a code request must answer before a code is sent.
type HumanCheck interface {
	// Ask draws a new question and returns its ID and its picture as PNG.
	Ask(ctx context.Context) (id string, image []byte, err error)
	// Check answers proof, written "<id>:<answer>". A question takes one answer, right or wrong.
	Check(ctx context.Context, proof string) (bool, error)
}

// imageHumanCheck is the platform's own picture check: four characters drawn on noise, the
// answer compared case-insensitively. Only a keyed digest of the answer is kept, in the cache.
type imageHumanCheck struct {
	cache func() Cache
}

// NewImageHumanCheck returns the picture check keeping its questions in the cache that cache
// returns. The web store asks the same questions as terminals do.
func NewImageHumanCheck(cache func() Cache) HumanCheck {
	return imageHumanCheck{cache: cache}
}

func humanDriver() *base64Captcha.DriverString {
	return &base64Captcha.DriverString{
		Height: 48, Width: 160, NoiseCount: 0, ShowLineOptions: 2, Length: 4,
		Source: "ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789",
	}
}

func humanAnswerDigest(id, answer string) (string, error) {
	return kit.OpDigest([]byte("human-check\x00"), []byte(id), []byte("\x00"), []byte(strings.ToLower(strings.TrimSpace(answer))))
}

func (h imageHumanCheck) Ask(ctx context.Context) (string, []byte, error) {
	cache := h.cache()
	if cache == nil {
		return "", nil, errHumanCheckDown
	}
	driver := humanDriver()
	id, question, answer := driver.GenerateIdQuestionAnswer()
	item, err := driver.DrawCaptcha(question)
	if err != nil {
		return "", nil, err
	}
	var image bytes.Buffer
	if _, err := item.WriteTo(&image); err != nil {
		return "", nil, err
	}
	digest, err := humanAnswerDigest(id, answer)
	if err != nil {
		return "", nil, err
	}
	if err := cache.Set(ctx, "term:human:"+id, digest, humanCheckTTL); err != nil {
		return "", nil, errHumanCheckDown
	}
	return id, image.Bytes(), nil
}

func (h imageHumanCheck) Check(ctx context.Context, proof string) (bool, error) {
	id, answer, ok := strings.Cut(strings.TrimSpace(proof), ":")
	if !ok || id == "" || strings.TrimSpace(answer) == "" {
		return false, nil
	}
	cache := h.cache()
	if cache == nil {
		return false, errHumanCheckDown
	}
	var stored string
	if err := cache.Get(ctx, "term:human:"+id, &stored); err != nil {
		if kit.IsCacheMiss(err) {
			return false, nil
		}
		return false, errHumanCheckDown
	}
	// The first answer spends the question, so a wrong one cannot be followed by another guess.
	first, err := cache.SetNX(ctx, "term:human:used:"+id, "1", humanCheckTTL)
	if err != nil {
		return false, errHumanCheckDown
	}
	_ = cache.Delete(ctx, "term:human:"+id)
	if !first {
		return false, nil
	}
	digest, err := humanAnswerDigest(id, answer)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(digest), []byte(stored)) == 1, nil
}
