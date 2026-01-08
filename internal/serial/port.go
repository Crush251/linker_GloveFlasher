// Package serial 提供串口通信的封装功能
// 包括串口枚举、打开、读写等操作
package serial

import (
	"fmt"
	"path/filepath"
	"runtime"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// PortInfo 表示一个串口设备的信息
type PortInfo struct {
	Name string `json:"name"` // 串口名称，如 /dev/ttyUSB0 或 COM3
	Desc string `json:"desc"` // 串口描述信息
}

// SerialPort 封装串口操作
type SerialPort struct {
	port     serial.Port
	portName string
}

// DefaultMode 返回默认的串口配置
// 波特率 2000000，8 数据位，1 停止位，无校验
func DefaultMode() *serial.Mode {
	return &serial.Mode{
		BaudRate: 2000000,
		DataBits: 8,
		StopBits: serial.OneStopBit,
		Parity:   serial.NoParity,
	}
}

// CustomMode 返回自定义波特率的串口配置
// baudRate: 自定义波特率，8 数据位，1 停止位，无校验
func CustomMode(baudRate int) *serial.Mode {
	return &serial.Mode{
		BaudRate: baudRate,
		DataBits: 8,
		StopBits: serial.OneStopBit,
		Parity:   serial.NoParity,
	}
}

// ListPorts 枚举系统中所有可用的串口
// 根据不同操作系统采用不同的扫描策略
func ListPorts() ([]PortInfo, error) {
	var ports []PortInfo

	// 使用串口库的枚举功能获取详细端口列表
	detailedPorts, err := enumerator.GetDetailedPortsList()
	if err == nil && len(detailedPorts) > 0 {
		for _, p := range detailedPorts {
			desc := p.Product
			if desc == "" {
				desc = p.Name
			}
			if p.IsUSB {
				desc = fmt.Sprintf("USB: %s (VID:%s PID:%s)", desc, p.VID, p.PID)
			}
			ports = append(ports, PortInfo{
				Name: p.Name,
				Desc: desc,
			})
		}
		return ports, nil
	}

	// 如果枚举失败，根据操作系统使用不同的兜底策略
	switch runtime.GOOS {
	case "windows":
		ports = listWindowsPorts()
	case "linux":
		ports = listLinuxPorts()
	case "darwin":
		ports = listDarwinPorts()
	default:
		return nil, fmt.Errorf("不支持的操作系统: %s", runtime.GOOS)
	}

	return ports, nil
}

// listWindowsPorts 在 Windows 上枚举串口
// 尝试 COM1 到 COM256
func listWindowsPorts() []PortInfo {
	var ports []PortInfo
	for i := 1; i <= 256; i++ {
		portName := fmt.Sprintf("COM%d", i)
		// 尝试打开端口来检测是否存在
		port, err := serial.Open(portName, DefaultMode())
		if err == nil {
			port.Close()
			ports = append(ports, PortInfo{
				Name: portName,
				Desc: fmt.Sprintf("Windows %s", portName),
			})
		}
	}
	return ports
}

// listLinuxPorts 在 Linux 上枚举串口
// 扫描 /dev/ttyUSB*, /dev/ttyACM*, /dev/ttyS* 等
func listLinuxPorts() []PortInfo {
	var ports []PortInfo
	patterns := []string{
		"/dev/ttyUSB*",
		"/dev/ttyACM*",
		"/dev/ttyS*",
	}

	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			ports = append(ports, PortInfo{
				Name: match,
				Desc: fmt.Sprintf("Linux Serial Port: %s", filepath.Base(match)),
			})
		}
	}
	return ports
}

// listDarwinPorts 在 macOS 上枚举串口
// 扫描 /dev/tty.*, /dev/cu.* 等
func listDarwinPorts() []PortInfo {
	var ports []PortInfo
	patterns := []string{
		"/dev/tty.*",
		"/dev/cu.*",
	}

	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			// 排除一些非串口设备
			base := filepath.Base(match)
			if base == "tty.Bluetooth-Incoming-Port" {
				continue
			}
			ports = append(ports, PortInfo{
				Name: match,
				Desc: fmt.Sprintf("macOS Serial Port: %s", base),
			})
		}
	}
	return ports
}

// Open 打开指定的串口
func Open(portName string, mode *serial.Mode) (*SerialPort, error) {
	if mode == nil {
		mode = DefaultMode()
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		return nil, fmt.Errorf("打开串口 %s 失败: %w", portName, err)
	}

	// 设置读取超时时间
	if err := port.SetReadTimeout(time.Second * 3); err != nil {
		port.Close()
		return nil, fmt.Errorf("设置读取超时失败: %w", err)
	}

	return &SerialPort{
		port:     port,
		portName: portName,
	}, nil
}

// Close 关闭串口
func (sp *SerialPort) Close() error {
	if sp.port != nil {
		return sp.port.Close()
	}
	return nil
}

// Write 向串口写入数据
func (sp *SerialPort) Write(data []byte) (int, error) {
	return sp.port.Write(data)
}

// Read 从串口读取数据
func (sp *SerialPort) Read(buf []byte) (int, error) {
	return sp.port.Read(buf)
}

// ReadWithTimeout 带超时的读取操作
func (sp *SerialPort) ReadWithTimeout(buf []byte, timeout time.Duration) (int, error) {
	if err := sp.port.SetReadTimeout(timeout); err != nil {
		return 0, err
	}
	return sp.port.Read(buf)
}

// Flush 刷新串口缓冲区
func (sp *SerialPort) Flush() error {
	return sp.port.ResetInputBuffer()
}

// PortName 返回串口名称
func (sp *SerialPort) PortName() string {
	return sp.portName
}
