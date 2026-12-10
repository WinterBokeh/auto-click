# auto-click

macOS 上的游戏自动点击工具：截取目标应用窗口 → 纯 Go 模板匹配 → 在命中区域按正态分布随机点击。

可用于阴阳师、明日方舟等需要反复点同一批按钮的场景。

## 特性

- 不依赖 OpenCV：模板匹配是自己实现的灰度归一化互相关（NCC），`go build` 即用，无需 `brew install opencv`
- 按目标窗口截屏，而不是整屏匹配，窗口移动/缩放后自动适配
- 启动时用 promptui 向导选择目标窗口，不需要手填进程名
- 配置化：YAML 配置 + CLI 参数覆盖；支持规则循环和多步骤情景
- 坐标统一为逻辑点（1x），自动处理 Retina 2x，不再依赖“坐标除以 2”
- 保留防检测设计：正态分布点击 + 匹配耗时的天然随机性

> 旧版（OpenCV 实现）已归档在 `_legacy/`，仅作参考。

## 环境要求

- macOS（窗口枚举使用 CGWindowList，截屏使用 robotgo/ScreenCaptureKit）
- Go 1.24+
- 首次运行需要在「系统设置 → 隐私与安全性」中给终端授权：
  - **屏幕录制**：截屏与窗口标题
  - **辅助功能**：移动鼠标、发送点击

## 构建与运行

```bash
go build -o auto-click ./cmd/auto-click

# 查看当前可见窗口（确认进程名 / 窗口标题）
./auto-click windows

# 启动向导选择目标窗口并运行
./auto-click

# 或者用配置文件非交互运行
./auto-click run -c config.yaml
```

首次使用建议先用调试模式确认能匹配到按钮（`-dry-run` 不会真的点击）：

```bash
./auto-click run -c config.yaml -once -dry-run -debug
```

其他命令：

```bash
./auto-click init                 # 生成 config.example.yaml
./auto-click check -c config.yaml # 校验配置并加载所有模板
./auto-click version
```

`run` 常用参数：

- `-c <file>`：配置文件，默认读取 `./config.yaml`（不存在则用默认值）
- `-app <name>`：目标应用进程名，覆盖配置
- `-templates <dir>`：模板目录
- `-interval 500ms`、`-threshold 0.7`、`-template-scale 2`
- `-select`：强制进入窗口选择向导；`-no-select`：禁用向导
- `-dry-run`：只识别不点击
- `-once`：只执行一轮后退出（调试）
- `-debug`：输出每条模板的相似度和耗时

## 模板图片

在 `templates_dir`（默认 `img`）下放按钮截图，用 macOS QQ 截图工具截取即可。

- 文件名顺序就是匹配优先级：每帧按文件名（规则中列出）的顺序匹配，第一个达到阈值的立即点击
- QQ 截图在 Retina 屏上是真实分辨率的 2 倍，因此 `template_scale` 默认 `2`；如果模板来自 1x 外接屏，改成 `1`
- 模板缩放只影响模板的预处理，窗口截图会按“截图像素 / 窗口逻辑尺寸”自动归一化
- 不支持带 alpha 的透明抠图，请截带背景的完整按钮区域

## 配置

`./auto-click init` 会生成带注释的 `config.example.yaml`。最小配置只需要模板目录：

```yaml
app:
  name: "MuMuPlayer"
templates_dir: img
template_scale: 2
rules:
  - name: 战斗
    templates: [battle.png, battle2.png]
    threshold: 0.75
    cooldown: 1s
```

- `app.name`：`auto-click windows` 输出里的「应用」列；精确匹配优先，否则包含匹配
- `app.window_title`：同一进程多窗口时按标题包含匹配（向导会自动填）
- `app.activate`：目标不在前台时自动激活，默认 `false`
- `app.require_foreground`：默认 `true`，目标不在前台时暂停，避免点击送到其他应用
- `refresh_interval`：每帧间隔，默认 `500ms`
- `threshold`：相似度阈值，默认 `0.7`
- `click.sigma`：正态分布标准差（逻辑像素），`0` 表示点击中心
- `click.move_sleep_ms`：移动鼠标后的等待毫秒数
- 不配置 `rules` 时，模板目录下所有图片按文件名字典序组成一条默认规则（兼容旧用法）

### 多步骤情景

配置 `scenario` 后进入情景模式（`rules` 不再生效）：

```yaml
scenario:
  name: daily
  loop: false
  steps:
    - wait:  {template: start.png, timeout: 60s}
    - click: {template: start.png, timeout: 10s}
    - wait:  {template: result.png, timeout: 300s}
    - sleep: 2s
```

- `wait`：轮询直到模板出现，超时报错退出
- `click`：等待模板出现后点击
- `sleep`：固定等待
- 每个 step 可以用 `threshold` 覆盖全局阈值

## 匹配与性能

匹配算法等价于 OpenCV 的 `TM_CCOEFF_NORMED`：

- 截图按窗口逻辑尺寸归一化为灰度图，并建立 1/4 金字塔
- 粗层先找候选（模板按 4 个相位变体处理降采样错位），再在全分辨率局部精匹配
- 每帧只预处理一次，所有规则/模板共享
- 方差过低的区域直接跳过

本机（Apple M4 Pro）基准：1600×900 窗口、3 个 64×36 模板约 15–17ms。模板越大越慢（粗层扫描成本与模板像素数成正比）。实际每轮还要算上截屏：robotgo 走 ScreenCaptureKit，每次约 100ms（首次冷启动约 200ms），因此整轮约 0.15s 左右，默认 500ms 间隔有充足余量。可运行：

```bash
go test ./internal/matcher -bench . -benchmem
```

## 已知限制

- 只支持前台窗口：目标窗口被遮挡或不在前台时会暂停（可开 `app.activate` 自动切回）
- 窗口必须完整位于一块显示器内（支持多显示器，但窗口不能跨屏）
- 不做后台点击（不发送 CGEventPostToPid），点击是真实的鼠标事件
- 内部使用逻辑点坐标，匹配结果与窗口位置绑定；运行中移动窗口会自动重新取 bounds

## 免责声明

自动化操作可能违反游戏服务条款，存在账号风险。使用本程序造成的一切后果由使用者自行承担。建议间歇运行，不要长时间无人值守挂机。
