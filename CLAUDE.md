# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目概述

macOS 上的游戏自动点击工具：截取目标应用窗口 → 纯 Go 灰度模板匹配（NCC）→ 在命中区域按正态分布随机点击。module 名为 `auto-click`，Go 1.24+，仅支持 macOS。

旧版 OpenCV 实现已归档到 `_legacy/`（Go 工具链会忽略 `_` 开头的目录），不要在新代码里引用。

## 常用命令

- 构建：`go build -o auto-click ./cmd/auto-click`
- 测试：`go test ./...`
- 匹配器基准：`go test ./internal/matcher -bench . -benchmem`
- 静态检查：`go vet ./...`、`gofmt -w .`
- 运行：`./auto-click`（启动 promptui 向导选窗口）、`./auto-click run -c config.yaml`、`./auto-click windows`、`./auto-click check -c config.yaml`、`./auto-click init`
- 调试单帧：`./auto-click run -c config.yaml -once -dry-run -debug`
- 无 OpenCV / 无 brew 依赖。robotgo 与窗口枚举需要 CGO，必须在本机编译，不能交叉编译

## 架构

分层按目录组织，依赖方向是 `cmd → engine → {window, capture, matcher, click, config}`：

- `cmd/auto-click/`：CLI 入口、子命令、promptui 启动向导、示例配置常量
- `internal/config/`：YAML 配置、自定义 Duration（支持 `500ms` 和毫秒数字）、默认值、校验、隐式规则发现
- `internal/window/`：`window_darwin.go` 用 cgo 调 CGWindowList 枚举可见窗口（layer 0）、按应用名/标题筛选、获取显示器边界；`window_other.go` 为非 darwin 提供报错桩
- `internal/capture/`：robotgo 整块显示器截屏（串行化全局 `robotgo.DisplayID`）
- `internal/matcher/`：灰度转换 + 面积缩放、1/4 金字塔、NCC 粗到细匹配、模板相位变体；纯 Go，无 cgo，可独立测试
- `internal/click/`：正态分布随机点 + robotgo 真实点击
- `internal/engine/`：主循环（规则优先级、冷却、前台约束）、`scenario` 多步骤模式、可注入的 Deps 便于测试
- `internal/applog/`：带级别和时间戳的日志

数据流：`window.List` → 按 `app.name/title` 找窗口与 DisplayID → 截取整块显示器 → 按窗口 bounds 裁剪 → `matcher.NewFrame` 归一化到逻辑尺寸灰度图 → 每条规则/模板 `Frame.Match` → 命中则 `click.RandomPoint` + 点击。

## 关键约定

- **坐标统一为逻辑点（1x）**：帧按“截图像素宽 / 窗口逻辑宽”自动缩放，模板按 `template_scale`（默认 2，QQ 截图是 Retina 2x）缩放。匹配结果直接是窗口内逻辑坐标，点击时**不要**再除以 2。
- **模板匹配的相位问题**：模板在截图中的位置不一定是 4 的倍数，直接降采样会与帧的 1/4 网格错位，因此粗层模板有 dx/dy ∈ {0,2} 的 4 个相位变体；修改金字塔逻辑时要保持这一点。匹配语义等价 `TM_CCOEFF_NORMED`，阈值默认 0.7。
- **粗匹配用直接互相关，不要改回增量滑动**：x 方向滑动时模板系数会随位移改变，简单的“去左列/加右列”更新对互相关不成立（曾因此产生错误评分）。
- `FindIds`/`GetBounds` 这类 robotgo 旧接口没有使用；窗口几何统一走 `internal/window` 的 cgo 实现，保证列表与 bounds 一致。
- 前台约束默认开启（`app.require_foreground`）：目标不在前台时跳过点击，避免误点其他应用。
- 前台场景下截屏 = 整块显示器 + 按窗口 bounds 裁剪，因此窗口必须完整位于一块显示器内；跨屏会被拒绝。
- 不配置 `rules` 时，模板目录下图片按文件名字典序组成一条默认规则，保持旧版优先级语义。
- `scenario` 与 `rules` 同时配置时 `scenario` 优先。
- 配置文件写入请通过 `auto-click init` 生成（内容在 `cmd/auto-click/example.go`，已与 `configs/config.example.yaml` 同步）；修改示例时两处都要更新。
- 文档与注释使用中文，代码标识符用英文，与既有风格一致。

## 测试

- `internal/matcher`：合成灰度图的定位、亮度不变性、无匹配、小模板回退、模板缩放；benchmark 用白噪声最坏情况
- `internal/engine`：fake 窗口/截屏/点击，覆盖规则点击位置、冷却、前台约束、dry-run、scenario
- `internal/config`：默认值、Duration 解析、规则发现、校验、scenario 校验
- 无法单元测试的部分（CGWindowList、robotgo 截屏/点击）靠 `windows`、`check`、`-once -dry-run -debug` 手动验证
