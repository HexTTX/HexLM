/******************************************************************************
 *  File: internal/services/ip_region_service.go
 *  Description: Business service for service, providing IPRegionResult and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/lionsoul2014/ip2region/binding/golang/service"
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

const ipRegionSearcherCount = 20

type ipRegionLookup interface {
	Search(ip any) (string, error)
	Close()
}

type ipRegionConfigFactory func(cachePolicy int, xdbPath string, searchers int) (*service.Config, error)

type ipRegionLookupFactory func(v4Config, v6Config *service.Config) (ipRegionLookup, error)

type ipRegionServiceBuilder struct {
	newV4Config ipRegionConfigFactory
	newV6Config ipRegionConfigFactory
	newLookup   ipRegionLookupFactory
}

type IPRegionService struct {
	mu     sync.RWMutex
	lookup ipRegionLookup
}

type ipRegionBuilder func() (*IPRegionService, error)

type ipRegionRegistry struct {
	mu      sync.RWMutex
	service *IPRegionService
	build   ipRegionBuilder
}

var defaultIPRegionServiceBuilder = ipRegionServiceBuilder{
	newV4Config: service.NewV4Config,
	newV6Config: service.NewV6Config,
	newLookup: func(v4Config, v6Config *service.Config) (ipRegionLookup, error) {
		return service.NewIp2Region(v4Config, v6Config)
	},
}

var ipRegionServices = newIPRegionRegistry(newDefaultIPRegionService)

func newIPRegionRegistry(build ipRegionBuilder) *ipRegionRegistry {
	return &ipRegionRegistry{build: build}
}

func (r *ipRegionRegistry) Init() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.service != nil {
		return nil
	}

	service, err := r.build()
	if service != nil {
		r.service = service
	}
	return err
}

func (r *ipRegionRegistry) Get() *IPRegionService {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.service
}

func (r *ipRegionRegistry) Close() {
	r.mu.Lock()
	service := r.service
	r.service = nil
	r.mu.Unlock()

	if service != nil {
		service.Close()
	}
}

func newDefaultIPRegionService() (*IPRegionService, error) {
	return defaultIPRegionServiceBuilder.build(
		config.ResolveAssetPath("ip2region.xdb"),
		config.ResolveAssetPath("ip2region_v6.xdb"),
	)
}

func (b ipRegionServiceBuilder) build(v4Path, v6Path string) (*IPRegionService, error) {
	var initErrors []error

	v4Config, err := b.newV4Config(service.VIndexCache, v4Path, ipRegionSearcherCount)
	if err != nil {
		initErrors = append(initErrors, fmt.Errorf("load IPv4 ip2region asset %q: %w", v4Path, err))
	}

	v6Config, err := b.newV6Config(service.VIndexCache, v6Path, ipRegionSearcherCount)
	if err != nil {
		initErrors = append(initErrors, fmt.Errorf("load IPv6 ip2region asset %q: %w", v6Path, err))
	}

	if v4Config == nil && v6Config == nil {
		if len(initErrors) == 0 {
			initErrors = append(initErrors, errors.New("no ip2region database configuration is available"))
		}
		return nil, errors.Join(initErrors...)
	}

	lookup, err := b.newLookup(v4Config, v6Config)
	if err != nil {
		initErrors = append(initErrors, fmt.Errorf("create ip2region search service: %w", err))
		return nil, errors.Join(initErrors...)
	}

	return newIPRegionService(lookup), errors.Join(initErrors...)
}

func newIPRegionService(lookup ipRegionLookup) *IPRegionService {
	return &IPRegionService{lookup: lookup}
}

func InitIPRegionService() error {
	err := ipRegionServices.Init()
	if err != nil && ipRegionServices.Get() != nil {
		kit.SugaredLogger.Warnf("[IP解析] ip2region 部分数据库不可用: %v", err)
		return nil
	}
	return err
}

func GetIPRegionService() *IPRegionService {
	return ipRegionServices.Get()
}

func CloseIPRegionService() {
	ipRegionServices.Close()
}

// Resolve parses an IP address and returns region info.
// Result format from current ip2region data: "Country|Province|City|ISP|ISO-alpha2"
func (s *IPRegionService) Resolve(ip string) IPRegionResult {
	if s == nil {
		return IPRegionResult{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.lookup == nil {
		return IPRegionResult{}
	}

	region, err := s.lookup.Search(ip)
	if err != nil {
		return IPRegionResult{}
	}

	return parseRegion(region)
}

func (s *IPRegionService) Close() {
	if s == nil {
		return
	}

	s.mu.Lock()
	lookup := s.lookup
	s.lookup = nil
	s.mu.Unlock()

	if lookup != nil {
		lookup.Close()
	}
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
	return resolveIPDisplayMetadata(ip, GetIPRegionService())
}

func resolveIPDisplayMetadata(ip string, svc *IPRegionService) IPDisplayMetadata {
	parsedIP := net.ParseIP(strings.TrimSpace(ip))
	if parsedIP == nil {
		return IPDisplayMetadata{Location: "未知地区"}
	}
	if parsedIP.IsLoopback() || parsedIP.IsPrivate() || parsedIP.IsLinkLocalUnicast() || parsedIP.IsUnspecified() || parsedIP.IsMulticast() {
		return IPDisplayMetadata{Location: "内网地址"}
	}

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
