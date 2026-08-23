//go:build windows
/******************************************************************************
 *  File: api/cloud_function_worker_limit_windows.go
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

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func configureCloudFunctionWorkerMemoryLimit(_ int) error {
	return nil
}

func limitCloudFunctionWorkerProcess(process *os.Process, limitBytes int) (func(), error) {
	if process == nil || process.Pid <= 0 {
		return nil, fmt.Errorf("invalid cloud function worker process")
	}
	pid := uint64(process.Pid)
	if pid > uint64(^uint32(0)) {
		return nil, fmt.Errorf("cloud function worker process id exceeds Windows range")
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	info.ProcessMemoryLimit = uintptr(limitBytes)
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), // #nosec G103 -- required by the Windows Job Object API.
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	processHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(pid),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(processHandle) }()
	if err := windows.AssignProcessToJobObject(job, processHandle); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	return func() { _ = windows.CloseHandle(job) }, nil
}
