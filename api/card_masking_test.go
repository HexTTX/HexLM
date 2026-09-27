/******************************************************************************
 *  File: api/card_masking_test.go
 *  Description: Unit tests for card_masking
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import "testing"

func TestMaskCardCodeHandlesShortValues(t *testing.T) {
	cases := map[string]string{
		"":     "****",
		"A":    "****",
		"AB":   "****",
		"ABC":  "****",
		"ABCD": "ABCD****",
	}
	for input, expected := range cases {
		if actual := maskCardCode(input); actual != expected {
			t.Errorf("maskCardCode(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestCardListMaskHandlesShortValues(t *testing.T) {
	cases := map[string]string{
		"":     "****",
		"A":    "****",
		"AB":   "AB****",
		"ABC":  "AB****",
		"ABCD": "AB****",
	}
	for input, expected := range cases {
		if actual := maskCardListCode(input); actual != expected {
			t.Errorf("card list mask(%q) = %q, want %q", input, actual, expected)
		}
	}
}
