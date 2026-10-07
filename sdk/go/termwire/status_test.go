package termwire

import (
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

// contractCodes is the status code table of the terminal protocol contract.
// The enum in term.proto must hold exactly these values.
var contractCodes = []int32{
	0,
	1, 2, 3, 4, 5, 6, 7,
	20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36,
	40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59,
	60, 61, 62, 63, 64, 65, 66, 67,
	255,
}

func TestStatusEnumMatchesContract(t *testing.T) {
	if len(termv1.Status_name) != len(contractCodes) {
		t.Fatalf("enum has %d values, contract has %d", len(termv1.Status_name), len(contractCodes))
	}
	for _, code := range contractCodes {
		if _, ok := termv1.Status_name[code]; !ok {
			t.Errorf("contract code %d is missing from the enum", code)
		}
	}
}

func TestCategoryOf(t *testing.T) {
	cases := map[termv1.Status]Category{
		0:   CategorySuccess,
		1:   CategoryFrameProtocol,
		19:  CategoryFrameProtocol,
		20:  CategoryAuthSession,
		36:  CategoryAuthSession,
		39:  CategoryAuthSession,
		40:  CategoryBizLogic,
		59:  CategoryBizLogic,
		60:  CategoryRateRisk,
		79:  CategoryRateRisk,
		80:  CategoryInternalError,
		254: CategoryInternalError,
		255: CategoryInternalError,
		-1:  CategoryInternalError,
	}
	for s, want := range cases {
		if got := CategoryOf(s); got != want {
			t.Errorf("CategoryOf(%d) = %d, want %d", s, got, want)
		}
	}
}
