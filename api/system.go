package api

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

// 系统启动时间
var startTime = time.Now()

// 各服务独立启动时间（支持重连时重置）
var (
	serviceStartTimes = map[string]time.Time{
		"api":   time.Now(),
		"db":    time.Now(),
		"auth":  time.Now(),
		"cache": time.Now(),
	}
	serviceStartMutex sync.RWMutex
)

// resetServiceStartTime 重置服务启动时间（用于重连场景）
func resetServiceStartTime(serviceID string) {
	serviceStartMutex.Lock()
	defer serviceStartMutex.Unlock()
	serviceStartTimes[serviceID] = time.Now()
}

// getServiceStartTime 获取服务启动时间
func getServiceStartTime(serviceID string) time.Time {
	serviceStartMutex.RLock()
	defer serviceStartMutex.RUnlock()
	if t, ok := serviceStartTimes[serviceID]; ok {
		return t
	}
	return startTime
}

// 系统平台标识
var (
	isWindows = runtime.GOOS == "windows"
	isLinux   = runtime.GOOS == "linux"
)

// 服务健康状态跟踪（用于检测重连）
var (
	lastDBHealthy = true
	dbHealthMutex sync.Mutex
)

// 缓存的系统指标（后台定时更新，避免请求时阻塞，确保 API 响应 <50ms）
var (
	cachedCPUPercent float64
	cachedMemInfo    *LinuxMemInfo
	metricsMutex     sync.RWMutex
)

// LinuxMemInfo Linux 内存信息（从 /proc/meminfo 解析）
type LinuxMemInfo struct {
	MemTotal     uint64 // 总内存（字节）
	MemAvailable uint64 // 可用内存（字节）
	MemUsed      uint64 // 已用内存（字节）
	UsedPercent  float64
}

// LinuxCPUTimes Linux CPU 时间片（从 /proc/stat 解析）
type LinuxCPUTimes struct {
	User    uint64
	Nice    uint64
	System  uint64
	Idle    uint64
	IOWait  uint64
	IRQ     uint64
	SoftIRQ uint64
	Total   uint64
}

// 初始化后台 CPU 采集（非阻塞异步采样）
func init() {
	go func() {
		// 持续采样，1 秒间隔
		for {
			var cpuVal float64
			var err error

			if isWindows {
				// Windows: 使用 GetSystemTimes API（与 gopsutil/任务管理器一致）
				cpuVal, err = getWindowsCPUUsage()
				if err == nil {
					metricsMutex.Lock()
					cachedCPUPercent = cpuVal
					metricsMutex.Unlock()
				}
				time.Sleep(time.Second)
			} else if isLinux {
				// Linux: 使用高精度 /proc/stat 采集（内含 1 秒采样间隔）
				cpuVal, err = getLinuxCPUUsage()
				if err == nil {
					metricsMutex.Lock()
					cachedCPUPercent = cpuVal
					metricsMutex.Unlock()
				}
				// 同时更新 Linux 内存缓存
				if memInfo, e := readLinuxMemInfo(); e == nil {
					metricsMutex.Lock()
					cachedMemInfo = memInfo
					metricsMutex.Unlock()
				}
				// getLinuxCPUUsage 内部已 sleep 1 秒，无需额外等待
			} else {
				// Mac/其他: 使用 gopsutil 作为后备
				cpuPercent, e := cpu.Percent(time.Second, false)
				if e == nil && len(cpuPercent) > 0 {
					cpuVal = cpuPercent[0]
				}
				err = e
				if err == nil {
					metricsMutex.Lock()
					cachedCPUPercent = cpuVal
					metricsMutex.Unlock()
				}
				time.Sleep(time.Second)
			}
		}
	}()
}

// ServiceStatus 服务状态
type ServiceStatus struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Status        string `json:"status"` // operational, degraded, outage
	Latency       int    `json:"latency"`
	Uptime        string `json:"uptime"`         // 格式化的运行时间
	UptimeSeconds int64  `json:"uptime_seconds"` // 运行秒数（前端计算用）
	StartTime     string `json:"start_time"`     // 启动时间 YYYY-MM-DD HH:mm:ss
}

// SystemMetric 系统指标
type SystemMetric struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Value        float64 `json:"value"`         // 系统使用百分比
	ProcessValue float64 `json:"process_value"` // 本程序占用百分比
	Used         string  `json:"used"`          // 已用（带单位）
	Total        string  `json:"total"`         // 总计（带单位）
	Max          float64 `json:"max"`
	Unit         string  `json:"unit"`
}

// Incident 事件记录
type Incident struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Desc   string `json:"desc"`
	Status string `json:"status"` // resolved, investigating, ongoing
	Time   string `json:"time"`
}

type AgentPortalServiceStatus struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// GetSystemStatus 获取系统状态（兼容旧接口）
func GetSystemStatus(c *gin.Context) {
	// 获取服务状态
	services := getServiceStatuses()

	// 获取系统指标
	metrics := getSystemMetrics()

	// 获取最近事件（从数据库或缓存）
	incidents := getRecentIncidents()

	c.JSON(http.StatusOK, gin.H{
		"services":  services,
		"metrics":   metrics,
		"incidents": incidents,
	})
}

// GetSystemMetrics 获取系统硬件指标（高频数据：CPU/内存/磁盘）
// 建议前端 3 秒刷新一次
func GetSystemMetrics(c *gin.Context) {
	writeSystemMetrics(c, true)
}

func agentPortalServices() []AgentPortalServiceStatus {
	return []AgentPortalServiceStatus{{
		ID:     "agent_portal",
		Name:   "代理门户",
		Status: "operational",
	}}
}

// GetAgentSystemStatus returns only the authenticated agent portal availability.
func GetAgentSystemStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"services": agentPortalServices()})
}

// GetAgentSystemMetrics preserves the endpoint while withholding infrastructure metrics.
func GetAgentSystemMetrics(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"metrics": []SystemMetric{}})
}

// GetAgentSystemServices returns only the authenticated agent portal availability.
func GetAgentSystemServices(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"services": agentPortalServices()})
}

func writeSystemMetrics(c *gin.Context, includeHeartbeatDiagnostics bool) {
	defer func() {
		if r := recover(); r != nil {
			// 捕获 panic，返回错误而不是崩溃
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": fmt.Sprintf("获取系统指标失败: %v", r),
			})
		}
	}()

	response := gin.H{
		"metrics":  getSystemMetrics(),
		"database": core.GetDatabaseRuntimeStats(),
	}
	if includeHeartbeatDiagnostics {
		response["heartbeat_diagnostics"] = kit.GetHeartbeatDiagnosticsSnapshot()
		response["sqlite_write_admission"] = kit.GetSQLiteWriteAdmissionStats()
	}
	c.JSON(http.StatusOK, response)
}

// GetSystemServices 获取服务状态（低频探测数据：服务状态/延迟）
// 建议前端 10 秒刷新一次
func GetSystemServices(c *gin.Context) {
	services := getServiceStatuses()
	incidents := getRecentIncidents()
	c.JSON(http.StatusOK, gin.H{
		"services":  services,
		"incidents": incidents,
	})
}

// getServiceStatuses 获取各服务状态
func getServiceStatuses() []ServiceStatus {
	// 并行测量各服务延迟
	var apiLatency, dbLatency, authLatency, cacheLatency int
	var authStatus, cacheStatus string
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		apiLatency = measureAPILatency()
	}()
	go func() {
		defer wg.Done()
		dbLatency = measureDBLatency()
	}()
	go func() {
		defer wg.Done()
		authStatus, authLatency = measureAuthHealth()
	}()
	go func() {
		defer wg.Done()
		cacheStatus, cacheLatency = measureCacheHealth()
	}()

	wg.Wait()

	// 构建服务状态（每个服务独立启动时间）
	services := []ServiceStatus{
		buildServiceStatus("api", "API 服务", getAPIStatus(apiLatency), apiLatency),
		buildServiceStatus("db", "数据库", getDatabaseStatus(), dbLatency),
		buildServiceStatus("auth", "认证服务", authStatus, authLatency),
		buildServiceStatus("cache", "缓存服务", cacheStatus, cacheLatency),
	}

	return services
}

// buildServiceStatus 构建服务状态（使用独立启动时间）
func buildServiceStatus(id, name, status string, latency int) ServiceStatus {
	startTime := getServiceStartTime(id)
	uptime := time.Since(startTime)

	return ServiceStatus{
		ID:            id,
		Name:          name,
		Status:        status,
		Latency:       latency,
		Uptime:        formatUptime(uptime),
		UptimeSeconds: int64(uptime.Seconds()),
		StartTime:     startTime.Format("2006-01-02 15:04:05"),
	}
}

// getAPIStatus 根据 API 延迟判断状态
func getAPIStatus(latency int) string {
	if latency >= 999 {
		return "outage"
	} else if latency > 100 {
		return "degraded"
	}
	return "operational"
}

// getServiceStatusByLatency 根据延迟判断服务状态
func getServiceStatusByLatency(latency, warnThreshold, errorThreshold int) string {
	if latency >= errorThreshold {
		return "degraded"
	} else if latency >= warnThreshold {
		return "degraded"
	}
	return "operational"
}

// getSystemMetrics 获取系统指标
func getSystemMetrics() []SystemMetric {
	metrics := []SystemMetric{}

	// 获取当前进程信息（安全获取，失败不影响其他指标）
	var procCPU, procMemPercent float64
	func() {
		defer func() { _ = recover() }()
		pid, validPID := normalizeProcessID(os.Getpid())
		if !validPID {
			return
		}
		proc, procErr := process.NewProcess(pid)
		if procErr != nil {
			return
		}
		if cpuPct, err := proc.CPUPercent(); err == nil {
			procCPU = cpuPct / float64(runtime.NumCPU())
		}
		if memPct, err := proc.MemoryPercent(); err == nil {
			procMemPercent = float64(memPct)
		}
	}()

	// CPU 使用率（使用后台缓存的值）
	metricsMutex.RLock()
	cpuVal := cachedCPUPercent
	linuxMem := cachedMemInfo
	metricsMutex.RUnlock()

	numCPU := runtime.NumCPU()
	metrics = append(metrics, SystemMetric{
		ID:           "cpu",
		Name:         "CPU",
		Value:        round2(cpuVal),
		ProcessValue: round2(procCPU),
		Used:         fmt.Sprintf("%.1f%%", cpuVal),
		Total:        fmt.Sprintf("%d 核心", numCPU),
		Max:          100,
		Unit:         "%",
	})

	metrics = appendLinuxMemoryMetric(metrics, isLinux, linuxMem, procMemPercent)

	// 如果 Linux 内存信息获取失败，或非 Linux 平台，使用 gopsutil 作为后备
	if len(metrics) < 2 {
		memInfo, err := mem.VirtualMemory()
		if err == nil && memInfo != nil {
			metrics = append(metrics, SystemMetric{
				ID:           "memory",
				Name:         "内存",
				Value:        round2(memInfo.UsedPercent),
				ProcessValue: round2(procMemPercent),
				Used:         formatBytes(memInfo.Used),
				Total:        formatBytesRound(memInfo.Total),
				Max:          100,
				Unit:         "%",
			})
		}
	}

	// 磁盘使用率 - Windows 兼容（Total 四舍五入）
	diskPath := getDiskPath()
	diskInfo, err := disk.Usage(diskPath)
	if err == nil && diskInfo != nil {
		metrics = append(metrics, SystemMetric{
			ID:    "disk",
			Name:  "磁盘",
			Value: round2(diskInfo.UsedPercent),
			Used:  formatBytes(diskInfo.Used),
			Total: formatBytesRound(diskInfo.Total), // 四舍五入：476.9GB -> 477GB
			Max:   100,
			Unit:  "%",
		})
	}

	// 协程数（作为负载指标）
	numGoroutine := runtime.NumGoroutine()
	goroutinePercent := float64(numGoroutine) / 10 // 1000个协程=100%
	if goroutinePercent > 100 {
		goroutinePercent = 100
	}
	metrics = append(metrics, SystemMetric{
		ID:    "goroutine",
		Name:  "协程",
		Value: round2(goroutinePercent),
		Used:  fmt.Sprintf("%d", numGoroutine),
		Total: "1000",
		Max:   100,
		Unit:  "%",
	})

	return metrics
}

func appendLinuxMemoryMetric(metrics []SystemMetric, linux bool, memInfo *LinuxMemInfo, processMemoryPercent float64) []SystemMetric {
	if !linux || memInfo == nil {
		return metrics
	}

	return append(metrics, SystemMetric{
		ID:           "memory",
		Name:         "内存",
		Value:        round2(memInfo.UsedPercent),
		ProcessValue: round2(processMemoryPercent),
		Used:         formatBytes(memInfo.MemUsed),
		Total:        formatBytesRound(memInfo.MemTotal),
		Max:          100,
		Unit:         "%",
	})
}

// formatBytes 格式化字节数为人类可读格式
func formatBytes(bytes uint64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.1fTB", float64(bytes)/TB)
	case bytes >= GB:
		return fmt.Sprintf("%.1fGB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.1fMB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.1fKB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}

// formatBytesRound 格式化字节数为人类可读格式（四舍五入到整数）
// 用于内存总量等需要整数显示的场景
func formatBytesRound(bytes uint64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.0fTB", math.Round(float64(bytes)/TB))
	case bytes >= GB:
		return fmt.Sprintf("%.0fGB", math.Round(float64(bytes)/GB))
	case bytes >= MB:
		return fmt.Sprintf("%.0fMB", math.Round(float64(bytes)/MB))
	case bytes >= KB:
		return fmt.Sprintf("%.0fKB", math.Round(float64(bytes)/KB))
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}

// getDiskPath 获取磁盘路径（Windows 兼容）
func getDiskPath() string {
	// 获取当前可执行文件所在目录
	exe, err := os.Executable()
	if err != nil {
		// 回退到当前工作目录
		wd, _ := os.Getwd()
		exe = wd
	}

	// 获取绝对路径
	absPath, err := filepath.Abs(exe)
	if err != nil {
		return "/"
	}

	// Windows: 返回盘符如 "C:"
	// Linux/Mac: 返回 "/"
	if len(absPath) >= 2 && absPath[1] == ':' {
		return absPath[:2] // 例如 "D:"
	}
	return "/"
}

// getRecentIncidents 获取最近事件
func getRecentIncidents() []Incident {
	// 这里可以从数据库获取，暂时返回空数组
	// 表示系统运行正常，无异常事件
	return []Incident{}
}

// getDatabaseStatus 检查数据库状态
func getDatabaseStatus() string {
	return serviceProvider().SystemHealth().GetDatabaseStatus()
}

// measureAPILatency 测量 API 延迟
func measureAPILatency() int {
	// 真实测量：对自身 /ping 端点发起 HTTP 请求
	client := runtimeProbeHTTPClient()

	start := time.Now()
	resp, err := client.Get(runtimeProbeURL(os.Getenv("PORT")))
	if err != nil {
		return 999
	}
	defer func() { _ = resp.Body.Close() }()

	latency := int(time.Since(start).Milliseconds())
	if latency < 1 {
		latency = 1
	}
	return latency
}

func runtimeProbeURL(port string) string {
	const defaultPort = 8080
	for i := 0; i < len(port); i++ {
		if port[i] < '0' || port[i] > '9' {
			return fmt.Sprintf("http://127.0.0.1:%d/ping", defaultPort)
		}
	}
	parsedPort, err := strconv.Atoi(port)
	if err != nil || parsedPort < 1 || parsedPort > 65535 {
		parsedPort = defaultPort
	}
	return fmt.Sprintf("http://127.0.0.1:%d/ping", parsedPort)
}

func runtimeProbeHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// measureDBLatency 测量数据库延迟
func measureDBLatency() int {
	latency, healthy := serviceProvider().SystemHealth().MeasureDBLatency()
	if !healthy {
		markDBUnhealthy()
		return latency
	}

	// 检测重连：从不健康恢复到健康，重置启动时间
	dbHealthMutex.Lock()
	wasUnhealthy := !lastDBHealthy
	lastDBHealthy = true
	dbHealthMutex.Unlock()

	if wasUnhealthy {
		resetServiceStartTime("db")
	}

	return latency
}

// markDBUnhealthy 标记数据库不健康
func markDBUnhealthy() {
	dbHealthMutex.Lock()
	lastDBHealthy = false
	dbHealthMutex.Unlock()
}

// measureAuthHealth verifies that the active JWT key can serve authentication.
func measureAuthHealth() (string, int) {
	start := time.Now()
	finish := func(status string) (string, int) {
		latency := int(time.Since(start).Microseconds()) / 1000
		if latency < 1 {
			latency = 1
		}
		return status, latency
	}

	if len(kit.SecretKey) == 0 {
		return finish("outage")
	}

	probeID := fmt.Sprintf("system-health-probe-%d", time.Now().UnixNano())
	token, err := kit.GenerateTokenWithSession(probeID, "system-health-probe", "health", "")
	if err != nil {
		return finish("outage")
	}

	claims, err := kit.ParseToken(token)
	if err != nil || claims.UserID != probeID {
		return finish("outage")
	}

	return finish("operational")
}

// measureCacheHealth verifies that the active cache facade can serve a round trip.
func measureCacheHealth() (string, int) {
	start := time.Now()
	finish := func(status string) (string, int) {
		latency := int(time.Since(start).Microseconds()) / 1000
		if latency < 1 {
			latency = 1
		}
		return status, latency
	}

	if core.Cache == nil {
		return finish("outage")
	}

	probeID := fmt.Sprintf("%d", time.Now().UnixNano())
	key := "system-health-probe:" + probeID
	value := fmt.Sprintf("%q", "system-health-probe:"+probeID)
	if err := core.Cache.Set(key, value, time.Minute); err != nil {
		return finish("outage")
	}

	cleanupNeeded := true
	defer func() {
		if cleanupNeeded {
			_ = core.Cache.Delete(key)
		}
	}()

	stored, err := core.Cache.Get(key)
	if err != nil || stored != value {
		return finish("outage")
	}

	if err := core.Cache.Delete(key); err != nil {
		cleanupNeeded = false
		return finish("outage")
	}
	cleanupNeeded = false

	if config.IsRedisRequired() && (!core.RedisEnabled || core.RedisClient == nil) {
		return finish("outage")
	}
	if core.RedisEnabled && core.RedisClient == nil {
		return finish("outage")
	}
	if config.IsRedisEnabled() && !core.RedisEnabled {
		return finish("degraded")
	}

	return finish("operational")
}

// formatUptime 格式化运行时间
func formatUptime(d time.Duration) string {
	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%d天%d时", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d时%d分", hours, minutes)
	}
	return fmt.Sprintf("%d分", minutes)
}

// round2 保留两位小数
func round2(f float64) float64 {
	return float64(int(f*100)) / 100
}

// GetSystemDebug 调试接口 - 查看系统数据
