# 播放性能排查记录 · 2026-12-25

**旧频谱的音频分析是本次 CPU 升高的主因。** 在同一个 mpv 进程中关闭频谱，CPU 从 94.3% 降至 4.0%，再次开启回到 94.2%。整个实验没有启动 Go 界面。

[旧实现 1f99f57](https://github.com/qbmzc/fnmusic-tui/blob/1f99f57/internal/player/spectrum.lua) 将音频分成 6 组，每组 20 个频段，持续执行混音、带通滤波和 RMS 统计。75 ms 是频谱数据的上报间隔，降低界面刷新率仍会让滤波器持续处理音频。[改动 7a222b8](https://github.com/qbmzc/fnmusic-tui/commit/7a222b8) 移除了这条分析链路，保留 mpv 播放。飘雪只在终端绘制，按 V 可关闭。

## 测量结果

macOS，mpv 0.42.0，CoreAudio，FFplay 9.1。输入为同一份本地 44.1 kHz、16 位、双声道静音 WAV。每个状态稳定约 1 秒后采样 4 秒。CPU 按进程累计 CPU 时间增量除以实际经过时间计算，100% 代表占满一个逻辑核心。RSS 为采样起止值，单位 MiB。

| 进程与状态 | 音频滤镜组数 | CPU | RSS 起点 → 终点 |
| --- | ---: | ---: | ---: |
| 新启动 mpv，仅加载项目元数据脚本 | 0 | 4.0% | 150 → 157 |
| 旧版 mpv，开启频谱 | 6 | 94.3% | 216 → 208 |
| 同一进程，关闭频谱 | 0 | 4.0% | 192 → 207 |
| 同一进程，再次开启 | 6 | 94.2% | 205 → 235 |
| 单独运行 FFplay，无界面 | — | 1.5% | 35 → 35 |

另外在同一进程保留 6 组滤波器、跳过 Lua 周期上报，CPU 仍可达 120%。另一次分别启动进程并移除定时器，20、60、120 个频段分别测得 9.0%、16.2%、25.7%。不同轮次绝对值波动大，判断因果优先看同一进程开关对照。

按下方命令复测，滤镜组数为 6 → 0 → 6，CPU 为 95.2% → 4.7% → 96.5%。这一轮关闭分析期间 RSS 仍从 298 MiB 增至 359 MiB。短时 RSS 包含共享驻留页，无法据此判定内存泄漏或估算可回收内存。FFplay 仅做本地播放对照，未验证功能等价性。以上结果不覆盖网络串流、真实曲库、Linux 或长时间播放，Linux 串流见下节。

## Linux 串流内存

Linux，mpv 0.42.0，空音频输出。本地 HTTP 服务提供 3 份 132 MB 的 96 kHz、24 位、双声道静音 WAV，循环切歌 10 次，每首播放约 4 秒。各配置 CPU 均为 0.5%–2%，RSS 单位 MiB。

| 配置 | 首曲 RSS | 第 10 首 RSS |
| --- | ---: | ---: |
| mpv 默认值 | 208 | 498 |
| 前向缓存 32 MiB，回看 8 MiB | 114 | 238 |
| 仅设 `MALLOC_ARENA_MAX=2` | 207 | 209 |
| 两者都设 | 110 | 151 |

默认配置约 6 首后不再上涨，未见持续泄漏。mpv 默认前向缓存上限为 150 MiB，可容纳整首无损歌曲；限制 glibc 分配区数量后切歌基本不再上涨，说明增量主要是分配器保留的已释放内存。

播放器现在同时使用这两项设置。这种规格约可缓冲 1 分钟，往回跳转超出回看缓存时可能重新请求网络。`MALLOC_ARENA_MAX` 仅对 glibc 有效，macOS 只受缓存上限影响，尚未实测。真实曲库与声卡也未覆盖。

## 如何复测

以下步骤复测上文的频谱 CPU 对照。


在仓库根目录执行以下命令。临时目录仅存放合成音频、旧脚本和 IPC 套接字。需要本机安装 ffmpeg、mpv 和 Python 3。

```sh
work=$(mktemp -d)
git show 1f99f57:internal/player/spectrum.lua > "$work/spectrum.lua"
ffmpeg -loglevel error -f lavfi -i anullsrc=r=44100:cl=stereo -t 65 -c:a pcm_s16le "$work/test.wav"
mpv --no-config --no-video --audio-display=no --idle=yes --no-terminal \
  --input-media-keys=yes --input-ipc-server="$work/ipc" \
  --script=internal/player/metadata.lua --script="$work/spectrum.lua" "$work/test.wav" &
pid=$!
python3 - "$work/ipc" "$pid" <<'PYTHON'
import json, socket, subprocess, sys, time

time.sleep(1)
ipc = socket.socket(socket.AF_UNIX)
ipc.connect(sys.argv[1])
events = ipc.makefile()

def command(*args):
    ipc.sendall((json.dumps(dict(command=args, request_id=9)) + "\n").encode())
    for line in events:
        reply = json.loads(line)
        if reply.get("request_id") == 9:
            assert reply["error"] == "success", reply
            return reply.get("data")

def sample():
    elapsed, rss = subprocess.check_output(
        ["ps", "-p", sys.argv[2], "-o", "time=,rss="]).split()
    minutes, seconds = elapsed.split(b":")
    return int(minutes)*60 + float(seconds), int(rss)/1024

for stage in ("on", "off", "on-again"):
    if stage != "on":
        command("script-message", "fnmusic-spectrum-toggle")
    time.sleep(1)
    groups = len(command("get_property", "af"))
    start, before = sample()
    t = time.monotonic()
    time.sleep(4)
    end, after = sample()
    cpu = 100 * (end-start) / (time.monotonic()-t)
    print(stage, groups, f"{cpu:.1f}%", round(before), round(after))
PYTHON
kill "$pid"
```

复测无频谱基线时去掉旧脚本参数，只采样一次，不发送切换命令。macOS 的 ps 输出 RSS 单位为 KiB。FFplay 对照命令为 `ffplay -nodisp -autoexit -loglevel error -nostats "$work/test.wav"`。

## 后续优化参考

- 内存排查优先对比全新进程和多次切歌后的物理内存占用，分开记录 TUI 与 mpv，固定曲目、封面、网络缓存和输出设备。
- 如需恢复频谱，先用同一段 PCM 做单次 FFT 再聚合频段，单独测分析和绘制开销。
- 如需替换 mpv，先验证带认证的串流、跨源重定向凭据处理、CUE 分轨和续播、定位与切歌、封面、媒体键及耳机断开暂停。
