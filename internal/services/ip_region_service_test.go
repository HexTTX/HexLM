package services

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseRegionKeepsCarrierISP(t *testing.T) {
	result := parseRegion("中国|0|广西壮族自治区|玉林市|电信")

	require.Equal(t, "中国", result.Country)
	require.Equal(t, "广西壮族自治区", result.Province)
	require.Equal(t, "玉林市", result.City)
	require.Equal(t, "电信", result.ISP)
}

func TestFormatIPDisplayMetadataUsesCompactDomesticLocationAndCarrier(t *testing.T) {
	result := formatIPDisplayMetadata(IPRegionResult{
		Country:  "中国",
		Province: "广西壮族自治区",
		City:     "玉林市",
		ISP:      "中国电信",
	})

	require.Equal(t, "广西玉林", result.Location)
	require.Equal(t, "中国电信", result.Carrier)
}

func TestFormatIPDisplayMetadataHidesForeignAndUnknownRegions(t *testing.T) {
	require.Equal(t, IPDisplayMetadata{Location: "未知地区"}, formatIPDisplayMetadata(IPRegionResult{}))
	require.Equal(t, IPDisplayMetadata{Location: "未知地区"}, formatIPDisplayMetadata(IPRegionResult{
		Country:  "美国",
		Province: "加利福尼亚州",
		City:     "洛杉矶",
		ISP:      "Google",
	}))
}
