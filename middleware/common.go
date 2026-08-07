package middleware

import (
	"log"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"noteapp/utils"
)

// 访问日志。Gin 自带的格式偏乱，这里按自己的格式打
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		if q := c.Request.URL.RawQuery; q != "" {
			path = path + "?" + q
		}
		c.Next()
		log.Printf("%s %s %d %v %s", c.Request.Method, path, c.Writer.Status(), time.Since(start), c.ClientIP())
	}
}

// panic 兜底，别让单个请求把整个服务打挂
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("请求 panic: %v\n%s", err, debug.Stack())
				utils.ServerErr(c, "服务内部错误")
				c.Abort()
			}
		}()
		c.Next()
	}
}

// 本地用 ApiFox / 浏览器调试时跨域会拦，简单放开
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// 请求体限流，防止有人贴一篇超大文本把内存撑爆
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			utils.Fail(c, utils.CodeParamErr, "请求体过大")
			c.Abort()
			return
		}
		c.Next()
	}
}
