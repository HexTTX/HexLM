//go:build !windows && !linux && !darwin
/******************************************************************************
 *  File: api/cloud_function_worker_limit_other.go
 *  Description: HTTP API handlers for cloud / worker / rate limit, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/


package api

import "os"

func configureCloudFunctionWorkerMemoryLimit(_ int) error {
	return nil
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {
		// Unsupported platforms apply no process limiter, so the compatibility callback owns nothing to release.
	}, nil
}
