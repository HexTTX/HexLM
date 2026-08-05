# Browser Performance Testing

HexLM 的浏览器性能基准只在本地或发布前运行，不属于 CI 门禁，也不向线上发送性能数据。

## Prerequisites

在 `frontend` 目录安装依赖和 Playwright 三套测试浏览器：

```powershell
npm ci
npx playwright install chromium firefox webkit
```

## Run the baseline

默认会以单 worker 运行 Chromium、Firefox 和 WebKit，并生成 Playwright HTML 报告：

```powershell
npm run test:e2e:perf
```

性能 JSON 作为测试附件写入 `test-results`，HTML 报告默认写入 `playwright-report`。查看 HTML 报告：

```powershell
npx playwright show-report
```

本地快速试跑可以减少路由往返次数：

```powershell
$env:PERF_ROUTE_CYCLES = '5'
npm run test:e2e:perf
```

固定 mock 列表默认包含 1 条记录；可用 `PERF_LIST_COUNT` 做 1、100、1000 条规模对照。规模试跑建议减少轮数并关闭强制阈值，因为节点数量会随数据规模自然增加：

```powershell
$env:PERF_LIST_COUNT = '1000'
$env:PERF_ROUTE_CYCLES = '3'
Remove-Item Env:PERF_ENFORCE -ErrorAction SilentlyContinue
npm run test:e2e:perf
```

还可以用 `PERF_VIEWPORT=mobile` 覆盖到 390×844 移动端，或用 `PERF_REFRESH=1` 在采样前刷新一次用户列表页，验证刷新后的会话恢复和首个路由切换：

```powershell
$env:PERF_VIEWPORT = 'mobile'
$env:PERF_REFRESH = '1'
$env:PERF_ROUTE_CYCLES = '5'
npm run test:e2e:perf
```

## Enforce thresholds

默认运行只记录指标和违规项，不会因本机调度噪声失败。发布前可以显式启用集中阈值：

```powershell
$env:PERF_ENFORCE = '1'
npm run test:e2e:perf
```

报告包含路由总耗时、组件挂载耗时、视觉过渡耗时、Navigation/Resource Timing、FCP/LCP/CLS/INP（浏览器支持时）、长任务、帧间隔、DOM 节点趋势和可用的 JS 堆内存趋势。长跑门禁对帧数和最大帧间隔使用 P95，避免单个本机调度离群点掩盖长期趋势；路由总耗时和长任务仍保留严格阈值。Firefox 和 WebKit 不提供与 Chromium 等价的公开 JS 堆内存接口时，报告会标记为 `supported: false`，并保留 DOM 节点和路由层趋势作为跨内核指标。

## Compare reduced motion

设置 `PERF_REDUCED_MOTION=1` 可运行同一组路由切换但模拟系统“减少动态效果”偏好。附件中的 `motionPreference` 会标记为 `reduce`，并将首次稳定绘制与视觉过渡分别记录，便于判断耗时主要来自组件挂载、布局绘制还是动画：

```powershell
$env:PERF_REDUCED_MOTION = '1'
$env:PERF_ROUTE_CYCLES = '20'
npm run test:e2e:perf
```

性能结果应在相同机器、相同路由数据和相同 `PERF_ROUTE_CYCLES` 下比较。单次绝对值不能单独证明存在内存泄漏；应结合重复运行后的首末增量、最大增量和浏览器开发者工具堆快照判断。
