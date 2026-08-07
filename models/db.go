package models

import (
	"log"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"noteapp/config"
)

var db *gorm.DB

// 打开 SQLite 本地文件库。busy_timeout 是必须的，
// 否则多 goroutine 并发写会直接抛 database is locked
func InitDB(cfg *config.Config) (*gorm.DB, error) {
	dsn := cfg.DBPath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	level := logger.Silent
	if cfg.RunMode == "debug" {
		level = logger.Warn
	}
	conn, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:                                   logger.Default.LogMode(level),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := conn.DB()
	if err != nil {
		return nil, err
	}
	// SQLite 写是串行的，连接池开太大反而更容易撞锁
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)
	db = conn
	return conn, nil
}

func DB() *gorm.DB { return db }

func AutoMigrate(conn *gorm.DB) error {
	if err := conn.AutoMigrate(&User{}, &Note{}, &Tag{}, &NoteTag{}); err != nil {
		return err
	}
	log.Println("数据库表结构检查完成")
	return nil
}

func Close(conn *gorm.DB) {
	if conn == nil {
		return
	}
	if sqlDB, err := conn.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
