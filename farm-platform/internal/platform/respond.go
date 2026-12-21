package platform

import (
	"log"

	"github.com/gin-gonic/gin"

	"farm-platform/pkg/dto"
	"farm-platform/pkg/errs"
)

// OK 输出统一成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(200, dto.APIResponse{Code: errs.CodeOK, Message: "ok", Data: data})
}

// Fail 输出统一错误响应；非业务错误按 500 处理并记录日志。
func Fail(c *gin.Context, err error) {
	if e, ok := errs.As(err); ok {
		c.AbortWithStatusJSON(e.HTTPStatus, dto.APIResponse{Code: e.Code, Message: e.Message})
		return
	}
	log.Printf("[error] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	c.AbortWithStatusJSON(500, dto.APIResponse{Code: errs.CodeInternal, Message: "服务内部错误"})
}
