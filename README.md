# MySpotify for Android

[MySpotify](https://github.com/margbug01/MySpotify) 的 Android 适配分支：把原本面向 Windows / macOS 桌面的第三方 Spotify 客户端移植至 Android 手机上，让它在手机上能真正播放音乐，并按手机屏幕重排界面。

> **原仓库：[margbug01/MySpotify](https://github.com/margbug01/MySpotify)**
> 界面框架：[egoist/mygo](https://github.com/egoist/mygo)
> 本仓库基于上游提交 `b060e8b`（*Recognize per-user liked songs in recent cards and the library (#14)*），保留了上游完整提交历史，可以用 `git merge upstream/main` 跟上游更新。
> 上游的英文/多语言说明保留在 `README.upstream.md`、`README.zh-CN.md`、`README.zh-TW.md`、`README.ja.md`、`README.it.md`。
### 项目原作者表示以后会适配Android，后期版本更新Android版本后，本仓库就停止更新并归档

---

## 下载安装

到 [Releases](https://github.com/CaptchaOvO/MySpotify-For-Android/releases) 下载 APK（`MySpotify-For-Android-<版本>-arm64.apk`），传到手机上安装即可：

- 只构建了 **arm64**（绝大多数 Android 手机），debug 签名，Android 8.0（API 26）及以上。
- 包名是 `dev.margbug.vinyl`，覆盖安装不会丢登录态和设置。
- 应用在桌面上的名字是 **MySpotify For Android**。

## 这个分支做了哪些适配

### 1. Android 原生播放（替代 WebView 里的 EME 播放）

桌面版是在 WebView 里用 EME（Widevine / FairPlay）播放的，Android 上没有等价可用的路径能把播放状态、系统媒体控制等接好。本分支在 Android 上改用系统自带的媒体栈播放：

- 新增 `internal/player/androidplayer/`：Go 插件 + Kotlin 实现（`mygo-plugin.json`），用 **media3 ExoPlayer 1.11.1** 播放，DRM 走系统 **MediaDrm（Widevine）**；许可证、证书、音频/视频流仍由 Go 侧原有的本地 HTTP 服务（`http://127.0.0.1:<port>`）代理转发，不改变取流与许可证逻辑。
- `internal/player/web_android.go` / `web_other.go` / `web.go` / `player.go`：Android 上把播放器命令（`load / play / pause / seek / rate / unload / volume`）转给原生播放器，原生事件（进度、缓冲、播放结束、错误等）回传给播放器的状态机；曲目元数据（歌名、歌手、专辑、时长、封面）在加载时一并交给原生层，切歌时保持媒体项、只暂停不清空，避免系统媒体面板闪烁。
- **系统媒体控制**：Kotlin 侧 `VinylMediaService`（`MediaSessionService`）+ `ForwardingPlayer`，提供通知栏/锁屏媒体控制，接收耳机、蓝牙与媒体键命令并转发回 Go；前台服务权限与 media3 依赖写在插件的 `mygo-plugin.json` 里。

### 2. 手机窄屏自适应界面

按窗口宽度 **< 700dp** 自动切换为手机布局：

- 侧栏改为**抽屉**（`internal/app/ui_drawer.go`：遮罩、拖动关闭、返回键关闭）；顶栏改为 ☰ / 返回 / 搜索按钮，搜索跳转搜索页。
- 播放底栏改为 **Dock 样式**（`internal/app/ui_mobile.go`）：顶边一条可拖动的细进度线，中间上层传输控制、下层歌名和时间，左侧封面 + 歌名 + 歌手 + 喜欢，右侧歌词 / 队列 / 设备 / 音量。
- 正在播放页竖排布局（`nowPlayingMobile`）：封面、歌名、可拖动进度条、传输控制、歌词/队列分页。
- 首页、每日推荐、榜单、搜索、歌单、歌手、专辑/歌曲、设置、统计、最近、收听、致谢等页面逐页按窄屏调整边距、列数、标题字号与头部布局（`ui_main.go` 中的 `narrow / sideW / padX / listPad / insets / safeTop / safeBottom` 等辅助函数）。
- **系统栏与安全区**：页面与正在播放铺满到屏幕顶和底——状态栏后面就是页面自己的顶部渐变（如首页的封面色调晕染）与播放页背景，工具栏按钮和播放页控件仍保持在系统栏下方；底部播放栏的毛玻璃材质一直铺到屏幕最底、盖住手势条区域（用负 Margin 越过 mygo 根节点的 inset padding，和 mygo 自己的 `BottomBar` 同一做法）。

### 3. 构建与依赖适配

- 新增 `third_party/mygo/`：`github.com/egoist/mygo` v0.11.1 的一份副本，唯一的功能改动是 `cmd/mygo/android.go` 生成的 AndroidManifest 加上 `android:usesCleartextTraffic="true"`——播放器的本地服务是 `http://127.0.0.1:<port>`，ExoPlayer 要取媒体、许可证和证书，而 Android 9+ 默认禁止明文 HTTP。`go.mod` 通过 `replace github.com/egoist/mygo => ./third_party/mygo` 指向它。
  为减小仓库体积，这份副本去掉了 mygo 自己的文档、网站、示例、基准测试和 `*_test.go`，保留了 `LICENSE` 等许可证文件。
- 测试调整：`hotkeys_test.go`、`ui_desk_test.go` 中对应已删除设置项的用例改写或跳过；`proxy_test.go` 改为验证已保存代理仍会生效；新增 `internal/app/bar_inset_test.go` 作为手机安全区（底栏、状态栏、正在播放贴边）的回归测试。

---

## 构建

需要：**Go 1.27.3**、**JDK 17**、**Android SDK（API 36 平台）**、**Android NDK r27c**（Gradle 由 mygo 工具自动调用，media3 等依赖首次构建时会下载）。

```sh
# 桌面（Windows / macOS / Linux）
go build ./...

# Android arm64 调试 APK（debug 签名）
go tool mygo build -platform android/arm64
# 产物：build.noindex/android/vinyl-<version>.apk（以及 .aab）
```

首次构建需要能访问 Go 模块代理（例如 `GOPROXY=https://proxy.golang.org,direct` 或 `https://goproxy.cn,direct`）。

## 已知限制

- 只验证过 `android/arm64` 真机（竖屏为主，可旋转）；其他 ABI 与平板宽窗口布局没有在真机上验证。
- 产物默认是 debug 签名；桌面版的 GitHub 自动更新不适用于 Android。
- 桌面平台原有功能仍然保留，但本分支主要面向 Android 手机。

---

## 版权声明与法律规避

以下两节原样引自原作者仓库 [margbug01/MySpotify](https://github.com/margbug01/MySpotify) 的 `README.zh-CN.md`（英文原文见 `README.upstream.md`），适用于包括本分支在内的全部代码：

### 风险和边界

- **不是官方客户端。** 数据走网页播放器的 Pathfinder GraphQL 和 spclient 接口，这些都没有公开文档，Spotify 改了 MySpotify 就会坏。
- **访客身份。** 不登录时，MySpotify 用和网页播放器相同的办法取一个匿名身份，只看 Spotify 对所有人公开的内容；听歌仍然要登录自己的账号。
- **条款。** Spotify 的用户条款不允许用第三方程序访问它的服务。用 MySpotify 可能导致账号被限制或封禁。只用你自己的账号，别拿它做任何商业用途。
- **广告。** 网页播放器的免费版会插广告，MySpotify 不放。这一点 Spotify 很可能不喜欢；如果你在意，请用官方客户端或订阅 Premium。
- **不碰密钥。** MySpotify 不破解 DRM：解密在 WebView2 的 Widevine 或 WebKit 的 FairPlay 模块里完成，程序拿不到密钥，也拿不到解密后的音频和画面（所以在 macOS 上截图、录屏时 MV 画面是黑的）。程序只读文件头里写明的加密方式和密钥编号（key ID），用来在日志里说清某首歌为什么放不了。缓存里存的是 CDN 给的加密分段，每次播放仍要向 Spotify 申请许可证，不能离线。
- **歌词来源。** 补歌词用的网易云接口没有公开文档，频繁搜索会被它限流，哪天也可能改掉；它和 LRCLIB 都只收到歌名、歌手、专辑和时长。
- **别频繁起播。** 许可证接口按设备限流，短时间里反复起播（比如半小时十几次）会被 429 一阵子。

> 本分支说明：Android 上解密由系统的 MediaDrm（Widevine）模块完成，同样不接触密钥，只向 Spotify 申请许可证；缓存与离线限制同上。

### 许可证

[AGPL-3.0](LICENSE)，随上游。[`licenses/`](licenses) 是编进程序的第三方代码的许可证，随程序发出去（Windows 在 exe 旁边，macOS 在 app 的 Resources 里）。图标是 MySpotify 自己画的（`tools/icons.py`，「转动的唱片」：一张黑胶，三道纹路接住光）。Spotify 是 Spotify AB 的商标，名字里的 Spotify 只是说明它播放的是什么，截图里的封面和照片版权归各自的权利人。

本分支的修改同样以 **AGPL-3.0** 发布，遵循上游许可证；`third_party/mygo/` 保留 [MyGo](https://github.com/egoist/mygo) 自己的许可证（`third_party/mygo/LICENSE`）。

### 致谢（引自上游 README）

- 界面来自 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)（一个网易云音乐客户端），数据和播放换成了 Spotify。仓库保留了上游历史，可以 `git merge upstream/main` 拉作者的界面更新。
- [MyGo](https://github.com/egoist/mygo)：Go 的原生界面框架。
- [hls.js](https://github.com/video-dev/hls.js)（Apache-2.0），在 `internal/player/web/hls.min.js`。
- [Flutify](https://github.com/is-hp-is-mad/Flutify)：Connect 协议结构的参考。
- 歌词来自 [LRCLIB](https://lrclib.net/) 和网易云音乐。

本分支另外用到：[AndroidX Media3](https://github.com/androidx/media)（Apache-2.0，ExoPlayer / MediaSession）与 Android 系统的 MediaDrm / Widevine。
