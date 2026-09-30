package termauth

import (
	"bytes"
	"context"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func TestPictureCheckDrawsAPNGAndTakesOneAnswer(t *testing.T) {
	cache := kit.NewCacheManager(kit.NewMemoryCache(), nil)
	check := imageHumanCheck{cache: func() Cache { return cache }}
	ctx := context.Background()

	id, image, err := check.Ask(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, id)
	require.True(t, bytes.HasPrefix(image, []byte("\x89PNG")), "the question is a PNG")

	// Plant a known answer: only its digest is ever stored.
	digest, err := humanAnswerDigest("known", "AbC7")
	require.NoError(t, err)
	require.NoError(t, cache.Set(ctx, "term:human:known", digest, time.Minute))
	ok, err := check.Check(ctx, "known:abc7")
	require.NoError(t, err)
	require.True(t, ok, "answers compare without case")
	ok, err = check.Check(ctx, "known:abc7")
	require.NoError(t, err)
	require.False(t, ok, "a question takes one answer")

	require.NoError(t, cache.Set(ctx, "term:human:guess", digest, time.Minute))
	ok, err = check.Check(ctx, "guess:wrong")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = check.Check(ctx, "guess:abc7")
	require.NoError(t, err)
	require.False(t, ok, "a wrong answer spends the question too")

	for _, proof := range []string{"", "no-colon", "known:", ":abc7", id + ":"} {
		ok, err := check.Check(ctx, proof)
		require.NoError(t, err, proof)
		require.False(t, ok, proof)
	}
}

func TestPictureCheckReportsAMissingCache(t *testing.T) {
	check := imageHumanCheck{cache: func() Cache { return nil }}
	_, _, err := check.Ask(context.Background())
	require.ErrorIs(t, err, errHumanCheckDown)
	_, err = check.Check(context.Background(), "a:b")
	require.ErrorIs(t, err, errHumanCheckDown)
}
