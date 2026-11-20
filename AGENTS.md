# fnmusic-tui

- 独立 Go 项目，基于 FeiNiuMusic 的接口协议实现；不要修改 Flutter 仓库。
- 首版 macOS/Linux；Go + Bubble Tea v2 + Lip Gloss v2，外部 mpv 进程通过 Unix socket JSON IPC 控制。
- 按 Enter 从所选歌曲建立队列。顺序播放和手动切歌可从播放来源跨页，翻页或搜索只改变浏览列表。
- `go fmt ./...`、`go vet ./...`、`go test ./...`、`go build -o bin/fnmusic-tui ./cmd/fnmusic-tui`。
- mpv 集成测试：`FEINIU_MPV_TEST=1 go test ./internal/player -v`，使用生成的静音 WAV 和真实 mpv。
- `go run ./cmd/fnmusic-tui --demo` 可检查界面；demo 无音频输出，不代表服务端联调通过。
- 外部 JSON 仅在 API 层解析兼容类型，内部不重复防御。保留跨源重定向剥离凭据规则。
- 密码不得写入参数、日志或文件；会话文件权限 0600。不要提交真实 token、服务器配置。
- 技术设计、使用说明统一维护在 `/Users/cong/Space/my-doc/docs/fnmusic-tui/`，更新侧边栏，按用户全局规范提交推送。
- 只在独立概念或实际复用时抽取函数，不引入通用插件/服务框架。
