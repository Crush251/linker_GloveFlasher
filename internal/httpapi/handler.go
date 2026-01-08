// Package httpapi 提供 HTTP API 接口
// 包括串口枚举、升级启动、状态查询等接口
package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"reglove/internal/serial"
	"reglove/internal/upgrade"
)

// Handler HTTP 请求处理器
type Handler struct {
	manager *upgrade.UpgradeManager // 升级任务管理器
}

// NewHandler 创建新的 HTTP 处理器
func NewHandler(manager *upgrade.UpgradeManager) *Handler {
	return &Handler{
		manager: manager,
	}
}

// RegisterRoutes 注册所有 API 路由
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// API 路由（兼容 Go 1.21 及以下版本）
	mux.HandleFunc("/api/ports", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		h.handleGetPorts(w, r)
	})

	mux.HandleFunc("/api/upgrade", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		h.handleStartUpgrade(w, r)
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		h.handleGetStatus(w, r)
	})

	mux.HandleFunc("/api/query", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		h.handleQuery(w, r)
	})
}

// handleGetPorts 处理获取串口列表请求
// GET /api/ports
// 返回系统中所有可用的串口列表
func (h *Handler) handleGetPorts(w http.ResponseWriter, r *http.Request) {
	slog.Info("收到获取串口列表请求")

	ports, err := serial.ListPorts()
	if err != nil {
		slog.Error("枚举串口失败", "error", err)
		h.jsonError(w, "枚举串口失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 如果没有找到串口，返回空数组而不是 null
	if ports == nil {
		ports = []serial.PortInfo{}
	}

	slog.Info("找到串口", "count", len(ports))
	h.jsonResponse(w, ports)
}

// UpgradeRequest 升级请求参数
type UpgradeRequest struct {
	Ports    []string // 要升级的串口列表
	Firmware []byte   // 固件数据
}

// handleStartUpgrade 处理启动升级请求
// POST /api/upgrade
// 使用 multipart/form-data 格式，包含 ports 和 file 字段
func (h *Handler) handleStartUpgrade(w http.ResponseWriter, r *http.Request) {
	slog.Info("收到启动升级请求")

	// 解析 multipart 表单，限制最大 128MB
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		slog.Error("解析表单失败", "error", err)
		h.jsonError(w, "解析表单失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	// 获取串口列表
	portsJSON := r.FormValue("ports")
	if portsJSON == "" {
		h.jsonError(w, "缺少 ports 参数", http.StatusBadRequest)
		return
	}

	var ports []string
	if err := json.Unmarshal([]byte(portsJSON), &ports); err != nil {
		slog.Error("解析串口列表失败", "error", err)
		h.jsonError(w, "解析串口列表失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	if len(ports) == 0 {
		h.jsonError(w, "请至少选择一个串口", http.StatusBadRequest)
		return
	}

	// 获取固件文件
	file, header, err := r.FormFile("file")
	if err != nil {
		slog.Error("获取固件文件失败", "error", err)
		h.jsonError(w, "获取固件文件失败: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	// 读取固件内容
	firmware, err := io.ReadAll(file)
	if err != nil {
		slog.Error("读取固件文件失败", "error", err)
		h.jsonError(w, "读取固件文件失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if len(firmware) == 0 {
		h.jsonError(w, "固件文件为空", http.StatusBadRequest)
		return
	}

	// 解析波特率（可选，默认 2000000）
	baudRateStr := r.FormValue("baudRate")
	baudRate := 2000000 // 默认值
	if baudRateStr != "" {
		if br, err := strconv.Atoi(baudRateStr); err == nil && br > 0 {
			baudRate = br
		}
	}

	slog.Info("开始升级任务",
		"ports", ports,
		"firmware_name", header.Filename,
		"firmware_size", len(firmware),
		"baudRate", baudRate)

	// 清除之前的状态，开始新的升级任务
	h.manager.ClearStatus()
	h.manager.StartUpgradeWithBaudRate(ports, firmware, baudRate)

	// 返回成功响应
	h.jsonResponse(w, map[string]interface{}{
		"success": true,
		"message": "升级任务已启动",
		"ports":   ports,
	})
}

// handleGetStatus 处理获取升级状态请求
// GET /api/status
// 返回所有端口的升级状态
func (h *Handler) handleGetStatus(w http.ResponseWriter, r *http.Request) {
	status := h.manager.GetAllStatus()

	// 如果没有状态，返回空数组
	if status == nil {
		status = []upgrade.UpgradeStatus{}
	}

	h.jsonResponse(w, status)
}

// jsonResponse 发送 JSON 响应
func (h *Handler) jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("编码 JSON 响应失败", "error", err)
	}
}

// ErrorResponse 错误响应结构
type ErrorResponse struct {
	Error   bool   `json:"error"`
	Message string `json:"message"`
}

// jsonError 发送 JSON 错误响应
func (h *Handler) jsonError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(ErrorResponse{
		Error:   true,
		Message: message,
	})
}

// QueryRequest 查询请求参数
type QueryRequest struct {
	Ports    []string `json:"ports"`    // 要查询的串口列表
	BaudRate int      `json:"baudRate"` // 波特率
}

// QueryResult 查询结果
type QueryResult struct {
	Port      string `json:"port"`      // 串口名称
	Success   bool   `json:"success"`   // 是否成功
	HWVersion string `json:"hwVersion"` // 硬件版本号
	HandType  string `json:"handType"`  // 手类型
	Error     string `json:"error"`     // 错误信息（失败时）
}

// handleQuery 处理状态查询请求
// POST /api/query
// 请求：{"ports": ["COM3", "COM4"], "baudRate": 2000000}
// 响应：[{"port": "COM3", "success": true, "hwVersion": "1.2.3.4", "handType": "左手"}, ...]
func (h *Handler) handleQuery(w http.ResponseWriter, r *http.Request) {
	slog.Info("收到状态查询请求")

	// 解析 JSON 请求
	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		slog.Error("解析请求失败", "error", err)
		h.jsonError(w, "解析请求失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Ports) == 0 {
		h.jsonError(w, "请至少选择一个串口", http.StatusBadRequest)
		return
	}

	// 默认波特率
	if req.BaudRate <= 0 {
		req.BaudRate = 2000000
	}

	slog.Info("开始查询设备状态", "ports", req.Ports, "baudRate", req.BaudRate)

	// 并发查询所有串口
	results := make([]QueryResult, len(req.Ports))
	var wg sync.WaitGroup

	for i, portName := range req.Ports {
		wg.Add(1)
		go func(idx int, port string) {
			defer wg.Done()
			results[idx] = h.queryPort(port, req.BaudRate)
		}(i, portName)
	}

	wg.Wait()

	slog.Info("查询完成", "total", len(results))
	h.jsonResponse(w, results)
}

// queryPort 查询单个串口的设备状态
func (h *Handler) queryPort(portName string, baudRate int) QueryResult {
	result := QueryResult{
		Port:    portName,
		Success: false,
	}

	// 打开串口
	mode := serial.CustomMode(baudRate)
	sp, err := serial.Open(portName, mode)
	if err != nil {
		result.Error = fmt.Sprintf("打开串口失败: %v", err)
		slog.Error("打开串口失败", "port", portName, "error", err)
		return result
	}
	defer sp.Close()

	// 清空缓冲区
	sp.Flush()

	// 构建查询帧
	queryFrame := upgrade.BuildQueryFrame()
	slog.Debug("发送查询帧", "port", portName, "frame", fmt.Sprintf("% 02X", queryFrame))

	// 发送查询命令
	if _, err := sp.Write(queryFrame); err != nil {
		result.Error = fmt.Sprintf("发送命令失败: %v", err)
		slog.Error("发送命令失败", "port", portName, "error", err)
		return result
	}

	// 读取响应（超时3秒）
	buf := make([]byte, 256)
	var response []byte
	startTime := time.Now()
	timeout := time.Second * 3

	for time.Since(startTime) < timeout {
		n, err := sp.ReadWithTimeout(buf, time.Millisecond*100)
		if err != nil {
			continue
		}
		if n > 0 {
			response = append(response, buf[:n]...)

			// 检查是否收到完整帧（至少9字节）
			if len(response) >= 9 {
				// 查找帧头
				for i := 0; i < len(response); i++ {
					if response[i] == 0x5D && len(response) >= i+9 {
						frame := response[i : i+9]
						slog.Debug("收到响应帧", "port", portName, "frame", fmt.Sprintf("% 02X", frame))

						// 解析响应
						status, err := upgrade.ParseQueryResponse(frame)
						if err != nil {
							result.Error = fmt.Sprintf("解析响应失败: %v", err)
							slog.Error("解析响应失败", "port", portName, "error", err)
							return result
						}

						// 成功
						result.Success = true
						result.HWVersion = status.GetVersionString()
						result.HandType = status.GetHandTypeString()
						slog.Info("查询成功", "port", portName, "version", result.HWVersion, "hand", result.HandType)
						return result
					}
				}
			}
		}
	}

	// 超时
	result.Error = "读取响应超时"
	slog.Warn("读取响应超时", "port", portName)
	return result
}
