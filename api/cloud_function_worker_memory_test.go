package api

import (
	"os"
	"testing"
)

func TestCloudFunctionWorkerMemoryLimitMatchesExecutionTier(t *testing.T) {
	for _, test := range []struct {
		name     string
		coverage string
		worker   string
		want     int
	}{
		{name: "production", want: maxCloudFunctionMemoryBytes},
		{name: "test worker", worker: "1", want: maxCloudFunctionMemoryBytes + cloudFunctionWorkerTestBytes},
		{name: "coverage test worker", coverage: "1", worker: "1", want: maxCloudFunctionMemoryBytes + cloudFunctionWorkerTestBytes + cloudFunctionWorkerCoverageBytes},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.coverage == "" {
				t.Setenv(cloudFunctionWorkerCoverageEnv, "")
			} else {
				t.Setenv(cloudFunctionWorkerCoverageEnv, test.coverage)
			}
			if test.worker == "" {
				t.Setenv(cloudFunctionWorkerTestEnv, "")
			} else {
				t.Setenv(cloudFunctionWorkerTestEnv, test.worker)
			}

			if got := cloudFunctionWorkerMemoryLimit(); got != test.want {
				t.Fatalf("cloudFunctionWorkerMemoryLimit() = %d, want %d (coverage=%q worker=%q)", got, test.want, os.Getenv(cloudFunctionWorkerCoverageEnv), os.Getenv(cloudFunctionWorkerTestEnv))
			}
		})
	}
}
