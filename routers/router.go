package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"noteapp/config"
	"noteapp/controllers"
	"noteapp/middleware"
	"noteapp/utils"
)

const maxBodyBytes = 2 << 20

// 装配全部路由。公开接口只有注册、登录和探活，其余都要带令牌
func Setup(cfg *config.Config) *gin.Engine {
	if cfg.RunMode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(middleware.Recovery(), middleware.AccessLog(), middleware.CORS(), middleware.BodyLimit(maxBodyBytes))

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, utils.Result{Code: utils.CodeNotFound, Msg: "接口不存在", Data: nil})
	})
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, utils.Result{Code: utils.CodeParamErr, Msg: "请求方法不被支持", Data: nil})
	})

	api := r.Group("/api/v1")
	{
		api.GET("/ping", controllers.Ping)
		pub := api.Group("/user")
		{
			pub.POST("/register", controllers.Register)
			pub.POST("/login", controllers.Login)
		}
		auth := api.Group("")
		auth.Use(middleware.JWTAuth())
		{
			user := auth.Group("/user")
			{
				user.GET("/profile", controllers.Profile)
				user.PUT("/nickname", controllers.UpdateNickname)
				user.PUT("/password", controllers.ChangePassword)
			}
			note := auth.Group("/notes")
			{
				// search / overview 要排在 :id 前面，否则会被当成 ID 匹配走
				note.GET("/search", controllers.SearchNotes)
				note.GET("/overview", controllers.NoteOverview)
				note.POST("", controllers.CreateNote)
				note.GET("", controllers.ListNotes)
				note.GET("/:id", controllers.GetNote)
				note.PUT("/:id", controllers.UpdateNote)
				note.DELETE("/:id", controllers.DeleteNote)
			}
			tag := auth.Group("/tags")
			{
				tag.GET("", controllers.ListTags)
				tag.POST("", controllers.CreateTag)
				// 按标签名查笔记走 query，避免和 :id 这条路由在同一层冲突
				tag.GET("/notes", controllers.NotesByTag)
				tag.DELETE("/:id", controllers.DeleteTag)
			}
		}
	}
	return r
}
