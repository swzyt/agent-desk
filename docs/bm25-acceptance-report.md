# BM25 最终验收记录

基线提交为 `1f9968ec3a388b1805904d998311ca275ff63dce`，工作区无未提交修改。

## 已执行命令

| 命令 | 结果 |
| --- | --- |
| `docker compose -f docker-compose.bm25.yml config` | 阻塞。该文件是覆盖文件，单独执行时报 `service "qdrant" has neither an image nor a build context specified`。 |
| `docker compose -f docker-compose.yml -f docker-compose.bm25.yml config` | 通过。解析出 agent-desk、mysql、qdrant，BM25 环境变量为 `KNOWLEDGE_RETRIEVAL_MODE=bm25`、`BM25_K1=1.2`、`BM25_B=0.75`。 |
| `go build ./cmd/server` | 通过。 |
| `go test ./...` | 通过。 |
| `go test ./internal/handlers/dashboard ./internal/services ./internal/ai/rag ./internal/ai/rag/bm25` | 通过。 |
| `cd web && corepack pnpm typecheck` | 通过。系统没有直接安装 `pnpm`，使用 Corepack 执行。 |
| `git diff --check` | 通过。 |

## 代码路径核验

- 客服知识调试入口为 `POST /api/dashboard/knowledge-retrieve/debug/search` 和 `POST /api/dashboard/knowledge-retrieve/debug/answer`，两者均先执行 `RequirePermission`。本轮没有可用登录态，因此未进行真实 HTTP 认证请求。
- `KNOWLEDGE_RETRIEVAL_MODE=bm25` 进入 lexical 检索，其他值进入向量检索。BM25 使用中文单字与重叠双字、英文大小写归一化，结果按分数排序。
- 前端 `highlightText` 使用 React 文本节点和 `<mark>`，关键词正则带 `giu`，可覆盖中文和英文大小写。前端类型检查通过。
- 反馈接口服务层使用事务内 `FirstOrCreate`，重复提交相同检索记录、用户、类型、原因和备注时复用已有记录。真实 HTTP 重复提交未执行，因为缺少登录态和运行数据库。

## 未完成与阻塞证据

- 本机没有 `agent-desk-bm25:local` 镜像，且当前没有可用登录态、模型 API 和初始化数据库，未启动完整 Compose 服务或执行真实客服问答。
- `docker-compose.bm25.yml` 必须与 `docker-compose.yml` 一起传给 Compose。单独执行失败是文件使用方式限制，未修改该覆盖文件。
- 真实模型不可用时，单元测试和静态路径验证只能覆盖 BM25、向量分支、排序、关键词高亮和反馈幂等实现，无法证明线上模型生成质量或 HTTP P95。

## 12 月 28 日隔离环境复测

在 e1ccd9f8 的应用源码上使用 Node 24.23.0，运行 `cd web && corepack pnpm build` 生成真实 Next.js 静态产物。`corepack pnpm typecheck`、根目录 `go test ./...` 和 FAQ Excel 导入导出服务测试通过。全仓 `corepack pnpm lint` 报告 86 个错误和 13061 个警告，扫描范围包含内嵌编辑器生成文件。

标准 Compose 构建复现 docker/dockerfile:1.7 元数据 not found。使用 BuildKit 内置 Dockerfile 解析器后进入基础镜像解析，golang:1.26-alpine 同样返回 not found；本地只有 1.24、1.25 镜像。测试使用 `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/bally28img/agent-desk ./cmd/server`，再通过 FROM scratch、COPY 和 ENTRYPOINT 打包静态二进制。使用 docker buildx build --load 导入后，Compose 以 --no-build --pull never 启动项目 bally28，使用独立网络和卷，MySQL 和 Qdrant 仅在项目网络可达。本机入口为 http://127.0.0.1:19385/ 。

通过认证 HTTP 创建专用知识库，在其 MySQL 表中插入 10000 条合成 FAQ。首次搜索从空内存索引加载全部语料并返回 SKU42 唯一命中，耗时 90.45 ms。之后串行发送 100 次 debug/search 请求，按顺序循环订单、退款、SKU42、发票和空命中词，以升序第 95 个值计算客户端 HTTP P95 为 16.52 ms。数据库修改答案后下一次检索命中新词。未测混合文档语料或异步重建按钮完成时间。

真实反馈 HTTP 请求对同一日志提交两次后数据库只有一条，匿名提交被拒。Playwright Chromium 登录后台，在知识库详情中打开调试面板查询“退款”，页面渲染 5 个 mark。未验证细粒度角色矩阵、标注集 Top3、真实向量模型质量和长期可用性。
## 标准 Compose 验收

官方镜像清单包含 golang:1.26-alpine。Docker Hub 在当前 BuildKit 网络返回 not found，DaoCloud 镜像源返回 linux/arm64 对应的清单。Dockerfile 支持可选 BASE_IMAGE_PREFIX。标准多阶段构建、MySQL、Qdrant 和应用启动全部成功，首页 HTTP 200，本机测试入口 http://127.0.0.1:19386/ 。

```sh
BASE_IMAGE_PREFIX=docker.m.daocloud.io/library/ BM25_PORT=19386 docker compose -p bally28standard -f docker-compose.yml -f docker-compose.bm25.yml up -d --build
```

本机额外指定 DOCKER_CONTEXT=kiri 和独立 DOCKER_CONFIG，复用当前 cli-plugins、contexts、buildx 目录，避免缺失 docker-credential-osxkeychain 影响公开镜像匿名获取。

通过后台重建 API 依次提交两个知识库，共 5000 条 FAQ 和 5000 篇 Markdown 文档。后台完成日志分别记录 69 ms 和 114 ms。从第一个 HTTP 请求到确认两个完成日志的总时长上界为 183.1 ms。跨库查询返回 10 个命中，包含两种来源。独立 FAQ 环境此前实测 100 次 HTTP 请求 P95 16.52 ms。

go test ./... 通过。兼容开关回归覆盖空值、vector、未知值和 bm25。Node 24 与 Corepack pnpm 构建和类型检查通过。基线 e3d4c10e 及当前分支在相同生成资源下均有 86 个 ESLint 错误，其中 78 个来自生成的编辑器文件。两个变更的前端文件单独执行 ESLint 通过。真实向量模型质量、标注集 Top3 提升和长期可用性仍待验证。
