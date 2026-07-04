# OpenDownloader 开发总文档

## 目录

1. [项目概述](#1-项目概述)
2. [技术选型](#2-技术选型)
3. [系统架构](#3-系统架构)
4. [项目结构](#4-项目结构)
5. [开发路线图](#5-开发路线图)
6. [开发规范](#6-开发规范)
7. [模块依赖关系](#7-模块依赖关系)

---

## 1. 项目概述

### 1.1 项目简介

**OpenDownloader** 是一个现代化、开源的HTTP下载器，专注于提供高效的HTTP/HTTPS下载体验，支持多线程下载、断点续传，并提供TUI终端界面和Chrome浏览器扩展。

### 1.2 核心功能

| 功能模块 | 支持协议 | 说明 |
|---------|---------|------|
| HTTP/HTTPS下载 | HTTP/1.1, HTTP/2 | 多线程下载、断点续传、限速 |
| TUI界面 | BubbleTea | 终端用户界面 |
| Chrome插件 | Manifest V3 | 浏览器下载接管 |
| Native Messaging | Chrome Native Messaging | 浏览器与本地程序通信 |

### 1.3 设计目标

- **高性能**: 多线程分片下载，充分利用网络带宽
- **简单易用**: TUI界面简洁直观，Chrome插件无缝接管下载
- **可靠稳定**: 断点续传，网络中断后可恢复
- **轻量便携**: 单文件可执行，无需安装依赖

### 1.4 运行平台

- **操作系统**: Windows 10/11
- **浏览器**: Chrome 90+ (Manifest V3)

---

## 2. 技术选型

### 2.1 核心语言

**Go 1.21+**

选择理由：
- 静态类型 + 编译型语言，性能优异
- 内置并发支持（goroutine + channel），适合 IO 密集型任务
- 跨平台编译，生成单一可执行文件
- 丰富的标准库和网络库

### 2.2 技术栈

| 层级 | 技术选型 | 说明 |
|-----|---------|------|
| 语言 | Go 1.21+ | 核心开发语言 |
| TUI框架 | BubbleTea | Go TUI 框架，优雅的声明式API |
| 数据库 | SQLite + GORM | 轻量级、易部署 |
| HTTP库 | 标准库 net/http | 成熟稳定，支持 http2 |
| 配置 | viper | 支持多格式配置 |
| 日志 | zap | 高性能结构化日志 |

### 2.3 Chrome插件技术

| 部分 | 技术 | 说明 |
|-----|------|------|
| Manifest | Manifest V3 | Chrome插件新版本规范 |
| 前端框架 | 原生JS | 减少依赖，提高加载速度 |
| 通信 | Chrome Native Messaging | 与本地程序通信 |
| 样式 | CSS3 | 原生样式，无需框架 |

---

## 3. 系统架构

### 3.1 整体架构图

```
┌─────────────────────────────────────────────────────────────┐
│                       OpenDownloader                        │
├─────────────────────────────────────────────────────────────┤
│  ┌─────────────┐            ┌─────────────────────────┐    │
│  │   TUI CLI   │            │      Chrome Plugin       │    │
│  │  (BubbleTea)│            │    (Native Messaging)   │    │
│  └──────┬──────┘            └───────────┬─────────────┘    │
│         │                              │                    │
│         └──────────────────────────────┼────────────────────┘
│                                       │                      │
│                                ┌──────▼──────┐              │
│                                │   Gateway   │              │
│                                │  (Scheduler)│              │
│                                └──────┬──────┘              │
│                                       │                      │
│                                ┌──────▼──────┐              │
│                                │  HTTP       │              │
│                                │ Downloader  │              │
│                                └──────┬──────┘              │
│                                       │                      │
│         ┌─────────────────────────────┼─────────────────────┐
│         │                             │                     │
│    ┌────▼────┐                  ┌──────▼──────┐        ┌─────▼─────┐
│    │ Worker  │                  │  Database   │        │  Logger   │
│    │  Pool   │                  │   (SQLite)  │        │   (zap)   │
│    └─────────┘                  └─────────────┘        └───────────┘
└─────────────────────────────────────────────────────────────────────┘
```

### 3.2 模块职责

#### TUI (终端界面)
- 显示下载任务列表
- 展示下载进度和速度
- 提供快捷键操作
- 显示设置和日志

#### Chrome Plugin (浏览器插件)
- 拦截浏览器下载请求
- 通过右键菜单添加下载任务
- 显示下载状态通知

#### Gateway (网关层)
- 统一入口，调度各模块
- 维护下载任务状态机
- 提供事件通知

#### HTTP Downloader (HTTP下载模块)
- 处理 HTTP/HTTPS 请求
- 支持 Range 请求
- 多线程分片下载
- 断点续传

#### Plugin System (插件系统)
- Chrome 插件通信
- Native Messaging 协议处理

#### Scheduler (调度器)
- 下载任务队列管理
- 带宽分配
- 并发控制

#### Worker Pool (工作池)
- goroutine 池化管理
- 任务分发
- 资源限制

#### Database (数据库)
- SQLite 存储
- 下载任务记录
- 配置持久化

#### Logger (日志系统)
- 结构化日志
- 多级别输出
- 日志轮转

---

## 4. 项目结构

### 4.1 目录结构

```
OpenDownloader/
├── cmd/                          # 应用程序入口
│   └── tui/                      # TUI应用入口
│       └── main.go               # 终端界面程序
│
├── internal/                     # 内部包（非导出）
│   ├── http/                     # HTTP下载核心
│   │   ├── client.go             # HTTP客户端
│   │   ├── downloader.go         # 下载器
│   │   ├── range.go              # Range处理
│   │   └── resume.go             # 断点续传
│   │
│   ├── core/                     # 核心组件
│   │   ├── scheduler.go          # 任务调度
│   │   ├── worker.go             # Worker实现
│   │   ├── pool.go               # goroutine池
│   │   └── limiter.go            # 限速器
│   │
│   ├── config/                   # 配置管理
│   │   ├── config.go             # 配置结构
│   │   └── loader.go             # 配置加载
│   │
│   ├── database/                 # 数据库层
│   │   ├── db.go                 # 数据库连接
│   │   ├── task.go               # 任务表
│   │   └── migrate.go            # 数据迁移
│   │
│   ├── plugin/                   # 插件系统
│   │   └── chrome/               # Chrome插件通信
│   │       ├── native.go         # Native Messaging
│   │       └── protocol.go       # 通信协议
│   │
│   ├── logger/                   # 日志系统
│   │   └── logger.go             # 日志封装
│   │
│   └── model/                    # 数据模型
│       └── task.go               # 下载任务模型
│
├── tui/                          # TUI界面
│   ├── main.go                   # TUI入口
│   ├── views/                    # 视图
│   │   ├── home.go               # 首页
│   │   ├── list.go               # 下载列表
│   │   ├── detail.go             # 详情
│   │   ├── settings.go           # 设置
│   │   └── logs.go               # 日志
│   ├── components/               # 组件
│   │   ├── progress.go           # 进度条
│   │   ├── table.go              # 表格
│   │   ├── modal.go              # 弹窗
│   │   └── input.go              # 输入框
│   ├── styles/                   # 样式
│   │   └── theme.go              # 主题定义
│   └── handlers/                 # 事件处理
│       └── keyboard.go           # 键盘事件
│
├── browser/                      # 浏览器扩展
│   └── chrome/                   # Chrome插件
│       ├── manifest.json         # 清单文件
│       ├── background.js         # 后台脚本
│       ├── content.js            # 内容脚本
│       ├── popup/                # 弹出页面
│       │   ├── popup.html
│       │   ├── popup.js
│       │   └── popup.css
│       ├── options/              # 选项页面
│       │   ├── options.html
│       │   ├── options.js
│       │   └── options.css
│       └── icons/                # 图标
│           ├── icon16.png
│           ├── icon48.png
│           └── icon128.png
│
├── pkg/                          # 公共包（可导出）
│   ├── types/                    # 类型定义
│   │   └── task.go               # 任务类型
│   └── utils/                    # 工具函数
│       ├── file.go               # 文件工具
│       └── net.go                # 网络工具
│
├── scripts/                      # 脚本
│   └── build.ps1                 # Windows构建脚本
│
├── test/                         # 测试
│   └── unit/                     # 单元测试
│
├── docs/                         # 文档
│   ├── DEVELOPMENT.md            # 本文档
│   ├── MAIN_PROGRAM.md           # 主程序开发文档
│   ├── EXTENSION.md              # 扩展开发文档
│   └── BUILD.md                  # 打包文档
│
├── configs/                      # 配置文件
│   └── config.yaml               # 默认配置
│
├── .gitignore                    # Git忽略
├── go.mod                        # Go模块
├── go.sum                        # 依赖锁定
├── Makefile                      # Makefile
└── README.md                     # 项目说明
```

### 4.2 模块导入关系

```
cmd/tui/main.go
    └── tui (BubbleTea)
            └── internal/core (Scheduler, Worker)
                    ├── internal/http (HTTP Downloader)
                    └── internal/database (SQLite)

browser/chrome/*
    └── internal/plugin/chrome (Native Messaging)
            └── internal/core (Scheduler, Worker)
```

---

## 5. 开发路线图

### 第一阶段：基础设施 (第1-4周)

| 周次 | 内容 | 里程碑 |
|-----|------|-------|
| 1 | 项目搭建、Go环境、目录结构 | 项目骨架完成 |
| 2 | 配置系统、日志系统、数据库层 | 基础设施完成 |
| 3 | HTTP下载核心：单线程、Range支持 | HTTP下载可用 |
| 4 | 断点续传、多线程下载 | 多线程完成 |

### 第二阶段：用户界面 (第5-8周)

| 周次 | 内容 | 里程碑 |
|-----|------|-------|
| 5 | BubbleTea框架学习、首页设计 | TUI框架完成 |
| 6 | 下载列表、详情页面 | 列表页完成 |
| 7 | 设置页面、主题支持 | 完整UI完成 |
| 8 | 快捷键、交互优化 | TUI完成 |

### 第三阶段：浏览器集成 (第9-12周)

| 周次 | 内容 | 里程碑 |
|-----|------|-------|
| 9 | Chrome插件框架、Manifest V3 | 插件框架完成 |
| 10 | Native Messaging通信 | 通信完成 |
| 11 | 右键菜单、下载拦截 | 功能完成 |
| 12 | 选项页面、功能完善 | 插件完成 |

### 第四阶段：优化与发布 (第13-14周)

| 周次 | 内容 | 里程碑 |
|-----|------|-------|
| 13 | 性能优化、Bug修复 | 稳定版本 |
| 14 | 文档完善、发布准备 | v1.0发布 |

---

## 6. 开发规范

### 6.1 代码规范

#### 命名规范

| 类型 | 规范 | 示例 |
|-----|------|------|
| 包名 | 小写、下划线分隔 | `http_download` |
| 结构体 | 大驼峰 | `HTTPClient` |
| 接口 | 大驼峰，`er`结尾 | `Downloader` |
| 方法 | 大驼峰 | `Download()` |
| 变量 | 小驼峰或全大写 | `taskID`, `MaxWorkers` |
| 常量 | 全大写、下划线 | `MaxRetryCount`, `BufferSize` |
| 错误变量 | `Err`开头 | `ErrTaskNotFound`, `ErrDownloadFailed` |

#### Go代码风格

```go
package httpdownloader

import (
    "errors"
    "net/http"
    "time"
)

var (
    ErrInvalidURL      = errors.New("invalid url")
    ErrConnectionReset = errors.New("connection reset")
    ErrTimeout         = errors.New("request timeout")
)

type Config struct {
    Timeout    time.Duration
    MaxRetries int
    BufferSize int
}

type Client struct {
    config Config
    client *http.Client
}

func NewClient(cfg Config) *Client {
    return &Client{
        config: cfg,
        client: &http.Client{
            Timeout: cfg.Timeout,
        },
    }
}

func (c *Client) Download(url string) error {
    return nil
}
```

### 6.2 错误处理

```go
func (c *Client) Download(url string) error {
    if url == "" {
        return fmt.Errorf("download: %w", ErrInvalidURL)
    }

    resp, err := c.client.Get(url)
    if err != nil {
        return fmt.Errorf("download get: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("download: unexpected status %d", resp.StatusCode)
    }

    return nil
}

if errors.Is(err, ErrInvalidURL) {
    // 处理无效URL
}
```

### 6.3 日志规范

```go
logger.Info("download started",
    zap.String("url", url),
    zap.Int64("size", size),
    zap.Int("threads", threads),
)

logger.Error("download failed",
    zap.String("url", url),
    zap.Error(err),
)
```

### 6.4 并发规范

```go
func (d *Downloader) Download(ctx context.Context, url string) error {
    ctx, cancel := context.WithCancel(ctx)
    defer cancel()

    g, ctx := errgroup.WithContext(ctx)
    for i := 0; i < d.cfg.Threads; i++ {
        i := i
        g.Go(func() error {
            return d.downloadPiece(ctx, i)
        })
    }
    return g.Wait()
}
```

### 6.5 数据库规范

```go
type Task struct {
    ID        uint      `gorm:"primaryKey"`
    URL       string    `gorm:"size:2048;not null"`
    Filename  string    `gorm:"size:255"`
    Size      int64     `gorm:"default:0"`
    Progress  int       `gorm:"default:0"`
    Status    string    `gorm:"size:32;default:'pending'"`
    CreatedAt time.Time
    UpdatedAt time.Time
}
```

---

## 7. 模块依赖关系

### 7.1 核心模块依赖图

```
                    ┌─────────────┐
                    │   cmd/tui   │
                    │  (入口)     │
                    └──────┬──────┘
                           │
                    ┌──────▼──────┐
                    │     tui     │
                    │  (BubbleTea)│
                    └──────┬──────┘
                           │
                    ┌──────▼──────┐
                    │  internal/  │
                    │    core     │
                    │ (调度器)    │
                    └──────┬──────┘
                           │
        ┌──────────────────┼──────────────────┐
        │                  │                  │
   ┌────▼────┐        ┌────▼────┐       ┌─────▼─────┐
   │internal/│        │internal/│       │internal/  │
   │  http   │        │database │       │  plugin   │
   │(HTTP下载)│       │ (SQLite) │       │  chrome   │
   └─────────┘        └─────────┘       └───────────┘
```

### 7.2 关键接口定义

```go
type Downloader interface {
    Download(ctx context.Context, task *Task) error
    Pause(ctx context.Context, taskID uint) error
    Resume(ctx context.Context, taskID uint) error
    Cancel(ctx context.Context, taskID uint) error
}

type Scheduler interface {
    Submit(task *Task) error
    Cancel(taskID uint) error
    Pause(taskID uint) error
    Resume(taskID uint) error
    GetStatus(taskID uint) (*TaskStatus, error)
    ListTasks() ([]*TaskStatus, error)
}
```

---

## 附录

### A. 参考资源

- [Go语言官方文档](https://go.dev/doc/)
- [Chrome扩展开发文档](https://developer.chrome.com/docs/extensions/mv3/)
- [BubbleTea文档](https://github.com/charmbracelet/bubbletea)

### B. 相关文档

- [主程序开发文档](./MAIN_PROGRAM.md) - 核心下载功能详细实现
- [扩展开发文档](./EXTENSION.md) - Chrome插件开发
- [打包文档](./BUILD.md) - 构建与发布

### C. 版本历史

| 版本 | 日期 | 说明 |
|-----|------|------|
| v0.1 | TBD | 初始文档结构 |