// 多串口设备固件升级工具 - 服务端入口
// 提供 HTTP API 和静态文件服务
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"reglove/internal/httpapi"
	"reglove/internal/upgrade"
)

//go:embed web/*
var webFS embed.FS

func main() {
	// 命令行参数
	addr := flag.String("addr", ":1211", "HTTP 服务监听地址（例如: :1211 或 1211 或 0.0.0.0:1211）")
	webDir := flag.String("web", "", "静态文件目录（默认自动检测）")
	debug := flag.Bool("debug", false, "启用调试模式")
	flag.Parse()

	// 配置日志
	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))
	slog.SetDefault(logger)

	// 规范化地址格式
	listenAddr := normalizeAddr(*addr)

	slog.Info("多串口固件升级工具启动中...", "addr", listenAddr)

	// 创建升级管理器
	manager := upgrade.NewUpgradeManager()

	// 创建 HTTP 处理器
	handler := httpapi.NewHandler(manager)

	// 创建路由
	mux := http.NewServeMux()

	// 注册 API 路由
	handler.RegisterRoutes(mux)

	// 确定静态文件目录
	// 优先级：命令行参数 > 本地 web 目录 > 嵌入的文件系统
	staticDir := *webDir

	if staticDir != "" {
		// 1. 使用命令行指定的目录
		if info, err := os.Stat(staticDir); err != nil || !info.IsDir() {
			slog.Error("指定的 web 目录不存在", "path", staticDir)
			os.Exit(1)
		}
		absStaticDir, _ := filepath.Abs(staticDir)
		slog.Info("使用外部静态文件目录（开发模式）", "path", absStaticDir)
		mux.Handle("/", http.FileServer(http.Dir(staticDir)))

	} else if info, err := os.Stat("web"); err == nil && info.IsDir() {
		// 2. 使用当前目录下的 web 目录（开发模式）
		absStaticDir, _ := filepath.Abs("web")
		slog.Info("使用本地 web 目录（开发模式）", "path", absStaticDir)
		mux.Handle("/", http.FileServer(http.Dir("web")))

	} else {
		// 3. 使用嵌入的文件系统（生产模式）
		slog.Info("使用嵌入的 web 文件（生产模式）")
		webContent, err := fs.Sub(webFS, "web")
		if err != nil {
			slog.Error("获取嵌入的 web 文件失败", "error", err)
			os.Exit(1)
		}
		mux.Handle("/", http.FileServer(http.FS(webContent)))
	}

	// 启动 HTTP 服务
	slog.Info("HTTP 服务已启动", "url", getServiceURL(listenAddr))
	if err := http.ListenAndServe(listenAddr, mux); err != nil {
		slog.Error("HTTP 服务启动失败", "error", err)
		os.Exit(1)
	}
}

// normalizeAddr 规范化地址格式
// 支持多种输入格式：
//   - "1211" -> ":1211"
//   - ":1211" -> ":1211"
//   - "0.0.0.0:1211" -> "0.0.0.0:1211"
//   - "192.168.1.100:1211" -> "192.168.1.100:1211"
func normalizeAddr(addr string) string {
	if addr == "" {
		return ":1211"
	}

	// 如果已经包含冒号，直接返回
	if addr[0] == ':' {
		return addr
	}

	// 检查是否包含冒号（例如 0.0.0.0:1211）
	for i := 0; i < len(addr); i++ {
		if addr[i] == ':' {
			return addr
		}
	}

	// 纯数字端口，添加冒号前缀
	return ":" + addr
}

// getServiceURL 获取服务访问 URL
func getServiceURL(addr string) string {
	if addr == "" || addr[0] == ':' {
		// 监听所有接口
		port := addr
		if port == "" {
			port = ":1211"
		}
		return "http://localhost" + port
	}

	// 指定了 IP 地址
	return "http://" + addr
}
