# fnmusic-tui

在终端里浏览和播放飞牛音乐。连接自己的飞牛音乐服务器，使用本机 mpv 输出声音。

支持 macOS 和 Linux，提供 amd64 / arm64 安装包。使用 Go、Bubble Tea v2 和 Lip Gloss v2 构建。

## 安装

### macOS：Homebrew

```bash
brew install --cask qbmzc/tap/fnmusic-tui
fnmusic-tui
```

Homebrew 会自动安装 mpv。更新时执行：

```bash
brew update
brew upgrade --cask qbmzc/tap/fnmusic-tui
```

### 下载二进制

从 [Releases](https://github.com/qbmzc/fnmusic-tui/releases/latest) 下载对应系统和架构的压缩包，使用同一版本的 `checksums.txt` 校验 SHA-256，解压后将 `fnmusic-tui` 放入 PATH 中。

需要单独安装 mpv，并确保终端可以执行 `mpv`。例如 Ubuntu / Debian：

```bash
sudo apt install mpv
```

手动安装的二进制可通过 `fnmusic-tui update` 更新；Homebrew 安装请使用上面的 brew 命令。

## 登录和使用

首次运行会打开登录表单，填写可直接访问的飞牛服务器地址、用户名和密码。按 Tab 切换字段，按 Enter 登录；登录成功后进入曲库。

```bash
fnmusic-tui
```

重新登录或切换账号：

```bash
fnmusic-tui login
```

也可以预填地址和用户名，密码仍在终端中隐藏输入：

```bash
fnmusic-tui login --server https://nas.example.com --user your-username
```

需要服务器的直接访问地址，当前不支持 FNID 探测、FN 中继或安全码登录。跨网访问推荐通过 Tailscale 等内网穿透/组网工具，或使用局域网 IP、DDNS 固定地址直连，播放更稳定。通过 SSH 运行时，声音由运行程序的远端机器输出。

## 功能

- 浏览歌曲、收藏、歌单和最近播放，搜索歌曲或歌手。
- 顺序播放、单曲循环和随机播放，支持跨页切歌。
- 同步歌词与逐字高亮，点击歌词或进度条跳转。
- 暂停、音量、快进快退，以及正常退出后的本机续播。
- 默认开启飘雪，按 `V` 切换，正常退出时记住选择。
- 键盘与鼠标操作，界面随终端尺寸调整。
- macOS 系统播放卡片、媒体键和耳机断开暂停。

按 Enter 从所选歌曲建立播放队列；翻页或搜索只改变浏览列表，播放仍沿用原来的来源。正常退出后，下次启动可按 `c` 恢复上次进度。

## 常用快捷键

| 按键 | 操作 |
| --- | --- |
| `↑` / `↓`、`k` / `j` | 选择歌曲 |
| `Enter` | 播放歌曲 / 打开歌单 |
| `Space` | 暂停 / 继续 |
| `n` / `p` | 下一首 / 上一首 |
| `←` / `→` | 后退 / 前进 5 秒 |
| `+` / `=` / `-` | 音量增减 5% |
| `r` | 切换顺序 / 单曲 / 随机模式 |
| `1` / `2` / `3` / `4` | 歌曲 / 收藏 / 歌单 / 最近播放 |
| `[` / `]`、`PageUp` / `PageDown` | 上一页 / 下一页 |
| `/` | 搜索歌曲或歌手 |
| `f` | 收藏 / 取消收藏 |
| `l` | 打开 / 关闭歌词页 |
| `c` | 从上次进度续播 |
| `V` | 开关飘雪 |
| `U` | 检查新版本 |
| `?` | 查看完整快捷键 |
| `Esc` | 返回 / 关闭页面 |
| `q` / `Ctrl+C` | 退出 |

支持单击选中、双击播放和滚轮浏览。建议终端至少为 78 列 × 24 行；最小为 48 列 × 18 行。

## 本地数据

密码不保存。登录会话保存在 `session.json`，续播记录保存在同目录的 `resume.json`：

- macOS：`~/Library/Application Support/fnmusic-tui/`
- Linux：`$XDG_CONFIG_HOME/fnmusic-tui/`，未设置时为 `~/.config/fnmusic-tui/`

会话文件包含登录 token，权限为 `0600`，请勿分享或提交到仓库。当前支持保存一个账号，重新登录会覆盖原会话。

## 源码构建

需要 Go 1.26 或更高版本，以及 mpv。

```bash
git clone https://github.com/qbmzc/fnmusic-tui.git
cd fnmusic-tui
go build -o bin/fnmusic-tui ./cmd/fnmusic-tui
./bin/fnmusic-tui
```

无需服务器或 mpv 即可查看演示界面；demo 不输出音频：

```bash
go run ./cmd/fnmusic-tui --demo
```

开发检查：

```bash
go fmt ./...
go vet ./...
go test ./...
go build -o bin/fnmusic-tui ./cmd/fnmusic-tui
```

使用真实 mpv 和生成的静音 WAV 运行集成测试：

```bash
FEINIU_MPV_TEST=1 go test ./internal/player -v
```

## 反馈

遇到问题请提交 [Issue](https://github.com/qbmzc/fnmusic-tui/issues)，附上系统、终端、`fnmusic-tui --version`、`mpv --version` 和复现步骤。请移除服务器地址、账号和 token 等私人信息。
