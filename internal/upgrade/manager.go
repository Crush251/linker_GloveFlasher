// Package upgrade 提供固件升级管理功能
// 实现多串口并发升级，根据《摇操手套升级协议文档》进行通信
package upgrade

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"reglove/internal/serial"
)

// UpgradeStatus 表示单个端口的升级状态
type UpgradeStatus struct {
	Port     string `json:"port"`     // 串口名称
	Status   string `json:"status"`   // 状态：idle, uploading, success, failed
	Progress int    `json:"progress"` // 进度百分比 0-100
	Message  string `json:"message"`  // 当前步骤描述或错误信息
}

// 状态常量
const (
	StatusIdle      = "idle"      // 空闲状态
	StatusUploading = "uploading" // 上传中
	StatusSuccess   = "success"   // 升级成功
	StatusFailed    = "failed"    // 升级失败
)

// UpgradeManager 升级任务管理器
// 负责管理多个串口的并发升级任务
type UpgradeManager struct {
	mu      sync.RWMutex                  // 读写锁，保护状态数据
	status  map[string]*UpgradeStatus     // 各端口的升级状态
	cancels map[string]context.CancelFunc // 各端口的取消函数
}

// NewUpgradeManager 创建新的升级管理器
func NewUpgradeManager() *UpgradeManager {
	return &UpgradeManager{
		status:  make(map[string]*UpgradeStatus),
		cancels: make(map[string]context.CancelFunc),
	}
}

// GetAllStatus 获取所有端口的升级状态
// 返回状态列表的副本，避免外部修改
func (m *UpgradeManager) GetAllStatus() []UpgradeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]UpgradeStatus, 0, len(m.status))
	for _, s := range m.status {
		result = append(result, *s)
	}
	return result
}

// GetStatus 获取指定端口的升级状态
func (m *UpgradeManager) GetStatus(port string) *UpgradeStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if s, ok := m.status[port]; ok {
		copyStatus := *s
		return &copyStatus
	}
	return nil
}

// updateStatus 更新指定端口的状态（内部使用）
func (m *UpgradeManager) updateStatus(port, status string, progress int, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.status[port]; ok {
		s.Status = status
		s.Progress = progress
		s.Message = message
	}
}

// StartUpgrade 启动多端口升级任务（使用默认波特率）
// ports: 要升级的串口列表
// firmware: 固件数据
func (m *UpgradeManager) StartUpgrade(ports []string, firmware []byte) {
	m.StartUpgradeWithBaudRate(ports, firmware, 2000000)
}

// StartUpgradeWithBaudRate 启动多端口升级任务（支持自定义波特率）
// ports: 要升级的串口列表
// firmware: 固件数据
// baudRate: 串口波特率
func (m *UpgradeManager) StartUpgradeWithBaudRate(ports []string, firmware []byte, baudRate int) {
	// 为每个端口创建初始状态
	m.mu.Lock()
	for _, port := range ports {
		m.status[port] = &UpgradeStatus{
			Port:     port,
			Status:   StatusUploading,
			Progress: 0,
			Message:  "准备开始升级...",
		}
	}
	m.mu.Unlock()

	// 为每个端口启动一个 goroutine 执行升级
	var wg sync.WaitGroup
	for _, port := range ports {
		wg.Add(1)
		go func(portName string) {
			defer wg.Done()

			// 创建带取消功能的上下文
			ctx, cancel := context.WithCancel(context.Background())
			m.mu.Lock()
			m.cancels[portName] = cancel
			m.mu.Unlock()

			// 执行升级流程
			m.UpgradePort(ctx, portName, firmware, baudRate)

			// 清理取消函数
			m.mu.Lock()
			delete(m.cancels, portName)
			m.mu.Unlock()
		}(port)
	}

	// 后台等待所有任务完成
	go func() {
		wg.Wait()
		slog.Info("所有升级任务已完成")
	}()
}

// CancelUpgrade 取消指定端口的升级任务
func (m *UpgradeManager) CancelUpgrade(port string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cancel, ok := m.cancels[port]; ok {
		cancel()
		delete(m.cancels, port)
	}
}

// CancelAll 取消所有升级任务
func (m *UpgradeManager) CancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for port, cancel := range m.cancels {
		cancel()
		delete(m.cancels, port)
		if s, ok := m.status[port]; ok {
			s.Status = StatusFailed
			s.Message = "升级已取消"
		}
	}
}

// ClearStatus 清除所有状态（用于新一轮升级前）
func (m *UpgradeManager) ClearStatus() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = make(map[string]*UpgradeStatus)
}

// UpgradePort 执行单个端口的升级流程
// 升级流程按协议分为三个阶段：
// 1. 升级请求（SubCmd=0x01）
// 2. 升级中（SubCmd=0x02）- 分包发送数据
// 3. 升级结束（SubCmd=0x03）
func (m *UpgradeManager) UpgradePort(ctx context.Context, portName string, firmware []byte, baudRate int) {
	slog.Info("开始升级", "port", portName, "firmware_size", len(firmware), "baudRate", baudRate)

	// 计算固件相关参数
	totalPackets := CalcTotalPackets(len(firmware))
	firmwareChecksum := CalcFirmwareChecksum(firmware)
	packets := SplitFirmware(firmware)

	slog.Info("固件分析完成",
		"port", portName,
		"total_packets", totalPackets,
		"checksum", fmt.Sprintf("0x%04X", firmwareChecksum))

	// ========== 阶段0：打开串口 ==========
	m.updateStatus(portName, StatusUploading, 0, "正在打开串口...")

	sp, err := serial.Open(portName, serial.CustomMode(baudRate))
	if err != nil {
		slog.Error("打开串口失败", "port", portName, "error", err)
		m.updateStatus(portName, StatusFailed, 0, fmt.Sprintf("打开串口失败: %v", err))
		return
	}
	defer sp.Close()

	// 清空接收缓冲区
	sp.Flush()

	// ========== 阶段1：升级请求 ==========
	m.updateStatus(portName, StatusUploading, 5, "发送升级请求...")
	slog.Debug("发送升级请求", "port", portName, "total_packets", totalPackets)

	if err := m.sendUpgradeRequest(ctx, sp, totalPackets); err != nil {
		slog.Error("升级请求失败", "port", portName, "error", err)
		m.updateStatus(portName, StatusFailed, 5, fmt.Sprintf("升级请求失败: %v", err))
		return
	}
	slog.Info("升级请求成功", "port", portName)

	// ========== 阶段2：升级中（发送数据包） ==========
	for i, packet := range packets {
		select {
		case <-ctx.Done():
			m.updateStatus(portName, StatusFailed, 0, "升级已取消")
			return
		default:
		}

		// 包计数从 1 开始
		pktCount := uint16(i + 1)

		// 计算进度：5% - 90% 用于数据传输
		progress := 5 + int(float64(pktCount)/float64(totalPackets)*85)
		m.updateStatus(portName, StatusUploading, progress,
			fmt.Sprintf("正在发送第 %d/%d 包", pktCount, totalPackets))

		slog.Debug("发送数据包",
			"port", portName,
			"packet", pktCount,
			"total", totalPackets,
			"size", len(packet))

		if err := m.sendDataPacket(ctx, sp, totalPackets, pktCount, packet); err != nil {
			slog.Error("发送数据包失败",
				"port", portName,
				"packet", pktCount,
				"error", err)
			m.updateStatus(portName, StatusFailed, progress,
				fmt.Sprintf("发送第 %d 包失败: %v", pktCount, err))
			return
		}
	}

	// ========== 阶段3：升级结束 ==========
	m.updateStatus(portName, StatusUploading, 95, "发送升级结束命令...")
	slog.Debug("发送升级结束", "port", portName, "checksum", fmt.Sprintf("0x%04X", firmwareChecksum))

	if err := m.sendUpgradeEnd(ctx, sp, totalPackets, firmwareChecksum); err != nil {
		slog.Error("升级结束命令失败", "port", portName, "error", err)
		m.updateStatus(portName, StatusFailed, 95, fmt.Sprintf("升级结束失败: %v", err))
		return
	}

	// ========== 升级完成 ==========
	m.updateStatus(portName, StatusSuccess, 100, "升级完成")
	slog.Info("升级完成", "port", portName)
}

// sendUpgradeRequest 发送升级请求（阶段1）
// 请求帧：5D 08 05 01 [包总数2B] 00 00 [校验]
// 响应帧：5D 08 02 01 [状态] [校验]
func (m *UpgradeManager) sendUpgradeRequest(ctx context.Context, sp *serial.SerialPort, totalPackets uint16) error {
	frame := BuildUpgradeRequestFrame(totalPackets)
	slog.Debug("升级请求帧", "hex", fmt.Sprintf("% 02X", frame))
	return m.sendAndWaitResponse(ctx, sp, frame, SubCmdRequest, "升级请求")
}

// sendDataPacket 发送数据包（阶段2）
// 请求帧：5D 08 [长度] 02 [包总数2B] [包计数2B] [数据] [校验]
// 响应帧：5D 08 02 02 [状态] [校验]
func (m *UpgradeManager) sendDataPacket(ctx context.Context, sp *serial.SerialPort, totalPackets, pktCount uint16, data []byte) error {
	frame := BuildDataPacketFrame(totalPackets, pktCount, data)
	return m.sendAndWaitResponse(ctx, sp, frame, SubCmdData, fmt.Sprintf("数据包 %d", pktCount))
}

// sendUpgradeEnd 发送升级结束（阶段3）
// 请求帧：5D 08 07 03 [包总数2B] 00 00 [校验和2B] [校验]
// 响应帧：5D 08 02 03 [状态] [校验]
func (m *UpgradeManager) sendUpgradeEnd(ctx context.Context, sp *serial.SerialPort, totalPackets uint16, firmwareChecksum uint16) error {
	frame := BuildUpgradeEndFrame(totalPackets, firmwareChecksum)
	slog.Debug("升级结束帧", "hex", fmt.Sprintf("% 02X", frame))
	return m.sendAndWaitResponse(ctx, sp, frame, SubCmdEnd, "升级结束")
}

// sendAndWaitResponse 发送帧并等待响应
// 支持重试机制
func (m *UpgradeManager) sendAndWaitResponse(ctx context.Context, sp *serial.SerialPort, frame []byte, expectedSubCmd byte, desc string) error {
	for retry := 0; retry < MaxRetries; retry++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		fmt.Println(frame)
		// 发送帧
		if _, err := sp.Write(frame); err != nil {
			slog.Warn("发送帧失败，准备重试", "desc", desc, "retry", retry+1, "error", err)
			time.Sleep(time.Millisecond * 100)
			continue
		}

		// 等待响应
		resp, err := m.readResponse(sp, time.Second*3)
		if err != nil {
			slog.Warn("读取响应失败，准备重试", "desc", desc, "retry", retry+1, "error", err)
			continue
		}

		slog.Debug("收到响应", "desc", desc, "hex", fmt.Sprintf("% 02X", resp))

		// 解析响应帧
		respFrame, err := ParseResponseFrame(resp)
		if err != nil {
			slog.Warn("解析响应失败，准备重试", "desc", desc, "retry", retry+1, "error", err)
			continue
		}

		// 检查子命令是否匹配
		if respFrame.SubCmd != expectedSubCmd {
			slog.Warn("子命令不匹配，准备重试",
				"desc", desc,
				"retry", retry+1,
				"expected", fmt.Sprintf("0x%02X", expectedSubCmd),
				"got", fmt.Sprintf("0x%02X", respFrame.SubCmd))
			continue
		}

		// 检查状态
		if respFrame.IsSuccess() {
			return nil
		}

		if respFrame.IsFailed() {
			slog.Warn("设备返回失败状态，准备重试", "desc", desc, "retry", retry+1)
			continue
		}
	}

	return fmt.Errorf("%w: %s", ErrMaxRetries, desc)
}

// readResponse 从串口读取响应帧
// 响应帧格式：帧头(5D) + 命令(08) + 长度 + 子命令 + 状态 + [数据区] + 校验
func (m *UpgradeManager) readResponse(sp *serial.SerialPort, timeout time.Duration) ([]byte, error) {
	buf := make([]byte, 256)
	var response []byte
	startTime := time.Now()

	for time.Since(startTime) < timeout {
		//n, err := sp.ReadWithTimeout(buf, time.Millisecond*100)
		n, err := sp.Read(buf)
		//直接 打印一下buf
		slog.Debug("读取响应", "buf", fmt.Sprintf("% 02X", buf[:n]))
		if err != nil {
			continue
		}
		if n > 0 {
			response = append(response, buf[:n]...)

			// 检查是否收到足够的数据来判断帧长度
			// 最小帧：帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 状态(1) + 校验(1) = 6
			if len(response) >= 6 {
				// 找到帧头位置
				headerIdx := -1
				for i := 0; i < len(response); i++ {
					if response[i] == FrameHeader {
						headerIdx = i
						break
					}
				}

				if headerIdx >= 0 && len(response) > headerIdx+2 {
					// 获取长度字段
					length := response[headerIdx+2]
					// 计算期望的帧总长度
					expectedLen := 3 + int(length) + 1 // 帧头+命令+长度 + 长度值 + 校验

					// 检查是否收到完整帧
					if len(response) >= headerIdx+expectedLen {
						return response[headerIdx : headerIdx+expectedLen], nil
					}
				}
			}
		}
	}

	if len(response) > 0 {
		return response, nil
	}
	return nil, ErrTimeout
}
