/******************************************************************************
 *  File: api/system_docs_api.go
 *  Description: HTTP handler for the embedded public API documentation
 ******************************************************************************/

package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GetApiDocs 获取接口文档。
func GetApiDocs(c *gin.Context) {
	body, err := publicAPIDocsSnapshot.getWithError(loadEmbeddedAPIDocs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "接口文档生成失败"})
		return
	}

	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}
