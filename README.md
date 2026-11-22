# LumeHub · 光盒

> 收纳影像，寄存私藏

极简的个人影像展示与私有资源托管：单 Go 进程托管 API、静态资源与前端，JSON 文件持久化，**无需数据库**。

| | |
|---|---|
| **当前版本** | [VERSION](VERSION)（[CHANGELOG.md](CHANGELOG.md)） |
| **技术栈** | Go 1.24 · Vue 3 · Vite · Pinia · TypeScript |

## 功能概览

- **画廊**：瀑布流 / 网格布局、图片与视频预览、原图查看、链接复制
- **访问控制**：公开分类、加密分类与查看密钥（`?k=`）、多账号与角色权限
- **登录**：支持从原登录弹窗跳转到多鱼账号，验证后返回原画廊。
- **管理**：在线上传（含分片）、条目编辑与排序、分类与布局、存储配额、回收站
- **图片组**：JPG 网页预览 + RAW 等原文件单独下载

## 文档索引

| 文档 | 内容 |
|------|------|
| [Backend/README.md](Backend/README.md) | Go 服务运行、数据目录、REST API、维护脚本 |
| [Frontend/README.md](Frontend/README.md) | 前端开发、构建与目录结构 |
| [Backend/images_README.md](Backend/images_README.md) | 资源目录、命名与 `items.json` 规范（定稿） |
| [Backend/.env.example](Backend/.env.example) | 生产环境变量示例 |
| [Backend/supervisor.example.ini](Backend/supervisor.example.ini) | Supervisor 守护进程示例 |

## 项目结构

```text
LumeHub/
├── README.md
├── CHANGELOG.md
├── VERSION
├── Backend/                 # Go 后端、数据与前端构建产物
│   ├── cmd/lumehub/         # 主服务入口
│   ├── cmd/resourceindex/   # 资源索引工具
│   ├── cmd/vidthumb/        # 视频缩略图工具
│   ├── internal/            # API、存储、认证等
│   ├── scripts/             # 数据校验与迁移（Node.js）
│   ├── data/                # 运行时数据（分类、资源与站点配置）
│   ├── www/                 # `pnpm build` 输出目录
│   ├── .env.example
│   └── supervisor.example.ini
└── Frontend/                # Vue 3 源码
    └── src/
```

```mermaid
flowchart LR
  Browser --> Go["Go :5353"]
  Go --> API["/api/*"]
  Go --> Res["/resource/*"]
  Go --> SPA["www/ SPA"]
  API --> Data["data/*.json"]
  Res --> Files["data/resource/"]
```

## 本地开发

需要 **Go 1.24+**、**Node.js** `^20.19` 或 `>=22.12`、**pnpm**。

```bash
# 终端 1：后端（在 Backend 目录）
cd Backend && go run ./cmd/lumehub
# → http://127.0.0.1:5353

# 终端 2：前端热更新（在 Frontend 目录）
cd Frontend && pnpm install && pnpm dev
# → Vite 将 /api、/resource 代理到 :5353
```

一体化预览（接近生产）：在 `Frontend` 执行 `pnpm build` 后，仅启动 Go 服务即可。

### 接入多鱼账号

1. 在 DuoYu-ID 登记 LumeHub 为机密 Web 项目，保存项目 ID 和客户端密钥。若私有画廊仅供指定成员浏览，请启用项目准入并添加成员。普通成员可浏览私有画廊，加密画廊仍需查看密码。将需要管理画廊、存储和回收站的成员设为本项目的 `admin`。
2. 登记精确回调地址。用 Go 同域预览时可填写 `http://127.0.0.1:5353/api/auth/duoyu/callback`。用 Vite 时改为浏览器实际访问的主机和端口（例如 `http://127.0.0.1:5173/api/auth/duoyu/callback`），保留现有 `/api` 代理。线上入口和账号中心均使用 HTTPS。
3. 在启动 Go 服务的环境中设置下表四项，再重启服务。配置示例见 [Backend/.env.example](Backend/.env.example)。Go 进程从环境读取配置，客户端密钥仅存于后端。

| 环境变量 | 内容 |
|---|---|
| `DUOYU_ISSUER` | 账号中心对外 origin，本机示例为 `http://localhost:5252` |
| `DUOYU_CLIENT_ID` | LumeHub 在该中心登记的项目 ID |
| `DUOYU_CLIENT_SECRET` | 该机密 Web 项目的客户端密钥 |
| `DUOYU_REDIRECT_URI` | 与浏览器入口同源、已登记的完整回调地址 |
| `DUOYU_REFRESH_ENABLED` | 已在多鱼项目启用刷新令牌时设为 `true`，下次登录申请 `offline_access` |

点击弹窗中的“使用多鱼账号登录”后，由多鱼账号处理密码、通行密钥或扫码。LumeHub 后端通过授权码和 S256 PKCE 换取令牌，校验身份并读取项目角色。站内身份以 `iss + sub` 区分，同邮箱的历史本地账号不会自动合并。昵称、头像和账号安全在多鱼账号中心管理。

浏览器只保存 HttpOnly 会话 Cookie。启用续期并确认授权后，LumeHub 后端在访问令牌临近到期或用户回来时串行轮换刷新令牌。站内会话最长默认为 7 天，可用 `LUMEHUB_SESSION_HOURS` 调整，账号中心授权也必须有效。未启用续期时，站内会话受原始 ID Token 和 Access Token 的到期时间限制。

服务端最多缓存 15 秒的成员资料与项目角色，之后的受保护请求先向多鱼 UserInfo 重新核验。前台打开的页面也定期同步，回到标签页时再次检查。账号停用、授权失效或无法核验时停止使用旧权限；轮换结果不确定时要求重新登录。本站退出或 Go 进程重启会丢弃内存会话和令牌。

多鱼账号是唯一登录方式。未配置时仍可浏览公开画廊，私有画廊及管理操作需要有效的多鱼会话。

## 宝塔部署

Go 进程同时提供 API、静态资源与前端页面，**无需 Nginx 反代**；放行监听端口后直连访问。

### 1. 构建与上传

编译见 [Backend/README.md · 生产构建](Backend/README.md#生产构建)；**上传哪些目录**见 [Backend/README.md · 上传到服务器](Backend/README.md#上传到服务器)。

### 2. 权限

```bash
chmod +x /www/wwwroot/lumehub/lumehub
chown -R www:www /www/wwwroot/lumehub
```

### 3. Supervisor 守护（推荐）

宝塔 → 软件商店 → **Supervisor 管理器** → 添加守护进程，参考 [Backend/supervisor.example.ini](Backend/supervisor.example.ini)：

| 配置项 | 示例值 |
|--------|--------|
| 运行目录 | `/www/wwwroot/lumehub` |
| 启动命令 | `/www/wwwroot/lumehub/lumehub` |
| 环境变量 | `LUMEHUB_ADDR=:5353` |

### 4. 放行端口

宝塔 → **安全** → 放行 **5353**（或与 `LUMEHUB_ADDR` 一致的其他端口）。

访问：`http://<服务器IP>:5353`

### 5. 上线检查清单

- [ ] 配置多鱼项目、回调地址及服务端客户端密钥
- [ ] 直连 HTTP 时**不要**设置 `LUMEHUB_COOKIE_SECURE=1`（仅 HTTPS 反代后启用）
- [ ] 定期备份整个 `data/` 目录

### 6. 版本更新

覆盖 `lumehub` 与 `www/`，**保留** `data/`。详见 [Backend/README.md · 版本更新](Backend/README.md#版本更新)。

## 环境变量

完整说明见 [Backend/README.md](Backend/README.md#环境变量) 与 [Backend/.env.example](Backend/.env.example)。

| 变量 | 含义 | 默认 |
|------|------|------|
| `LUMEHUB_ADDR` | 监听地址 | `:5353` |
| `LUMEHUB_DATA` | 数据根目录 | `./data` |
| `LUMEHUB_WWW` | 前端静态目录 | `./www` |
| `LUMEHUB_ROOT` | 工作目录（影响相对路径） | 当前工作目录 |
| `LUMEHUB_SESSION_HOURS` | 会话有效小时数 | 内置默认 |
| `LUMEHUB_COOKIE_SECURE` | HTTPS 下 Secure Cookie（`1` / `true`） | 关闭 |
| `LUMEHUB_NO_COLOR` | 关闭启动横幅颜色 | 关闭 |

## 发版前检查

```bash
cd Backend && go test ./...
cd Frontend && pnpm type-check
node Backend/scripts/validate-data.mjs
```

批量整理 `data/` 后另见 [Backend/images_README.md §7](Backend/images_README.md#7-执行与校验必须)。
