package services

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseRegionUsesCurrentFiveFieldFormat(t *testing.T) {
	result := parseRegion("中国|广西壮族自治区|玉林市|电信|CN")

	require.Equal(t, "中国", result.Country)
	require.Equal(t, "广西壮族自治区", result.Province)
	require.Equal(t, "玉林市", result.City)
	require.Equal(t, "电信", result.ISP)
	require.Equal(t, "CN", result.CountryCode)
}

func TestParseRegionNormalizesCurrentFormatSentinels(t *testing.T) {
	result := parseRegion("0|0|0|0|0")

	require.Empty(t, result.Country)
	require.Empty(t, result.Province)
	require.Empty(t, result.City)
	require.Empty(t, result.ISP)
	require.Empty(t, result.CountryCode)
}

func TestParseRegionPreservesForeignCurrentFields(t *testing.T) {
	result := parseRegion("United States|California|0|Google LLC|US")

	require.Equal(t, "United States", result.Country)
	require.Equal(t, "California", result.Province)
	require.Empty(t, result.City)
	require.Equal(t, "Google LLC", result.ISP)
	require.Equal(t, "US", result.CountryCode)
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
