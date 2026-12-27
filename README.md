# noteapp

笔记老是散在微信、备忘录、各种文档里，回头想找一句死活找不着？这个后端把笔记和标签归到一块，自己跑一个服务，想查就查。

## 跑起来

```bash
go mod download
go run .
```

默认监听 `:8080`，数据落在当前目录的 `note.db`。第一次启动会自动建表。

## 配置

全走环境变量，不改代码：

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `NOTE_ADDR` | `:8080` | 监听地址 |
| `NOTE_DB` | `note.db` | SQLite 文件路径 |
| `NOTE_JWT_SECRET` | 内置占位值 | JWT 签名密钥 |
| `NOTE_JWT_EXPIRE` | `72` | 令牌有效期（小时） |
| `NOTE_MODE` | `debug` | 设成 `release` 关掉 gin 的调试输出 |

`NOTE_JWT_SECRET` 不改的话启动时会打一条警告。上线前记得换。

## 接口

前缀统一是 `/api/v1`。除了 ping / register / login，其余都要在请求头带 `Authorization: Bearer <token>`。

### 公开

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/ping` | 探活 |
| POST | `/user/register` | 注册 |
| POST | `/user/login` | 登录，返回 token |

### 用户

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/user/profile` | 当前用户信息 |
| PUT | `/user/nickname` | 改昵称 |
| PUT | `/user/password` | 改密码 |

### 笔记

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/notes` | 新建 |
| GET | `/notes` | 列表，支持 `page` / `size` |
| GET | `/notes/search` | 按关键词搜标题和正文 |
| GET | `/notes/overview` | 统计概览 |
| GET | `/notes/:id` | 单条详情 |
| PUT | `/notes/:id` | 修改 |
| DELETE | `/notes/:id` | 删除 |

### 标签

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/tags` | 标签列表 |
| POST | `/tags` | 新建标签 |
| GET | `/tags/notes?name=xxx` | 按标签名查笔记 |
| DELETE | `/tags/:id` | 删标签 |

注意 `/notes/search` 和 `/notes/overview` 在路由表里必须排在 `/notes/:id` 前面，不然会被当成 ID 匹配走。标签查笔记也是同理，所以走 query 参数而不是路径参数。

## 快速试一下

```bash
curl -X POST http://localhost:8080/api/v1/user/register \
  -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"demo1234","nickname":"小明"}'

curl -X POST http://localhost:8080/api/v1/user/login \
  -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"demo1234"}'
```

拿到 token 后：

```bash
curl http://localhost:8080/api/v1/notes \
  -H "Authorization: Bearer <token>"
```

## 目录

```
config/       环境变量读取，只加载一次
models/       GORM 模型和建表
controllers/  接口处理
middleware/   JWT 鉴权、日志、CORS、Recovery、请求体限流
routers/      路由装配
utils/        统一返回结构、密码哈希、令牌签发
```

## 测试

```bash
go test ./...
```

每个测试用独立的临时 SQLite 文件，覆盖注册登录、令牌鉴权、笔记增删改查、搜索通配符转义、标签统计与孤儿清理、用户数据隔离、改密码和请求体限流。

## 几个实现上的取舍

- 请求体限了 2MB，防止有人往笔记正文里塞大文件。
- 关服务给在途请求留 5 秒收尾，不是直接掐连接。
- 密码不存明文，用加盐多轮 sha256 哈希，不引第三方加密库。
- 分页 size 上限 100，防止一次拉全表。
