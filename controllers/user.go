package controllers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"noteapp/config"
	"noteapp/middleware"
	"noteapp/models"
	"noteapp/utils"
)

type registerReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
}

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type changePwdReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

type nicknameReq struct {
	Nickname string `json:"nickname"`
}

type loginResp struct {
	Token     string      `json:"token"`
	ExpireAt  int64       `json:"expire_at"`
	TokenType string      `json:"token_type"`
	User      interface{} `json:"user"`
}

// POST /api/v1/user/register
func Register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误："+err.Error())
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Nickname = strings.TrimSpace(req.Nickname)
	if err := utils.ValidateUsername(req.Username); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	if err := utils.ValidatePassword(req.Password); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	if err := utils.ValidateNickname(req.Nickname); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	u, err := models.CreateUser(models.DB(), req.Username, req.Password, req.Nickname)
	if err != nil {
		if errors.Is(err, models.ErrUserExists) {
			utils.Fail(c, utils.CodeUserExists, "用户名已被占用，请换一个")
			return
		}
		utils.ServerErr(c, "注册失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "注册成功", gin.H{
		"id": u.ID, "username": u.Username, "nickname": u.Nickname, "created_at": u.CreatedAt,
	})
}

// POST /api/v1/user/login
func Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误："+err.Error())
		return
	}
	if strings.TrimSpace(req.Username) == "" || req.Password == "" {
		utils.ParamErr(c, "用户名和密码不能为空")
		return
	}
	u, err := models.VerifyLogin(models.DB(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrUserNotFound):
			utils.Fail(c, utils.CodeUserNotFound, "用户不存在")
		case errors.Is(err, models.ErrPasswordWrong):
			utils.Fail(c, utils.CodePasswordErr, "密码错误")
		case errors.Is(err, models.ErrUserDisabled):
			utils.Fail(c, utils.CodeForbidden, "账号已被禁用")
		default:
			utils.ServerErr(c, "登录失败："+err.Error())
		}
		return
	}
	token, exp, err := utils.GenerateToken(u.ID, u.Username)
	if err != nil {
		utils.ServerErr(c, "令牌生成失败")
		return
	}
	utils.SuccessMsg(c, "登录成功", loginResp{
		Token: token, ExpireAt: exp, TokenType: "Bearer",
		User: gin.H{"id": u.ID, "username": u.Username, "nickname": u.Nickname},
	})
}

// GET /api/v1/user/profile
func Profile(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	u, err := models.FindUserByID(models.DB(), uid)
	if err != nil {
		utils.Fail(c, utils.CodeUserNotFound, "用户不存在")
		return
	}
	ov, err := models.GetOverview(models.DB(), uid)
	if err != nil {
		utils.ServerErr(c, "统计信息查询失败")
		return
	}
	utils.Success(c, gin.H{
		"id": u.ID, "username": u.Username, "nickname": u.Nickname,
		"status": u.Status, "created_at": u.CreatedAt, "overview": ov,
	})
}

// PUT /api/v1/user/nickname
func UpdateNickname(c *gin.Context) {
	var req nicknameReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误")
		return
	}
	req.Nickname = strings.TrimSpace(req.Nickname)
	if req.Nickname == "" {
		utils.ParamErr(c, "昵称不能为空")
		return
	}
	if err := utils.ValidateNickname(req.Nickname); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	u, err := models.UpdateNickname(models.DB(), middleware.CurrentUserID(c), req.Nickname)
	if err != nil {
		utils.ServerErr(c, "修改失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "昵称已更新", gin.H{"id": u.ID, "nickname": u.Nickname})
}

// PUT /api/v1/user/password
func ChangePassword(c *gin.Context) {
	var req changePwdReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误")
		return
	}
	if err := utils.ValidatePassword(req.NewPassword); err != nil {
		utils.ParamErr(c, "新密码不合法："+err.Error())
		return
	}
	if req.OldPassword == req.NewPassword {
		utils.ParamErr(c, "新密码不能和旧密码相同")
		return
	}
	err := models.UpdatePassword(models.DB(), middleware.CurrentUserID(c), req.OldPassword, req.NewPassword)
	if err != nil {
		if errors.Is(err, models.ErrPasswordWrong) {
			utils.Fail(c, utils.CodePasswordErr, "原密码错误")
			return
		}
		utils.ServerErr(c, "修改失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "密码修改成功，请重新登录", nil)
}

// GET /api/v1/ping 探活，顺便返回软件名和版本
func Ping(c *gin.Context) {
	cfg := config.Get()
	utils.Success(c, gin.H{"app": cfg.AppName, "version": cfg.Version, "status": "running"})
}
