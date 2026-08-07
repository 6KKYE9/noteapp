package utils

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// 统一返回结构，前端/调用方只认这三个字段
type Result struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

// 分页包装，列表接口统一用这个
type PageData struct {
	Total int64       `json:"total"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
	List  interface{} `json:"list"`
}

const (
	CodeOK           = 0
	CodeParamErr     = 1001
	CodeUserExists   = 1002
	CodeUserNotFound = 1003
	CodePasswordErr  = 1004
	CodeUnauthorized = 1005
	CodeForbidden    = 1006
	CodeNotFound     = 1007
	CodeServerErr    = 5000
)

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Result{Code: CodeOK, Msg: "success", Data: data})
}

func SuccessMsg(c *gin.Context, msg string, data interface{}) {
	c.JSON(http.StatusOK, Result{Code: CodeOK, Msg: msg, Data: data})
}

// 业务失败一律 HTTP 200 + code 非 0，省得调用方到处判 status
func Fail(c *gin.Context, code int, msg string) {
	c.JSON(http.StatusOK, Result{Code: code, Msg: msg, Data: nil})
}

// 鉴权失败要真的返回 401，中间件里用
func Abort401(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, Result{Code: CodeUnauthorized, Msg: msg, Data: nil})
}

func ParamErr(c *gin.Context, msg string) {
	Fail(c, CodeParamErr, msg)
}

func ServerErr(c *gin.Context, msg string) {
	c.JSON(http.StatusInternalServerError, Result{Code: CodeServerErr, Msg: msg, Data: nil})
}

func Page(total int64, page, size int, list interface{}) PageData {
	return PageData{Total: total, Page: page, Size: size, List: list}
}
