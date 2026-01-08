/**
 * 多串口固件升级工具 - 前端脚本
 * 使用原生 JavaScript 实现
 */

// ========== 全局变量 ==========
let ports = [];                    // 可用串口列表
let selectedPorts = new Set();     // 已选择的串口
let selectedFile = null;           // 选择的固件文件
let statusPollingTimer = null;     // 状态轮询定时器
let isUpgrading = false;           // 是否正在升级
let currentBaudRate = 2000000;     // 当前波特率

// ========== DOM 元素引用 ==========
const elements = {
    portsContainer: document.getElementById('portsContainer'),
    refreshPorts: document.getElementById('refreshPorts'),
    selectAll: document.getElementById('selectAll'),
    selectedCount: document.getElementById('selectedCount'),
    baudRate: document.getElementById('baudRate'),
    fileUploadArea: document.getElementById('fileUploadArea'),
    firmwareFile: document.getElementById('firmwareFile'),
    fileInfo: document.getElementById('fileInfo'),
    fileName: document.getElementById('fileName'),
    fileSize: document.getElementById('fileSize'),
    clearFile: document.getElementById('clearFile'),
    queryStatus: document.getElementById('queryStatus'),
    startUpgrade: document.getElementById('startUpgrade'),
    querySection: document.getElementById('querySection'),
    queryList: document.getElementById('queryList'),
    statusSection: document.getElementById('statusSection'),
    statusList: document.getElementById('statusList'),
    overallStatus: document.getElementById('overallStatus'),
    toast: document.getElementById('toast'),
    toastMessage: document.getElementById('toastMessage')
};

// ========== 初始化 ==========
document.addEventListener('DOMContentLoaded', () => {
    // 加载串口列表
    loadPorts();

    // 绑定事件
    bindEvents();
});

/**
 * 绑定所有事件处理器
 */
function bindEvents() {
    // 刷新串口按钮
    elements.refreshPorts.addEventListener('click', loadPorts);

    // 全选复选框
    elements.selectAll.addEventListener('change', handleSelectAll);

    // 波特率变化
    elements.baudRate.addEventListener('change', (e) => {
        currentBaudRate = parseInt(e.target.value) || 2000000;
        console.log('波特率已更新:', currentBaudRate);
    });

    // 文件上传区域点击
    elements.fileUploadArea.addEventListener('click', () => {
        elements.firmwareFile.click();
    });

    // 文件拖拽
    elements.fileUploadArea.addEventListener('dragover', (e) => {
        e.preventDefault();
        elements.fileUploadArea.classList.add('dragover');
    });

    elements.fileUploadArea.addEventListener('dragleave', () => {
        elements.fileUploadArea.classList.remove('dragover');
    });

    elements.fileUploadArea.addEventListener('drop', (e) => {
        e.preventDefault();
        elements.fileUploadArea.classList.remove('dragover');
        const files = e.dataTransfer.files;
        if (files.length > 0) {
            handleFileSelect(files[0]);
        }
    });

    // 文件选择
    elements.firmwareFile.addEventListener('change', (e) => {
        if (e.target.files.length > 0) {
            handleFileSelect(e.target.files[0]);
        }
    });

    // 清除文件
    elements.clearFile.addEventListener('click', (e) => {
        e.stopPropagation();
        clearSelectedFile();
    });

    // 状态查询按钮
    elements.queryStatus.addEventListener('click', queryDeviceStatus);

    // 开始升级
    elements.startUpgrade.addEventListener('click', startUpgrade);
}

// ========== 串口相关函数 ==========

/**
 * 加载串口列表
 */
async function loadPorts() {
    // 显示加载状态
    elements.portsContainer.innerHTML = `
        <div class="loading">
            <div class="spinner"></div>
            <span>正在扫描串口...</span>
        </div>
    `;

    try {
        const response = await fetch('/api/ports');
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }

        ports = await response.json();

        // 检测操作系统类型并显示
        detectAndShowSystemType();

        if (ports.length === 0) {
            renderEmptyPorts();
        } else {
            renderPorts();
        }

        // 重置选择状态
        selectedPorts.clear();
        elements.selectAll.checked = false;
        updateSelectedCount();
        updateStartButton();

    } catch (error) {
        console.error('加载串口列表失败:', error);
        elements.portsContainer.innerHTML = `
            <div class="empty-state">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <circle cx="12" cy="12" r="10"/>
                    <line x1="12" y1="8" x2="12" y2="12"/>
                    <line x1="12" y1="16" x2="12.01" y2="16"/>
                </svg>
                <p>加载串口列表失败</p>
                <p style="font-size: 12px; margin-top: 4px;">${error.message}</p>
            </div>
        `;
        showToast('加载串口列表失败: ' + error.message, 'error');
    }
}

/**
 * 渲染空串口列表
 */
function renderEmptyPorts() {
    elements.portsContainer.innerHTML = `
        <div class="empty-state">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <path d="M8 21h8"/>
                <path d="M12 17v4"/>
            </svg>
            <p>未检测到串口设备</p>
            <p style="font-size: 12px; margin-top: 4px;">请连接设备后点击刷新</p>
        </div>
    `;
}

/**
 * 渲染串口列表
 */
function renderPorts() {
    elements.portsContainer.innerHTML = ports.map(port => `
        <div class="port-item" data-port="${escapeHtml(port.name)}">
            <label class="checkbox-wrapper" onclick="event.stopPropagation()">
                <input type="checkbox" 
                       value="${escapeHtml(port.name)}"
                       onchange="handlePortSelect(this)">
                <span class="checkmark"></span>
            </label>
            <div class="port-info">
                <span class="port-name">${escapeHtml(port.name)}</span>
                <span class="port-desc">${escapeHtml(port.desc)}</span>
            </div>
        </div>
    `).join('');

    // 为整个 port-item 添加点击事件
    elements.portsContainer.querySelectorAll('.port-item').forEach(item => {
        item.addEventListener('click', (e) => {
            if (e.target.type !== 'checkbox') {
                const checkbox = item.querySelector('input[type="checkbox"]');
                checkbox.checked = !checkbox.checked;
                handlePortSelect(checkbox);
            }
        });
    });
}

/**
 * 处理单个串口选择
 */
function handlePortSelect(checkbox) {
    const portName = checkbox.value;
    const portItem = checkbox.closest('.port-item');

    if (checkbox.checked) {
        selectedPorts.add(portName);
        portItem.classList.add('selected');
    } else {
        selectedPorts.delete(portName);
        portItem.classList.remove('selected');
    }

    // 更新全选状态
    elements.selectAll.checked = selectedPorts.size === ports.length && ports.length > 0;
    
    updateSelectedCount();
    updateStartButton();
}

/**
 * 处理全选
 */
function handleSelectAll() {
    const isChecked = elements.selectAll.checked;
    const checkboxes = elements.portsContainer.querySelectorAll('input[type="checkbox"]');

    checkboxes.forEach(checkbox => {
        checkbox.checked = isChecked;
        const portItem = checkbox.closest('.port-item');
        
        if (isChecked) {
            selectedPorts.add(checkbox.value);
            portItem.classList.add('selected');
        } else {
            selectedPorts.delete(checkbox.value);
            portItem.classList.remove('selected');
        }
    });

    updateSelectedCount();
    updateStartButton();
}

/**
 * 更新已选择数量显示
 */
function updateSelectedCount() {
    elements.selectedCount.textContent = `已选择 ${selectedPorts.size} 个设备`;
}

// ========== 文件相关函数 ==========

/**
 * 处理文件选择
 */
function handleFileSelect(file) {
    // 验证文件类型
    const validExtensions = ['.bin', '.hex', '.fw'];
    const ext = file.name.toLowerCase().slice(file.name.lastIndexOf('.'));
    
    if (!validExtensions.includes(ext)) {
        showToast('请选择有效的固件文件 (.bin, .hex, .fw)', 'error');
        return;
    }

    selectedFile = file;

    // 更新 UI
    elements.fileUploadArea.hidden = true;
    elements.fileInfo.hidden = false;
    elements.fileName.textContent = file.name;
    elements.fileSize.textContent = formatFileSize(file.size);

    updateStartButton();
}

/**
 * 清除已选择的文件
 */
function clearSelectedFile() {
    selectedFile = null;
    elements.firmwareFile.value = '';
    elements.fileUploadArea.hidden = false;
    elements.fileInfo.hidden = true;
    updateStartButton();
}

/**
 * 格式化文件大小
 */
function formatFileSize(bytes) {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / (1024 * 1024)).toFixed(2) + ' MB';
}

// ========== 升级相关函数 ==========

/**
 * 更新按钮状态
 */
function updateStartButton() {
    const canQuery = selectedPorts.size > 0;
    const canStart = selectedPorts.size > 0 && selectedFile !== null && !isUpgrading;
    elements.queryStatus.disabled = !canQuery;
    elements.startUpgrade.disabled = !canStart;
}

/**
 * 开始升级
 */
async function startUpgrade() {
    if (selectedPorts.size === 0 || !selectedFile) {
        showToast('请选择串口和固件文件', 'error');
        return;
    }

    isUpgrading = true;
    updateStartButton();

    // 显示状态区域
    elements.statusSection.hidden = false;
    elements.overallStatus.textContent = '准备中...';
    elements.overallStatus.className = 'overall-status';

    // 初始化状态列表
    renderInitialStatus();

    // 构建表单数据
    const formData = new FormData();
    formData.append('ports', JSON.stringify([...selectedPorts]));
    formData.append('file', selectedFile);
    formData.append('baudRate', currentBaudRate);

    try {
        const response = await fetch('/api/upgrade', {
            method: 'POST',
            body: formData
        });

        const result = await response.json();

        if (!response.ok || result.error) {
            throw new Error(result.message || '启动升级失败');
        }

        showToast('升级任务已启动', 'success');
        elements.overallStatus.textContent = '升级中...';

        // 开始轮询状态
        startStatusPolling();

    } catch (error) {
        console.error('启动升级失败:', error);
        showToast('启动升级失败: ' + error.message, 'error');
        elements.overallStatus.textContent = '启动失败';
        elements.overallStatus.className = 'overall-status failed';
        isUpgrading = false;
        updateStartButton();
    }
}

/**
 * 渲染初始状态列表
 */
function renderInitialStatus() {
    elements.statusList.innerHTML = [...selectedPorts].map(port => `
        <div class="status-item" data-port="${escapeHtml(port)}">
            <div class="status-header">
                <span class="status-port">${escapeHtml(port)}</span>
                <span class="status-badge idle">等待中</span>
            </div>
            <div class="progress-container">
                <div class="progress-bar">
                    <div class="progress-fill" style="width: 0%"></div>
                </div>
            </div>
            <div class="status-message">
                <span class="message-text">准备开始...</span>
                <span class="progress-percent">0%</span>
            </div>
        </div>
    `).join('');
}

/**
 * 开始状态轮询
 */
function startStatusPolling() {
    // 清除之前的定时器
    if (statusPollingTimer) {
        clearInterval(statusPollingTimer);
    }

    // 立即执行一次
    pollStatus();

    // 每秒轮询一次
    statusPollingTimer = setInterval(pollStatus, 1000);
}

/**
 * 轮询升级状态
 */
async function pollStatus() {
    try {
        const response = await fetch('/api/status');
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }

        const statusList = await response.json();
        updateStatusDisplay(statusList);

        // 检查是否全部完成
        checkUpgradeComplete(statusList);

    } catch (error) {
        console.error('获取状态失败:', error);
    }
}

/**
 * 更新状态显示
 */
function updateStatusDisplay(statusList) {
    statusList.forEach(status => {
        const item = elements.statusList.querySelector(`[data-port="${CSS.escape(status.port)}"]`);
        if (!item) return;

        // 更新状态类
        item.className = `status-item ${status.status}`;

        // 更新状态徽章
        const badge = item.querySelector('.status-badge');
        badge.className = `status-badge ${status.status}`;
        badge.textContent = getStatusText(status.status);

        // 更新进度条
        const progressFill = item.querySelector('.progress-fill');
        progressFill.style.width = `${status.progress}%`;

        // 更新消息
        const messageText = item.querySelector('.message-text');
        messageText.textContent = status.message;

        // 更新百分比
        const progressPercent = item.querySelector('.progress-percent');
        progressPercent.textContent = `${status.progress}%`;
    });
}

/**
 * 获取状态文本
 */
function getStatusText(status) {
    const textMap = {
        'idle': '等待中',
        'uploading': '升级中',
        'success': '成功',
        'failed': '失败'
    };
    return textMap[status] || status;
}

/**
 * 检查升级是否完成
 */
function checkUpgradeComplete(statusList) {
    if (statusList.length === 0) return;

    const allComplete = statusList.every(s => 
        s.status === 'success' || s.status === 'failed'
    );

    if (allComplete) {
        // 停止轮询
        if (statusPollingTimer) {
            clearInterval(statusPollingTimer);
            statusPollingTimer = null;
        }

        isUpgrading = false;
        updateStartButton();

        // 统计结果
        const successCount = statusList.filter(s => s.status === 'success').length;
        const failedCount = statusList.filter(s => s.status === 'failed').length;

        if (failedCount === 0) {
            elements.overallStatus.textContent = `全部成功 (${successCount}/${statusList.length})`;
            elements.overallStatus.className = 'overall-status success';
            showToast('所有设备升级完成！', 'success');
        } else if (successCount === 0) {
            elements.overallStatus.textContent = `全部失败 (${failedCount}/${statusList.length})`;
            elements.overallStatus.className = 'overall-status failed';
            showToast('所有设备升级失败', 'error');
        } else {
            elements.overallStatus.textContent = `部分成功 (${successCount}/${statusList.length})`;
            elements.overallStatus.className = 'overall-status';
            showToast(`升级完成: ${successCount} 成功, ${failedCount} 失败`, 'success');
        }
    }
}

// ========== 工具函数 ==========

/**
 * HTML 转义
 */
function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

/**
 * 显示 Toast 提示
 */
function showToast(message, type = 'info') {
    elements.toastMessage.textContent = message;
    elements.toast.className = `toast ${type}`;
    elements.toast.hidden = false;

    // 触发重绘以启用动画
    void elements.toast.offsetWidth;
    elements.toast.classList.add('show');

    // 3秒后自动隐藏
    setTimeout(() => {
        elements.toast.classList.remove('show');
        setTimeout(() => {
            elements.toast.hidden = true;
        }, 300);
    }, 3000);
}

// ========== 系统检测 ==========

/**
 * 检测操作系统类型并显示
 */
function detectAndShowSystemType() {
    if (ports.length === 0) return;
    
    // 根据串口名称判断系统类型
    const firstPort = ports[0].name;
    let systemType = 'Unknown';
    
    if (firstPort.startsWith('/dev/tty') || firstPort.startsWith('/dev/cu')) {
        // macOS 或 Linux
        if (firstPort.includes('USB') || firstPort.includes('ACM')) {
            systemType = 'Linux';
        } else if (firstPort.includes('usbserial') || firstPort.startsWith('/dev/cu')) {
            systemType = 'macOS';
        } else {
            systemType = 'Linux';
        }
    } else if (firstPort.startsWith('COM')) {
        systemType = 'Windows';
    }
    
    const systemTypeElement = document.getElementById('systemType');
    if (systemTypeElement) {
        systemTypeElement.textContent = systemType;
    }
}

// ========== 状态查询功能 ==========

/**
 * 查询设备状态
 */
async function queryDeviceStatus() {
    if (selectedPorts.size === 0) {
        showToast('请至少选择一个串口', 'error');
        return;
    }

    // 显示查询区域
    elements.querySection.hidden = false;
    elements.queryList.innerHTML = '<div class="loading"><div class="spinner"></div><span>查询中...</span></div>';

    try {
        const response = await fetch('/api/query', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json'
            },
            body: JSON.stringify({
                ports: [...selectedPorts],
                baudRate: currentBaudRate
            })
        });

        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }

        const results = await response.json();
        renderQueryResults(results);
        showToast('查询完成', 'success');
    } catch (error) {
        console.error('查询失败:', error);
        showToast('查询失败: ' + error.message, 'error');
        elements.queryList.innerHTML = `
            <div class="empty-state">
                <p>查询失败: ${escapeHtml(error.message)}</p>
            </div>
        `;
    }
}

/**
 * 渲染查询结果
 */
function renderQueryResults(results) {
    if (!results || results.length === 0) {
        elements.queryList.innerHTML = '<div class="empty-state"><p>没有查询结果</p></div>';
        return;
    }

    elements.queryList.innerHTML = results.map(r => `
        <div class="query-item ${r.success ? 'success' : 'failed'}">
            <div class="query-port">${escapeHtml(r.port)}</div>
            ${r.success ? `
                <div class="query-info">
                    <span>硬件版本: ${escapeHtml(r.hwVersion)}</span>
                    <span>手类型: ${escapeHtml(r.handType)}</span>
                </div>
            ` : `
                <div class="query-error">${escapeHtml(r.error)}</div>
            `}
        </div>
    `).join('');
}


