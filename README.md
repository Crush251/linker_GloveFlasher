# ReGlove - 多串口固件升级工具

一个基于 Go + Web 的多串口设备固件并行升级工具，支持跨平台（Windows/Linux/macOS），可同时为多个串口设备升级固件。

## 功能特性

- ✅ **跨平台串口枚举**：自动检测 Windows/Linux/macOS 下的串口设备
- ✅ **多设备并发升级**：支持同时向多个串口设备发送固件，各设备独立进度追踪
- ✅ **实时进度显示**：Web 界面实时展示每个设备的升级状态和进度百分比
- ✅ **标准升级协议**：实现《摇操手套升级协议》，包含三阶段握手、分包、校验、重试机制
- ✅ **现代化 UI**：深色科技风格界面，支持拖拽上传固件文件
- ✅ **单文件部署**：Web 文件内嵌到可执行文件，无需额外部署前端资源

## 升级协议说明

### 协议帧格式

**请求帧：**

```
帧头(0x5D) + 命令(0x08) + 长度 + 子命令 + 包总数(2B) + 包计数(2B) + 数据 + 校验和
```

**应答帧：**

```
帧头(0x5D) + 命令(0x08) + 长度 + 子命令 + 状态(00成功/01失败) + 数据区 + 校验和
```

### 升级流程（三阶段）

| 阶段            | 子命令 | 说明                            |
| --------------- | ------ | ------------------------------- |
| 阶段1：升级请求 | 0x01   | 发送包总数，等待设备确认        |
| 阶段2：升级中   | 0x02   | 逐包发送固件数据（每包200字节） |
| 阶段3：升级结束 | 0x03   | 发送固件校验和，完成升级        |

### 关键参数

- **数据包大小**：每包固定 200 字节，最后一包按实际长度
- **校验方式**：累加和校验（1字节）
- **重试次数**：每包最多重试 3 次
- **字节序**：包总数、包计数、固件校验和均使用**大端模式**

## 快速开始

### 1. 环境要求

- Go 1.21 或更高版本
- 支持的操作系统：Windows / Linux / macOS

### 2. 克隆项目

```bash
git clone <repository-url>
cd ReGlove
```

### 3. 安装依赖

```bash
go mod download
```

### 4. 运行

#### 方式一：直接运行（开发模式）

```bash
go run .
```

#### 方式二：编译后运行（推荐）

```bash
# 编译
go build -o reglove-upgrade

# Linux/macOS
./reglove-upgrade

# Windows
reglove-upgrade.exe
```

### 5. 访问 Web 界面

打开浏览器访问：**http://localhost:1211/**

## 命令行参数

```bash
./reglove-upgrade [选项]

选项：
  -addr string
        HTTP 服务监听地址（默认 ":1211"）
  -web string
        静态文件目录（默认使用内嵌文件，开发时可指定外部目录）
  -debug
        启用调试模式，输出详细日志
```

### 示例

```bash
# 使用默认端口启动
./reglove-upgrade

# 指定端口启动
./reglove-upgrade -addr :8080

# 启用调试模式
./reglove-upgrade -debug

# 开发模式：使用外部 web 目录
./reglove-upgrade -web ./web -debug
```

## 使用说明

### 1. 选择串口设备

- 页面加载后自动扫描可用串口
- 点击复选框选择要升级的设备
- 支持全选/取消全选

### 2. 上传固件文件

- 点击上传区域选择固件文件
- 或直接拖拽文件到上传区域
- 支持格式：`.bin`, `.hex`, `.fw`

### 3. 开始升级

- 点击"开始升级"按钮
- 实时查看各设备升级进度
- 升级完成后自动显示结果统计

### 4. 状态说明

| 状态   | 说明                       |
| ------ | -------------------------- |
| 等待中 | 设备已选择，等待开始       |
| 升级中 | 正在发送固件数据           |
| 成功   | 升级完成                   |
| 失败   | 升级失败（可查看错误信息） |

## 项目结构

```
ReGlove/
├── main.go                      # 程序入口
├── go.mod                       # Go 模块依赖
├── go.sum                       # 依赖校验文件
├── internal/
│   ├── serial/                  # 串口通信模块
│   │   └── port.go              # 串口枚举、打开、读写
│   ├── upgrade/                 # 升级协议模块
│   │   ├── protocol.go          # 帧构建、解析、校验
│   │   └── manager.go           # 升级流程控制、状态管理
│   └── httpapi/                 # HTTP API 模块
│       └── handler.go           # 路由和请求处理
└── web/                         # 前端资源（内嵌）
    ├── index.html               # 主页面
    ├── style.css                # 样式表
    └── main.js                  # 前端逻辑
```

## API 接口

| 接口             | 方法 | 说明             | 请求                       | 响应                                    |
| ---------------- | ---- | ---------------- | -------------------------- | --------------------------------------- |
| `/api/ports`   | GET  | 获取可用串口列表 | -                          | `[{name, desc}]`                      |
| `/api/upgrade` | POST | 启动升级任务     | `multipart: ports, file` | `{success, message}`                  |
| `/api/status`  | GET  | 查询升级状态     | -                          | `[{port, status, progress, message}]` |

### 接口示例

#### 1. 获取串口列表

```bash
curl http://localhost:1211/api/ports
```

响应：

```json
[
  {"name": "/dev/ttyUSB0", "desc": "USB: USB Serial (VID:1234 PID:5678)"},
  {"name": "/dev/ttyUSB1", "desc": "Linux Serial Port: ttyUSB1"}
]
```

#### 2. 启动升级

```bash
curl -X POST http://localhost:1211/api/upgrade \
  -F 'ports=["COM3","COM4"]' \
  -F 'file=@firmware.bin'
```

响应：

```json
{
  "success": true,
  "message": "升级任务已启动",
  "ports": ["COM3", "COM4"]
}
```

#### 3. 查询状态

```bash
curl http://localhost:1211/api/status
```

响应：

```json
[
  {
    "port": "COM3",
    "status": "uploading",
    "progress": 45,
    "message": "正在发送第 50/106 包"
  },
  {
    "port": "COM4",
    "status": "success",
    "progress": 100,
    "message": "升级完成"
  }
]
```

## 开发说明

### 技术栈

**后端：**

- Go 1.21+
- `go.bug.st/serial` - 串口通信库
- `net/http` - HTTP 服务器（标准库）

**前端：**

- 原生 HTML5 + CSS3 + JavaScript（无框架依赖）
- Fetch API 用于 HTTP 请求
- 响应式设计，支持移动端

### 编译选项

#### 基本编译

```bash
go build -o reglove-upgrade
```

#### 减小体积（生产环境）

```bash
# 去除调试信息和符号表
go build -ldflags="-s -w" -o reglove-upgrade
```

#### 交叉编译

```bash
# 编译 Windows 版本
GOOS=windows GOARCH=amd64 go build -o reglove_win.exe

# 编译 Linux 版本
GOOS=linux GOARCH=amd64 go build -o reglove_linux

# 编译 macOS 版本
GOOS=darwin GOARCH=amd64 go build -o reglove_mac
```

### 日志级别

- **Info**（默认）：基本操作日志
- **Debug**（`-debug`）：详细的协议帧、数据包、错误信息

## 故障排查

### 1. 找不到串口设备

**Linux：**

```bash
# 检查串口设备
ls /dev/tty*

# 添加用户到 dialout 组获取串口权限
sudo usermod -a -G dialout $USER
# 需要重新登录生效
```

**Windows：**

```bash
# 在设备管理器中查看 COM 口
devmgmt.msc
```

### 2. 端口被占用

```bash
# Linux/macOS
lsof -i :1211
kill <PID>

# Windows
netstat -ano | findstr :1211
taskkill /PID <PID> /F
```

### 3. 升级失败

- 检查串口是否被其他程序占用
- 确认固件文件格式正确
- 启用 `-debug` 查看详细错误日志
- 检查设备是否正确响应协议帧

## 协议验证

可以使用串口调试工具验证协议实现：

```bash
# 升级请求（106包）
5D 08 05 01 00 6A 00 00 D5

# 设备应答（成功）
5D 08 02 01 00 68

# 数据包示例（第1包，200字节数据）
5D 08 CD 02 00 6A 00 01 [200字节] [校验]

# 升级结束（固件校验和 0x0000）
5D 08 07 03 00 6A 00 00 00 00 D9
```

## 许可证

MIT License

## 常见问题（FAQ）

**Q: 可以同时升级多少个设备？**
A: 理论上无限制，每个设备独立 goroutine 处理，受系统资源限制。

**Q: 支持的固件文件大小限制是多少？**
A: 默认 32MB（可在代码中调整 `ParseMultipartForm` 参数）。

**Q: 升级中断后能否续传？**
A: 当前版本不支持断点续传，需要重新开始。

**Q: 如何自定义升级协议？**
A: 修改 `internal/upgrade/protocol.go` 中的帧格式和校验逻辑即可。

## 贡献

欢迎提交 Issue 和 Pull Request！

## 联系方式

如有问题或建议，请提交 Issue。
