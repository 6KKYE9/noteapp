package models

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"noteapp/utils"
)

// 笔记表。UserID 上加索引，所有查询都会带用户条件做数据隔离
type Note struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index;not null" json:"user_id"`
	Title     string    `gorm:"size:200;not null" json:"title"`
	Content   string    `gorm:"type:text" json:"content"`
	Pinned    int       `gorm:"default:0;index" json:"pinned"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Note) TableName() string { return "sys_note" }

// 出参结构，比实体多了 tags 和摘要，不想把关联塞进实体里
type NoteDTO struct {
	ID        uint      `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Pinned    int       `json:"pinned"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// 列表查询条件，控制器把 query 参数装进来传给模型层
type NoteQuery struct {
	UserID  uint
	Keyword string
	Tag     string
	Pinned  int
	Page    int
	Size    int
	OrderBy string
}

var (
	ErrNoteNotFound = errors.New("笔记不存在")
	ErrNoPermission = errors.New("无权操作该笔记")
)

const summaryRunes = 60

func makeSummary(content string) string {
	c := strings.TrimSpace(strings.ReplaceAll(content, "\n", " "))
	if utf8.RuneCountInString(c) <= summaryRunes {
		return c
	}
	r := []rune(c)
	return string(r[:summaryRunes]) + "..."
}

func toDTO(n *Note, tags []string, withContent bool) NoteDTO {
	if tags == nil {
		tags = []string{}
	}
	d := NoteDTO{
		ID: n.ID, Title: n.Title, Pinned: n.Pinned, Tags: tags,
		CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
	}
	if withContent {
		d.Content = n.Content
	} else {
		d.Summary = makeSummary(n.Content)
	}
	return d
}

// 新建笔记：笔记本体和标签关系写在同一个事务，任一步失败整体回滚
func CreateNote(db *gorm.DB, userID uint, title, content string, tags []string, pinned int) (*NoteDTO, error) {
	n := &Note{UserID: userID, Title: strings.TrimSpace(title), Content: content, Pinned: pinned}
	var bound []string
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(n).Error; err != nil {
			return err
		}
		names, err := replaceNoteTags(tx, userID, n.ID, tags)
		if err != nil {
			return err
		}
		bound = names
		return nil
	})
	if err != nil {
		return nil, err
	}
	dto := toDTO(n, bound, true)
	return &dto, nil
}

func GetNoteByID(db *gorm.DB, userID, noteID uint) (*NoteDTO, error) {
	n, err := findNoteOwned(db, userID, noteID)
	if err != nil {
		return nil, err
	}
	tagMap, err := loadTagsOfNotes(db, userID, []uint{n.ID})
	if err != nil {
		return nil, err
	}
	dto := toDTO(n, tagMap[n.ID], true)
	return &dto, nil
}

// 查笔记必须同时带 user_id，别人的 ID 直接当不存在处理
func findNoteOwned(db *gorm.DB, userID, noteID uint) (*Note, error) {
	var n Note
	err := db.Where("id = ? AND user_id = ?", noteID, userID).First(&n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoteNotFound
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// 更新：传 nil 表示该字段不动，传空切片表示清空标签
func UpdateNote(db *gorm.DB, userID, noteID uint, title, content *string, tags []string, pinned *int) (*NoteDTO, error) {
	n, err := findNoteOwned(db, userID, noteID)
	if err != nil {
		return nil, err
	}
	fields := map[string]interface{}{}
	if title != nil {
		n.Title = strings.TrimSpace(*title)
		fields["title"] = n.Title
	}
	if content != nil {
		n.Content = *content
		fields["content"] = n.Content
	}
	if pinned != nil {
		n.Pinned = *pinned
		fields["pinned"] = n.Pinned
	}
	var bound []string
	err = db.Transaction(func(tx *gorm.DB) error {
		if len(fields) > 0 {
			fields["updated_at"] = time.Now()
			if err := tx.Model(&Note{}).Where("id = ? AND user_id = ?", noteID, userID).Updates(fields).Error; err != nil {
				return err
			}
		}
		if tags != nil {
			names, err := replaceNoteTags(tx, userID, noteID, tags)
			if err != nil {
				return err
			}
			bound = names
			return cleanOrphanTags(tx, userID)
		}
		m, err := loadTagsOfNotes(tx, userID, []uint{noteID})
		if err != nil {
			return err
		}
		bound = m[noteID]
		return nil
	})
	if err != nil {
		return nil, err
	}
	fresh, err := findNoteOwned(db, userID, noteID)
	if err != nil {
		return nil, err
	}
	dto := toDTO(fresh, bound, true)
	return &dto, nil
}

// 删除笔记连带解绑标签，再顺手清掉变成孤儿的标签
func DeleteNote(db *gorm.DB, userID, noteID uint) error {
	if _, err := findNoteOwned(db, userID, noteID); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("note_id = ? AND user_id = ?", noteID, userID).Delete(&NoteTag{}).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", noteID, userID).Delete(&Note{}).Error; err != nil {
			return err
		}
		return cleanOrphanTags(tx, userID)
	})
}

// 列表 + 搜索 + 标签筛选走同一套 SQL 拼装，避免三份重复代码
func ListNotes(db *gorm.DB, q NoteQuery) ([]NoteDTO, int64, error) {
	tx := db.Model(&Note{}).Where("sys_note.user_id = ?", q.UserID)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + utils.EscapeLike(kw) + "%"
		tx = tx.Where(`(sys_note.title LIKE ? ESCAPE '\' OR sys_note.content LIKE ? ESCAPE '\')`, like, like)
	}
	if tag := strings.TrimSpace(q.Tag); tag != "" {
		tx = tx.Where(`sys_note.id IN (SELECT nt.note_id FROM sys_note_tag nt JOIN sys_tag t ON t.id = nt.tag_id WHERE t.user_id = ? AND t.name = ?)`, q.UserID, tag)
	}
	if q.Pinned == 1 {
		tx = tx.Where("sys_note.pinned = 1")
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	order := "sys_note.pinned desc, sys_note.updated_at desc"
	switch q.OrderBy {
	case "created_asc":
		order = "sys_note.pinned desc, sys_note.created_at asc"
	case "created_desc":
		order = "sys_note.pinned desc, sys_note.created_at desc"
	case "title":
		order = "sys_note.pinned desc, sys_note.title asc"
	}
	var notes []Note
	offset := (q.Page - 1) * q.Size
	if err := tx.Order(order).Offset(offset).Limit(q.Size).Find(&notes).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uint, 0, len(notes))
	for i := range notes {
		ids = append(ids, notes[i].ID)
	}
	tagMap, err := loadTagsOfNotes(db, q.UserID, ids)
	if err != nil {
		return nil, 0, err
	}
	list := make([]NoteDTO, 0, len(notes))
	for i := range notes {
		list = append(list, toDTO(&notes[i], tagMap[notes[i].ID], false))
	}
	return list, total, nil
}

// 概览数据：笔记总数、标签总数、置顶数、最近更新时间
type Overview struct {
	NoteTotal  int64      `json:"note_total"`
	TagTotal   int64      `json:"tag_total"`
	PinnedNum  int64      `json:"pinned_num"`
	LastUpdate *time.Time `json:"last_update"`
}

func GetOverview(db *gorm.DB, userID uint) (*Overview, error) {
	o := &Overview{}
	if err := db.Model(&Note{}).Where("user_id = ?", userID).Count(&o.NoteTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&Tag{}).Where("user_id = ?", userID).Count(&o.TagTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&Note{}).Where("user_id = ? AND pinned = 1", userID).Count(&o.PinnedNum).Error; err != nil {
		return nil, err
	}
	var last Note
	err := db.Where("user_id = ?", userID).Order("updated_at desc").First(&last).Error
	if err == nil {
		t := last.UpdatedAt
		o.LastUpdate = &t
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return o, nil
}
