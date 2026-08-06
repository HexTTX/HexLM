package services

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

type IPRegionResult struct {
	Country     string
	Province    string
	City        string
	ISP         string
	CountryCode string
}

type IPDisplayMetadata struct {
	Location string `json:"location"`
	Carrier  string `json:"carrier"`
}

type IPRegionService struct {
	contentBuff []byte
	pool        sync.Pool
}

var (
	ipRegionInstance *IPRegionService
	ipRegionOnce     sync.Once
)

func InitIPRegionService() error {
	var initErr error
	ipRegionOnce.Do(func() {
		xdbPath := config.ResolveAssetPath("ip2region.xdb")
		data, err := os.ReadFile(xdbPath) // #nosec G304 -- asset path is resolved under the configured application directory
		if err != nil {
			initErr = fmt.Errorf("read ip2region xdb: %w", err)
			return
		}

		svc := &IPRegionService{contentBuff: data}
		svc.pool = sync.Pool{
			New: func() any {
				s, _ := xdb.NewWithBuffer(xdb.IPv4, svc.contentBuff)
				return s
			},
		}

		ipRegionInstance = svc
		kit.SugaredLogger.Infof("[IP解析] ip2region 加载完成, 数据大小: %.2f MB", float64(len(data))/1024/1024)
	})
	return initErr
}

func GetIPRegionService() *IPRegionService {
	return ipRegionInstance
}

// Resolve parses an IP address and returns region info.
// Result format from current ip2region data: "Country|Province|City|ISP|ISO-alpha2"
func (s *IPRegionService) Resolve(ip string) IPRegionResult {
	if s == nil {
		return IPRegionResult{}
	}

	searcher := s.pool.Get().(*xdb.Searcher)
	defer s.pool.Put(searcher)

	region, err := searcher.Search(ip)
	if err != nil {
		return IPRegionResult{}
	}

	return parseRegion(region)
}

func parseRegion(region string) IPRegionResult {
	// format: "中国|广东省|深圳市|电信|CN"
	parts := strings.SplitN(region, "|", 5)
	if len(parts) < 4 {
		return IPRegionResult{}
	}

	result := IPRegionResult{
		Country:  parts[0],
		Province: parts[1],
		City:     parts[2],
		ISP:      parts[3],
	}
	if len(parts) >= 5 {
		result.CountryCode = parts[4]
	}

	if result.Country == "0" {
		result.Country = ""
	}
	if result.Province == "0" {
		result.Province = ""
	}
	if result.City == "0" {
		result.City = ""
	}
	if result.ISP == "0" {
		result.ISP = ""
	}
	if result.CountryCode == "0" {
		result.CountryCode = ""
	}

	return result
}

func ResolveIPDisplayMetadata(ip string) IPDisplayMetadata {
	parsedIP := net.ParseIP(strings.TrimSpace(ip))
	if parsedIP == nil {
		return IPDisplayMetadata{Location: "未知地区"}
	}
	if parsedIP.IsLoopback() || parsedIP.IsPrivate() || parsedIP.IsLinkLocalUnicast() {
		return IPDisplayMetadata{Location: "内网地址"}
	}

	svc := GetIPRegionService()
	if svc == nil {
		return IPDisplayMetadata{Location: "未知地区"}
	}
	return formatIPDisplayMetadata(svc.Resolve(parsedIP.String()))
}

func formatIPDisplayMetadata(region IPRegionResult) IPDisplayMetadata {
	if region.Country != "中国" {
		return IPDisplayMetadata{Location: "未知地区"}
	}

	province := compactChinesePlace(region.Province)
	city := compactChinesePlace(region.City)
	location := province
	if city != "" && city != province {
		location += city
	}
	if location == "" {
		location = "未知地区"
	}

	return IPDisplayMetadata{
		Location: location,
		Carrier:  normalizeIPCarrier(region.ISP),
	}
}

func compactChinesePlace(value string) string {
	value = strings.TrimSpace(value)
	replacements := []string{
		"维吾尔自治区",
		"壮族自治区",
		"回族自治区",
		"特别行政区",
		"自治区",
		"省",
		"市",
		"地区",
		"盟",
	}
	for _, suffix := range replacements {
		value = strings.TrimSuffix(value, suffix)
	}
	return value
}

func normalizeIPCarrier(isp string) string {
	isp = strings.TrimSpace(isp)
	switch {
	case strings.Contains(isp, "电信"):
		return "中国电信"
	case strings.Contains(isp, "移动"):
		return "中国移动"
	case strings.Contains(isp, "联通"):
		return "中国联通"
	case strings.Contains(isp, "广电"):
		return "中国广电"
	default:
		return ""
	}
}
