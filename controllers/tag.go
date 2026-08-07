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

type createTagReq struct {
	Name string `json:"name"`
}

// GET /api/v1/tags 返回标签及其下笔记数量
func ListTags(c *gin.Context) {
	stats, err := models.ListTagStats(models.DB(), middleware.CurrentUserID(c))
	if err != nil {
		utils.ServerErr(c, "标签查询失败："+err.Error())
		return
	}
	utils.Success(c, gin.H{"total": len(stats), "list": stats})
}

// POST /api/v1/tags 单独建标签，方便先建后用
func CreateTag(c *gin.Context) {
	var req createTagReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if err := utils.ValidateTagName(req.Name); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	t, err := models.FirstOrCreateTag(models.DB(), middleware.CurrentUserID(c), req.Name)
	if err != nil {
		utils.ServerErr(c, "标签创建失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "标签已就绪", t)
}

// DELETE /api/v1/tags/:id 删标签同时解除与笔记的绑定，笔记本身保留
func DeleteTag(c *gin.Context) {
	id, err := utils.ParseUintParam(c.Param("id"))
	if err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	if err := models.DeleteTag(models.DB(), middleware.CurrentUserID(c), id); err != nil {
		if errors.Is(err, models.ErrTagNotFound) {
			utils.Fail(c, utils.CodeNotFound, "标签不存在")
			return
		}
		utils.ServerErr(c, "标签删除失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "标签已删除", gin.H{"id": id})
}

// GET /api/v1/tags/notes?name=xxx 按标签名筛选笔记
func NotesByTag(c *gin.Context) {
	cfg := config.Get()
	name := strings.TrimSpace(c.Query("name"))
	if err := utils.ValidateTagName(name); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	uid := middleware.CurrentUserID(c)
	if _, err := models.FindTagByName(models.DB(), uid, name); err != nil {
		if errors.Is(err, models.ErrTagNotFound) {
			utils.Fail(c, utils.CodeNotFound, "标签不存在")
			return
		}
		utils.ServerErr(c, "标签查询失败："+err.Error())
		return
	}
	q := models.NoteQuery{
		UserID:  uid,
		Tag:     name,
		Keyword: strings.TrimSpace(c.Query("keyword")),
		Page:    utils.ParsePositiveInt(c.Query("page"), cfg.DefaultPage, 0),
		Size:    utils.ParsePositiveInt(c.Query("size"), cfg.DefaultSize, cfg.MaxPageSize),
		OrderBy: c.Query("order"),
	}
	list, total, err := models.ListNotes(models.DB(), q)
	if err != nil {
		utils.ServerErr(c, "查询失败："+err.Error())
		return
	}
	utils.Success(c, gin.H{"tag": name, "page": utils.Page(total, q.Page, q.Size, list)})
}
