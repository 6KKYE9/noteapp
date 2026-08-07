package middleware

import (
	"errors"

	"github.com/gin-gonic/gin"
	"noteapp/utils"
)

const (
	CtxUserID   = "ctx_user_id"
	CtxUsername = "ctx_username"
)

// 鉴权中间件：解析 Authorization 头里的 JWT，把用户信息塞进上下文
func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := utils.ExtractBearer(c.GetHeader("Authorization"))
		if raw == "" {
			// 兼容部分测试工具只会传 query 的情况
			raw = c.Query("token")
		}
		if raw == "" {
			utils.Abort401(c, "缺少身份令牌，请先登录")
			return
		}
		claims, err := utils.ParseToken(raw)
		if err != nil {
			if errors.Is(err, utils.ErrTokenExpired) {
				utils.Abort401(c, "登录已过期，请重新登录")
				return
			}
			utils.Abort401(c, "身份令牌无效")
			return
		}
		c.Set(CtxUserID, claims.UserID)
		c.Set(CtxUsername, claims.Username)
		c.Next()
	}
}

// 控制器统一用这个取当前用户，取不到说明中间件没挂上
func CurrentUserID(c *gin.Context) uint {
	v, ok := c.Get(CtxUserID)
	if !ok {
		return 0
	}
	id, ok := v.(uint)
	if !ok {
		return 0
	}
	return id
}

func CurrentUsername(c *gin.Context) string {
	v, ok := c.Get(CtxUsername)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}
