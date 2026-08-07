package models

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 标签按用户隔离，两个人可以各自有同名标签
type Tag struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index:idx_tag_user_name,unique;not null" json:"user_id"`
	Name      string    `gorm:"size:32;index:idx_tag_user_name,unique;not null" json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func (Tag) TableName() string { return "sys_tag" }

// 笔记和标签的中间表，手写而不是让 GORM 自动建，方便加索引和统计
type NoteTag struct {
	ID     uint `gorm:"primaryKey" json:"id"`
	NoteID uint `gorm:"index:idx_note_tag,unique;not null" json:"note_id"`
	TagID  uint `gorm:"index:idx_note_tag,unique;index;not null" json:"tag_id"`
	UserID uint `gorm:"index;not null" json:"user_id"`
}

func (NoteTag) TableName() string { return "sys_note_tag" }

// 带笔记数量的标签，给标签列表接口用
type TagStat struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	NoteCount int64  `json:"note_count"`
}

var ErrTagNotFound = errors.New("标签不存在")

// 有就取、没有就建。并发下靠唯一索引兜底，冲突了再查一次
func FirstOrCreateTag(db *gorm.DB, userID uint, name string) (*Tag, error) {
	n := strings.TrimSpace(name)
	var t Tag
	err := db.Where("user_id = ? AND name = ?", userID, n).First(&t).Error
	if err == nil {
		return &t, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	t = Tag{UserID: userID, Name: n}
	if err := db.Create(&t).Error; err != nil {
		var exist Tag
		if e := db.Where("user_id = ? AND name = ?", userID, n).First(&exist).Error; e == nil {
			return &exist, nil
		}
		return nil, err
	}
	return &t, nil
}

func ListTagsByUser(db *gorm.DB, userID uint) ([]Tag, error) {
	var list []Tag
	err := db.Where("user_id = ?", userID).Order("name asc").Find(&list).Error
	return list, err
}

// 一次 join 把每个标签下的笔记数查出来，避免 N+1
func ListTagStats(db *gorm.DB, userID uint) ([]TagStat, error) {
	var stats []TagStat
	err := db.Table("sys_tag AS t").
		Select("t.id AS id, t.name AS name, COUNT(nt.id) AS note_count").
		Joins("LEFT JOIN sys_note_tag AS nt ON nt.tag_id = t.id").
		Where("t.user_id = ?", userID).
		Group("t.id, t.name").
		Order("note_count desc, t.name asc").
		Scan(&stats).Error
	if stats == nil {
		stats = []TagStat{}
	}
	return stats, err
}

func FindTagByName(db *gorm.DB, userID uint, name string) (*Tag, error) {
	var t Tag
	err := db.Where("user_id = ? AND name = ?", userID, strings.TrimSpace(name)).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTagNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func FindTagByID(db *gorm.DB, userID, tagID uint) (*Tag, error) {
	var t Tag
	err := db.Where("user_id = ? AND id = ?", userID, tagID).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTagNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// 删标签连带解绑关系，两步放一个事务里，别留下悬空关联
func DeleteTag(db *gorm.DB, userID, tagID uint) error {
	if _, err := FindTagByID(db, userID, tagID); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tag_id = ? AND user_id = ?", tagID, userID).Delete(&NoteTag{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND user_id = ?", tagID, userID).Delete(&Tag{}).Error
	})
}

// 重设某条笔记的标签：先清空旧关系再插新的，调用方保证在事务里
func replaceNoteTags(tx *gorm.DB, userID, noteID uint, names []string) ([]string, error) {
	if err := tx.Where("note_id = ? AND user_id = ?", noteID, userID).Delete(&NoteTag{}).Error; err != nil {
		return nil, err
	}
	result := make([]string, 0, len(names))
	for _, name := range names {
		tag, err := FirstOrCreateTag(tx, userID, name)
		if err != nil {
			return nil, err
		}
		rel := NoteTag{NoteID: noteID, TagID: tag.ID, UserID: userID}
		if err := tx.Create(&rel).Error; err != nil {
			return nil, err
		}
		result = append(result, tag.Name)
	}
	return result, nil
}

// 批量取笔记的标签名，一次查完按 noteID 分组，列表接口用它避免逐条查
func loadTagsOfNotes(db *gorm.DB, userID uint, noteIDs []uint) (map[uint][]string, error) {
	out := make(map[uint][]string, len(noteIDs))
	if len(noteIDs) == 0 {
		return out, nil
	}
	type row struct {
		NoteID uint
		Name   string
	}
	var rows []row
	err := db.Table("sys_note_tag AS nt").
		Select("nt.note_id AS note_id, t.name AS name").
		Joins("JOIN sys_tag AS t ON t.id = nt.tag_id").
		Where("nt.user_id = ? AND nt.note_id IN ?", userID, noteIDs).
		Order("t.name asc").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.NoteID] = append(out[r.NoteID], r.Name)
	}
	return out, nil
}

// 清掉没有任何笔记引用的标签，笔记删除后调用一次
func cleanOrphanTags(tx *gorm.DB, userID uint) error {
	return tx.Exec(`DELETE FROM sys_tag WHERE user_id = ? AND id NOT IN (SELECT tag_id FROM sys_note_tag WHERE user_id = ?)`, userID, userID).Error
}
