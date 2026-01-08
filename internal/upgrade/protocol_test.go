package upgrade

import (
	"encoding/hex"
	"testing"
)

// TestUpgradeRequestFrame 测试升级请求帧
// 示例：升级包为21110byte，包总数为106
// 请求：5D 08 05 01 00 6A 00 00 D5
func TestUpgradeRequestFrame(t *testing.T) {
	totalPkts := uint16(106) // 0x006A
	frame := BuildUpgradeRequestFrame(totalPkts)

	expected := []byte{0x5D, 0x08, 0x05, 0x01, 0x00, 0x6A, 0x00, 0x00, 0xD5}

	if len(frame) != len(expected) {
		t.Errorf("帧长度不匹配: got %d, want %d", len(frame), len(expected))
	}

	for i, b := range expected {
		if frame[i] != b {
			t.Errorf("位置 %d 不匹配: got 0x%02X, want 0x%02X", i, frame[i], b)
		}
	}

	t.Logf("升级请求帧: % 02X", frame)
}

// TestDataPacketFrameFirst 测试第一个数据包
// 请求：5D 08 CD 02 00 6A 00 01 [200字节数据] 校验
func TestDataPacketFrameFirst(t *testing.T) {
	totalPkts := uint16(106)
	pktCount := uint16(1)
	data := make([]byte, 200) // 全零数据

	frame := BuildDataPacketFrame(totalPkts, pktCount, data)

	// 验证帧头
	if frame[0] != 0x5D {
		t.Errorf("帧头错误: got 0x%02X, want 0x5D", frame[0])
	}

	// 验证命令
	if frame[1] != 0x08 {
		t.Errorf("命令错误: got 0x%02X, want 0x08", frame[1])
	}

	// 验证长度
	expectedLen := byte(5 + 200) // 0xCD = 205
	if frame[2] != expectedLen {
		t.Errorf("长度错误: got 0x%02X, want 0x%02X", frame[2], expectedLen)
	}

	// 验证子命令
	if frame[3] != 0x02 {
		t.Errorf("子命令错误: got 0x%02X, want 0x02", frame[3])
	}

	// 验证包总数（大端）
	if frame[4] != 0x00 || frame[5] != 0x6A {
		t.Errorf("包总数错误: got 0x%02X%02X, want 0x006A", frame[4], frame[5])
	}

	// 验证包计数（大端）
	if frame[6] != 0x00 || frame[7] != 0x01 {
		t.Errorf("包计数错误: got 0x%02X%02X, want 0x0001", frame[6], frame[7])
	}

	// 验证校验和
	expectedChecksum := CalcChecksum(frame[0 : len(frame)-1])
	if frame[len(frame)-1] != expectedChecksum {
		t.Errorf("校验和错误: got 0x%02X, want 0x%02X", frame[len(frame)-1], expectedChecksum)
	}

	// 手动计算校验和（全零数据）
	// 5D + 08 + CD + 02 + 00 + 6A + 00 + 01 + (200个00)
	var manualSum uint16 = 0x5D + 0x08 + 0xCD + 0x02 + 0x00 + 0x6A + 0x00 + 0x01
	if frame[len(frame)-1] != byte(manualSum) {
		t.Errorf("手动校验和验证失败: got 0x%02X, want 0x%02X", frame[len(frame)-1], byte(manualSum))
	}

	t.Logf("第一包前10字节: % 02X", frame[0:10])
	t.Logf("第一包校验和: 0x%02X", frame[len(frame)-1])
}

// TestDataPacketFrameLast 测试最后一个数据包
// 请求：5D 08 73 02 00 6A 00 6A [110字节数据] 校验
func TestDataPacketFrameLast(t *testing.T) {
	totalPkts := uint16(106)
	pktCount := uint16(106)   // 0x006A
	data := make([]byte, 110) // 最后一包110字节

	frame := BuildDataPacketFrame(totalPkts, pktCount, data)

	// 验证长度
	expectedLen := byte(5 + 110) // 0x73 = 115
	if frame[2] != expectedLen {
		t.Errorf("长度错误: got 0x%02X, want 0x%02X (0x73)", frame[2], expectedLen)
	}

	// 验证包计数
	if frame[6] != 0x00 || frame[7] != 0x6A {
		t.Errorf("包计数错误: got 0x%02X%02X, want 0x006A", frame[6], frame[7])
	}

	t.Logf("最后一包前10字节: % 02X", frame[0:10])
	t.Logf("最后一包长度: %d, 数据区: %d", len(frame), len(data))
}

// TestUpgradeEndFrame 测试升级结束帧
// 请求：5D 08 07 03 00 6A 00 00 [校验和2B] D9
func TestUpgradeEndFrame(t *testing.T) {
	totalPkts := uint16(106)
	firmwareChecksum := uint16(0x0000)

	frame := BuildUpgradeEndFrame(totalPkts, firmwareChecksum)

	expected := []byte{0x5D, 0x08, 0x07, 0x03, 0x00, 0x6A, 0x00, 0x00, 0x00, 0x00, 0xD9}

	if len(frame) != len(expected) {
		t.Errorf("帧长度不匹配: got %d, want %d", len(frame), len(expected))
	}

	for i, b := range expected {
		if frame[i] != b {
			t.Errorf("位置 %d 不匹配: got 0x%02X, want 0x%02X", i, frame[i], b)
		}
	}

	t.Logf("升级结束帧: % 02X", frame)
}

// TestResponseFrame 测试响应帧解析
// 响应：5D 08 02 01 00 68
func TestResponseFrame(t *testing.T) {
	respData := []byte{0x5D, 0x08, 0x02, 0x01, 0x00, 0x68}

	frame, err := ParseResponseFrame(respData)
	if err != nil {
		t.Fatalf("解析响应帧失败: %v", err)
	}

	if frame.Header != 0x5D {
		t.Errorf("帧头错误: got 0x%02X, want 0x5D", frame.Header)
	}

	if frame.Cmd != 0x08 {
		t.Errorf("命令错误: got 0x%02X, want 0x08", frame.Cmd)
	}

	if frame.Length != 0x02 {
		t.Errorf("长度错误: got 0x%02X, want 0x02", frame.Length)
	}

	if frame.SubCmd != 0x01 {
		t.Errorf("子命令错误: got 0x%02X, want 0x01", frame.SubCmd)
	}

	if frame.Status != 0x00 {
		t.Errorf("状态错误: got 0x%02X, want 0x00", frame.Status)
	}

	if frame.Checksum != 0x68 {
		t.Errorf("校验和错误: got 0x%02X, want 0x68", frame.Checksum)
	}

	if !frame.IsSuccess() {
		t.Error("应该是成功状态")
	}

	t.Logf("响应帧解析成功: %+v", frame)
}

// TestCalcTotalPackets 测试包总数计算
func TestCalcTotalPackets(t *testing.T) {
	tests := []struct {
		size     int
		expected uint16
	}{
		{21110, 106}, // 21110 / 200 = 105 余 110，总共106包
		{200, 1},     // 正好1包
		{201, 2},     // 1包 + 1字节 = 2包
		{400, 2},     // 正好2包
		{0, 0},       // 空文件
	}

	for _, tt := range tests {
		result := CalcTotalPackets(tt.size)
		if result != tt.expected {
			t.Errorf("CalcTotalPackets(%d) = %d, want %d", tt.size, result, tt.expected)
		}
	}
}

// TestSplitFirmware 测试固件分包
func TestSplitFirmware(t *testing.T) {
	firmware := make([]byte, 21110)
	// 填充测试数据
	for i := range firmware {
		firmware[i] = byte(i % 256)
	}

	packets := SplitFirmware(firmware)

	if len(packets) != 106 {
		t.Errorf("包数量错误: got %d, want 106", len(packets))
	}

	// 验证前105包都是200字节
	for i := 0; i < 105; i++ {
		if len(packets[i]) != 200 {
			t.Errorf("第 %d 包大小错误: got %d, want 200", i+1, len(packets[i]))
		}
	}

	// 验证最后一包是110字节
	if len(packets[105]) != 110 {
		t.Errorf("最后一包大小错误: got %d, want 110", len(packets[105]))
	}

	t.Logf("分包成功: 总共 %d 包，前105包200字节，最后1包110字节", len(packets))
}

// TestChecksumCalculation 测试校验和计算
func TestChecksumCalculation(t *testing.T) {
	// 测试升级请求帧的校验和
	data := []byte{0x5D, 0x08, 0x05, 0x01, 0x00, 0x6A, 0x00, 0x00}
	checksum := CalcChecksum(data)
	expected := byte(0xD5)

	if checksum != expected {
		t.Errorf("校验和计算错误: got 0x%02X, want 0x%02X", checksum, expected)
	}

	// 手动验证
	var sum byte
	for _, b := range data {
		sum += b
	}
	t.Logf("手动计算: 0x%02X, CalcChecksum: 0x%02X", sum, checksum)
}

// TestQueryFrameAndResponse 测试状态查询帧和响应解析
func TestQueryFrameAndResponse(t *testing.T) {
	t.Run("构建查询帧", func(t *testing.T) {
		// 请求：5D 01 00 5E
		frame := BuildQueryFrame()
		expected := []byte{0x5D, 0x01, 0x00, 0x5E}

		if len(frame) != len(expected) {
			t.Errorf("帧长度不匹配: got %d, want %d", len(frame), len(expected))
		}

		for i, b := range expected {
			if frame[i] != b {
				t.Errorf("位置 %d 不匹配: got 0x%02X, want 0x%02X", i, frame[i], b)
			}
		}

		t.Logf("✓ 查询帧: % 02X", frame)
	})

	t.Run("解析版本号 - 10001", func(t *testing.T) {
		// 模拟响应：5D 01 05 [11 27 00 00] 00 SUM
		// 11 27 00 00 (小端) = 0x00002711 = 10001
		// 10001 -> "10001" -> 1.00.01
		data := []byte{0x5D, 0x01, 0x05, 0x11, 0x27, 0x00, 0x00, 0x00}
		checksum := CalcChecksum(data)
		data = append(data, checksum)

		status, err := ParseQueryResponse(data)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}

		if status.HardwareVersion != 10001 {
			t.Errorf("版本号错误: got %d, want 10001", status.HardwareVersion)
		}

		version := status.GetVersionString()
		if version != "1.00.01" {
			t.Errorf("版本字符串错误: got %s, want 1.00.01", version)
		}

		t.Logf("✓ 版本号 %d -> %s", status.HardwareVersion, version)
	})

	t.Run("解析版本号 - 20305", func(t *testing.T) {
		// 20305 = 0x4F51 -> 51 4F 00 00 (小端)
		// 20305 -> "20305" -> 2.03.05
		data := []byte{0x5D, 0x01, 0x05, 0x51, 0x4F, 0x00, 0x00, 0x01}
		checksum := CalcChecksum(data)
		data = append(data, checksum)

		status, err := ParseQueryResponse(data)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}

		version := status.GetVersionString()
		if version != "2.03.05" {
			t.Errorf("版本字符串错误: got %s, want 2.03.05", version)
		}

		handType := status.GetHandTypeString()
		if handType != "右手" {
			t.Errorf("手类型错误: got %s, want 右手", handType)
		}

		t.Logf("✓ 版本号 %d -> %s, 手类型: %s", status.HardwareVersion, version, handType)
	})

	t.Run("解析手类型", func(t *testing.T) {
		testCases := []struct {
			statusCode byte
			expected   string
		}{
			{0x00, "左手"},
			{0x01, "右手"},
			{0x02, "左手 Pro"},
			{0x03, "右手 Pro"},
			{0xFF, "未知型号(0xFF)"},
		}

		for _, tc := range testCases {
			data := []byte{0x5D, 0x01, 0x05, 0x11, 0x27, 0x00, 0x00, tc.statusCode}
			checksum := CalcChecksum(data)
			data = append(data, checksum)

			status, err := ParseQueryResponse(data)
			if err != nil {
				t.Fatalf("解析失败(statusCode=0x%02X): %v", tc.statusCode, err)
			}

			handType := status.GetHandTypeString()
			if handType != tc.expected {
				t.Errorf("状态码 0x%02X: got %s, want %s", tc.statusCode, handType, tc.expected)
			}
		}

		t.Log("✓ 所有手类型测试通过")
	})
}

// TestRealFrameExample 测试真实协议帧示例
func TestRealFrameExample(t *testing.T) {
	t.Run("升级请求", func(t *testing.T) {
		// 文档示例：5D 08 05 01 00 6A 00 00 D5
		hexStr := "5D0805010006A0000D5"
		expected, _ := hex.DecodeString(hexStr)

		frame := BuildUpgradeRequestFrame(106)

		if hex.EncodeToString(frame) != hex.EncodeToString(expected) {
			t.Errorf("升级请求帧不匹配\n  got: % 02X\n want: % 02X", frame, expected)
		} else {
			t.Logf("✓ 升级请求帧正确: % 02X", frame)
		}
	})

	t.Run("升级请求响应", func(t *testing.T) {
		// 文档示例：5D 08 02 01 00 68
		hexStr := "5D0802010068"
		respData, _ := hex.DecodeString(hexStr)

		frame, err := ParseResponseFrame(respData)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}

		if !frame.IsSuccess() {
			t.Error("应该是成功状态")
		} else {
			t.Logf("✓ 响应帧解析正确: SubCmd=0x%02X, Status=0x%02X", frame.SubCmd, frame.Status)
		}
	})

	t.Run("升级结束", func(t *testing.T) {
		// 文档示例：5D 08 07 03 00 6A 00 00 00 00 D9
		hexStr := "5D080703006A00000000D9"
		expected, _ := hex.DecodeString(hexStr)

		frame := BuildUpgradeEndFrame(106, 0x0000)

		if hex.EncodeToString(frame) != hex.EncodeToString(expected) {
			t.Errorf("升级结束帧不匹配\n  got: % 02X\n want: % 02X", frame, expected)
		} else {
			t.Logf("✓ 升级结束帧正确: % 02X", frame)
		}
	})
}
