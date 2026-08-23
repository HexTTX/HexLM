/******************************************************************************
 *  File: internal/kit/errors_concurrency_test.go
 *  Description: Unit tests for errors_concurrency module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppErrorFluentHelpersDoNotMutateSharedErrors(t *testing.T) {
	original := ErrSystemError
	derived := original.WithReason("request-specific")

	require.NotSame(t, original, derived)
	require.Empty(t, original.Reason)
	require.Equal(t, "request-specific", derived.Reason)

	withMessage := original.WithMessage("custom")
	require.NotSame(t, original, withMessage)
	require.Equal(t, GetErrorMessage(CodeSystemError), original.Message)

	withCause := original.WithError(assertErr{})
	require.NotSame(t, original, withCause)
	require.Nil(t, original.Err)
}

func TestErrorMessagesCanBeReadAndUpdatedConcurrently(t *testing.T) {
	const code = ErrorCode(9999)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			SetErrorMessage(code, "message")
			_ = GetErrorMessage(code)
			_ = NewAppError(code, nil)
		}(i)
	}
	wg.Wait()
	require.Equal(t, "message", GetErrorMessage(code))
}

type assertErr struct{}

func (assertErr) Error() string { return "cause" }
