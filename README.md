# Aegis AI Gateway (Go 语言实现)

参考 LiteLLM、Higress、APISIX AI、Kong AI Gateway 及 ParaView AI 网关等开源项目，使用 Go 语言重新构思的标准 AI 大模型网关。

## 核心功能（对齐 ParaView AI 网关 8 大能力）

| 功能模块 | 说明 |
|---------|------|
| **LLM 代理与统一接入** | OpenAI 兼容协议透传，适配 DeepSeek / 千问 / OpenAI / Ollama / vLLM 等多家供应商 |
| **多模型路由与策略调度** | 按成本、延迟、可用性、业务类型等策略智能路由与负载均衡 |
| **Token 计费与配额管理** | 按租户/Key/模型 × 输入/输出/总 Token × RPM/TPM 限流，准入预扣+响应后结算 |
| **Prompt 管理** | 模板统一维护、版本管理、变量配置与复用 |
| **数据隐私保护** | 输入输出内容脱敏，PII 识别，敏感信息过滤 |
| **安全防护与访问审计** | 事前预警、事中控制、事后追溯，完整审计链路 |
| **调用监控与运营分析** | TTFT/TPOT、请求量、成功率、成本归集全链路观测 |
| **AI 服务开放与应用接入** | 虚拟密钥、模型白名单、多租户隔离，统一 API 入口 |

## 项目结构

```
ai-gateway/
├── cmd/gateway/main.go            # 程序入口
├── internal/
│   ├── adapter/                   # 模型供应商适配层（OpenAI / Anthropic / Bedrock / Vertex / Ollama）
│   ├── auth/                      # 虚拟密钥鉴权（AI 服务开放与应用接入）
│   ├── audit/                     # 访问审计（安全防护与访问审计）
│   ├── billing/                   # Token 计费与账单归集（Token 计费与配额管理）
│   ├── breaker/                   # 熔断器（closed/open/half-open）
│   ├── concurrency/               # 模型并发控制（Redis 分布式计数）
│   ├── config/                    # 配置加载（YAML + Viper）
│   ├── guardrail/                 # 双向护栏（数据隐私保护）
│   ├── proxy/                     # 模型代理核心（请求生命周期编排，LLM 代理与统一接入）
│   ├── prompt/                    # Prompt 模板管理（版本/分类/变量/复用）
│   ├── ratelimit/                 # Redis Lua Token 级限流（预扣+结算）
│   ├── scheduler/                 # 智能调度器（多模型路由与策略调度）
│   └── semantic_cache/            # 语义缓存（Embedding 向量检索）
├── pkg/models/                    # 统一请求/响应/计费数据模型
├── pkg/observability/             # Prometheus + Langfuse 观测埋点（调用监控与运营分析）
├── web/                           # 管理后台（嵌入式 HTML 前端 + 指标端点）
├── configs/config.yaml            # 网关运行时配置
├── db/schema.sql                  # MySQL 建表语句（含 Prompt 模板表）
├── Dockerfile                     # 多阶段构建镜像
├── docker-compose.yml             # 一键部署
└── go.mod
```

## 快速启动

```bash
# 进入项目目录
cd ai-gateway

# 配置环境变量
cp .env.example .env
# 编辑 .env，填写相关密钥

# 构建并启动
docker-compose up -d --build

# 验证
curl http://localhost:8080/health
curl http://localhost:8080/v1/models

# 调用示例（业务方零改动）
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-dept-001" \
  -H "Content-Type: application/json" \
  -d '{"model":"enterprise-gpt-4o","messages":[{"role":"user","content":"你好"}]}'
```

## 核心端点

| 端点 | 说明 |
|------|------|
| `GET /health` | 健康检查 |
| `GET /v1/models` | 列出可用模型别名 |
| `POST /v1/chat/completions` | OpenAI 兼容聊天接口（主代理入口） |
| `POST /v1/chat/completions/stream` | SSE 流式聊天接口 |
| `GET /metrics` | Prometheus 指标（需开启 `enable_metrics`） |
| `GET /admin/` | 管理后台（需开启 `enable_admin`） |
| `GET /admin/models` | 模型管理 |
| `GET /admin/stats` | 系统统计 |
| `GET /admin/audit` | 审计日志 |

## 数据库

首次启动时，MySQL 会自动执行 `db/schema.sql` 创建所有表（租户、虚拟密钥、模型目录、路由规则、策略模板、账单、审计日志、Prompt 模板等）。

## 架构师视角

- **Go 语言数据面**：AI 网关核心负载是 I/O 密集型，Go 的 CSP 并发模型与原生 `net/http` 栈在高并发下的内存占用与上下文切换开销优于 Java/Python
- **控制面 + 数据面分离**：数据面无状态，所有共享状态落 Redis/MySQL/etcd，支持水平扩缩容
- **Token 严格预算**：准入时原子预扣 + 响应后结算，避免高并发超支
- **熔断器跨节点一致**：状态与计数器存储于 Redis，避免脑裂
- **模型别名隔离**：对外只暴露别名，底层供应商更换对业务透明
- **Prompt 管理**：模板版本管理、变量配置与复用，降低重复开发成本
- **Wasm 插件运行时**：原生支持自定义中间件热更换

## 运维成本

- 需维护组件：Go 网关（无状态，水平扩展）、Redis、MySQL、Langfuse、Prometheus
- 首期建议 Docker Compose 单机部署，后期按需拆分为微服务

## License

MIT