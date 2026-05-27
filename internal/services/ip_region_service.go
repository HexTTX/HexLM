package services

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"hexmlm/config"
	"hexmlm/internal/kit"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

type IPRegionResult struct {
	Country  string
	Province string
	City     string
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
		data, err := os.ReadFile(xdbPath)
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

// Resolve parses an IPv4 address and returns region info.
// Result format from ip2region: "国家|区域|省份|城市|ISP"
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
	// format: "中国|0|广东省|深圳市|电信"
	parts := strings.SplitN(region, "|", 5)
	if len(parts) < 4 {
		return IPRegionResult{}
	}

	result := IPRegionResult{
		Country:  parts[0],
		Province: parts[2],
		City:     parts[3],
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

	return result
}
