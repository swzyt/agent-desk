# Agent 问答外部搜索技术方案

本方案描述拟实现的行为。现有 OrganizationMember 提供组织角色，AIAgent.TeamIDs 表示转人工候选组。需要为外部搜索单独建立受控的 Agent 归属关联，旧数据默认关闭，由管理员绑定组织、可选团队与负责人。组织或团队归属不可由聊天请求指定。

## 配置与授权

管理接口置于 /api/dashboard 下，由 handler 验证当前身份。全局策略与归属变更限平台管理员，租户策略允许当前组织有效 OWNER，Agent 策略允许对应负责人。服务端在写事务内重新检查归属和策略版本，同时写审计事件。配置只包含 provider 标识和权重，凭据由服务进程环境提供。每次发起搜索前读取已提交策略，因此下一次请求即能看到关闭操作。

external_search.enabled 默认为 false。以字段为单位依次从 Agent、团队、组织、全局取值，显式 false、空列表和零额度均有独立含义。租户强制关闭先于继承，用户和场景限制取交集，blocked_domains 优先于 allowed_domains。max_queries_per_response 在同一回答中跨工具调用共享。budget.daily 与 budget.monthly 使用单一币种和整数微单位，组织和 Agent 各自执行上限。

## 执行与外发

在问答或知识检索工具已完成内部检索后触发，普通对话、后台索引和通用 MCP 搜索均不触发。只发送可公开的关键词，无法确认可公开时跳过。不得发送内部命中、聊天历史、附件或身份信息。provider 适配器使用固定 HTTPS 端点、禁止重定向、响应体大小限制与整体截止时间。按权重无放回选择，剩余时间及额度允许时尝试下一家。

内部答案单独保留，外部仅追加标题、经校验的 HTTPS URL 和限长纯文本摘要。使用域名白名单和来源等级排序，稳定去重；对同一事实的互斥结论标注分歧，缺乏证据时标为待核实。禁止将外部摘要拼入系统指令。

## 计费与故障

每次 provider 请求前，以唯一尝试 ID 在同一事务内依固定顺序对租户日、租户月、Agent 日、Agent 月执行有条件的额度预占。任一更新失败整笔回滚。每次故障切换单独预占。按调用或查询单价计费；按 token 定价的适配器需有可执行的 token 上界。成功后按实际量结算。发送后超时或崩溃进入待核账状态，保留预占，使用相同尝试 ID 幂等结算。UTC 日期决定周期，跨日结算引用原预占周期。

阈值跨越与记账同事务产生唯一告警事件，通知失败可重试。调用审计保留组织、Agent、provider、时间、费用、状态和稳定错误码，不保存查询原文或密钥。超时、网络权限、全部失败和额度耗尽分别记录原因，向用户追加本地化短提示并返回内部答案。

## 验收安排

用独立 Compose 项目、临时数据库卷及动态宿主端口运行服务。分别在 SQLite 和 MySQL 下验证并发上限、四个周期原子回滚、重复结算以及周期边界。两个可控 provider 测试加权选择、首家失败切换和双失败。用真实公开查询检查实际供应商的鉴权和返回格式，独立记录是否产生费用。比较两种语言的成功附录和降级结果，核查强制关闭、越权写入、不同 Agent 并行查询、策略生效延迟、敏感输入零出站及日志脱敏。验收报告分别列出实测、模拟及未验证项目。

## 已执行的适配器验证

本机运行 `go test ./internal/pkg/externalsearch` 通过。以下命令将同一测试编译为 Linux 二进制并在独立容器运行，HTTP 模拟服务仅绑定容器回环接口，宿主不发布端口。

```sh
build_dir=$(mktemp -d)
GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') CGO_ENABLED=0 \
  go test -c -o "$build_dir/provider.test" ./internal/pkg/externalsearch
docker run --rm --network none \
  --mount "type=bind,source=$build_dir/provider.test,target=/test,readonly" \
  --entrypoint /test mysql:8.4 -test.v
```

TestDecode、TestProviderHTTP/brave 和 TestProviderHTTP/google 通过。TestLiveProvider 跳过。真实环境中 Brave 需要 EXTERNAL_SEARCH_BRAVE_KEY，Google 需要 EXTERNAL_SEARCH_GOOGLE_KEY 和 EXTERNAL_SEARCH_GOOGLE_ENGINE。授权密钥由服务端运行环境注入，以下命令各发送一次公开关键词查询。

```sh
EXTERNAL_SEARCH_LIVE_PROVIDER=brave go test -count=1 -run '^TestLiveProvider$' ./internal/pkg/externalsearch
EXTERNAL_SEARCH_LIVE_PROVIDER=google go test -count=1 -run '^TestLiveProvider$' ./internal/pkg/externalsearch
```

## 第二阶段实现与验证边界

## Docker 端到端证据（2026-12-19）

提交 `6993b646` 的 HTTP 测试使用可控回环搜索服务和本地 OpenAI 兼容服务，覆盖配置入库、Agent 发布快照、客户会话、HTTP `/api/message/send`、异步 Agent 回复、内部答案与外部来源拼接、消息列表溯源。

```sh
touch web/out/.gitkeep
go test ./internal/bootstrap -run TestExternalSearchHTTPAnswer -count=1
```

结果为 PASS。`web/out/.gitkeep` 仅为本地临时 embed 占位文件，未提交，真实前端导出仍需 `cd web && pnpm build`。

MySQL 8.4 并发预算测试使用隔离容器，验证 32 个并发请求中 8 个成功、24 个额度耗尽、8 次 provider 调用、四条日/月使用量记录各达到 16，审计事件同步记录：

```sh
docker run -d --rm --name croaker-search-mysql -e MYSQL_ROOT_PASSWORD=rootpass -e MYSQL_DATABASE=croaker -e MYSQL_USER=test -e MYSQL_PASSWORD=testpass -p 13306:3306 mysql:8.4
EXTERNAL_SEARCH_TEST_MYSQL_DSN='test:testpass@tcp(127.0.0.1:13306)/croaker?parseTime=true' go test ./internal/services -run TestExternalSearchMySQLConcurrentAnswers -count=1
docker rm -f croaker-search-mysql
```

结果为 PASS。以上均为模拟 provider 结果，未接触真实供应商凭据。真实验证命令为 `EXTERNAL_SEARCH_LIVE_PROVIDER=brave go test -count=1 -run '^TestLiveProvider$' ./internal/pkg/externalsearch`，当前凭据缺失，未执行。
已接入 Agent Loop 的知识检索后追加入口、全局到租户/团队/Agent 的策略解析、用户与场景筛选、HTTPS 域名白名单和黑名单、加权随机故障切换、日月预算条件更新、80% 阈值事件、策略版本更新和修改审计。服务端入口为 dashboard Agent 路由下的 POST /external_search，仅认证用户可调用。模型启动迁移注册了策略、使用量和事件表。

`go test ./internal/ai/application/runtime ./internal/pkg/externalsearch ./internal/handlers/dashboard ./internal/repositories ./internal/models` 通过。完整 `go test ./internal/...` 受现有 web/embed.go 缺少 web/out 构建产物阻塞，需先执行前端导出或完整 Task build。真实供应商未验证，模拟 HTTP 适配器测试通过。问答入口尚未有带数据库和 provider 的完整 Docker 测试，当前实现需要后续审查配置字段在实际 Agent 组织归属模型中的接线。
