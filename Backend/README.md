# LumeHub 后端（Go）

单二进制 HTTP 服务：JSON API、静态资源（`data/resource`）、前端 SPA（`www/`）。同域部署，无跨域，无数据库。

**相关文档**：[项目总览](../README.md) · [资源规范](images_README.md) · [前端](../Frontend/README.md) · [宝塔部署](../README.md#宝塔部署)

## 目录

- [本地开发](#本地开发)
- [生产构建](#生产构建)
- [上传到服务器](#上传到服务器)
- [环境变量](#环境变量)
- [数据目录](#数据目录)
- [数据维护脚本](#数据维护脚本)
- [API 概览](#api-概览)
- [测试](#测试)

## 本地开发

需要 **Go 1.24+**。在 `Backend` 目录：

```bash
go run ./cmd/lumehub
```

默认 **http://127.0.0.1:5353**。

日常开发可在 `Frontend` 另开 `pnpm dev`（Vite 代理 `/api`、`/resource`），无需每次构建 `www/`。  
若要接近生产环境联调：先在 `Frontend` 执行 `pnpm build`，再启动后端。

### 资源编辑与缩略图

- 本地联调需要新版前端和后端一起运行。编辑默认保存为编辑版，再次打开会读取当前版本。仅在「文件」中选择覆盖原件并确认后才会替换原文件。
- 图片、文本、PDF、Office 文字和 ZIP 编辑不依赖 FFmpeg。音视频剪辑优先使用环境变量 `LUMEHUB_FFMPEG` 指定的可执行文件绝对路径。未配置时依次查找后端进程的 `PATH`、程序旁的 `bin/ffmpeg` 和 Linux 常用安装路径。请确保运行服务的账号有执行权限，调整环境变量后重启服务。视频导出使用 libx264 和 AAC。若服务器未安装相应工具，仍可编辑基本信息、替换文件，并在浏览器可播放时截取视频封面。
- 缩略图生成不按源图片的文件体积或像素总数跳过。图片生成与旧图补图共用解码队列。合并分片时只统计一次原件，保留项目原有的总存储配额。
- 缺图时通过受画廊权限保护的 `/resource/…/thumb/preview/{id}.jpg` 按需生成预览，并在进程内缓存。反向代理需将此路径交给 Go 服务。列表不会为补图请求原图，也不需要批量重写历史图库。

## 生产构建

发版前先在 `Frontend` 构建前端（产物写入 `Backend/www/`）：

```bash
cd Frontend && pnpm install && pnpm build
```

后端按开发机系统选 **一种** 方式编译 Linux 可执行文件，再按 [上传到服务器](#上传到服务器) 部署。  
Supervisor 与端口配置见 [项目 README · 宝塔部署](../README.md#宝塔部署)。

### Linux 上编译

在 Linux 开发机或服务器上，于 `Backend` 目录：

```bash
go build -trimpath -ldflags "-s -w" -o lumehub ./cmd/lumehub
```

产物：`Backend/lumehub`。

### Windows 上编译

在 `Backend` 目录交叉编译 Linux 可执行文件：

```powershell
cd Frontend; pnpm build
cd ..\Backend
.\scripts\build-linux.ps1
```

产物：`Backend/dist/linux-amd64/lumehub`。  
上传用宝塔文件管理或 WinSCP 手动操作，见 [上传到服务器](#上传到服务器)。

## 上传到服务器

**已有站点升级**时仅替换后端程序和匹配的 `www/` 构建产物。请保留服务器的整个 `data/` 目录，特别是 `data/resource/` 和续传记录。下文的数据目录初始化仅用于新站点。

服务在服务器上以 **一个目录** 为根（示例 `/www/wwwroot/lumehub/`），进程的工作目录即该路径。  
以下路径均相对于 `Backend/`，上传后保持相同层级：

```text
/www/wwwroot/lumehub/          ← 服务器根目录（LUMEHUB_ROOT）
├── lumehub                    ← Go 可执行文件（Linux 上 chmod +x）
├── www/                       ← 前端构建产物（pnpm build 输出）
│   ├── index.html
│   └── assets/
└── data/                      ← 运行时数据（JSON + 图片/视频）
    ├── categories.json
    ├── accounts.json       # 旧版本遗留，可选
    ├── storage.json
    ├── trash.json
    ├── resource/              ← 各分类原图、缩略图（体积最大）
    └── system/                ← 头像、系统占位图等
```

### 各路径说明

| 路径 | 来源 | 是否必传 | 说明 |
|------|------|----------|------|
| `lumehub` | `go build` 或 `dist/linux-amd64/lumehub` | **每次发版** | 后端主程序；Windows 编译后从此处取 |
| `www/` | `Frontend` 的 `pnpm build` | **每次发版** | 整目录覆盖；含 `index.html` 与 `assets/` |
| `data/` | 本地 `Backend/data/` | **仅首次** | 分类、站点配置与资源库；日常发版**不要覆盖** |
| `data/resource/` | 同上 | **仅首次或单独同步** | 用户图片/视频，体积大，与程序发版分开管理 |
| `.env` | 可选 | 否 | 变量通常写在 Supervisor 环境配置中，见 [.env.example](.env.example) |

**不要上传：** `internal/`、`cmd/`、`scripts/`、`go.mod`、源码及 Windows 上的 `lumehub.exe`、`dist/` 等构建中间目录。

### 首次部署

1. 在服务器创建目录，例如 `/www/wwwroot/lumehub/`
2. 上传 **`lumehub`** 和 **`www/`**。仅在首次安装且服务器无数据时初始化 **`data/`**。
3. 执行 `chmod +x lumehub`；按需 `chown`（见 [宝塔部署 · 权限](../README.md#2-权限)）
4. 按[多鱼账号接入说明](../README.md#接入多鱼账号)配置服务端环境变量，配置 Supervisor 并启动

**Linux 手动上传**（在 `Backend` 目录，按实际修改）：

```bash
scp lumehub user@服务器IP:/www/wwwroot/lumehub/
scp -r www user@服务器IP:/www/wwwroot/lumehub/
scp -r data user@服务器IP:/www/wwwroot/lumehub/    # 仅首次
```

**Windows 手动上传**（编译完成后，用宝塔 / WinSCP 上传到 `REMOTE_PATH`，例如 `/www/wwwroot/lumehub/`）：

| 本地路径 | 上传到服务器 |
|----------|----------------|
| `dist/linux-amd64/lumehub` | `lumehub`（覆盖） |
| `www/` 整个文件夹 | `www/`（整目录覆盖） |
| `data/` 整个文件夹 | `data/`（**仅首次**） |

上传后在服务器执行 `chmod +x lumehub`，并在 Supervisor 中重启进程。

<details>
<summary>可选：scp 自动上传（scripts/deploy.ps1）</summary>

复制 [deploy.example.env](deploy.example.env) 为 `deploy.env`，填写 `DEPLOY_TARGET`、`REMOTE_PATH` 后：

```powershell
.\scripts\deploy.ps1              # 上传已有产物
.\scripts\deploy.ps1 -Build        # 先编译再上传
.\scripts\deploy.ps1 -BuildFrontend  # 前端 + 编译 + 上传
```

脚本只上传 `lumehub` 与 `www/`，**不会覆盖** `data/`。
</details>

### 版本更新

只替换会随代码变更的部分，**保留服务器上的 `data/`**（含用户上传的资源与画廊配置）：

| 操作 | 上传 |
|------|------|
| 后端或前端有更新 | 覆盖 `lumehub` + `www/` |
| 仅前端 UI 更新 | 仅覆盖 `www/` |
| 仅后端逻辑更新 | 仅覆盖 `lumehub` |

上传后在 Supervisor 中 **重启进程**。

### 仅同步资源库

若在本地整理过 `data/resource/` 或 JSON，可单独同步整个 `data/`，或只传变更的文件。大体积资源建议用 rsync / 宝塔同步，不必每次随程序发版。

## 环境变量

| 变量 | 含义 | 默认 |
|------|------|------|
| `LUMEHUB_ADDR` | 监听地址 | `:5353` |
| `LUMEHUB_DATA` | 数据根目录 | `./data` |
| `LUMEHUB_WWW` | 前端静态目录 | `./www` |
| `LUMEHUB_ROOT` | 工作目录（影响相对路径） | 当前工作目录 |
| `DUOYU_ISSUER`、`DUOYU_CLIENT_ID`、`DUOYU_CLIENT_SECRET`、`DUOYU_REDIRECT_URI` | 多鱼账号授权服务配置 | 空 |
| `DUOYU_REFRESH_ENABLED` | 在多鱼项目启用刷新令牌后设为 `true`，使新登录的会话自动续期 | 关闭 |
| `LUMEHUB_SESSION_HOURS` | 站内会话从登录开始的最长有效小时数 | 168 |
| `LUMEHUB_COOKIE_SECURE` | HTTPS 下 Secure Cookie（`1` / `true`） | 关闭 |
| `LUMEHUB_NO_COLOR` | 关闭启动横幅颜色 | 关闭 |

生产示例：[.env.example](.env.example) · Supervisor：[supervisor.example.ini](supervisor.example.ini)

## 数据目录

```text
data/
  categories.json      # 大类 / 子分类、布局、公开与加密
  accounts.json        # 可选，仅兼容旧站点头像配置；新安装使用内置头像。请勿提交旧账号记录
  storage.json         # 存储配额与用量
  trash.json           # 回收站
  upload_sessions/     # 临时分片和续传元数据，不对外提供静态访问
  upload_receipts/     # 确认上传结果，供响应丢失后重试
  resource/
    {folderKey}/
      items.json       # 条目索引
      original/        # 原文件
      thumb/           # 缩略图
  system/
    avatar/            # 用户头像
    resource/          # 系统占位图、默认头像等
```

目录约定：[data/resource/README.md](data/resource/README.md)  
完整字段规范：[images_README.md](images_README.md)

要点：

- **首页**：`sort` 最小的首个可见子分类
- **条目 ID**：`{hex12}_{YYYYMMDD}`
- **业务 URL**：`/resource/{folderKey}/{linkName}`
- **加密公开**：`/resource/.../{linkName}?k={view-key}`

## 数据维护脚本

在 `Backend` 目录执行（需 **Node.js**）：

| 命令 | 作用 |
|------|------|
| `node scripts/sync-resource-items.mjs` | 扫描磁盘，重写各目录 `items.json` |
| `node scripts/migrate-items-metadata.mjs` | 补充 `linkName`、`thumbnail` 等 |
| `node scripts/migrate-thumb-filenames.mjs` | 缩略图文件名迁移 |
| `node scripts/normalize-link-names.mjs` | 规范化 `linkName` |
| `node scripts/reorganize-data.mjs` | 批量整理目录结构 |
| `node scripts/validate-data.mjs` | 校验数据结构 |

Go 工具：`go run ./cmd/resourceindex` · `go run ./cmd/vidthumb`

批量整理后执行 `validate-data.mjs` 与 `go test ./...`（见 [images_README.md §7](images_README.md#7-执行与校验必须)）。

## API 概览

站内画廊写操作需要项目管理权限。

### 分类与条目

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/categories` | 全部分类元数据 |
| PATCH | `/api/categories/visibility` | 修改分类可见性 |
| PATCH | `/api/categories/name` | 修改分类名称 |
| PATCH | `/api/categories/folder-key` | 修改 `folderKey` |
| PATCH | `/api/categories/sub-major` | 调整子分类所属大类 |
| PATCH | `/api/categories/nav-order` | 导航排序 |
| POST | `/api/categories/major` | 创建大类 |
| POST | `/api/categories/sub` | 创建子分类 |
| DELETE | `/api/categories/major` | 删除大类 |
| DELETE | `/api/categories/sub` | 删除子分类 |
| GET | `/api/category/{folderKey}` | 布局 + 条目列表 |
| PATCH | `/api/category/{folderKey}/layout` | 更新布局 |
| POST | `/api/category/{folderKey}/upload` | 上传文件 |
| POST | `/api/category/{folderKey}/upload/session` | 创建或继续分片上传 |
| GET | `/api/category/{folderKey}/upload/session/{id}` | 查询已确认分片、校验进度或完成记录 |
| PUT | `/api/category/{folderKey}/upload/session/{id}/chunk/{index}` | 写入分片，索引从 0 开始 |
| POST | `/api/category/{folderKey}/upload/session/{id}/complete` | 校验并发布 |
| DELETE | `/api/category/{folderKey}/upload/session/{id}` | 取消未发布的上传并清理分片 |
| PATCH | `/api/category/{folderKey}/items/{itemId}` | 更新条目 |
| DELETE | `/api/category/{folderKey}/items/{itemId}` | 删除条目 |

### 分片与缓存约定

新会话绑定账号及画廊。客户端为每次独立选择生成 32 位十六进制标识，直传使用表单字段 `deliveryKey`，分片使用 JSON 字段 `key`。同一选择重试时复用标识。已提交的任务可通过原会话取回结果，移入回收站的文件不会被重试重新发布。

1. 创建会话时传入 `filename` 和总字节数 `size`。实况照片同时传 `motion` 和 `motionSize`，先发送静图再发送视频。按服务器返回的 `chunkSize` 切片。默认 4 MiB，达到 256 MiB 时为 8 MiB，达到 2 GiB 时为 16 MiB。
2. 用 GET 获取 `received` 和 `hashes`。分片请求体为二进制，`X-Chunk-SHA256` 使用该片的十六进制 SHA-256。不同序号可以并行写入。校验未通过的片不计入完成进度。
3. 单文件分片按偏移写入一个未公开的临时文件。完成时逐片复核文件内容和顺序，再把已验证的文件移入画廊。实况照片和旧会话沿用流式合并，预留分片和合并文件所需的磁盘空间。
4. 完成期间状态中 `finalizing` 为真，`verifiedBytes` 表示已复核字节数。完成后可通过 `completed` 取回当前资源。传输中断时保留服务端已确认的片，损坏的片可以单独补传。新建上传时按小时检查并清理闲置超过 36 小时的记录。

当状态返回 `canVerifyParts: true` 时，客户端可在完成请求中传入 `partsSha256`。按分片序号拼接每一片的 64 位小写十六进制 SHA-256 字符串，对这段无分隔符的 ASCII 文本计算 SHA-256。服务端会核对落盘内容、各片长度和整组摘要，成功时仅返回资源信息。未启用此选项的客户端仍能获得整文件 `sha256`。两种校验方式不能同时指定。

文件传输沿用图库的总存储配额。部署时让反向代理接受 16 MiB 分片以及编辑和直传所需的请求体，允许 PUT 和 DELETE。将 `/api/` 与 `/resource/` 转发给 Go 服务，确保短链接、缩略图、访问权限和回收站状态统一校验。资源响应使用 ETag 重新验证，带内容哈希的前端静态文件可使用长期缓存。

#### 分片替换已有资源

将上面分片接口的前缀换成 `/api/category/{folderKey}/items/{itemId}/upload/session`，状态、分片、完成与取消的路径后缀和方法相同。所有请求都需要编辑权限、原账号和目标画廊访问凭证。普通上传和替换的会话不可混用。

- 创建和完成请求都传入资源当前的 `expectedUpdatedAt` 和 `saveMode`。取值 `edit` 表示保留原件，`replace` 表示确认覆盖原件。保存编辑版可选择与原件或当前版本同格式的文件，覆盖时需与原件同格式。每次替换只接收一个文件。
- 完成请求还要传入 `fields` 对象，可包含 `title`、`tags` 和 `linkName`，省略的字段保持原值。短链接冲突时可修改后再次完成。成功后保留原资源 ID 和排序，额度按替换前后的净增量计算，包含生成的缩略图。
- 查询续传进度和提交时会检查版本。资源变更返回 412，已移走的资源不能恢复旧任务。完成响应丢失时，同一会话可以取回同一版本的结果，不会重复发布。

### 认证与账号

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/auth/duoyu/start` | 发起多鱼授权 |
| GET | `/api/auth/duoyu/callback` | 验证回调，建立站内会话并返回原页面 |
| POST | `/api/auth/logout` | 登出 |
| GET | `/api/auth/status` | 登录状态、当前用户资料、会话剩余时间和账号中心入口 |
| GET | `/api/auth/me` | 当前用户 |

### 存储与回收站

| 方法 | 路径 | 说明 |
|------|------|------|
| GET / PATCH | `/api/storage` | 存储配额与用量 |
| POST | `/api/storage/recalculate` | 重新计算用量 |
| GET / DELETE | `/api/trash` | 回收站列表 / 清空 |
| DELETE | `/api/trash/{folderKey}` | 永久删除目录下全部 |
| DELETE | `/api/trash/{folderKey}/items/{itemId}` | 永久删除单条 |
| POST | `/api/trash/{folderKey}/items/{itemId}/restore` | 恢复单条 |
| POST | `/api/trash/{folderKey}/restore` | 恢复目录全部 |

### 静态与 SPA

| 路径 | 说明 |
|------|------|
| `/resource/*` | 业务与加密资源 |
| `/resource/system/*` | 系统资源 |
| `/` | SPA → `www/index.html` |

## 测试

```bash
go test ./...
```
