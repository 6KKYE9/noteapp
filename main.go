package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"noteapp/config"
	"noteapp/models"
	"noteapp/routers"
)

func main() {
	log.SetFlags(log.LstdFlags)
	cfg := config.Load()
	log.Printf("正在启动 %s", cfg.FullName())
	if cfg.UsingDefaultSecret() {
		log.Println("警告：当前使用的是默认 JWT 密钥，正式部署前请通过环境变量 NOTE_JWT_SECRET 替换")
	}

	conn, err := models.InitDB(cfg)
	if err != nil {
		log.Fatalf("数据库打开失败：%v", err)
	}
	defer models.Close(conn)
	if err := models.AutoMigrate(conn); err != nil {
		log.Fatalf("建表失败：%v", err)
	}
	log.Printf("SQLite 数据文件：%s", cfg.DBPath)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           routers.Setup(cfg),
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// HTTP 服务单开一条 goroutine，主协程等着收退出信号或启动错误
	errCh := make(chan error, 1)
	go func() {
		log.Printf("服务已启动，监听 %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-quit:
		log.Println("收到退出信号，正在关闭服务")
	case err := <-errCh:
		log.Printf("服务异常退出：%v", err)
	}

	// 给在途请求 5 秒收尾，避免直接掐断连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("关闭超时：%v", err)
	}
	log.Println("服务已退出")
}
