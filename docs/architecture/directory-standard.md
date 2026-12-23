# Cloudy Music 项目目录与文件命名规范

2026-12-21 制定 · 适用于 `D:\Cloudy-Music` 主仓库。

本文规定仓库各目录的职责边界、文件准入规则、测试与构建产物存放方式，以及 Git 纳入与排除原则。新功能开发、文档维护和自动化脚本均须遵循本规范。

## 1. 仓库顶层结构

```text
Cloudy-Music/
├── .github/          # GitHub Actions 工作流（仅手动触发的 CI 检查）
├── cmd/              # 独立命令行与服务端可执行入口（不含桌面主程序入口）
├── internal/         # 内部业务包、桌面 UI 与平台适配代码
├── mobile/           # 独立 Go 模块：Android/移动端 Gio 原型（当前暂缓）
├── resources/        # 随应用打包的运行时静态资源（字体、图标、开源许可）
├── icon/             # 应用图标源文件与生成工具
├── docs/             # 分类整理的项目文档（唯一文档中心）
├── scripts/          # 构建、测试分片、验收、部署与签发辅助脚本
├── build/            # 本地构建、测试与证据产物目录（Git 忽略 + go.mod ignore）
├── AGENTS.md         # 项目级长期开发协作规范
├── README.md         # 仓库首页与快速验证入口
├── LICENSE           # GNU AGPL v3 许可证
├── main.go           # 桌面客户端及内置受限子进程入口
├── mygo.json         # MyGo 应用元数据、版本与平台打包配置
├── go.mod / go.sum   # 根 Go 模块依赖与 build 隔离声明
├── .go-version       # CI 与打包脚本校验的 Go 工具链版本
├── .gitignore        # Git 排除清单
└── .gitattributes    # 行尾与文本属性规范
```

## 2. 各目录职责与准入规则

| 目录 | 负责什么 | 允许放入 | 禁止放入 |
|---|---|---|---|
| `cmd/` | 独立 CLI 与服务端入口（`cloudyd`、`cloudyd-ctl`、`cloudy-server`、`migrate-library`、`sourcepack`、`bridgepack`） | 精简的 `main.go`、命令行参数解析、入口级集成测试 | 复杂通用业务逻辑（应下沉至 `internal/`）、私有音源实现 |
| `internal/` | Go 共享核心逻辑、播放器引擎、私人云协议与服务端、桌面 MyGo 界面（`internal/app`）与平台适配 | 符合 Go 自然包结构的源码与同包 `*_test.go` | 临时产物、二进制可执行文件、私有凭据、真实用户数据库、无实际用途的空占位包 |
| `mobile/` | 独立 `go.mod` 的移动端原型（当前保留 Gio Android 验证代码，暂缓开发） | 移动端入口、`mobile/client` 轻量薄层、Android Gradle 工程 | 复制粘贴桌面业务逻辑（未来应直接复用 `internal/` 共享核心）、APK/密钥库 |
| `resources/` | 随桌面端和服务端分发的静态资源（字体、图标、`resources/licenses/credits.md`） | 明确受 `scripts/signedupdate/resources.txt` 和 `buildproof` 校验的资源 | 临时构建输出、私有音源包、用户配置 |
| `icon/` | 图标素材（如 `AppIcon.icon`）及图标生成脚本 | 品牌图标资产与构建辅助源码 | 未授权第三方素材 |
| `docs/` | 全部项目文档，按主题分类存放，根目录设 `docs/README.md` 导航 | Markdown 文档、示例配置（如 `docs/sources/mapped.example.json`）、随包纯文本说明（如 `docs/server/windows-server.txt`）、历史交接证据（`docs/handoff/`） | 二进制产物、超大未压缩截图集、含真实凭据或未脱敏生产信息的日志 |
| `scripts/` | 构建、验收、独立复核、测试分片、签名更新演练、服务端运维与反代示例 | 可复现的 `.ps1` / `.go` / `.mjs` / `.py` 脚本及其配套 `README.md` 与 `*.go.txt` overlay 夹具 | 特定开发机的硬编码绝对路径（必须支持参数覆盖或仓库相对路径）、私有密钥 |
| `build/` | 本地构建产物、候选交付包、测试输出、性能采样与历史审计证据 | 仅限本地未跟踪产物，按第 5 节子目录规范分类存放 | 任何提交进 Git 的文件；不得在此目录直接编辑主仓源码 |

## 3. 新功能如何选择目录

1. **纯业务规则与数据模型**（曲目标识、歌单排序、曲库持久化、搜索合并、推荐/FM 规则、播放历史、同步合并等）：
   - 优先归入已有的共享 `internal/*` 包（如 `internal/model`、`internal/customsource`、`internal/playlistimport`、`internal/player`、`internal/lyrics`、`internal/download`、`internal/local`、`internal/privatecloud`）。
   - 仅当模块职责清晰、体量充足且无现有包承载时，按第一阶段规划建立独立共享包（如 `internal/library`、`internal/recommend`、`internal/history`、`internal/syncclient`）。**不得预先创建空目录或空包。**
2. **桌面界面与交互**（MyGo 页面、控件、动效、主题、窗口布局）：
   - 放入 `internal/app`（以 `ui_*.go` 或对应视觉模块命名）。禁止将不依赖窗口的通用业务规则继续堆入 `internal/app`。
3. **平台适配代码**：
   - 使用 Go 原生构建标签和文件名后缀隔离：`*_windows.go`、`*_linux.go`、`*_darwin.go`、`*_unix.go`、`*_other.go`。
   - 共享核心通过小接口（如路径提供者、凭据存储、音频输出）消费平台能力，避免核心包直接引入 `golang.org/x/sys/windows` 或 `mygo`。
4. **测试文件**：
   - 单元测试与包内集成测试紧邻被测源码，放在同一包的 `*_test.go` 中。
   - 跨二进制/实包/沙盒验收测试放在 `scripts/acceptance/`、`scripts/signedupdate/` 或 `scripts/review/`（overlay 探针以 `*.go.txt` 存放，运行期不修改受跟踪源码）。
   - 测试夹具使用 `testdata/` 或 `t.TempDir()`，严禁读写当前用户的真实 `%APPDATA%` / `%LOCALAPPDATA%` 曲库或线上私人云。

## 4. `docs/` 文档目录规范

```text
docs/
├── README.md             # 统一文档导航入口
├── ROADMAP.md            # 正式开发总计划（唯一排期入口）
├── progress.md           # 真实开发进度与验收台账
├── product-scope.md      # 最终产品形态与仓库边界
├── credits.md            # 开源署名与第三方许可（与 resources/licenses/credits.md 同步）
├── architecture/         # 架构设计、目录规范、源码审计、抽离清单、跨平台矩阵
├── desktop/              # 桌面端 UI 规范、旧库迁移、签名软件更新
├── mobile/               # 移动端技术验证与评估文档
├── legal/                # 隐私政策与用户协议（Android 构建时复制进 APK）
├── server/               # 私人云与独立 Cloudy Server 使用手册及随包说明
├── sources/              # 音源包 v1/v2、LX 隔离、桥接组件、私人曲库、示例与审计
├── testing/              # Windows 隔离验收指南、各阶段验收报告
├── deployment/           # 服务端部署索引（指向 scripts/server/ 实操手册与模板）
└── handoff/              # 历史交接与证据归档（round1/round2 原始内容严禁篡改）
```

## 5. `build/` 构建与产物目录规范

```text
build/
├── desktop/
│   ├── windows/          # Windows 本地开发构建输出
│   ├── linux/            # Linux 交叉/本机桌面构建输出
│   └── macos/            # macOS 交叉/本机桌面构建输出
├── server/               # 独立服务端（cloudyd / cloudyd-ctl / Cloudy Server）构建输出
├── mobile/               # 移动端编译归档（如 client.a、gio.exe）
├── release/              # 正式或本地候选交付归档（如 delivery-2026-12-21-*）
├── tests/                # 自动化测试、独立探针与验收输出（如 review-probes、verify-*）
├── evidence/             # 历史审计与多轮验证证据（audits/、rounds/、sources/、notes/、logs/）
├── performance/          # 性能基线、内存采样与长稳报告
└── temp/                 # 临时构建暂存、打包 staging、Go 缓存、沙盒准备目录
```

### 历史兼容性与隔离约束

- **Go 模块隔离**：根 `go.mod` 已声明 `ignore build`（Go 1.25+），确保 `go list ./...`、`go vet ./...`、`go test ./...` 与 `go build ./...` 不会误扫描 `build/` 内的任何临时源码或历史克隆副本。执行 `gofmt` 时必须显式限定范围：`gofmt -l main.go cmd internal scripts`。
- **历史兼容路径保留**：`build/windows-candidate`（CI 与打包脚本默认候选入口）、`build/acceptance`、`build/ds-evidence`、`build/codex-review-b4fb99f`、`build/sources-B4-20261219-115000`、`build/sources-C3-20261219-160707`、`build/acl-recovery` 因存在脚本硬引用或恢复备份用途，保留原位不动，不得擅自删除。
- **临时文件约束**：新脚本产生的 `pack-*`、`c3-temp/*`、`inventory-*`、`sandbox-*`、`验收 隔离 *` 等一次性目录统一写入 `build/temp/`，避免散落在 `build/` 根级。

## 6. Git 纳入与排除原则

- **允许提交**：源码、单元测试、文档、非敏感配置示例、构建/验收脚本、开源许可与图标资源。
- **严禁提交**（已在 `.gitignore` 中排除）：`/build/`、`/.mygo/`、`*.exe`、`*.key`、`*.pem`、`*.seed`、`*.pfx`、`*.p12`、`*.crt`、`*.sqlite*`、`*.db*`、`*.cloudysource`、`*.cloudybridge`、`*.wsb`、`/custom-sources.json`、`/sourcepacks.json`、`/cloud-device.json`、`.env*`。
- **跨仓边界**：私人音源适配器、平台专用桥接源码、真实曲库样本与发布私钥仅存在于私有仓库 `D:\Cloudy-Sources` 或受限离线介质，严禁进入 `Cloudy-Music`。
