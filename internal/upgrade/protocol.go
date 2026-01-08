// Package upgrade 提供固件升级协议的实现
// 根据《摇操手套升级协议文档》实现
// 协议特点：帧头0x5D，命令0x08，累加和校验
package upgrade

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// 协议常量定义
const (
	// 帧头和命令
	FrameHeader byte = 0x5D // 帧头固定为 0x5D
	CmdUpgrade  byte = 0x08 // 升级命令固定为 0x08
	CmdQuery    byte = 0x01 // 状态查询命令

	// 子命令类型（升级的三个阶段）
	SubCmdRequest byte = 0x01 // 升级请求
	SubCmdData    byte = 0x02 // 升级中（传输数据）
	SubCmdEnd     byte = 0x03 // 升级结束

	// 应答状态（协议层使用）
	RespStatusOK   byte = 0x00 // 成功
	RespStatusFail byte = 0x01 // 失败

	// 数据包大小：升级中数据区每包固定 200 字节
	PacketDataSize = 200

	// 重试次数
	MaxRetries = 3
)

// 错误定义
var (
	ErrInvalidFrame     = errors.New("无效的帧格式")
	ErrChecksumMismatch = errors.New("校验和错误")
	ErrTimeout          = errors.New("通信超时")
	ErrUpgradeFailed    = errors.New("设备返回升级失败")
	ErrMaxRetries       = errors.New("超过最大重试次数")
	ErrPacketMismatch   = errors.New("包计数不匹配")
)

// RequestFrame 请求帧结构
// 帧格式：帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 包总数(2) + 包计数(2) + 数据(长度-5) + 校验(1)
type RequestFrame struct {
	Header    byte   // 帧头：固定 0x5D
	Cmd       byte   // 命令：固定 0x08
	Length    byte   // 长度：5 + 数据长度
	SubCmd    byte   // 子命令：0x01/0x02/0x03
	TotalPkts uint16 // 包总数（大端）
	PktCount  uint16 // 包计数（大端）
	Data      []byte // 数据区
	Checksum  byte   // 累加和校验
}

// ResponseFrame 应答帧结构
// 帧格式：帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 状态(1) + 数据区(长度-2) + 校验(1)
type ResponseFrame struct {
	Header   byte   // 帧头：固定 0x5D
	Cmd      byte   // 命令：固定 0x08
	Length   byte   // 长度：2 + 数据区长度
	SubCmd   byte   // 子命令
	Status   byte   // 状态：0x00 成功，0x01 失败
	Data     []byte // 数据区
	Checksum byte   // 累加和校验
}

// CalcChecksum 计算累加和校验
// 从帧头开始到校验前的所有字节累加，取低 8 位
func CalcChecksum(data []byte) byte {
	var sum byte
	for _, b := range data {
		sum += b
	}
	return sum
}

// BuildRequestFrame 构建请求帧
// subCmd: 子命令（0x01/0x02/0x03）
// totalPkts: 包总数
// pktCount: 当前包计数
// data: 数据区（升级请求和结束时可为空或固定内容）
func BuildRequestFrame(subCmd byte, totalPkts, pktCount uint16, data []byte) []byte {
	// 长度 = 5（子命令1 + 包总数2 + 包计数2）+ 数据长度
	length := byte(5 + len(data))

	// 帧总长度 = 帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 包总数(2) + 包计数(2) + 数据(n) + 校验(1)
	frameLen := 1 + 1 + 1 + 1 + 2 + 2 + len(data) + 1
	frame := make([]byte, frameLen)

	frame[0] = FrameHeader
	frame[1] = CmdUpgrade
	frame[2] = length
	frame[3] = subCmd

	// 包总数和包计数使用大端模式
	binary.BigEndian.PutUint16(frame[4:6], totalPkts)
	binary.BigEndian.PutUint16(frame[6:8], pktCount)

	// 复制数据区
	if len(data) > 0 {
		copy(frame[8:8+len(data)], data)
	}

	// 计算校验和（从帧头到数据末尾）
	checksum := CalcChecksum(frame[0 : frameLen-1])
	frame[frameLen-1] = checksum

	return frame
}

// BuildUpgradeRequestFrame 构建升级请求帧（阶段1）
// totalPkts: 固件分包后的总包数
// 请求帧长度固定为 5，无数据区，包计数为 0
// 示例：5D 08 05 01 00 6A 00 00 D5
func BuildUpgradeRequestFrame(totalPkts uint16) []byte {
	return BuildRequestFrame(SubCmdRequest, totalPkts, 0, nil)
}

// BuildDataPacketFrame 构建数据包帧（阶段2）
// totalPkts: 包总数
// pktCount: 当前包序号（从 1 开始）
// data: 数据内容（每包固定 200 字节，最后一包按实际长度）
// 示例：5D 08 CD 02 00 6A 00 01 [200字节数据] 校验
func BuildDataPacketFrame(totalPkts, pktCount uint16, data []byte) []byte {
	return BuildRequestFrame(SubCmdData, totalPkts, pktCount, data)
}

// BuildUpgradeEndFrame 构建升级结束帧（阶段3）
// totalPkts: 包总数
// firmwareChecksum: 固件校验和（2字节，大端模式）
// 长度为 7，数据区为升级包校验和
// 示例：5D 08 07 03 00 6A 00 00 [校验和2字节] D9
func BuildUpgradeEndFrame(totalPkts uint16, firmwareChecksum uint16) []byte {
	data := make([]byte, 2)
	binary.BigEndian.PutUint16(data, firmwareChecksum)
	return BuildRequestFrame(SubCmdEnd, totalPkts, 0, data)
}

// ParseResponseFrame 解析应答帧
// 应答帧格式：帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 状态(1) + 数据区(长度-2) + 校验(1)
func ParseResponseFrame(data []byte) (*ResponseFrame, error) {
	// 最小帧长度：帧头(1) + 命令(1) + 长度(1) + 子命令(1) + 状态(1) + 校验(1) = 6
	if len(data) < 6 {
		return nil, fmt.Errorf("%w: 数据长度不足 %d < 6", ErrInvalidFrame, len(data))
	}

	// 检查帧头
	if data[0] != FrameHeader {
		return nil, fmt.Errorf("%w: 帧头错误 0x%02X != 0x%02X", ErrInvalidFrame, data[0], FrameHeader)
	}

	// 检查命令
	if data[1] != CmdUpgrade {
		return nil, fmt.Errorf("%w: 命令错误 0x%02X != 0x%02X", ErrInvalidFrame, data[1], CmdUpgrade)
	}

	length := data[2]
	// 预期帧总长度 = 帧头(1) + 命令(1) + 长度(1) + 长度值 + 校验(1)
	expectedLen := 3 + int(length) + 1
	if len(data) < expectedLen {
		return nil, fmt.Errorf("%w: 帧长度不匹配 %d < %d", ErrInvalidFrame, len(data), expectedLen)
	}

	frame := &ResponseFrame{
		Header:   data[0],
		Cmd:      data[1],
		Length:   length,
		SubCmd:   data[3],
		Status:   data[4],
		Checksum: data[expectedLen-1],
	}

	// 提取数据区（如果有）
	dataLen := int(length) - 2 // 长度 - 子命令(1) - 状态(1)
	if dataLen > 0 {
		frame.Data = make([]byte, dataLen)
		copy(frame.Data, data[5:5+dataLen])
	}

	// 验证校验和（从帧头开始计算）
	calcChecksum := CalcChecksum(data[0 : expectedLen-1])
	if calcChecksum != frame.Checksum {
		return nil, fmt.Errorf("%w: 计算值 0x%02X != 接收值 0x%02X",
			ErrChecksumMismatch, calcChecksum, frame.Checksum)
	}

	return frame, nil
}

// IsSuccess 检查应答是否成功
func (f *ResponseFrame) IsSuccess() bool {
	return f.Status == RespStatusOK
}

// IsFailed 检查应答是否失败
func (f *ResponseFrame) IsFailed() bool {
	return f.Status == RespStatusFail
}

// SplitFirmware 将固件数据分割成多个数据包
// 每包固定 200 字节，最后一包按实际长度
// 返回分割后的数据包列表
func SplitFirmware(firmware []byte) [][]byte {
	var packets [][]byte
	for i := 0; i < len(firmware); i += PacketDataSize {
		end := i + PacketDataSize
		if end > len(firmware) {
			end = len(firmware)
		}
		packet := make([]byte, end-i)
		copy(packet, firmware[i:end])
		packets = append(packets, packet)
	}
	return packets
}

// CalcFirmwareChecksum 计算固件校验和
// 对所有固件数据进行累加，返回 16 位校验和
func CalcFirmwareChecksum(firmware []byte) uint16 {
	var sum uint16
	for _, b := range firmware {
		sum += uint16(b)
	}
	return sum
}

// CalcTotalPackets 计算固件分包后的总包数
// 每包 200 字节，不足 200 字节按一包计算
func CalcTotalPackets(firmwareSize int) uint16 {
	if firmwareSize <= 0 {
		return 0
	}
	packets := firmwareSize / PacketDataSize
	if firmwareSize%PacketDataSize != 0 {
		packets++
	}
	return uint16(packets)
}

// ========== 状态查询协议 ==========

// DeviceStatus 设备状态信息
type DeviceStatus struct {
	HardwareVersion uint32 // 硬件版本号（Byte0-3 小端模式，解析为5位十进制）
	StatusCode      byte   // 状态码（Byte4），用于推断手型号/类型
}

// BuildQueryFrame 构建状态查询请求帧
// 请求：5D 01 00 5E
func BuildQueryFrame() []byte {
	frame := []byte{FrameHeader, CmdQuery, 0x00}
	// 计算校验和（从帧头开始）
	checksum := CalcChecksum(frame)
	return append(frame, checksum)
}

// ParseQueryResponse 解析状态查询响应帧
// 应答：5D 01 05 Byte0 Byte1 Byte2 Byte3 Byte4 Crc
// Byte0-3: 硬件版本号（小端模式）
// Byte4: 手类型（0x00左手，0x01右手）
func ParseQueryResponse(data []byte) (*DeviceStatus, error) {
	// 最小长度：帧头(1) + 命令(1) + 长度(1) + 数据(5) + 校验(1) = 9
	if len(data) < 9 {
		return nil, fmt.Errorf("%w: 数据长度不足 %d < 9", ErrInvalidFrame, len(data))
	}

	// 检查帧头
	if data[0] != FrameHeader {
		return nil, fmt.Errorf("%w: 帧头错误 0x%02X != 0x%02X", ErrInvalidFrame, data[0], FrameHeader)
	}

	// 检查命令
	if data[1] != CmdQuery {
		return nil, fmt.Errorf("%w: 命令错误 0x%02X != 0x%02X", ErrInvalidFrame, data[1], CmdQuery)
	}

	length := data[2]
	if length != 5 {
		return nil, fmt.Errorf("%w: 长度错误 %d != 5", ErrInvalidFrame, length)
	}

	// 验证校验和
	expectedLen := 3 + int(length) + 1 // 帧头+命令+长度 + 数据 + 校验 = 9
	if len(data) < expectedLen {
		return nil, fmt.Errorf("%w: 帧长度不匹配 %d < %d", ErrInvalidFrame, len(data), expectedLen)
	}

	// 计算并验证校验和（从帧头开始）
	checksum := data[expectedLen-1]
	calcChecksum := CalcChecksum(data[0 : expectedLen-1])
	if calcChecksum != checksum {
		return nil, fmt.Errorf("%w: 计算值 0x%02X != 接收值 0x%02X",
			ErrChecksumMismatch, calcChecksum, checksum)
	}

	// 解析数据
	// Byte0-3: 硬件版本号（小端模式 uint32）
	hwVersion := binary.LittleEndian.Uint32(data[3:7])
	// Byte4: 状态码（用于推断手型号/类型）
	statusCode := data[7]

	return &DeviceStatus{
		HardwareVersion: hwVersion,
		StatusCode:      statusCode,
	}, nil
}

// GetHandTypeString 根据状态码获取手类型字符串
func (ds *DeviceStatus) GetHandTypeString() string {
	// 根据状态码映射手型号/类型
	// 这里可以根据实际协议定义来映射
	switch ds.StatusCode {
	case 0x00:
		return "左手"
	case 0x01:
		return "右手"
	default:
		return fmt.Sprintf("未知型号(0x%02X)", ds.StatusCode)
	}
}

// GetVersionString 获取版本号字符串
// 版本号解析逻辑：
// 1. 将 uint32 值转换为 5 位十进制字符串（不足补0）
// 2. 第1位：主版本，第2-3位：副版本，第4-5位：子版本
// 例如：10001 -> "10001" -> 主版本=1, 副版本=00, 子版本=01 -> "1.0.1"
func (ds *DeviceStatus) GetVersionString() string {
	// 将 uint32 转换为 5 位十进制字符串，前面补0
	valueStr := fmt.Sprintf("%05d", ds.HardwareVersion)

	// 如果超过5位，直接返回原值字符串
	if len(valueStr) > 5 {
		valueStr = fmt.Sprintf("%d", ds.HardwareVersion)
	}

	// 从5位字符串中提取版本号
	if len(valueStr) >= 5 {
		major := valueStr[0:1] // 第1位：主版本
		minor := valueStr[1:3] // 第2-3位：副版本
		sub := valueStr[3:5]   // 第4-5位：子版本
		return fmt.Sprintf("%s.%s.%s", major, minor, sub)
	}

	// 兜底：如果长度不够，返回原值
	return fmt.Sprintf("%d", ds.HardwareVersion)
}
