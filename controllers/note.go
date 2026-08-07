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

type createNoteReq struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
	Pinned  int      `json:"pinned"`
}

// 更新用指针，区分"没传这个字段"和"传了空值"
type updateNoteReq struct {
	Title   *string   `json:"title"`
	Content *string   `json:"content"`
	Tags    *[]string `json:"tags"`
	Pinned  *int      `json:"pinned"`
}

// POST /api/v1/notes
func CreateNote(c *gin.Context) {
	var req createNoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误："+err.Error())
		return
	}
	if err := utils.ValidateNoteTitle(req.Title); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	if err := utils.ValidateNoteContent(req.Content); err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	tags, err := utils.NormalizeTags(req.Tags)
	if err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	pinned := 0
	if req.Pinned == 1 {
		pinned = 1
	}
	dto, err := models.CreateNote(models.DB(), middleware.CurrentUserID(c), req.Title, req.Content, tags, pinned)
	if err != nil {
		utils.ServerErr(c, "笔记创建失败："+err.Error())
		return
	}
	utils.SuccessMsg(c, "笔记创建成功", dto)
}

// GET /api/v1/notes 列表，支持关键词、标签、置顶、排序、分页
func ListNotes(c *gin.Context) {
	cfg := config.Get()
	q := models.NoteQuery{
		UserID:  middleware.CurrentUserID(c),
		Keyword: strings.TrimSpace(c.Query("keyword")),
		Tag:     strings.TrimSpace(c.Query("tag")),
		Page:    utils.ParsePositiveInt(c.Query("page"), cfg.DefaultPage, 0),
		Size:    utils.ParsePositiveInt(c.Query("size"), cfg.DefaultSize, cfg.MaxPageSize),
		OrderBy: c.Query("order"),
	}
	if c.Query("pinned") == "1" {
		q.Pinned = 1
	}
	list, total, err := models.ListNotes(models.DB(), q)
	if err != nil {
		utils.ServerErr(c, "查询失败："+err.Error())
		return
	}
	utils.Success(c, utils.Page(total, q.Page, q.Size, list))
}

// GET /api/v1/notes/:id
func GetNote(c *gin.Context) {
	id, err := utils.ParseUintParam(c.Param("id"))
	if err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	dto, err := models.GetNoteByID(models.DB(), middleware.CurrentUserID(c), id)
	if err != nil {
		respondNoteErr(c, err)
		return
	}
	utils.Success(c, dto)
}

// PUT /api/v1/notes/:id
func UpdateNote(c *gin.Context) {
	id, err := utils.ParseUintParam(c.Param("id"))
	if err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	var req updateNoteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ParamErr(c, "请求参数格式错误："+err.Error())
		return
	}
	if req.Title == nil && req.Content == nil && req.Tags == nil && req.Pinned == nil {
		utils.ParamErr(c, "没有需要更新的字段")
		return
	}
	if req.Title != nil {
		if err := utils.ValidateNoteTitle(*req.Title); err != nil {
			utils.ParamErr(c, err.Error())
			return
		}
	}
	if req.Content != nil {
		if err := utils.ValidateNoteContent(*req.Content); err != nil {
			utils.ParamErr(c, err.Error())
			return
		}
	}
	var tags []string
	if req.Tags != nil {
		normalized, err := utils.NormalizeTags(*req.Tags)
		if err != nil {
			utils.ParamErr(c, err.Error())
			return
		}
		// 这里必须是非 nil 切片，nil 在模型层表示不改标签
		tags = normalized
		if tags == nil {
			tags = []string{}
		}
	}
	var pinned *int
	if req.Pinned != nil {
		p := 0
		if *req.Pinned == 1 {
			p = 1
		}
		pinned = &p
	}
	dto, err := models.UpdateNote(models.DB(), middleware.CurrentUserID(c), id, req.Title, req.Content, tags, pinned)
	if err != nil {
		respondNoteErr(c, err)
		return
	}
	utils.SuccessMsg(c, "笔记更新成功", dto)
}

// DELETE /api/v1/notes/:id
func DeleteNote(c *gin.Context) {
	id, err := utils.ParseUintParam(c.Param("id"))
	if err != nil {
		utils.ParamErr(c, err.Error())
		return
	}
	if err := models.DeleteNote(models.DB(), middleware.CurrentUserID(c), id); err != nil {
		respondNoteErr(c, err)
		return
	}
	utils.SuccessMsg(c, "笔记已删除", gin.H{"id": id})
}

// GET /api/v1/notes/search?keyword=xxx 关键词模糊搜索，标题和正文一起匹配
func SearchNotes(c *gin.Context) {
	cfg := config.Get()
	keyword := strings.TrimSpace(c.Query("keyword"))
	if keyword == "" {
		utils.ParamErr(c, "搜索关键词不能为空")
		return
	}
	q := models.NoteQuery{
		UserID:  middleware.CurrentUserID(c),
		Keyword: keyword,
		Tag:     strings.TrimSpace(c.Query("tag")),
		Page:    utils.ParsePositiveInt(c.Query("page"), cfg.DefaultPage, 0),
		Size:    utils.ParsePositiveInt(c.Query("size"), cfg.DefaultSize, cfg.MaxPageSize),
		OrderBy: c.Query("order"),
	}
	list, total, err := models.ListNotes(models.DB(), q)
	if err != nil {
		utils.ServerErr(c, "搜索失败："+err.Error())
		return
	}
	utils.Success(c, gin.H{
		"keyword": keyword,
		"page":    utils.Page(total, q.Page, q.Size, list),
	})
}

// GET /api/v1/notes/overview 汇总统计
func NoteOverview(c *gin.Context) {
	ov, err := models.GetOverview(models.DB(), middleware.CurrentUserID(c))
	if err != nil {
		utils.ServerErr(c, "统计失败："+err.Error())
		return
	}
	utils.Success(c, ov)
}

func respondNoteErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrNoteNotFound):
		utils.Fail(c, utils.CodeNotFound, "笔记不存在")
	case errors.Is(err, models.ErrNoPermission):
		utils.Fail(c, utils.CodeForbidden, "无权操作他人的笔记")
	default:
		utils.ServerErr(c, "操作失败："+err.Error())
	}
}
