package models

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"noteapp/utils"
)

// 用户表。Password 存的是"盐$哈希"，json 标签是 "-" 防止误序列化出去
type User struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Password  string    `gorm:"size:160;not null" json:"-"`
	Nickname  string    `gorm:"size:32" json:"nickname"`
	Status    int       `gorm:"default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (User) TableName() string { return "sys_user" }

var (
	ErrUserExists    = errors.New("用户名已被占用")
	ErrUserNotFound  = errors.New("用户不存在")
	ErrUserDisabled  = errors.New("账号已被禁用")
	ErrPasswordWrong = errors.New("密码错误")
)

// 注册：先查重再落库。用户名统一转小写，避免 Abc / abc 视为两个人
func CreateUser(db *gorm.DB, username, password, nickname string) (*User, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	var count int64
	if err := db.Model(&User{}).Where("username = ?", uname).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrUserExists
	}
	hashed, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	if nickname == "" {
		nickname = uname
	}
	u := &User{Username: uname, Password: hashed, Nickname: nickname, Status: 1}
	if err := db.Create(u).Error; err != nil {
		// 并发注册同名时唯一索引会兜底报错，翻译成业务错误
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return u, nil
}

func FindUserByName(db *gorm.DB, username string) (*User, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	var u User
	err := db.Where("username = ?", uname).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func FindUserByID(db *gorm.DB, id uint) (*User, error) {
	var u User
	err := db.First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// 登录校验：用户不存在和密码错误分开返回，方便控制器给不同提示
func VerifyLogin(db *gorm.DB, username, password string) (*User, error) {
	u, err := FindUserByName(db, username)
	if err != nil {
		return nil, err
	}
	if u.Status != 1 {
		return nil, ErrUserDisabled
	}
	if !utils.CheckPassword(password, u.Password) {
		return nil, ErrPasswordWrong
	}
	return u, nil
}

func UpdatePassword(db *gorm.DB, userID uint, oldPwd, newPwd string) error {
	u, err := FindUserByID(db, userID)
	if err != nil {
		return err
	}
	if !utils.CheckPassword(oldPwd, u.Password) {
		return ErrPasswordWrong
	}
	hashed, err := utils.HashPassword(newPwd)
	if err != nil {
		return err
	}
	return db.Model(u).Update("password", hashed).Error
}

func UpdateNickname(db *gorm.DB, userID uint, nickname string) (*User, error) {
	u, err := FindUserByID(db, userID)
	if err != nil {
		return nil, err
	}
	if err := db.Model(u).Update("nickname", nickname).Error; err != nil {
		return nil, err
	}
	u.Nickname = nickname
	return u, nil
}
