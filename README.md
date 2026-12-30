# 中华诗歌 · 本地检索系统

<img width="1920" height="942" alt="image" src="https://github.com/user-attachments/assets/f0a86f70-6b53-48b0-9718-11ab585bef0e" />
<img width="1920" height="1037" alt="image" src="https://github.com/user-attachments/assets/9d52ba95-3edb-430b-b480-810c46154c2a" />


基于 [chinese-poetry](https://github.com/chinese-poetry/chinese-poetry) 开源语料构建的离线诗词检索应用：SQLite 全文检索数据库 + Go 单文件服务 + 原生 HTML 前端。无需联网、无需安装依赖，双击 exe 即弹出窗口并自动打开浏览器；**程序与数据库可以整体复制到任意文件夹、改任意名字使用**，不再写死任何安装目录。

---阿里云网盘地址：https://www.alipan.com/s/V5y2MhzbC4G

## 一、目录结构

```
F:\中华诗歌\                  （此处仅为示例位置，可整体拷贝到任意目录）
├── chinese-poetry\         原始语料仓库（JSON 源文件）
├── poetry.db               SQLite 数据库（约 487 MB，含全文索引）
├── poetry-server.exe       服务程序 · 64 位版（带图形界面，前端已内嵌，单文件可运行）
├── poetry-server-x86.exe   服务程序 · 32 位版（功能与 64 位版完全相同，供 32 位 Windows 使用）
├── README.md               本说明
└── src\                    工程源码
    ├── build\build_db.py   建库脚本（Python 3）
    │   └── dict\           T→S 繁简词典（TSCharacters.txt / TSPhrases.txt，含异体字补充）
    └── server\             Go 服务源码
        ├── web\            前端三件套（index.html / style.css / app.js）
        └── dict\           与建库脚本同口径的繁简词典
```

> 数据库默认按 **程序所在目录的 `poetry.db`** 自动寻找，因此只要把 `poetry-server.exe` 和 `poetry.db` 放在同一个文件夹下即可运行；目录可以随意改名、移动，数据库文件也可以改名（此时在界面里手动选择即可）。

---

## 二、快速开始

### 双击即用

直接双击 `poetry-server.exe`（64 位系统推荐）；若是 32 位 Windows，双击 `poetry-server-x86.exe`，两者功能、界面、用法完全一致：

1. 弹出「中华诗歌 · 本地诗词服务」窗口，**自动从 exe 所在目录寻找 `poetry.db`** 并启动服务；
2. 服务就绪后，**默认浏览器自动打开首页**；
3. 窗口内可随时：**停止服务 / 打开页面 / 修改监听端口 / 修改最大并发连接数 / 选择数据库文件**；
4. 关闭窗口会提示并停止服务，释放端口。

窗口默认监听 `0.0.0.0:8080`（即 `:8080`）：同一局域网内的手机、平板、其他电脑可用窗口中显示的「局域网访问」地址访问。首次启动若弹出 Windows 防火墙提示，请选择允许，否则其他设备无法连接。

### 数据库查找与手动选择

- **默认**：启动时自动查找 exe 同目录的 `poetry.db`（接着是当前工作目录的 `poetry.db`），不依赖任何写死的路径；整个文件夹拷贝到别处、或文件夹/程序改名后照样能用。
- **手动选择**：窗口「服务设置」里有「数据库文件」一行，右侧显示当前使用的数据库文件名与所在目录；点「选择数据库…」可挑选任意位置的 `.db` 文件。程序会先校验它是否为本程序的诗词数据库（检查核心数据表与统计信息），不合格会弹出「数据库不可用」并说明原因。
  - **服务运行中选择**：自动停掉旧服务、换用新数据库在**原端口**重新启动，无需手动重启，状态栏会显示「已切换数据库：xxx.db」；
  - **服务停止时选择**：仅记录选择，点「启动服务」后生效；
  - 若同目录没有 `poetry.db`，启动会失败并在窗口里提示「请点击上方「选择数据库…」指定数据库文件」。

### 图形界面可调项

| 设置 | 范围 | 说明 |
|---|---|---|
| 监听端口 | 1–65535 | 默认 8080。修改后需先「停止服务」再「启动服务」才生效；被占用时窗口会给出失败提示 |
| 最大并发连接 | 1–256 | 默认 16。对应数据库连接池上限，占用内存随并发增加 |
| 数据库文件 | `.db` 文件 | 默认同目录 `poetry.db`。可随时点「选择数据库…」更换，运行中更换立即生效 |
| 启动后自动打开浏览器 | 开 / 关 | 默认勾选；取消勾选后仅启动服务，不弹页面 |

### 命令行模式（可选）

```bash
cd /d F:\中华诗歌

:: 不显示窗口，直接用命令行启动无界面服务
poetry-server.exe -nogui -addr :8080 -concurrency 16 -open
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-db` | 自动查找 | 数据库文件路径；默认按顺序查找：exe 同目录 `poetry.db` → 当前工作目录 `poetry.db`。不写死任何安装目录 |
| `-addr` | `:8080` | 监听地址。`:8080` 等价 `0.0.0.0:8080`（局域网可访问）；`127.0.0.1:8080` 仅本机可访问 |
| `-concurrency` | `16` | 数据库最大并发连接数（1–256） |
| `-open` | 开 | 启动后自动打开浏览器；`-open=false` 可关闭 |
| `-nogui` | 关 | 不使用图形界面，按命令行方式运行（按 Ctrl+C 退出） |

---

## 三、数据规模

| 项目 | 数量 |
|---|---|
| 作品总数 | 389,543 篇（含残句） |
| 总字数 | 24,882,218 字 |
| 作者 | 13,612 位有作品传世（按数据库 author 表统计） |
| 平仄标注 | 311,855 首（逐行对齐） |
| 典籍 | 22 部（《唐诗三百首》《宋词三百首》《古文观止》《论语》等） |
| 标签 | 244 个（题材归类） |
| 可选展示作品 | 370,929 篇（`work_meta.clean=1`，剔除残句、缺字、异常署名） |
| 名篇选集 | 《唐诗三百首》366 篇、《宋词三百首》280 篇（按原书卷第编号） |

**数据集**包含 `tang`（全唐诗）、`song`（全宋诗）、`ci`（宋词）、`yuan`（元曲）、`yuding`（御定全唐诗），以及先秦至明清的经典典籍（《诗经》《楚辞》《论语》《孟子》《大学》《中庸》《花间集》《南唐二主词》《幽梦影》《古文观止》《唐诗三百首》《千家诗》《声律启蒙》《幼学琼林》《弟子规》《纳兰词》等）。

---

## 四、功能一览

- **首页**：每日一首（唐诗、宋词各一首，按日期确定性轮换，竖排诗笺样式，点击直达详情）、检索框与推荐关键词、全库统计、名篇诵读（两选集各展示前 6 篇）、分集（数据集）卡片入口。
- **全文检索**：标题 / 作者 / 词牌 / 正文分字段检索，繁简同检；结果摘要自动高亮；分面叠加数据集、朝代、标签筛选；排序支持 **相关度 / 收录顺序 / 篇幅长 / 篇幅短**。
- **名篇**：按《唐诗三百首》（366 篇）与《宋词三百首》（280 篇）原书顺序浏览，标注「第 X 篇」次第，可逐页翻看。
- **作品详情**：简体正文（默认）+ 逐行平仄标注、注释与标签、上/下一篇、作者小传与同作者作品、同词牌作品。
- **简繁切换**：页面右上角「简 / 繁」胶囊按钮，一键切换**全站**显示（首页、检索、名篇、作者、典籍、统计、详情全部统一生效），选择记录在浏览器本地，下次打开仍保持；默认显示**简体**。
- **作者名录 / 作者详情**：按作品数、总字数、姓名排序，小传与作品列表。
- **典籍**：按经史子集类目浏览 22 部典籍，按卷 / 节分组展开，整书阅读。
- **统计页**：数据集、字数、朝代、词牌、作者 Top、标签分布条形图，以及数据库表结构说明。
- **其他**：导航栏「随机」按钮随机打开一篇作品、深浅色主题切换（记忆偏好）、移动端自适应、无关键词也可直接浏览全库。

### 检索语法

| 写法 | 含义 |
|---|---|
| `明月` | 全字段短语检索（繁简同检，繁体“明月”与简体“明月”均命中） |
| `春风 杨柳` | 多个词同时出现（AND） |
| `春风 -杨柳` | 排除含“杨柳”的作品 |
| `明月&field=title` | 限定字段（`title` / `author` / `rhythmic` / `content`） |
| 左侧筛选 | `dataset=tang,ci` 多选集、`dynasty=唐` 朝代、`tag=…` 标签，可与关键词叠加 |

**键盘快捷键**：在任意页面按 `/` 聚焦搜索框（首页 / 检索页 / 作者页），回车开始检索，`Esc` 退出输入。

> 深翻页保护：无关键词浏览或搜索翻页超过第 1,000 页（20,000 条）时停止，并提示用关键词或筛选缩小范围，避免全表深翻卡顿。

---

## 五、HTTP API 文档

统一前缀 `/api`，返回 JSON：成功为 `{"ok":true,"data":…}`，失败为 `{"ok":false,"error":"…"}`。列表接口通用参数 `page`（从 1 起）、`size`（默认 20，上限 100）。

| 接口 | 参数 | 返回要点 |
|---|---|---|
| `GET /api/health` | — | 存活检查 |
| `GET /api/stats` | — | 全库统计（作品数、字数、作者数、朝代分布、数据集分布、Top 作者 / 词牌、选集计数、典籍数、标签数） |
| `GET /api/facets` | `ds`（可选，数据集过滤） | 当前范围内的朝代分面与标签分面（含计数），用于左侧筛选 |
| `GET /api/search` | `q` 关键词；`field` 字段（空=全部 / `title` / `author` / `rhythmic` / `content`）；`sort` 排序（`relevance` / `id` / `length` / `length_asc`）；`dataset` 可重复或逗号分隔；`dynasty`；`tag`；`page`；`size` | `total`、`items`（含高亮区间 `title_hl` / `author_hl` / `rhythm_hl` / `excerpt_hl`）、`browse` 是否无关键词浏览、`ms` 耗时、`hint` 提示 |
| `GET /api/work/{id}` | — | 作品全字段：繁体原文与简体文本（`content` / `content_s`）、逐行平仄（`strain_lines`）、注释、标签、作者小传与作品数、所属典籍、上/下一篇、同作者与同词牌推荐 |
| `GET /api/author` | `name`（简体名）；`sort`=`id`\|`length`；`page`；`size` | 作者信息 + 作品列表 |
| `GET /api/authors` | `q` 前缀；`sort`=`work_count`\|`name`\|`chars`；`page`；`size` | 作者名录（作品数、总字数、小传） |
| `GET /api/masterpiece/tags` | — | 名篇选集标签与篇数（唐诗三百首 / 宋词三百首） |
| `GET /api/masterpiece` | `tag` 选集名；`page`；`size` | 按原书次第返回名篇：`total`、`items`、`ord`（各篇序号）、`ms` |
| `GET /api/books` | — | 22 部典籍列表（类目、篇数、字数、简介） |
| `GET /api/book/{id}` | — | 典籍详情，按卷 / 节分组的作品列表 |
| `GET /api/random` | `ds`（可选，限定数据集） | 随机取一篇完整作品，返回 `{"id":…}` |
| `GET /api/day` | — | 每日一首：返回日期与当日唐诗、宋词各一首（按日期确定性选取） |
| `GET /api/suggest` | `q` 前缀；`type`（可选限定 `author` / `title` / `rhythmic`） | 联想：作者（`authors`）、标题（`titles`）、词牌（`rhythmic`） |
| `GET /api/tags` | `ds`（可选） | 标签及作品数（`items`） |
| `GET /api/dict` | — | 返回内嵌的繁简词典原文（`chars` / `phrases` 两个 TSV 文本，约 48 KB gzip 前），供前端在本地对未带简体列的字段（作者小传、标签、数据集名、朝代名、注释等）做统一的繁→简转换；带 `Cache-Control: max-age=86400` |

示例：

```
GET /api/search?q=明月&field=title&sort=relevance&dataset=tang&page=1&size=10
GET /api/search?q=春风 -杨柳&sort=relevance
GET /api/work/8126
GET /api/author?name=李白&sort=id
GET /api/masterpiece?tag=唐诗三百首&page=1&size=20
```

---

## 六、数据库设计

数据库 `poetry.db`（约 487 MB）为只读访问、WAL 日志模式，服务端以 `query_only` 打开。共 9 张表：

| 表 | 行数 | 作用 |
|---|---|---|
| `work` | 389,543 | 作品主表：id、uid、dataset、collection、title/title_s（繁/简）、rhythmic/rhythmic_s 词牌、author/author_s、dynasty、volume、section、chapter、book_id、tags、content/content_s（繁/简原文）、notes、bio、meta、line_count、char_count、has_strain |
| `work_fts` | 389,543 | FTS5 全文索引（contentless，`content=''`）：5 列 `title_s, author_s, rhythmic_s, content_s, dataset`，写入前将每个汉字用空格切开，`unicode61` 分词，实现任意中文子串短语检索与 bm25 加权排序 |
| `work_meta` | 389,543 | 作品窄表（WITHOUT ROWID）：`id, dynasty, dataset, clean, char_count`。覆盖索引 `ix_wm_clean` / `ix_wm_ds(dataset, clean, char_count DESC)` / `ix_wm_dyn` / `ix_wm_clean_len(clean, char_count DESC)` / `ix_wm_ds_id(dataset, clean)`，让计数、浏览、按篇幅排序全部走覆盖索引，不 JOIN 大表 |
| `work_tag` | 2,229 | 规范化标签表 (`tag, work_id`) WITHOUT ROWID，标签筛选先走此表 |
| `work_tag_ord` | 646 | 名篇选集顺序表 (`tag, ord, work_id`) WITHOUT ROWID，记录《唐诗三百首》366 篇、《宋词三百首》280 篇的原书次第 |
| `author` | 13,685 | 作者表：id、name/name_s、朝代、小传、作品数、总字数、所属数据集（其中有作品传世 13,612 位） |
| `book` | 22 | 典籍表：id、key、标题、作者、朝代、类目、摘要、简介、篇数、字数 |
| `strain` | 311,855 | 平仄标注表 (`work_id, strains`)：每篇作品一整段平仄文本，换行与正文各行一一对应 |
| `meta` | 1 | 统计缓存（stats JSON），服务启动时一次加载到内存 |

> `clean` 口径（无热度门槛）：`char_count>=16`、标题 / 作者 / 正文不含缺字符「□」、标题不以「句」开头、作者非空且不超过 3 字、标题或词牌非空。共 370,929 篇标为 `clean=1`。

### 性能要点

1. **FTS5 外部内容表 + 单字切分**：中文以空格逐字切分后写入 FTS，查询把短语转成 `"明 月"` 短语匹配，等价于任意子串精确匹配，免去中文分词器依赖；标题 / 作者 / 词牌 / 正文 / 数据集五列同表，带数据集筛选时也走索引。
2. **窄表覆盖索引**：所有列表计数、无关键词浏览、按篇幅排序只用 `work_meta` 的窄行与覆盖索引，避免回表扫描数万字的 `work` 主表；浏览默认按 id 顺序，实测 0.1–0.4 ms 且无排序临时表。
3. **名篇原书次第**：`work_tag_ord` 按 `(tag, ord)` 聚簇存储，按选集顺序翻页即索引顺序扫描，无需二次排序。
4. **简繁双列与展示**：检索与高亮都在简体列上完成；数据库对每篇作品同时保存繁体原文与逐字等长的简体列（`*_s` 与原文严格同长，因此高亮区间可直接复用）；前端默认展示简体正文，未带简体列的辅助字段（作者小传、注释、标签等）由前端用 `/api/dict` 的词典在本地做繁→简，切换「繁」时全部还原为原文。字典已补充 107 个古籍常见异体字（遶→绕、蹋→踏、隠→隐、疎→疏、簷→檐、鴈→雁等），建库与前端转换同口径。
5. **服务层**：纯 Go 无 CGO 编译（modernc.org/sqlite），连接池默认 16（界面 / `-concurrency` 可调），DSN 强制 `mode=ro&query_only`；响应 gzip 压缩；前端 `//go:embed` 内嵌，单文件分发；启动即加载统计缓存。
6. **深翻页保护**：浏览模式超过 20,000 条偏移直接返回空并提示，防止深 OFFSET 扫描拖慢服务。

---

## 七、重新建库与编译

### 重建数据库

```bash
# 先在任务管理器或命令行结束正在运行的 poetry-server.exe，否则文件被占用
taskkill /IM poetry-server.exe /F

cd /d F:\中华诗歌\src\build
python build_db.py
```

建库脚本从 `F:\中华诗歌\chinese-poetry` 读取 JSON 语料，重建 `F:\中华诗歌\poetry.db`（耗时约数分钟，生成约 487 MB）。脚本内已内嵌完整 DDL、索引、FTS 写入、统计与选集顺序逻辑；繁简词典位于 `src\build\dict\`。词典 `TSCharacters.txt` 在原表之外补充了 107 条古籍常见异体字到规范简体的映射（遶→绕、蹋→踏、隠→隐、疎→疏、簷→檐、鴈→雁、髪→发、浄→净、徧→遍、慙→惭 等），`src\server\dict\` 与之一致，两处需同步修改。

> 依赖：Python 3.10+（标准库即可，无需第三方包）。

### 重新编译服务（带图形界面）

```bash
cd /d F:\中华诗歌\src\server
set GOMODCACHE=F:\dev\go\modcache
set GOPROXY=off
set GOSUMDB=off

:: 64 位版
go build -trimpath -ldflags "-H windowsgui -s -w" -o poetry-server.exe .

:: 32 位版（交叉编译）
set GOARCH=386
go build -trimpath -ldflags "-H windowsgui -s -w" -o poetry-server-x86.exe .
set GOARCH=amd64
```

> 两个版本共用同一份源码与同一个 `poetry.db`（数据库格式与架构无关）。窗口图标与清单通过资源文件嵌入：64 位用 `rsrc_windows_amd64.syso`，32 位用 `rsrc_windows_386.syso`（如修改了 `app.ico` 或 `poetry.manifest`，用 `rsrc -arch 386 -manifest poetry.manifest -ico app.ico -o rsrc_windows_386.syso` 与 `rsrc -arch amd64 -manifest poetry.manifest -ico app.ico -o rsrc_windows_amd64.syso` 重新生成）。
>
> 依赖：Go 1.26 及以上（go.mod 声明 `go 1.26.0`，本机使用 go1.27.5；纯 Go 数据库驱动，无需 CGO）。图形界面使用 `github.com/lxn/walk`；前端文件位于 `src\server\web\`，通过 `//go:embed all:web` 内嵌，**修改前端后必须重新编译 exe 才生效**。
>
> 若本机模块缓存不在 `F:\dev\go\modcache`，把 `GOMODCACHE` 换成实际缓存目录，或将 `GOPROXY` 设为可用的 Go 模块代理再编译。`src\server\gui_other.go` 提供非 Windows 平台的命令行桩，Windows 平台自动使用 `gui_windows.go` 的图形界面。`-H windowsgui` 让程序以窗口程序方式运行、不弹黑色控制台；若不需要图形界面，可去掉该参数编译为控制台版。

---

## 八、常见问题

- **双击后没有弹出页面**：确认界面里「启动后自动打开浏览器」处于勾选状态（默认已勾选）；或在窗口里点「打开页面」按钮。若浏览器被系统拦截，可手动访问窗口显示的「本机访问」地址。
- **端口占用**：窗口启动失败时会提示；把监听端口改成其他值（如 8090）后重新启动。
- **数据库找不到**：默认自动查找 exe 同目录的 `poetry.db`；也可在界面点「选择数据库…」手动指定，或用命令行 `-db` 指定路径（路径含空格请加引号）。把 exe 和 `poetry.db` 放进同一文件夹、任意改名即可用。
- **数据库想换一个**：界面「服务运行中」时点「选择数据库…」选新的 `.db` 文件，程序会校验后自动用原端口重载，无需重启。
- **局域网访问**：默认监听 `0.0.0.0`，用窗口显示的「局域网访问」地址即可；若无法访问请检查 Windows 防火墙是否放行本程序。
- **繁简显示**：全站默认显示**简体中文**；点页面右上角的「简 / 繁」按钮可一键切换全站显示，选择会记住（刷新、下次打开仍保持）。检索时简体繁体都可用，无需切换。
- **数据更新**：修改或更新 `chinese-poetry` 源文件后，先停止服务再运行建库脚本，完成后重新启动服务即可。若之前手动指定过数据库，重启后仍按 exe 同目录的 `poetry.db` 启动，需要时再点「选择数据库…」。

---

## 九、数据来源与致谢

语料来自开源项目 [chinese-poetry](https://github.com/chinese-poetry/chinese-poetry)（MIT 许可），包含全唐诗、全宋诗、宋词、五代诗词、诗经、楚辞、论语、四书五经、蒙学、唐诗三百首、宋词三百首、古文观止等数据集；繁简转换词典取自繁简对照表（TSCharacters / TSPhrases）。本程序仅做本地整理与检索展示。
