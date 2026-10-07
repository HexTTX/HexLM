package termwire

import termv1 "github.com/HexTTX/HexLM/sdk/go/termv1"

// Category is the range a status code falls in. A client that meets a code it
// does not know handles it as the generic failure of its range.
type Category uint8

// Status categories. The reserved range 80-254 has no category of its own: a
// code nobody can place is handled as the internal error.
const (
	CategorySuccess Category = iota
	CategoryFrameProtocol
	CategoryAuthSession
	CategoryBizLogic
	CategoryRateRisk
	CategoryInternalError
)

// CategoryOf returns the range of a status code.
func CategoryOf(s termv1.Status) Category {
	switch {
	case s == termv1.Status_STATUS_SUCCESS:
		return CategorySuccess
	case s >= 1 && s <= 19:
		return CategoryFrameProtocol
	case s >= 20 && s <= 39:
		return CategoryAuthSession
	case s >= 40 && s <= 59:
		return CategoryBizLogic
	case s >= 60 && s <= 79:
		return CategoryRateRisk
	default:
		return CategoryInternalError
	}
}
