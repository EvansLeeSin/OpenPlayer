# OpenPlayer 架构设计 v0.3

> 一期：OpenList 本地 NFO 离线海报墙 + 安卓手机/平板播放
> 二期：可配置规则的外部站点 → 海报墙 + 播放（首批两个站点，见 §9）
>
> v0.3 变更：基于真实片库（约 2500 个文件）修订扫描规则；新增"未刮削条目""分段视频""合集""私密库"；
> 播放器改为复用 Kazumi 维护的 media-kit 分支并参考其播放器实现；补充两个二期站点的实测分析。
> 界面设计见 `02-ui-design.md`，视觉稿见 `mockup/index.html`。

## 0. 已确认决策

| 项 | 结论 | 设计影响 |
|---|---|---|
| 使用端 | 仅安卓手机 + 安卓平板 | Flutter 原生 App，手机和平板自适应布局 |
| 架构 | 轻量 Go 服务 + Flutter App | 服务与 OpenList 部署在同一台 NAS 上 |
| 服务器 | **arm64 NAS** | Go 交叉编译 `GOARCH=arm64`；SQLite 用 modernc 纯 Go 驱动（不需要 CGO）；Docker 多架构镜像 |
| OpenList | **v4.2.10，未开签名**，仅本地存储 | `/d{path}` 直链不带 sign；链接不过期，目录修改时间可信 |
| 用户 / 规模 / 网络 | 单用户 / 几百到上千条目 / 仅局域网 | 无用户体系；鉴权只用一个 API Token；不需要 HTTPS 和转码 |
| 补图 | 允许联网 | NFO 里的 TMDB 等图片 URL 在扫描时下载缓存，支持配置代理 |
| 播放内核 | media_kit（libmpv），**锁定使用 Kazumi 维护的分支** | 见 §7 |
| 二期 | 服务端 YAML 规则适配器 + 可选浏览器引擎 | 见 §9 |
| 私密库 | 指定的三个片库设为私密，指纹 / 面容解锁，失败时用 PIN | 见 §6 |
| 未刮削的发布包 | 自动：多视频目录合成一张合集卡，单视频目录显示为普通条目；App 里可对单个包改为"展开为单独条目" | 见 §5.3 |
| 抽帧海报 | 允许：服务端用 ffmpeg 给没有图的视频抽帧 | Docker 镜像内置 ffmpeg |
| 协议 | App 采用 GPL-3.0，直接复用 Kazumi / Fladder 的代码 | 见 §7.2 |

账号、密码、Token 只通过服务端配置文件或环境变量提供，**不写入仓库**。

---

## 1. 总体架构

```
┌──────────── 安卓 App (Flutter) ─ 手机 / 平板自适应 ───────────┐
│ 首页 │ 片库海报墙 │ 详情(季/集/分段/合集) │ 播放器 │ 搜索 │ 设置  │
│ 私密库锁（指纹/PIN）  图片磁盘缓存  WebView(二期：过站点验证)      │
└───────┬───────────────────────────────────────┬───────────────┘
        │ REST /api/* (Bearer Token)            │ 视频流直连 OpenList /d/{path}
┌───────▼────────── Go 服务 (arm64 Docker) ────┐  │ （HTTP Range，服务端不经手）
│ API │ Library │ Scan │ Artwork │ Playback     │  │
│ Source Registry                              │  │
│  ├─ openlist: Walker/NFO/命名解析/图片匹配      │  │
│  └─ site(二期): 规则引擎 / Fetcher / 浏览器引擎  │  │
│ SQLite + data/cache/artwork  (+ 可选 ffmpeg)   │  │
└───────┬───────────────────────┬──────────────┘  │
        │ /api/fs/list, /d       │ 补图 / 二期抓取   │
┌───────▼───────────────────────▼─────┐           │
│ OpenList (本地盘)  │  TMDB / 图床 / 外部站点    │◄─┘
└─────────────────────────────────────┘
```

保留服务端的理由和 v0.2 相同：手机和平板共享一份索引和播放进度；图片在服务端统一缩放；二期规则在服务端更新，不需要重新发 App。

---

## 2. 核心设计原则（为二期留口子）

1. 与来源无关的领域模型：App 和 API 只认 `MediaItem / Season / Episode / Part / Collection / PlaySource`。
2. Source 插件化 + 能力声明：`Indexed`（扫描入库，一期 OpenList）/ `Live`（实时抓取 + TTL 缓存，二期站点）。
3. 库里只存定位信息（locator），不存最终 URL：播放时由对应 Source 的 `Resolver` 生成 `PlayInfo`。
4. 图片统一由服务端代理和缓存：App 只请求 `/api/image/{id}?w=`。
5. 一个条目可以有多个播放来源（多版本、多线路），一个播放来源可以由多个分段组成（CD1/CD2…）。
6. 外部 ID 全部保留：tmdb / imdb / tvdb / 编号（`num`）/ 各站点 ID…，二期用来跨源合并卡片和显示"本地已有"。

---

## 3. 片库调研结论（2026-12 实测，详细清单只保存在本地 `docs/private/`）

规模：约 190 个目录、2300 个文件、800 多个视频；**约三分之二的视频没有 NFO**。片库里有四种刮削风格：

| 类型 | 特点 |
|---|---|
| A 标准电影 / 剧集 | MoviePilot / Emby 风格（Kodi 兼容）：`片名 (年份)/片名 (年份) - 2160p.mkv`、`tvshow.nfo`、`Season 1/season.nfo`、`剧名 - S01E01 - 第1集.nfo` |
| B 编号类 | 扩展 NFO：`<num>` 编号、`<cover>` 在线封面 URL、`maker / label / series`、`extrafanart/` 剧照 |
| C 逐场景 | 每个场景一个 `<movie>` NFO，`<set>` 是所属影片；`<thumb>` 写相对文件名 |
| D 未刮削 | 只有视频文件，常见"整包下载"的目录，一个目录几十到两百多个视频 |

### 3.1 观察到的布局与对策

| 现象 | 例子（已脱敏） | 对策 |
|---|---|---|
| 标准电影目录 | `疯狂动物城 (2016)/疯狂动物城 (2016) - 2160p.mkv` + 同名 `.nfo` + `poster/fanart/backdrop/logo/clearart/disc/banner/thumb` | 一个目录一个条目；`movie.nfo` 和同名 NFO 都存在时合并，以同名 NFO 优先 |
| 剧集 | `tvshow.nfo`、`Season 1/season.nfo`、`S01E01` 单集 NFO + `-thumb.jpg`、`season01-poster.jpg` | 标准 Kodi 剧集规则 |
| **原始发布包重复** | `片名 (年份)/原种附件/<hash>/<发布名>/poster.jpg`、`movie.nfo` | 默认跳过 `原种附件/`（可配置的跳过名单），否则会扫出重复条目 |
| **垃圾 NFO** | 几十字节的广告文本也用 `.nfo` 后缀 | 根元素不是 `movie / tvshow / episodedetails / season` 的一律忽略 |
| **分段视频** | `ABC-123.wmv` + `ABC-123-CD2…CD4.wmv`（各自有 NFO）；`abc00123_2…_6.mp4`；`abc-123b/c/d.wmv` | 识别 `-CDn / -partN / -ptN / _n / 末尾 a-d`，合并为**一个条目的分段**，按顺序连播，进度按"第几段 + 段内时间"记录 |
| 相对路径图片 | `<thumb aspect="poster">scene_sc1_2160p-poster.jpg</thumb>` | `<thumb>` 既可能是 URL，也可能是相对 NFO 的文件名 |
| 在线图片 | `<thumb>https://image.tmdb.org/...</thumb>`、`<cover>https://<图床>/covers/...</cover>` | 本地没有对应图时联网补图（部分图床要带 Referer，按域名配置请求头） |
| 合集 / 系列 | `<set><name>…</name></set>`、`<series>` | 新增 `collection` 表，海报墙支持"按合集折叠"，详情页显示同合集的其他条目 |
| 非标准 NFO 字段 | `num / maker / label / publisher / criticrating / website`、`uniqueid type="<站点名>"` | 解析器保留未知字段到 `extra_json`；`num` 进入 `uniqueids` |
| 未刮削视频 | `<整包目录>/Studio.23.04.20.Title.1080p-GROUP.mp4`；`Movie.Name.1998.BluRay.1080p.DTS-HD.MA.5.1.x264-GROUP.mkv` | 见 §5.3 |
| 旁挂预览图 | `X.wmv.jpg`、`abc00123pl.jpg`、`<视频名>.jpg` | 作为未刮削条目的海报候选 |
| 老编码 / 容器 | 上百个 `.avi`、`.wmv`，少量 `.divx`、`.iso` | 播放器必须是 mpv 一类的全能内核；`.iso` 一期标记为"不支持"，只显示 |
| 杂项文件 | `.clfstmp`（临时文件）、`.url`、`.mht`、`.txt`、`.html` | 忽略 |
| 横版封面 | 编号类和场景类封面大多是横图 | 片库可设置卡片形状：竖版 2:3 / 横版 16:9 / 自动（按图片宽高） |
| 私密内容 | 部分目录不适合出现在首页 | 片库级"私密"开关，见 §6 |

## 4. 领域模型与表结构（SQLite）

```sql
source        (id, type, name, config_json, enabled)                 -- openlist | site
library       (id, name, sort_order,
               private,                     -- 私密库：解锁前不出现在首页、搜索、继续观看里
               card_shape,                  -- portrait | landscape | auto
               metadata_mode,               -- nfo | nfo_then_filename（未刮削也入库）
               group_unscraped)             -- file | folder（未刮削文件按文件还是按目录成条）
library_root  (id, library_id, source_id, root_path, skip_globs_json)

collection    (id, library_id, name, kind, poster_artwork_id,       -- kind: set | series | pack(未刮削发布包目录)
               dir_path, expand)                                     -- expand: 用户选择"展开为单独条目"
media_item (
  id, library_id, source_id, collection_id, kind,                    -- movie | tvshow
  ext_key, title, original_title, sort_title, sort_pinyin, year, plot, tagline,
  rating, runtime, premiered, mpaa, studio, director,
  uniqueids_json,                         -- {tmdb, imdb, tvdb, num, <站点>, ...}
  genres_json, tags_json, extra_json,
  meta_origin,                            -- nfo | filename | site(二期)
  nfo_path, nfo_mtime, dir_mtime, status, added_at, updated_at,
  UNIQUE(source_id, ext_key)
)
season / episode                          -- 同 v0.2
person / item_person
artwork (id, owner_type, owner_id, type, origin_kind, origin_locator, origin_mtime,
         cache_key, width, height, dominant_color, blurhash, status)
         -- type 增加 extrafanart（剧照，详情页横向浏览）
play_source (id, owner_type, owner_id, source_id, label, priority,
             container, resolution, video_codec, hdr, audio_codec, channels, playable)
play_part   (id, play_source_id, part_no, locator, size, duration, subtitles_json)  -- 单文件也有 1 个 part
playback_state (play_source_id PK, part_no, position, duration, finished, updated_at, device)
scan_job (...)
```

---

## 5. 一期：OpenList 扫描

### 5.1 OpenList 客户端
- 登录：`POST /api/auth/login` 换 Token（账号密码来自服务端配置或环境变量）；过期自动重新登录。
- 列目录：`POST /api/fs/list {path, per_page:0, refresh:false}`，并发 4。
- 取文件：`/d{urlencoded path}`（未开签名，不带 sign）。如果以后开启签名，从 `fs/list` 返回的 `sign` 字段取值拼上，接口不变。
- 地址：配置里分开设 `internal_url`（服务端访问）和 `public_url`（写进 `PlayInfo` 给 App 用，例如 `http://<NAS 地址>:5244`）。

### 5.2 识别流程（按目录）
1. 跳过：命中跳过名单（`原种附件/`、`extras/`、`sample/`、`trailers/`、`.ignore`、`.nomedia`）的目录。
2. 有 `tvshow.nfo` → 剧集根；按 Season 目录和 `SxxEyy` 识别季和集。
3. 收集本目录的视频，按命名规则分组：**多版本**（` - 2160p`、` - 1080p`）→ 同条目多个 play_source；**分段**（`-CDn`、`_n`、`a/b/c`）→ 同一个 play_source 的多个 part。
4. 每组找 NFO：`<组基名>.nfo` > `movie.nfo`（目录里只有一组时）；校验根元素。
5. 有 NFO → `meta_origin=nfo`；没有 NFO 且片库是 `nfo_then_filename` → 进入 §5.3。
6. 图片匹配（本地优先）：
   - 海报：`<基名>-poster.*` > `poster.*` > `folder.*` > `cover.*` > NFO `<thumb aspect="poster">`（本地文件或 URL）> `<poster>` > `<cover>`（横版封面，裁右半边作为竖版海报）
   - 背景：`<基名>-fanart.*` > `fanart.*` > `backdrop.*` > `background.*`
   - 其他：`logo.* / clearlogo.*`（详情页字卡可用）、`<基名>-thumb.*`（单集）、`season01-poster.*`、`extrafanart/*`
7. 外挂字幕：`<视频基名>*.{ass,ssa,srt,vtt}`，从后缀识别语言（`chs / cht / chi / zh-cn / chseng / eng`）。

### 5.3 未刮削条目（约 550 个视频，一期必须处理）
- **标题清洗**：去掉分辨率、编码、来源、发布组、站点水印（如 `1080p`、`P2P`、`WEBDL`、`[STUDIO.2023]`、`(某站.cc)`）；识别日期（`23.04.20`、`2024-03-22`）和编号（`[A-Z]{2,6}-?\d{2,5}`）。
- **分组（已确认：自动）**：先排除分段（`-CDn`、`_n` 等，合并为一个条目）；目录里剩下 ≥2 个互相独立的未刮削视频时，这个目录成为一个合集（`collection.kind=pack`），海报墙上只显示一张合集卡（标注"152 部"），点进去是这个包自己的海报墙；只有 1 个视频的目录显示为普通条目。每个合集可以在 App 里单独设置"展开为单独条目"（存在 `collection.expand` 上，重新扫描后保留）。
  - 实测有 6 个这样的大包（25–209 个视频），以及若干 5 个场景的影片目录。
  - 合集卡的海报：目录里的封面图 > 第一个视频的抽帧图。
- **海报**：旁挂图片（`<视频名>.jpg`、`<视频名>.<扩展名>.jpg`、`*pl.jpg`、目录里唯一的一张图）> 服务端用 ffmpeg 抽一帧（已确认启用；直接读 OpenList 直链，跳到时长约 10% 的位置取一帧，避开片头黑屏和片商标志）> App 占位卡片。
- **抽帧任务**：扫描完成后放进后台队列，并发 1–2，不阻塞扫描；约 550 个视频首次全部处理完大约需要 10–30 分钟，之后只处理新增文件。处理完的海报通过 SSE 推给 App 刷新。
- **技术信息**：可选用 `ffprobe` 读时长、分辨率、编码，补到 play_source 上，用来在 App 里显示"4K""HEVC"等标签。
- 未刮削条目在 App 里有明显标记，二期可以对它们"按编号去站点 A 补资料"（见 §9.3）。

### 5.4 NFO 解析
- 宽松的 XML 解析：容忍 BOM、`standalone`、GBK 编码、末尾的 URL 行、重复字段；用 CDATA 包裹的文字照常读取。
- 标准字段 + 编号类扩展字段（`num / maker / label / series / cover / poster`）+ 场景类字段（`uniqueid type=<站点>`、`website`）；其余字段保存到 `extra_json`。
- `internal/nfo` 是独立的包；用按真实结构仿写的 NFO 做表驱动单测（`testdata/` 只放仿写样例，不放真实片库内容）。

### 5.5 扫描、增量、图片缓存
- 增量扫描：目录 `modified` 没变就跳过整个子树；NFO 按 `mtime + size` 判断是否需要重新解析。
- 删除：连续 N 次扫描都没见到才物理删除。
- 图片：`data/cache/artwork/{sha1}/orig` + 300/500/800/1280 宽的 JPEG（纯 Go 缩放，arm64 无依赖）；同时记录主色和 blurhash。
- 进度：SSE 推送给 App 的设置页显示。

---

## 6. 私密库

- 片库开关 `private`。打开后，这个库的条目不出现在首页、最近加入、继续观看和全局搜索里，除非 App 处于"已解锁"状态。
- App 端：解锁方式是指纹 / 面容，失败时退回 PIN；切到后台立即重新上锁；打开私密库期间设置 `FLAG_SECURE`，禁止截图、最近任务预览显示空白。
- 服务端：API 默认不返回私密条目；请求带 `X-Private-Unlock`（App 解锁后由服务端签发、短时有效的令牌）才返回。单用户局域网下这样做的目的只是防止误露，不是强安全。

---

## 7. 播放（复用开源实现，减少兼容性方面的二次开发）

### 7.1 播放内核
- **media_kit 用 `Predidit/media-kit` 分支**（MIT 协议）：Kazumi（4.6 万 star）用的就是这个分支，2026-12 仍在持续更新 libmpv 二进制；上游 media_kit 从 2025-12 起没有发版。以 git 依赖方式锁定提交号。
- App 里依然只依赖自定义的 `PlayerEngine` 接口，真需要替换内核时只改这一层。

### 7.2 可以参考或复用的开源项目

| 项目 | 协议 | 参考什么 |
|---|---|---|
| **Kazumi**（Flutter，media_kit 分支） | GPL-3.0 | 播放页整体：手势（亮度 / 音量 / 拖动进度 / 长按倍速）、调节浮层、进度条、硬解设置、Anime4K 超分；二期的 WebView 视频嗅探、XPath 规则引擎 |
| **Fladder**（Flutter Jellyfin 客户端） | GPL-3.0 | 手机 / 平板自适应的媒体库界面、音轨和字幕选择、记住轨道偏好、安卓 libass 字体问题的修复 |
| **playra**（Flutter 本地片库播放器） | MIT | 字幕发现和排序、本地片库的续播逻辑 |
| Jellyfin 的命名规则（Emby.Naming） | GPL-2.0 | 多版本、分段、剧集文件名的识别规则（只参考规则，用 Go 重写） |

**协议（已确认）**：App 采用 GPL-3.0，可以直接复用 Kazumi、Fladder 的代码，复用的文件保留原版权声明并在 `app/NOTICE.md` 里登记来源；Go 服务是独立程序，不受影响。

### 7.3 mpv 配置要点
- 硬解：`hwdec=mediacodec-copy` 优先，播放失败自动回退软解；`.wmv`（VC-1/WMV3）、`.avi`/`.divx`（MPEG-4 ASP）走软解，FFmpeg 都能处理。
- 字幕：内置思源黑体（Noto Sans SC），通过 `sub-fonts-dir` 指定，解决安卓上 ASS 找不到字体的问题；记住每个条目选过的字幕和音轨。
- 局域网缓存：`cache=yes`，`demuxer-max-bytes` 设 150MB 左右，4K REMUX 拖动进度也不卡。
- 分段：用 mpv 的播放列表顺序播放各 part，进度条显示整体时长（每段时长来自 NFO、`ffprobe` 或首次播放时记录）。

### 7.4 流程
`GET /api/play/{play_source_id}` → `PlayInfo{parts[{url, headers, subtitles}], resume:{part_no, position}}` → App 直连 OpenList 播放 → 每 10 秒、暂停和退出时 `POST /api/progress`。

---

## 8. API（v1）

```
GET  /api/home                                继续观看 / 最近加入 / 各片库前 N 条（默认不含私密）
GET  /api/libraries
GET  /api/items?library=&collection=&kind=&genre=&year=&watched=&sort=&q=&cursor=
GET  /api/items/{id}                          详情 + 季 + play_sources(+parts) + 演职员 + 剧照
GET  /api/collections/{id}
GET  /api/image/{artwork_id}?w=
GET  /api/play/{play_source_id}
POST /api/progress | /api/items/{id}/watched | /api/items/{id}/refresh
POST /api/private/unlock                      → 短时有效的私密令牌
管理: /api/sources /api/libraries /api/scan /api/scan/events(SSE)
二期: /api/sites/{id}/categories|browse|search|detail|resolve
```

卡片统一结构：`{ref, title, year, kind, shape, poster:{id, color, blurhash}, badges[], progress?, origin}`。

---

## 9. 二期：站点适配器（基于 2026-12 实测）

### 9.1 站点 A：服务端渲染的静态页面，难度低
- 普通 HTTP 请求可以直接拿到完整 HTML，未遇到反爬。
- **详情页带 schema.org JSON-LD（`@type: Movie`）**：`name`、`alternateName`（编号）、`datePublished`、`duration`、`image`、`actor[]`、`director`、`productionCompany`、`aggregateRating`、`video.contentUrl`（预告片）。直接读结构化数据，不需要写 CSS 选择器。
- 播放来源有三类：
  - **预告片**：直链 mp4，可以直接播放；
  - **外部播放渠道**：跳到另一个站点。需要再写一个规则作为"下一跳"适配器去解析，否则只能在浏览器里打开；
  - **磁力链接**：不能直接播放。可选做法是交给 OpenList 的离线下载（aria2 / qBittorrent）下到本地盘，下次扫描就进入片库。
- 封面是横版：卡片用横版，竖版海报取右半边。

### 9.2 站点 B：有前置验证，难度高
- Next.js，前端渲染；首页之外的路径对普通 HTTP 请求返回 **403**，返回的是一个需要执行 JavaScript 的验证页（Cloudflare）；部分功能需要会员和登录。
- 需要浏览器引擎，两种做法：
  - **A（推荐）App 端 WebView 过验证**：App 用 WebView 打开站点，通过验证（需要时登录），把 Cookie 和 User-Agent 交给服务端；手机和 NAS 在同一个局域网，出口 IP 相同，服务端用同样的 UA 带着 Cookie 去请求接口。Cookie 过期后由 App 提示重新验证。
  - **B 服务端无头浏览器**：在 NAS 上跑 Chromium（arm64 可用，约需 300MB 内存），拦截页面发出的 JSON 接口请求。
- 规则层面：优先**抓站点自己的 JSON 接口**，而不是解析渲染后的 DOM，这样更稳定。
- 维护成本最高，适配器状态要能在 App 里显示（可用 / 需要重新验证 / 规则失效）。

### 9.3 对规则 DSL 的影响

```yaml
id: site-a
engine: http                    # http | browser
cookies: none                   # none | from_app(WebView 交接)
list:   { url: "/explore/?page={page}", item: { css: "a[href*='/videos/']" }, fields: {...} }
detail: { extract: jsonld }     # jsonld | next_data | css | xpath | jsonpath
play:
  - { kind: direct, from: "jsonld.video.contentUrl", label: 预告 }
  - { kind: external, css: "a.play-channel", chain: site-c }          # 交给下一跳规则
  - { kind: magnet, css: "a[href^='magnet:']", action: offline_download }
ids: { num: "jsonld.alternateName" }   # 与本地 NFO 的 <num> 对齐
```

- 提取器：`jsonld`、`next_data`（Next.js 内嵌数据）、`css`、`xpath`、`jsonpath`、`regex`，外加后处理管线。
- 浏览器引擎：`engine: browser` + `capture: { url_pattern: "/api/works/*" }` 拦截接口响应。
- **和本地片库联动**：编号（`num`）相同时，站点卡片显示"本地已有"；本地未刮削的编号类视频可以按编号从站点取 JSON-LD 补全资料。
- 安全：规则请求限制超时和响应大小；禁止访问内网地址（OpenList 例外，单独放行）。
- 具体站点的地址和规则文件只放在部署环境的 `data/rules/` 里，不进仓库。

---

## 10. 工程结构

```
OpenPlayer/
├─ server/                 Go 服务（cmd/、internal/{api,domain,library,scan,naming,nfo,artwork,playback,store,source/{openlist,site}}）
│  ├─ testdata/            按真实结构仿写的目录树和 NFO 样例（不含真实片库内容）
│  └─ Dockerfile           linux/arm64 + linux/amd64，可选带 ffmpeg 的镜像
├─ app/                    Flutter（lib/{core/{api,player_engine,private_lock},features/*,design/}）
└─ docs/design/            01 架构 / 02 界面 / mockup 视觉稿
```

## 11. 里程碑

| 阶段 | 内容 |
|---|---|
| M0 | **播放技术验证**：Flutter 空壳 + Predidit/media-kit，在你的手机和平板上实测 4 类真实文件：4K HEVC + DTS + ASS 的 mkv、`.wmv`（VC-1）、`.avi`/`.divx`、分段连播 |
| M1 | Go 服务骨架：配置、迁移、Token 鉴权、OpenList 客户端、arm64 镜像 |
| M2 | `naming` + `nfo` 两个包：多版本、分段、剧集、标题清洗、番号识别、垃圾 NFO 过滤（用真实样例测试） |
| M3 | 扫描（增量、软删、跳过名单、未刮削条目、合集）+ 图片缓存 + 联网补图 + 可选 ffmpeg 抽帧 |
| M4 | App：首页、海报墙、详情、手机/平板自适应、私密库锁 |
| M5 | App：播放器（参考 Kazumi）、分段连播、字幕和音轨、进度同步 |
| M6 | 打磨：拼音索引、筛选、定时扫描、部署文档 |
| 二期 | 规则引擎 → 站点 A 适配器（http + jsonld）→ WebView 交接 Cookie → 站点 B 适配器 → 编号联动 |

## 12. 决策记录
- 2026-12：私密库 = 指定的三个片库，指纹 + PIN；未刮削发布包 = 自动合集卡；允许 ffmpeg 抽帧；App 采用 GPL-3.0。
