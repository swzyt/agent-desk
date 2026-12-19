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
