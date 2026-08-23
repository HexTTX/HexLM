//go:build !race
/******************************************************************************
 *  File: internal/services/perf_baseline_test.go
 *  Description: Unit tests for perf_baseline module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-15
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
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// perfBaselineFile 是基线 JSON 的文件名（与本测试同目录）
const perfBaselineFile = "perf-baseline.json"

// TestPerfBaselineRegression 跑 hot-path bench，对比 perf-baseline.json 的分配类指标。
//
// 设计：
//   - 只检查 B/op 和 allocs/op（跨机器/负载稳定）。
//   - ns/op 不检查（随 CPU 速度波动），只记录参考。
//   - 默认警告不阻塞：超容差打 warn 日志，但测试仍 PASS。
//   - 唯一让测试 FAIL 的情形：基线文件缺失/损坏、bench 无法运行、
//     或指标超容差 2 倍（严重回归，几乎肯定是真问题）。
//
// 更新基线：make perf-baseline-update 或手动重跑 bench 后编辑 JSON。
func TestPerfBaselineRegression(t *testing.T) {
	baseline := loadPerfBaseline(t)

	for _, bm := range baseline.Benchmarks {
		bm := bm // capture
		t.Run(bm.Name, func(t *testing.T) {
			result := runBenchByName(t, bm.Name)

			bytesTol := float64(baseline.Tolerance.BytesOpPct) / 100
			allocsTol := float64(baseline.Tolerance.AllocsOpPct) / 100

			// 检查 allocs/op
			actualAllocs := result.AllocsPerOp()
			baseAllocs := float64(bm.Baseline.AllocsPerOp)
			allocsRatio := float64(actualAllocs) / baseAllocs

			if allocsRatio > 1+allocsTol {
				msg := perfRegressMsg(bm.Name, "allocs/op", baseAllocs, float64(actualAllocs), allocsRatio, allocsTol)
				if allocsRatio > 2.0 {
					t.Errorf("严重回归（>2x）: %s", msg)
				} else {
					t.Logf("WARNING 分配回归（不阻塞）: %s", msg)
				}
			} else {
				t.Logf("OK %s allocs/op=%.0f (base %.0f, ratio %.2f)", bm.Name, float64(actualAllocs), baseAllocs, allocsRatio)
			}

			// 检查 B/op
			actualBytes := result.AllocedBytesPerOp()
			baseBytes := float64(bm.Baseline.BytesPerOp)
			bytesRatio := float64(actualBytes) / baseBytes

			if bytesRatio > 1+bytesTol {
				msg := perfRegressMsg(bm.Name, "B/op", baseBytes, float64(actualBytes), bytesRatio, bytesTol)
				if bytesRatio > 2.0 {
					t.Errorf("严重回归（>2x）: %s", msg)
				} else {
					t.Logf("WARNING 字节回归（不阻塞）: %s", msg)
				}
			} else {
				t.Logf("OK %s B/op=%.0f (base %.0f, ratio %.2f)", bm.Name, float64(actualBytes), baseBytes, bytesRatio)
			}

			// ns/op 仅记录，不判断
			t.Logf("REF %s ns/op=%d (ref %d, 不校验)", bm.Name, result.NsPerOp(), bm.Baseline.NsPerOpRef)
		})
	}
}

// --- bench 结果运行 ---

// runBenchByName 用 testing.Benchmark 运行指定 bench，返回稳定结果。
// 跑 3 次取最小 ns/op 那次（最贴近"无干扰"状态），分配指标取同次。
func runBenchByName(t *testing.T, name string) testing.BenchmarkResult {
	t.Helper()
	var best testing.BenchmarkResult
	var bestNs int64 = -1
	for i := 0; i < 3; i++ {
		r := testing.Benchmark(func(b *testing.B) {
			switch name {
			case "BenchmarkSessionServiceProcessHeartbeatSQLite":
				BenchmarkSessionServiceProcessHeartbeatSQLite(b)
			case "BenchmarkSessionServiceBuildSessionAuthContextSQLite":
				BenchmarkSessionServiceBuildSessionAuthContextSQLite(b)
			case "BenchmarkClientAuthServiceCheckAccountLoginSQLite":
				BenchmarkClientAuthServiceCheckAccountLoginSQLite(b)
			case "BenchmarkClientAuthServiceFinalizeAccountLoginReuseSQLite":
				BenchmarkClientAuthServiceFinalizeAccountLoginReuseSQLite(b)
			case "BenchmarkUsageSettlementCursorBatching":
				BenchmarkUsageSettlementCursorBatching(b)
			default:
				b.Fatalf("unknown bench: %s", name)
			}
		})
		if r.N == 0 {
			t.Fatalf("bench %s returned N=0", name)
		}
		if bestNs < 0 || r.NsPerOp() < bestNs {
			best = r
			bestNs = r.NsPerOp()
		}
	}
	return best
}

// --- 基线文件解析 ---

type perfBaseline struct {
	SchemaVersion int            `json:"schema_version"`
	Description   string         `json:"description"`
	Tolerance     perfTolerance  `json:"tolerance"`
	Benchmarks    []perfBenchDef `json:"benchmarks"`
}

type perfTolerance struct {
	BytesOpPct  int    `json:"bytes_op_pct"`
	AllocsOpPct int    `json:"allocs_op_pct"`
	Note        string `json:"note"`
}

type perfBenchDef struct {
	Name     string        `json:"name"`
	What     string        `json:"what"`
	Baseline perfBaselineV `json:"baseline"`
}

type perfBaselineV struct {
	BytesPerOp  int64 `json:"bytes_per_op"`
	AllocsPerOp int64 `json:"allocs_per_op"`
	NsPerOpRef  int64 `json:"ns_per_op_ref"`
}

func loadPerfBaseline(t *testing.T) perfBaseline {
	t.Helper()
	path := filepath.Join(".", perfBaselineFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read perf baseline %s: %v\n更新基线: make perf-baseline-update", path, err)
	}
	var b perfBaseline
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatalf("parse perf baseline: %v", err)
	}
	require.NotEmpty(t, b.Benchmarks, "perf-baseline.json 的 benchmarks 不能为空")
	return b
}

func perfRegressMsg(bench, metric string, base, actual, ratio, tol float64) string {
	return fmt.Sprintf("%s %s: base=%.0f actual=%.0f ratio=%.2f (容差 %.0f%%)",
		bench, metric, base, actual, ratio, tol*100)
}
