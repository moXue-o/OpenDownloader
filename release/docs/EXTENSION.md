# OpenDownloader 扩展开发文档

## 目录

1. [概述](#1-概述)
2. [Chrome插件开发](#2-chrome插件开发)
3. [Native Messaging通信](#3-native-messaging通信)

---

## 1. 概述

### 1.1 扩展体系架构

OpenDownloader 通过 Chrome 插件实现浏览器下载接管功能：

```
┌─────────────────────────────────────────────────────────────┐
│                   OpenDownloader 扩展系统                    │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│   ┌─────────────────┐                                       │
│   │   Chrome 插件    │                                       │
│   │  (Manifest V3)   │                                       │
│   └────────┬────────┘                                       │
│            │                                                │
│   ┌────────▼────────┐                                       │
│   │ Native Messaging │                                       │
│   │  (本地通信)       │                                       │
│   └────────┬────────┘                                       │
│            │                                                │
│   ┌────────▼────────┐                                       │
│   │  Plugin Gateway  │                                       │
│   │  (internal/      │                                       │
│   │   plugin/chrome) │                                       │
│   └────────┬────────┘                                       │
│            │                                                │
│   ┌────────▼────────┐                                       │
│   │   Scheduler     │                                       │
│   │  (任务调度)      │                                       │
│   └─────────────────┘                                       │
└─────────────────────────────────────────────────────────────┘
```

### 1.2 扩展类型

| 扩展类型 | 技术栈 | 用途 |
|---------|--------|------|
| Chrome插件 | Manifest V3, JS, CSS | 浏览器下载接管 |
| Native Messaging | stdio, JSON | 本地程序通信 |

---

## 2. Chrome插件开发

### 2.1 插件结构

```
browser/chrome/
├── manifest.json         # 清单文件 (Manifest V3)
├── background.js         # 后台脚本
├── content.js            # 内容脚本
├── popup/                # 弹出页面
│   ├── popup.html
│   ├── popup.js
│   └── popup.css
├── options/              # 选项页面
│   ├── options.html
│   ├── options.js
│   └── options.css
└── icons/                # 图标
    ├── icon16.png
    ├── icon48.png
    └── icon128.png
```

### 2.2 Manifest V3 配置

```json
// browser/chrome/manifest.json

{
  "manifest_version": 3,
  "name": "OpenDownloader",
  "description": "Integrate OpenDownloader with Chrome for seamless downloads",
  "version": "1.0.0",

  "icons": {
    "16": "icons/icon16.png",
    "48": "icons/icon48.png",
    "128": "icons/icon128.png"
  },

  "permissions": [
    "activeTab",
    "downloads",
    "contextMenus",
    "storage",
    "nativeMessaging",
    "notifications"
  ],

  "host_permissions": [
    "<all_urls>"
  ],

  "background": {
    "service_worker": "background.js",
    "type": "module"
  },

  "action": {
    "default_popup": "popup/popup.html",
    "default_icon": {
      "16": "icons/icon16.png",
      "48": "icons/icon48.png"
    },
    "default_title": "OpenDownloader"
  },

  "options_ui": {
    "page": "options/options.html",
    "open_in_tab": true
  },

  "web_accessible_resources": [
    {
      "resources": ["icons/*"],
      "matches": ["<all_urls>"]
    }
  ],

  "content_scripts": [
    {
      "matches": ["<all_urls>"],
      "js": ["content.js"],
      "run_at": "document_end"
    }
  ]
}
```

### 2.3 后台脚本

```javascript
// browser/chrome/background.js

let nativePort = null;
let isConnected = false;

chrome.runtime.onInstalled.addListener(() => {
    console.log('OpenDownloader extension installed');
    initNativeMessaging();
    createContextMenus();
});

function initNativeMessaging() {
    try {
        nativePort = chrome.runtime.connectNative('com.opendownloader.app');

        nativePort.onMessage.addListener((message) => {
            handleNativeMessage(message);
        });

        nativePort.onDisconnect.addListener(() => {
            console.log('Native messaging disconnected');
            isConnected = false;
            setTimeout(initNativeMessaging, 5000);
        });

        isConnected = true;
        console.log('Native messaging connected');
    } catch (error) {
        console.error('Failed to connect native messaging:', error);
        isConnected = false;
    }
}

function handleNativeMessage(message) {
    console.log('Received from native:', message);

    switch (message.type) {
        case 'download_complete':
            showNotification('Download Complete', message.filename);
            break;
        case 'download_error':
            showNotification('Download Error', message.error);
            break;
        case 'task_update':
            broadcastToPopup(message);
            break;
    }
}

function createContextMenus() {
    chrome.contextMenus.create({
        id: 'download_with_opendownloader',
        title: 'Download with OpenDownloader',
        contexts: ['link', 'video', 'audio']
    });

    chrome.contextMenus.create({
        id: 'download_all_links',
        title: 'Download all links with OpenDownloader',
        contexts: ['page']
    });
}

chrome.contextMenus.onClicked.addListener((info, tab) => {
    switch (info.menuItemId) {
        case 'download_with_opendownloader':
            if (info.linkUrl) {
                downloadURL(info.linkUrl);
            } else if (info.srcUrl) {
                downloadURL(info.srcUrl);
            }
            break;

        case 'download_all_links':
            getAllLinks(tab.id);
            break;
    }
});

function downloadURL(url, options = {}) {
    if (!isConnected) {
        console.error('Native messaging not connected');
        showNotification('Error', 'OpenDownloader is not running');
        return;
    }

    const message = {
        type: 'download',
        url: url,
        filename: options.filename || getFilenameFromURL(url),
        threads: options.threads || 4,
        options: options
    };

    nativePort.postMessage(message);
    console.log('Sent download request:', message);
}

function getAllLinks(tabId) {
    try {
        chrome.tabs.sendMessage(tabId, { action: 'getLinks' }).then((results) => {
            if (results && results.links) {
                for (const link of results.links) {
                    if (isDownloadable(link)) {
                        downloadURL(link);
                    }
                }
            }
        });
    } catch (error) {
        console.error('Failed to get links:', error);
    }
}

function isDownloadable(url) {
    if (!url) return false;
    if (!url.startsWith('http')) return false;
    if (url.includes('#')) return false;
    if (url.startsWith('javascript:')) return false;

    const downloadExtensions = [
        '.exe', '.msi', '.zip', '.rar', '.7z', '.tar', '.gz',
        '.pdf', '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx',
        '.mp3', '.wav', '.flac', '.aac',
        '.mp4', '.mkv', '.avi', '.mov', '.wmv', '.flv',
        '.jpg', '.jpeg', '.png', '.gif', '.bmp', '.svg',
        '.iso', '.dmg', '.img',
        '.apk', '.ipa'
    ];

    const lowerURL = url.toLowerCase();
    return downloadExtensions.some(ext => lowerURL.endsWith(ext));
}

function getFilenameFromURL(url) {
    try {
        const urlObj = new URL(url);
        const pathname = urlObj.pathname;
        const filename = pathname.split('/').pop();
        if (filename && filename.includes('.')) {
            return decodeURIComponent(filename);
        }
    } catch (error) {
        console.error('Failed to parse URL:', error);
    }
    return 'download';
}

function showNotification(title, message) {
    chrome.notifications.create({
        type: 'basic',
        iconUrl: 'icons/icon48.png',
        title: title,
        message: message
    });
}

function broadcastToPopup(message) {
    chrome.runtime.sendMessage({
        type: 'task_update',
        data: message
    }).catch(() => {});
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
    switch (message.action) {
        case 'getStatus':
            sendResponse({ connected: isConnected });
            break;

        case 'download':
            downloadURL(message.url, message.options);
            sendResponse({ success: true });
            break;

        case 'getTasks':
            if (isConnected) {
                nativePort.postMessage({ type: 'get_tasks' });
            }
            break;
    }
    return true;
});
```

### 2.4 内容脚本

```javascript
// browser/chrome/content.js

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
    if (message.action === 'getLinks') {
        const links = getAllDownloadableLinks();
        sendResponse({ links: links });
    }
    return true;
});

function getAllDownloadableLinks() {
    const links = [];
    const seen = new Set();

    document.querySelectorAll('a[href]').forEach(a => {
        const href = a.href;
        if (href && !seen.has(href)) {
            seen.add(href);
            links.push({
                url: href,
                text: a.textContent.trim(),
                type: 'link'
            });
        }
    });

    const mediaSelectors = [
        'video[src]',
        'video>source[src]',
        'audio[src]',
        'audio>source[src]',
        'img[src]',
        'embed[src]',
        'object[data]'
    ];

    mediaSelectors.forEach(selector => {
        document.querySelectorAll(selector).forEach(el => {
            const src = el.src || el.data;
            if (src && !seen.has(src)) {
                seen.add(src);
                links.push({
                    url: src,
                    type: 'media'
                });
            }
        });
    });

    return links;
}

function interceptDownloadButtons() {
    const downloadButtonSelectors = [
        'a[download]',
        'button.download',
        '.download-btn',
        '[class*="download"]',
        '[id*="download"]'
    ];

    downloadButtonSelectors.forEach(selector => {
        document.querySelectorAll(selector).forEach(el => {
            if (el.dataset.odIntercepted) return;
            el.dataset.odIntercepted = 'true';

            el.addEventListener('click', (e) => {
                const url = el.href || el.download || el.dataset.url;
                if (url && isDownloadable(url)) {
                    e.preventDefault();
                    e.stopPropagation();
                    chrome.runtime.sendMessage({
                        action: 'download',
                        url: url,
                        options: {
                            filename: el.download || getFilenameFromURL(url)
                        }
                    });
                }
            }, true);
        });
    });
}

if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', interceptDownloadButtons);
} else {
    interceptDownloadButtons();
}

const observer = new MutationObserver((mutations) => {
    mutations.forEach((mutation) => {
        mutation.addedNodes.forEach((node) => {
            if (node.nodeType === Node.ELEMENT_NODE) {
                interceptDownloadButtons();
            }
        });
    });
});

observer.observe(document.body, {
    childList: true,
    subtree: true
});

function getFilenameFromURL(url) {
    try {
        const urlObj = new URL(url);
        const pathname = urlObj.pathname;
        const filename = pathname.split('/').pop();
        if (filename && filename.includes('.')) {
            return decodeURIComponent(filename);
        }
    } catch (error) {
        console.error('Failed to parse URL:', error);
    }
    return 'download';
}

function isDownloadable(url) {
    if (!url) return false;
    if (!url.startsWith('http')) return false;
    if (url.includes('#')) return false;
    if (url.startsWith('javascript:')) return false;

    const downloadExtensions = [
        '.exe', '.msi', '.zip', '.rar', '.7z', '.tar', '.gz',
        '.pdf', '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx',
        '.mp3', '.wav', '.flac', '.aac',
        '.mp4', '.mkv', '.avi', '.mov', '.wmv', '.flv',
        '.jpg', '.jpeg', '.png', '.gif', '.bmp', '.svg',
        '.iso', '.dmg', '.img',
        '.apk', '.ipa'
    ];

    const lowerURL = url.toLowerCase();
    return downloadExtensions.some(ext => lowerURL.endsWith(ext));
}
```

### 2.5 Popup 页面

```html
<!-- browser/chrome/popup/popup.html -->

<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <link rel="stylesheet" href="popup.css">
</head>
<body>
    <div class="popup-container">
        <header class="header">
            <h1>OpenDownloader</h1>
            <span id="connection-status" class="status disconnected">Disconnected</span>
        </header>

        <div class="quick-add">
            <input type="text" id="url-input" placeholder="Enter URL...">
            <button id="add-btn" disabled>Add</button>
        </div>

        <div class="tasks-section">
            <h2>Recent Downloads</h2>
            <div id="tasks-list" class="tasks-list">
                <p class="empty-state">No recent downloads</p>
            </div>
        </div>

        <footer class="footer">
            <button id="open-settings" class="btn-link">Settings</button>
            <button id="open-tui" class="btn-link">Open TUI</button>
        </footer>
    </div>

    <script src="popup.js"></script>
</body>
</html>
```

```css
/* browser/chrome/popup/popup.css */

* {
    margin: 0;
    padding: 0;
    box-sizing: border-box;
}

body {
    width: 350px;
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
    font-size: 14px;
    color: #333;
    background: #fff;
}

.popup-container {
    padding: 16px;
}

.header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 16px;
}

.header h1 {
    font-size: 18px;
    font-weight: 600;
}

.status {
    padding: 4px 8px;
    border-radius: 4px;
    font-size: 12px;
}

.status.connected {
    background: #e6f4ea;
    color: #1e8e3e;
}

.status.disconnected {
    background: #fce8e6;
    color: #d93026;
}

.quick-add {
    display: flex;
    gap: 8px;
    margin-bottom: 16px;
}

#url-input {
    flex: 1;
    padding: 8px 12px;
    border: 1px solid #ddd;
    border-radius: 6px;
    font-size: 13px;
}

#url-input:focus {
    outline: none;
    border-color: #4a90d9;
}

#add-btn {
    padding: 8px 16px;
    background: #4a90d9;
    color: white;
    border: none;
    border-radius: 6px;
    cursor: pointer;
    font-size: 13px;
}

#add-btn:disabled {
    background: #ccc;
    cursor: not-allowed;
}

#add-btn:hover:not(:disabled) {
    background: #3a7bc8;
}

.tasks-section h2 {
    font-size: 14px;
    font-weight: 500;
    margin-bottom: 8px;
    color: #666;
}

.tasks-list {
    max-height: 300px;
    overflow-y: auto;
}

.empty-state {
    text-align: center;
    color: #999;
    padding: 24px;
}

.task-item {
    display: flex;
    align-items: center;
    padding: 10px;
    border-radius: 6px;
    background: #f8f9fa;
    margin-bottom: 8px;
}

.task-info {
    flex: 1;
    min-width: 0;
}

.task-name {
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.task-progress {
    font-size: 12px;
    color: #666;
    margin-top: 2px;
}

.progress-bar {
    height: 4px;
    background: #e0e0e0;
    border-radius: 2px;
    margin-top: 4px;
}

.progress-fill {
    height: 100%;
    background: #4a90d9;
    border-radius: 2px;
    transition: width 0.3s ease;
}

.footer {
    display: flex;
    justify-content: space-between;
    margin-top: 16px;
    padding-top: 16px;
    border-top: 1px solid #eee;
}

.btn-link {
    background: none;
    border: none;
    color: #4a90d9;
    cursor: pointer;
    font-size: 13px;
}

.btn-link:hover {
    text-decoration: underline;
}
```

```javascript
// browser/chrome/popup/popup.js

const connectionStatus = document.getElementById('connection-status');
const urlInput = document.getElementById('url-input');
const addBtn = document.getElementById('add-btn');
const tasksList = document.getElementById('tasks-list');
const openSettingsBtn = document.getElementById('open-settings');
const openTuiBtn = document.getElementById('open-tui');

let isConnected = false;
let tasks = [];

async function init() {
    try {
        const response = await chrome.runtime.sendMessage({ action: 'getStatus' });
        updateConnectionStatus(response.connected);
    } catch (error) {
        updateConnectionStatus(false);
    }

    chrome.runtime.onMessage.addListener((message) => {
        if (message.type === 'task_update') {
            updateTask(message.data);
        }
    });
}

function updateConnectionStatus(connected) {
    isConnected = connected;
    connectionStatus.textContent = connected ? 'Connected' : 'Disconnected';
    connectionStatus.className = 'status ' + (connected ? 'connected' : 'disconnected');
    addBtn.disabled = !connected;
}

urlInput.addEventListener('input', () => {
    const value = urlInput.value.trim();
    addBtn.disabled = !value || !isConnected;
});

urlInput.addEventListener('keypress', (e) => {
    if (e.key === 'Enter') {
        addDownload();
    }
});

addBtn.addEventListener('click', addDownload);

async function addDownload() {
    const url = urlInput.value.trim();
    if (!url) return;

    try {
        await chrome.runtime.sendMessage({ action: 'download', url: url });
        urlInput.value = '';
        addBtn.disabled = true;
    } catch (error) {
        console.error('Failed to add download:', error);
    }
}

function updateTask(task) {
    const existingIndex = tasks.findIndex(t => t.id === task.id);

    if (existingIndex >= 0) {
        tasks[existingIndex] = task;
    } else {
        tasks.unshift(task);
        if (tasks.length > 10) {
            tasks.pop();
        }
    }

    renderTasks();
}

function renderTasks() {
    if (tasks.length === 0) {
        tasksList.innerHTML = '<p class="empty-state">No recent downloads</p>';
        return;
    }

    tasksList.innerHTML = tasks.map(task => `
        <div class="task-item" data-id="${task.id}">
            <div class="task-info">
                <div class="task-name">${escapeHtml(task.filename || task.display_name)}</div>
                <div class="task-progress">${task.progress}% - ${formatSpeed(task.speed)}</div>
                <div class="progress-bar">
                    <div class="progress-fill" style="width: ${task.progress}%"></div>
                </div>
            </div>
        </div>
    `).join('');
}

openSettingsBtn.addEventListener('click', () => {
    chrome.runtime.openOptionsPage();
});

openTuiBtn.addEventListener('click', () => {
    window.open('opendownloader://open');
});

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

function formatSpeed(bytesPerSecond) {
    if (bytesPerSecond < 1024) {
        return bytesPerSecond + ' B/s';
    } else if (bytesPerSecond < 1024 * 1024) {
        return (bytesPerSecond / 1024).toFixed(1) + ' KB/s';
    } else {
        return (bytesPerSecond / (1024 * 1024)).toFixed(1) + ' MB/s';
    }
}

init();
```

### 2.6 选项页面

```html
<!-- browser/chrome/options/options.html -->

<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>OpenDownloader Settings</title>
    <link rel="stylesheet" href="options.css">
</head>
<body>
    <div class="settings-container">
        <header class="header">
            <h1>OpenDownloader Settings</h1>
        </header>

        <form id="settings-form">
            <section class="settings-section">
                <h2>General</h2>

                <div class="setting-item">
                    <label for="auto-intercept">Auto-intercept downloads</label>
                    <input type="checkbox" id="auto-intercept" name="autoIntercept">
                    <p class="setting-desc">Automatically intercept downloads from Chrome</p>
                </div>

                <div class="setting-item">
                    <label for="notifications">Show notifications</label>
                    <input type="checkbox" id="notifications" name="notifications" checked>
                    <p class="setting-desc">Show notifications when downloads complete</p>
                </div>
            </section>

            <section class="settings-section">
                <h2>Download Settings</h2>

                <div class="setting-item">
                    <label for="download-dir">Download Directory</label>
                    <input type="text" id="download-dir" name="downloadDir">
                    <p class="setting-desc">Default download directory</p>
                </div>

                <div class="setting-item">
                    <label for="max-threads">Max Threads</label>
                    <input type="number" id="max-threads" name="maxThreads" min="1" max="32">
                    <p class="setting-desc">Maximum concurrent download threads</p>
                </div>

                <div class="setting-item">
                    <label for="max-speed">Speed Limit (KB/s)</label>
                    <input type="number" id="max-speed" name="maxSpeed" min="0">
                    <p class="setting-desc">Maximum download speed (0 = unlimited)</p>
                </div>
            </section>

            <section class="settings-section">
                <h2>Connection</h2>

                <div class="setting-item">
                    <label for="native-host">Native Messaging Host</label>
                    <input type="text" id="native-host" name="nativeHost" value="com.opendownloader.app">
                    <p class="setting-desc">Native messaging host name</p>
                </div>
            </section>

            <div class="actions">
                <button type="submit" class="btn-primary">Save Settings</button>
                <button type="button" class="btn-secondary" id="reset-btn">Reset to Defaults</button>
            </div>
        </form>

        <div id="status-message" class="status-message hidden"></div>
    </div>

    <script src="options.js"></script>
</body>
</html>
```

```css
/* browser/chrome/options/options.css */

* {
    margin: 0;
    padding: 0;
    box-sizing: border-box;
}

body {
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
    font-size: 14px;
    color: #333;
    background: #f5f5f5;
    padding: 20px;
}

.settings-container {
    max-width: 600px;
    margin: 0 auto;
    background: #fff;
    border-radius: 8px;
    box-shadow: 0 2px 4px rgba(0,0,0,0.1);
    padding: 24px;
}

.header {
    margin-bottom: 24px;
    padding-bottom: 16px;
    border-bottom: 1px solid #eee;
}

.header h1 {
    font-size: 24px;
    font-weight: 600;
}

.settings-section {
    margin-bottom: 24px;
}

.settings-section h2 {
    font-size: 16px;
    font-weight: 600;
    margin-bottom: 16px;
    color: #666;
}

.setting-item {
    margin-bottom: 16px;
}

.setting-item label {
    display: block;
    font-weight: 500;
    margin-bottom: 8px;
}

.setting-item input[type="text"],
.setting-item input[type="number"] {
    width: 100%;
    padding: 8px 12px;
    border: 1px solid #ddd;
    border-radius: 4px;
    font-size: 14px;
}

.setting-item input[type="checkbox"] {
    width: 18px;
    height: 18px;
}

.setting-desc {
    font-size: 12px;
    color: #999;
    margin-top: 4px;
}

.actions {
    display: flex;
    gap: 12px;
    margin-top: 24px;
    padding-top: 16px;
    border-top: 1px solid #eee;
}

.btn-primary {
    padding: 10px 24px;
    background: #4a90d9;
    color: white;
    border: none;
    border-radius: 4px;
    cursor: pointer;
    font-size: 14px;
}

.btn-primary:hover {
    background: #3a7bc8;
}

.btn-secondary {
    padding: 10px 24px;
    background: #fff;
    color: #666;
    border: 1px solid #ddd;
    border-radius: 4px;
    cursor: pointer;
    font-size: 14px;
}

.btn-secondary:hover {
    background: #f5f5f5;
}

.status-message {
    margin-top: 16px;
    padding: 12px;
    border-radius: 4px;
    font-size: 14px;
}

.status-message.success {
    background: #e6f4ea;
    color: #1e8e3e;
}

.status-message.error {
    background: #fce8e6;
    color: #d93026;
}

.status-message.hidden {
    display: none;
}
```

```javascript
// browser/chrome/options/options.js

const DEFAULT_SETTINGS = {
    autoIntercept: true,
    notifications: true,
    downloadDir: '',
    maxThreads: 4,
    maxSpeed: 0,
    nativeHost: 'com.opendownloader.app'
};

const form = document.getElementById('settings-form');
const statusMessage = document.getElementById('status-message');
const resetBtn = document.getElementById('reset-btn');

async function init() {
    await loadSettings();
    setupEventListeners();
}

async function loadSettings() {
    try {
        const result = await chrome.storage.local.get(Object.keys(DEFAULT_SETTINGS));

        Object.keys(DEFAULT_SETTINGS).forEach(key => {
            const input = form.elements[key];
            if (input) {
                if (input.type === 'checkbox') {
                    input.checked = result[key] !== undefined ? result[key] : DEFAULT_SETTINGS[key];
                } else {
                    input.value = result[key] !== undefined ? result[key] : DEFAULT_SETTINGS[key];
                }
            }
        });
    } catch (error) {
        console.error('Failed to load settings:', error);
        showStatus('Failed to load settings', 'error');
    }
}

async function saveSettings(e) {
    e.preventDefault();

    const settings = {};

    Object.keys(DEFAULT_SETTINGS).forEach(key => {
        const input = form.elements[key];
        if (input) {
            if (input.type === 'checkbox') {
                settings[key] = input.checked;
            } else {
                settings[key] = input.value;
            }
        }
    });

    try {
        await chrome.storage.local.set(settings);
        showStatus('Settings saved successfully', 'success');
    } catch (error) {
        console.error('Failed to save settings:', error);
        showStatus('Failed to save settings', 'error');
    }
}

async function resetSettings() {
    try {
        await chrome.storage.local.set(DEFAULT_SETTINGS);
        await loadSettings();
        showStatus('Settings reset to defaults', 'success');
    } catch (error) {
        console.error('Failed to reset settings:', error);
        showStatus('Failed to reset settings', 'error');
    }
}

function setupEventListeners() {
    form.addEventListener('submit', saveSettings);
    resetBtn.addEventListener('click', resetSettings);
}

function showStatus(message, type) {
    statusMessage.textContent = message;
    statusMessage.className = 'status-message ' + type;
    statusMessage.classList.remove('hidden');

    setTimeout(() => {
        statusMessage.classList.add('hidden');
    }, 3000);
}

init();
```

---

## 3. Native Messaging通信

### 3.1 通信协议

Native Messaging 使用 JSON 格式进行通信：

```json
// 请求格式
{
    "type": "download",
    "url": "https://example.com/file.zip",
    "filename": "file.zip",
    "threads": 4,
    "options": {}
}

// 响应格式
{
    "type": "response",
    "success": true,
    "task_id": 123,
    "message": "Download started"
}

// 事件格式
{
    "type": "event",
    "event": "task_update",
    "data": {
        "id": 123,
        "progress": 50,
        "speed": 1048576
    }
}
```

### 3.2 Native Host 实现

```go
// internal/plugin/chrome/native.go

package chrome

import (
    "bufio"
    "encoding/json"
    "fmt"
    "io"
    "os"
    "sync"
)

// Host Native Messaging Host
type Host struct {
    handler MessageHandler
    running bool
    mu      sync.Mutex
}

// MessageHandler 消息处理器接口
type MessageHandler interface {
    HandleDownload(req *DownloadRequest) (*DownloadResponse, error)
    HandleGetTasks(req *TasksRequest) (*TasksResponse, error)
    HandlePauseTask(req *PauseRequest) (*PauseResponse, error)
    HandleResumeTask(req *ResumeRequest) (*ResumeResponse, error)
    HandleCancelTask(req *CancelRequest) (*CancelResponse, error)
}

// NewHost 创建 Native Host
func NewHost(handler MessageHandler) *Host {
    return &Host{
        handler: handler,
        running: true,
    }
}

// Run 启动 Host（使用 stdio 通信）
func (h *Host) Run() error {
    reader := bufio.NewReader(os.Stdin)
    writer := bufio.NewWriter(os.Stdout)

    for {
        h.mu.Lock()
        running := h.running
        h.mu.Unlock()
        if !running {
            return nil
        }

        lengthBuf := make([]byte, 4)
        _, err := io.ReadFull(reader, lengthBuf)
        if err != nil {
            return err
        }

        length := int(lengthBuf[0]) | int(lengthBuf[1])<<8 |
                  int(lengthBuf[2])<<16 | int(lengthBuf[3])<<24

        if length <= 0 || length > 10*1024*1024 {
            return fmt.Errorf("invalid message length: %d", length)
        }

        messageBuf := make([]byte, length)
        _, err = io.ReadFull(reader, messageBuf)
        if err != nil {
            return err
        }

        var message Message
        if err := json.Unmarshal(messageBuf, &message); err != nil {
            continue
        }

        response := h.processMessage(&message)

        responseBuf, err := json.Marshal(response)
        if err != nil {
            continue
        }

        responseLength := len(responseBuf)
        responseHeader := []byte{
            byte(responseLength),
            byte(responseLength >> 8),
            byte(responseLength >> 16),
            byte(responseLength >> 24),
        }

        if _, err := writer.Write(responseHeader); err != nil {
            return err
        }

        if _, err := writer.Write(responseBuf); err != nil {
            return err
        }

        writer.Flush()
    }
}

// processMessage 处理消息
func (h *Host) processMessage(msg *Message) *Response {
    switch msg.Type {
    case "download":
        req := &DownloadRequest{}
        if data, ok := msg.Data.(map[string]interface{}); ok {
            if url, ok := data["url"].(string); ok {
                req.URL = url
            }
            if filename, ok := data["filename"].(string); ok {
                req.Filename = filename
            }
            if threads, ok := data["threads"].(float64); ok {
                req.Threads = int(threads)
            }
        }

        resp, err := h.handler.HandleDownload(req)
        if err != nil {
            return &Response{
                Success: false,
                Message: err.Error(),
            }
        }

        return &Response{
            Success: true,
            Type:    "response",
            Data:    resp,
        }

    case "get_tasks":
        resp, err := h.handler.HandleGetTasks(&TasksRequest{})
        if err != nil {
            return &Response{
                Success: false,
                Message: err.Error(),
            }
        }

        return &Response{
            Success: true,
            Type:    "response",
            Data:    resp,
        }

    case "pause":
        req := &PauseRequest{}
        if data, ok := msg.Data.(map[string]interface{}); ok {
            if taskID, ok := data["task_id"].(float64); ok {
                req.TaskID = uint(taskID)
            }
        }

        _, err := h.handler.HandlePauseTask(req)
        if err != nil {
            return &Response{
                Success: false,
                Message: err.Error(),
            }
        }

        return &Response{
            Success: true,
            Type:    "response",
        }

    case "resume":
        req := &ResumeRequest{}
        if data, ok := msg.Data.(map[string]interface{}); ok {
            if taskID, ok := data["task_id"].(float64); ok {
                req.TaskID = uint(taskID)
            }
        }

        _, err := h.handler.HandleResumeTask(req)
        if err != nil {
            return &Response{
                Success: false,
                Message: err.Error(),
            }
        }

        return &Response{
            Success: true,
            Type:    "response",
        }

    case "cancel":
        req := &CancelRequest{}
        if data, ok := msg.Data.(map[string]interface{}); ok {
            if taskID, ok := data["task_id"].(float64); ok {
                req.TaskID = uint(taskID)
            }
        }

        _, err := h.handler.HandleCancelTask(req)
        if err != nil {
            return &Response{
                Success: false,
                Message: err.Error(),
            }
        }

        return &Response{
            Success: true,
            Type:    "response",
        }

    default:
        return &Response{
            Success: false,
            Message: fmt.Sprintf("unknown message type: %s", msg.Type),
        }
    }
}

// Message 消息结构
type Message struct {
    Type string      `json:"type"`
    Data interface{} `json:"data,omitempty"`
}

// Response 响应结构
type Response struct {
    Success bool        `json:"success"`
    Type    string      `json:"type,omitempty"`
    Message string      `json:"message,omitempty"`
    Data    interface{} `json:"data,omitempty"`
}

// DownloadRequest 下载请求
type DownloadRequest struct {
    URL       string `json:"url"`
    Filename  string `json:"filename"`
    Threads   int    `json:"threads"`
    Options   map[string]interface{} `json:"options,omitempty"`
}

// DownloadResponse 下载响应
type DownloadResponse struct {
    TaskID uint `json:"task_id"`
}

// TasksRequest 获取任务列表请求
type TasksRequest struct{}

// TasksResponse 获取任务列表响应
type TasksResponse struct {
    Tasks []*TaskInfo `json:"tasks"`
}

// TaskInfo 任务信息
type TaskInfo struct {
    ID          uint   `json:"id"`
    Filename    string `json:"filename"`
    Size        int64  `json:"size"`
    Downloaded  int64  `json:"downloaded"`
    Progress    int    `json:"progress"`
    Speed       int64  `json:"speed"`
    Status      string `json:"status"`
}

// PauseRequest 暂停请求
type PauseRequest struct {
    TaskID uint `json:"task_id"`
}

// PauseResponse 暂停响应
type PauseResponse struct{}

// ResumeRequest 恢复请求
type ResumeRequest struct {
    TaskID uint `json:"task_id"`
}

// ResumeResponse 恢复响应
type ResumeResponse struct{}

// CancelRequest 取消请求
type CancelRequest struct {
    TaskID uint `json:"task_id"`
}

// CancelResponse 取消响应
type CancelResponse struct{}
```

### 3.3 Native Messaging 配置

在 Windows 上，需要创建注册表项：

```reg
Windows Registry Editor Version 5.00

[HKEY_CURRENT_USER\Software\Google\Chrome\NativeMessagingHosts\com.opendownloader.app]
@="C:\\Program Files\\OpenDownloader\\opendownloader.json"

[HKEY_CURRENT_USER\Software\Classes\opendownloader]
@="OpenDownloader Protocol"
"URL Protocol"=""

[HKEY_CURRENT_USER\Software\Classes\opendownloader\shell]

[HKEY_CURRENT_USER\Software\Classes\opendownloader\shell\open]

[HKEY_CURRENT_USER\Software\Classes\opendownloader\shell\open\command]
@="\"C:\\Program Files\\OpenDownloader\\opendownloader.exe\" \"%1\""
```

```json
// opendownloader.json

{
    "name": "com.opendownloader.app",
    "description": "OpenDownloader Native Messaging Host",
    "path": "C:\\Program Files\\OpenDownloader\\opendownloader.exe",
    "type": "stdio"
}
```

---

## 附录

### A. 相关文档

- [总开发文档](./DEVELOPMENT.md) - 项目整体规划
- [主程序开发文档](./MAIN_PROGRAM.md) - 核心下载功能详细实现
- [打包文档](./BUILD.md) - 构建与发布
