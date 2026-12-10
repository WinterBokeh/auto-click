package main

// exampleYAML 由 `auto-click init` 写出，同时保存在 configs/config.example.yaml。
const exampleYAML = `# auto-click 配置示例
# 启动时直接运行 ./auto-click（不带子命令）会用向导选择目标窗口，
# 然后读取当前目录下的 config.yaml（不存在则使用默认值）。

app:
  # 目标应用进程名（kCGWindowOwnerName），可在 auto-click windows 的输出中查看
  name: "MuMuPlayer"
  # 同一进程有多个窗口时，可用标题包含匹配进一步定位
  window_title: ""
  # 目标不在前台时是否自动激活；false 时默认暂停并等待
  activate: false
  # 是否要求目标窗口在前台（默认 true，避免误点到其他应用）
  require_foreground: true

# 截屏与匹配间隔
refresh_interval: 500ms
# 模板缩放：QQ 截图在 Retina 屏上是 2x，普通外接屏截图为 1
template_scale: 2
# 模板目录（相对路径基于当前工作目录）
templates_dir: img
# 默认相似度阈值（0-1）
threshold: 0.7

click:
  # 正态分布标准差（逻辑像素），0 表示点击中心
  sigma: 10
  # 移动鼠标后的等待毫秒数
  move_sleep_ms: 10

log:
  level: info

# 规则按顺序匹配，帧内第一个命中的规则执行点击后结束本帧。
# 不配置 rules 时，templates_dir 下的所有图片按文件名字典序组成一条默认规则。
rules:
  - name: 战斗
    templates: [0.png, 1.png]
    threshold: 0.75
    cooldown: 1s

# 可选：多步骤情景。配置 scenario 后优先使用情景模式，rules 不生效。
# scenario:
#   name: daily
#   loop: false
#   steps:
#     - wait:  {template: start.png, timeout: 60s}
#     - click: {template: start.png, timeout: 10s}
#     - wait:  {template: result.png, timeout: 300s}
#     - sleep: 2s
`
