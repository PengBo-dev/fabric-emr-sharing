package utils

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Response 统一响应结构
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Success 成功响应
func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "成功",
		Data:    data,
	})
}

// SuccessWithMessage 带消息的成功响应
func SuccessWithMessage(c *gin.Context, message string, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: message,
		Data:    data,
	})
}

// Fail 失败响应
func Fail(c *gin.Context, httpStatus int, bizCode int, message string, data interface{}) {
	c.JSON(httpStatus, Response{
		Code:    bizCode,
		Message: message,
		Data:    data,
	})
}

// BadRequest 400错误响应
func BadRequest(c *gin.Context, message string) {
	if message == "" {
		message = "请求参数错误"
	}
	Fail(c, http.StatusBadRequest, http.StatusBadRequest, message, nil)
}

// Unauthorized 401错误响应
func Unauthorized(c *gin.Context, message string) {
	if message == "" {
		message = "账号或密码错误"
	}
	Fail(c, http.StatusUnauthorized, http.StatusUnauthorized, message, nil)
}

// Forbidden 403链上授权拦截响应
func Forbidden(c *gin.Context, message string, data interface{}) {
	if message == "" {
		message = "无有效链上访问授权"
	}
	Fail(c, http.StatusForbidden, http.StatusForbidden, message, data)
}

// TamperDetected 409链下数据篡改告警响应（业务码 4091）
func TamperDetected(c *gin.Context, message string, data interface{}) {
	if message == "" {
		message = "严重安全告警：检测到链下病历数据被篡改，哈希校验不通过！"
	}
	Fail(c, http.StatusConflict, 4091, message, data)
}

// ServerError 500错误响应
func ServerError(c *gin.Context, message string) {
	if message == "" {
		message = "服务器内部错误"
	}
	Fail(c, http.StatusInternalServerError, http.StatusInternalServerError, message, nil)
}
