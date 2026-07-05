package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func GetSystemAccounts(c *gin.Context) {
	result, err := serviceProvider().AdminAccount().ListAccounts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取账户列表失败"})
		return
	}

	c.JSON(http.StatusOK, result)
}
