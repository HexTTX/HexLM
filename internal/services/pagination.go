/******************************************************************************
 *  File: internal/services/pagination.go
 *  Description: Business service for pagination, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

const (
	defaultServicePageSize = 20
	maxServicePageSize     = 100
)

func normalizeServicePagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > maxServicePageSize {
		pageSize = defaultServicePageSize
	}
	return page, pageSize
}
