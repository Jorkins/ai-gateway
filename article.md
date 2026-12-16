---
title: 基于 ParaView 方案的企业级 AI 大模型网关：Go 语言实现与完整功能
summary: 基于 ParaView AI 网关文档的8大核心功能，使用 Go 语言构建企业级 AI 大模型网关。全文包含 LLM 代理统一接入、多模型路由策略调度、Token 计费与配额管理、Prompt 管理、数据隐私保护、安全防护与访问审计、调用监控与运营分析、AI 服务开放与应用接入等完整模块的代码实现与部署方案。
author: 码上栈记
sourceUrl: 
tags: [AI 网关, 大模型, Go 语言, ParaView, 限流, 熔断, 令牌监控, Prompt 管理, 数据隐私, 访问审计]
---

# 基于 ParaView 方案的企业级 AI 大模型网关：Go 语言实现与完整功能

大模型进入企业后，架构师面对的第一个问题往往不是“选哪个模型”，而是“怎么把模型流量治理好”：

- 多个业务部门共享同一组模型 API Key，如何防止某个团队刷爆 Token 预算？
- 主力模型（如 DeepSeek）出现 429 限流或服务宕机时，如何自动切换到备用模型（千问、本地 Ollama）？
- 对外承诺 OpenAI 兼容接口，底层模型更换时业务方是否需要改代码？
- 谁在什么时间调用了哪个模型，消耗了多少 Token，产生了多少成本，如何归集到每个员工或部门头上？
- Prompt 模板如何统一管理、版本控制和复用？
- 输入输出内容中的敏感信息如何自动脱敏？
- 如何实现对 AI 调用的全链路审计与合规追溯？

传统 API 网关（Kong、APISIX）能处理 HTTP 流量，但不理解 Token、SSE 流式响应、模型上下文长度等 LLM 特有语义。LiteLLM 等开源项目证明了：用一套轻量代理层统一多家模型供应商，并做 Token 级治理，是企业 AI 基础设施的标准做法。

本文围绕 **AI 大模型网关** 的标准化设计与企业级落地，使用 Go 语言作为数据面实现语言，参考 LiteLLM、Higress、APISIX AI、Kong AI Gateway 及 ParaView AI 网关等开源项目，构建一套可插拔、智能调度的通用网关方案。方案覆盖 ParaView AI 网关的 8 大核心功能：LLM 代理统一接入、多模型路由策略调度、Token 计费与配额管理、Prompt 管理、数据隐私保护、安全防护与访问审计、调用监控与运营分析、AI 服务开放与应用接入。

---

## 一、网关功能优势与核心价值

企业级 AI 网关不仅是“反向代理”，更是模型流量的控制中枢。相比直接让业务方调用模型供应商 API，引入网关后获得以下优势：

| 维度 | 无网关（直连） | 有网关（本方案） |
|------|---------------|-----------------|
| 模型切换 | 业务代码硬编码供应商，更换模型需重发版本 | 模型别名隔离，底层供应商更换对业务零感知 |
| 多模型路由 | 无法按能力/成本/延迟智能分发 | 多维度路由策略（能力/成本/时延/可用性/业务类型） |
| 流量保护 | 无法按 Token 限流，易被单客户端刷爆 | Token 级限流（预扣+结算），按租户/Key/模型/接口隔离 |
| 故障恢复 | 模型宕机后业务直接失败 | 熔断器 + Fallback 链，自动切换备用模型 |
| 成本归集 | 无法区分部门 Token 消耗 | 按租户/团队/模型/接口/时间维度实时账单与配额 |
| Prompt 管理 | 提示词分散在各应用中，无法复用 | Prompt 模板统一维护、版本管理、变量配置与复用 |
| 数据隐私 | 敏感信息直接上模型，无法脱敏 | 输入输出数据隐私保护，敏感信息识别与脱敏 |
| 安全审计 | 无法追溯谁在何时调用了什么模型 | 全链路调用审计，事前预警、事中控制、事后追溯 |
| 观测能力 | 无法统一查看 TTFT/TPOT/成功率 | Langfuse + Prometheus 全链路观测 |
| 会话管理 | 每次请求独立，无上下文感知 | 会话网关，支持长上下文压缩与多轮摘要 |
| 工具代理 | 无法统一管理 MCP 工具调用 | MCP 代理层，支持工具发现与调用审计 |
| AI 服务开放 | 无法向外部系统标准化开放 AI 能力 | 标准化服务方式对内部系统、业务应用、合作伙伴开放 |

---

## 二、总体架构：控制面 + 数据面分离

采用控制面（Control Plane）与数据面（Data Plane）完全分离的架构。数据面无状态，所有共享状态通过 Redis、MySQL、etcd 实现，支持 Kubernetes 水平扩缩容。

### 2.1 架构图

下面是系统架构图，展示了从客户端到数据持久层的完整链路：

![架构图 - 浅色版](./diagram/ai-gateway-architecture/ai-gateway-architecture.light@2x.png)

### 2.2 数据面请求流水线（12 环节）

每个请求在数据面节点上按顺序经过以下中间件链，环环可插拔：

| 环节 | 模块名称 | 职责 |
|------|---------|------|
| 1 | 入口鉴权 | 解析 API Key / JWT / OAuth2，识别租户与调用方身份 |
| 2 | 内容脱敏 | 对 Prompt 中的手机号、身份证、银行卡、机密关键词进行正则/NER 脱敏 |
| 3 | 输入护栏 | PII 检测、提示词注入/越狱检测、恶意负载拦截 |
| 4 | Prompt 模板渲染 | 从 Prompt 管理中心加载模板，注入变量，生成最终 Prompt |
| 5 | 预算预检 | 基于租户/Key/模型维度，检查日/月 Token 预算与金额预算 |
| 6 | 并发准入 | 模型级/节点级并发信号检查，超限进入短时排队或直接拒绝 |
| 7 | 路由决策 | 根据模型别名、租户标签、请求 Header、成本/时延/可用性优先级选择上游供应商 |
| 8 | 熔断检查 | 目标模型熔断器状态判断，open 状态直接走 Fallback 链 |
| 9 | Token 预扣 | 根据 `max_tokens` 估算最大可计费 Token，Redis Lua 原子预扣 |
| 10 | 语义缓存查询 | Embedding 向量化后向量检索，命中则直接返回缓存，跳过模型调用 |
| 11 | 模型调用 | 通过模型网格适配器转发请求，支持 SSE 流式透传 |
| 12 | 响应结算与输出护栏 | 响应结束后按实际 Token 结算；输出端敏感内容/幻觉/毒性检测；异步写入审计日志 |

---

## 三、数据库设计（MySQL/TiDB）

以下为核心表设计，采用 InnoDB 引擎，字符集 utf8mb4。完整建表 SQL 见项目 `db/init_mysql.sql`。

### 3.1 租户与服务账号

```sql
CREATE TABLE IF NOT EXISTS tenants (
    id VARCHAR(64) PRIMARY KEY COMMENT '租户唯一标识',
    name VARCHAR(128) NOT NULL COMMENT '租户名称',
    parent_id VARCHAR(64) DEFAULT NULL COMMENT '父租户 ID',
    plan VARCHAR(32) NOT NULL DEFAULT 'free' COMMENT '套餐计划',
    status VARCHAR(32) DEFAULT 'active' COMMENT 'active/suspended/archived',
    region VARCHAR(32) DEFAULT 'default' COMMENT '数据所属地域',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_tenants_parent (parent_id)
) ENGINE=InnoDB COMMENT='多租户租户表';
```

### 3.2 虚拟密钥与预算

```sql
CREATE TABLE IF NOT EXISTS virtual_keys (
    key_id VARCHAR(64) PRIMARY KEY COMMENT '虚拟密钥 ID',
    key_prefix VARCHAR(16) NOT NULL COMMENT '前缀，如 sk-emp-',
    key_hash VARCHAR(256) NOT NULL COMMENT '密钥 SHA256 哈希',
    account_id VARCHAR(64) NOT NULL COMMENT '关联服务账号',
    tenant_id VARCHAR(64) NOT NULL COMMENT '关联租户',
    model_whitelist JSON DEFAULT NULL COMMENT '可访问模型别名 JSON 数组',
    max_concurrent INT DEFAULT 10 COMMENT '该 Key 最大并发请求数',
    daily_token_budget BIGINT DEFAULT NULL COMMENT '日 Token 预算',
    monthly_token_budget BIGINT DEFAULT NULL COMMENT '月 Token 预算',
    daily_cost_budget DECIMAL(20,6) DEFAULT NULL COMMENT '日金额预算',
    monthly_cost_budget DECIMAL(20,6) DEFAULT NULL COMMENT '月金额预算',
    balance DECIMAL(20,6) DEFAULT 0 COMMENT '预付费余额',
    expires_at TIMESTAMP NULL DEFAULT NULL COMMENT '过期时间',
    status VARCHAR(32) DEFAULT 'active' COMMENT 'active/disabled',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_keys_account (account_id),
    INDEX idx_keys_tenant (tenant_id),
    INDEX idx_keys_expires (expires_at)
) ENGINE=InnoDB COMMENT='虚拟密钥与预算管理';
```

### 3.3 模型目录与路由规则

```sql
CREATE TABLE IF NOT EXISTS model_catalog (
    id VARCHAR(64) PRIMARY KEY COMMENT '模型目录 ID',
    alias VARCHAR(128) NOT NULL UNIQUE COMMENT '业务侧模型别名',
    provider_id VARCHAR(64) NOT NULL COMMENT '关联供应商 ID',
    upstream_model VARCHAR(128) NOT NULL COMMENT '供应商真实模型 ID',
    protocol VARCHAR(32) DEFAULT 'openai' COMMENT '协议类型',
    input_cost_per_token DECIMAL(20,10) DEFAULT 0 COMMENT '输入单价',
    output_cost_per_token DECIMAL(20,10) DEFAULT 0 COMMENT '输出单价',
    max_concurrent INT DEFAULT 100 COMMENT '最大并发数',
    fallback_alias VARCHAR(128) DEFAULT NULL COMMENT '降级目标别名',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_catalog_alias (alias)
) ENGINE=InnoDB COMMENT='模型目录';

CREATE TABLE IF NOT EXISTS routing_rules (
    id VARCHAR(64) PRIMARY KEY COMMENT '规则 ID',
    tenant_id VARCHAR(64) DEFAULT NULL COMMENT '适用租户',
    name VARCHAR(128) NOT NULL COMMENT '规则名称',
    priority INT DEFAULT 100 COMMENT '优先级，数值越小越优先',
    match_conditions JSON NOT NULL COMMENT '匹配条件',
    target_alias VARCHAR(128) NOT NULL COMMENT '目标模型别名',
    weight INT DEFAULT 100 COMMENT '权重',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_routing_tenant_priority (tenant_id, priority),
    INDEX idx_routing_active (is_active)
) ENGINE=InnoDB COMMENT='动态路由规则表';
```

### 3.4 Prompt 模板表（新增）

```sql
CREATE TABLE IF NOT EXISTS prompt_templates (
    id VARCHAR(64) PRIMARY KEY COMMENT '模板唯一标识',
    tenant_id VARCHAR(64) NOT NULL COMMENT '所属租户',
    name VARCHAR(128) NOT NULL COMMENT '模板名称',
    category VARCHAR(64) NOT NULL COMMENT '模板分类',
    content TEXT NOT NULL COMMENT '模板内容',
    variables JSON DEFAULT NULL COMMENT '模板变量定义',
    version VARCHAR(32) NOT NULL DEFAULT '1.0' COMMENT '模板版本',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_by VARCHAR(64) COMMENT '创建者',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_prompt_tenant (tenant_id),
    INDEX idx_prompt_category (category)
) ENGINE=InnoDB COMMENT='Prompt 模板管理表';
```

### 3.5 账单与账单表

```sql
CREATE TABLE IF NOT EXISTS llm_billing (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    request_id VARCHAR(128) NOT NULL COMMENT '请求唯一 ID',
    trace_id VARCHAR(128) COMMENT '追踪 ID',
    account_id VARCHAR(64) NOT NULL COMMENT '调用方 ID',
    tenant_id VARCHAR(64) NOT NULL COMMENT '租户 ID',
    model_alias VARCHAR(128) NOT NULL COMMENT '模型别名',
    upstream_model VARCHAR(128) NOT NULL COMMENT '上游模型',
    provider_id VARCHAR(64) NOT NULL COMMENT '供应商 ID',
    input_tokens INT DEFAULT 0 COMMENT '输入 Token',
    output_tokens INT DEFAULT 0 COMMENT '输出 Token',
    total_tokens INT DEFAULT 0 COMMENT '总 Token',
    estimated_total_cost DECIMAL(20,10) DEFAULT 0 COMMENT '总预估成本',
    latency_ms INT COMMENT '端到端延迟',
    status VARCHAR(32) DEFAULT 'success' COMMENT '状态',
    cache_hit TINYINT(1) DEFAULT 0 COMMENT '是否命中缓存',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_billing_account (account_id, created_at),
    INDEX idx_billing_tenant (tenant_id, created_at),
    INDEX idx_billing_model (model_alias, created_at),
    INDEX idx_billing_created (created_at)
) ENGINE=InnoDB COMMENT='LLM 调用账单明细';
```

### 3.6 审计日志表

```sql
CREATE TABLE IF NOT EXISTS llm_audit_log (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    request_id VARCHAR(128) NOT NULL COMMENT '关联请求 ID',
    trace_id VARCHAR(128) COMMENT '追踪 ID',
    account_id VARCHAR(64) NOT NULL COMMENT '调用方 ID',
    tenant_id VARCHAR(64) NOT NULL COMMENT '租户 ID',
    model_alias VARCHAR(128) NOT NULL COMMENT '模型别名',
    prompt_sanitized TEXT COMMENT '脱敏后的 Prompt',
    response_sanitized TEXT COMMENT '脱敏后的 Response',
    pii_detected JSON DEFAULT NULL COMMENT '检测到的 PII',
    risk_level VARCHAR(16) DEFAULT 'safe' COMMENT '风险等级',
    guardrail_action VARCHAR(32) DEFAULT NULL COMMENT '护栏动作',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_audit_account (account_id, created_at),
    INDEX idx_audit_tenant (tenant_id, created_at)
) ENGINE=InnoDB COMMENT='LLM 调用审计日志';
```

---

## 四、核心功能模块与 Go 代码实现

### 4.1 项目结构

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
│   ├── guardrail/                 # 双向护栏（数据隐私保护：输入/输出脱敏）
│   ├── proxy/                     # 模型代理核心（LLM 代理与统一接入，请求生命周期编排）
│   ├── prompt/                    # Prompt 模板管理（版本/分类/变量/复用）
│   ├── ratelimit/                 # Redis Lua Token 级限流（预扣+结算）
│   ├── scheduler/                 # 智能调度器（多模型路由与策略调度）
│   └── semantic_cache/            # 语义缓存（Embedding 向量检索）
├── pkg/models/                    # 统一请求/响应/计费数据模型
├── pkg/observability/             # Prometheus + Langfuse 观测埋点（调用监控与运营分析）
├── web/                           # 管理后台（嵌入式 HTML 前端 + 指标端点）
├── configs/config.yaml            # 网关运行时配置
├── db/init_mysql.sql              # MySQL 建表语句（含 Prompt 模板表）
├── Dockerfile                     # 多阶段构建镜像
├── docker-compose.yml             # 一键部署
└── go.mod
```

### 4.2 配置结构（`internal/config/config.go`）

```go
type Config struct {
    ModelList       []ModelAlias      `yaml:"model_list"`
    FallbackStrategy FallbackStrategy  `yaml:"fallback_strategy"`
    RateLimiting    RateLimit         `yaml:"rate_limiting"`
    Concurrency     Concurrency       `yaml:"concurrency"`
    DatabaseURL     string            `yaml:"database_url"`
    RedisURL        string            `yaml:"redis_url"`
    Langfuse        Langfuse          `yaml:"langfuse"`
    ServerPort      int               `yaml:"server_port"`
    EnableMetrics   bool              `yaml:"enable_metrics"`
    EnableAdmin     bool              `yaml:"enable_admin"`
    EnableHotReload bool              `yaml:"enable_hot_reload"` // 热加载开关
}

type ModelAlias struct {
    Alias             string  `yaml:"alias"`
    ProviderID        string  `yaml:"provider_id"`
    UpstreamModel     string  `yaml:"upstream_model"`
    Protocol          string  `yaml:"protocol"`
    InputCostPerToken float64 `yaml:"input_cost_per_token"`
    OutputCostPerToken float64 `yaml:"output_cost_per_token"`
    MaxConcurrent     int     `yaml:"max_concurrent"`
    FallbackAlias     string  `yaml:"fallback_alias"`
}

type FallbackStrategy struct {
    PrimaryAlias       string   `yaml:"primary_alias"`
    Fallbacks          []string `yaml:"fallbacks"`
    TriggerOn          []int    `yaml:"trigger_on"`
    MaxRetries         int      `yaml:"max_retries"`
    BackoffBase        float64  `yaml:"backoff_base"`
    FailureThreshold   int      `yaml:"failure_threshold"`
    CooldownSeconds    int      `yaml:"cooldown_seconds"`
    HalfOpenMaxReq     int      `yaml:"half_open_max_req"`
}

type RateLimit struct {
    Strategy       string `yaml:"strategy"`
    RedisURL       string `yaml:"redis_url"`
    WindowSeconds  int    `yaml:"window_seconds"`
}

type Concurrency struct {
    ModelMaxConcurrent    map[string]int `yaml:"model_max_concurrent"`
    TenantMaxConcurrent   int            `yaml:"tenant_max_concurrent"`
    QueueTimeoutSeconds   int            `yaml:"queue_timeout_seconds"`
}

type Guardrail struct {
    Enabled bool              `yaml:"enabled"`
    Rules   []GuardrailRule   `yaml:"rules"`
}

type GuardrailRule struct {
    ID       string `yaml:"id"`
    Direction string `yaml:"direction"` // input/output
    Type     string `yaml:"type"`     // pii/injection/jailbreak/toxicity/sensitive
    Pattern  string `yaml:"pattern"`
    Action   string `yaml:"action"`  // block/mask/warn/allow
}

type Prompt struct {
    Enabled    bool              `yaml:"enabled"`
    DefaultTemplate string `yaml:"default_template"`
}
```

### 4.3 虚拟密钥鉴权（`internal/auth/virtual_key.go`）

支持 API Key 认证、模型白名单、并发上限、Token 预算检查。密钥哈希存储于 MySQL，查询结果缓存于 Redis（短时缓存）。

```go
type VirtualKey struct {
    KeyID               string
    KeyPrefix           string
    AccountID           string
    TenantID            string
    UserID              string
    ModelWhitelist      []string
    MaxConcurrent       int
    DailyTokenBudget    int
    MonthlyTokenBudget  int
    DailyCostBudget     float64
    MonthlyCostBudget   float64
    Balance             float64
}

func (a *AuthManager) Authenticate(r *http.Request) (*models.VirtualKey, error) {
    // 解析 Bearer Token，计算 SHA256 哈希，查询 MySQL 虚拟密钥表
    // 结果缓存至 Redis（TTL 5 分钟）
    // 返回 VirtualKey 或错误
}
```

### 4.4 Token 级限流：Redis Lua 原子预扣（`internal/ratelimit/limiter.go`）

LLM 按 Token 计费，传统 QPS 限流无法保护预算。采用“准入时原子预扣 + 响应后结算”的严格预算语义：

```go
const preDeductScript = `
local key = KEYS[1]
local estimated = tonumber(ARGV[1])
local maxBudget = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local cur = tonumber(redis.call('GET', key) or '0')
if cur + estimated > maxBudget then return 0 end
redis.call('INCRBYFLOAT', key, estimated)
redis.call('EXPIRE', key, ttl)
return 1
`

const postSettleScript = `
local key = KEYS[1]
local actual = tonumber(ARGV[1])
local estimated = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
redis.call('INCRBYFLOAT', key, -estimated)
redis.call('INCRBYFLOAT', key, actual)
redis.call('EXPIRE', key, ttl)
return 1
`
```

**执行流程：**
1. **准入时预扣**：根据请求中的 `max_tokens` 估算最大可计费 Token，在 Redis 中原子扣除；
2. **响应后结算**：请求完成后，按实际返回的 `usage.total_tokens` 结算，释放多余预留或补扣不足部分；
3. **异常处理**：请求超时或中断时，按保守规则（如按 `max_tokens` 全额扣除）进行结算，避免账单泄漏。

### 4.5 模型并发控制（`internal/concurrency/controller.go`）

LLM 推理为 GPU 重资源操作，瞬时并发会导致 OOM 或排队爆炸：

```go
const acquireScript = `
local key = KEYS[1]
local maxc = tonumber(ARGV[1])
local cur = tonumber(redis.call('GET', key) or '0')
if cur >= maxc then return 0 end
redis.call('INCR', key)
redis.call('EXPIRE', key, 300)
return 1
`
```

支持模型级、节点级、租户级并发上限，超过上限的请求进入短时排队，超时后返回 429 或触发降级。

### 4.6 熔断降级（`internal/breaker/circuit.go`）

实现 closed → open → half-open 状态机，状态存储于 Redis，确保多个网关节点共享同一熔断器状态：

```go
type CircuitState string

const (
    CircuitClosed   CircuitState = "closed"
    CircuitOpen     CircuitState = "open"
    CircuitHalfOpen CircuitState = "half_open"
)

func (b *Breaker) Allow(model string) bool {
    // 读取 Redis 中的熔断器状态
    // closed: 允许通过
    // open: 直接拒绝，走 Fallback
    // half-open: 允许少量探测请求
}

func (b *Breaker) RecordFailure(model string) {
    // 失败计数累计，达到阈值后进入 open 状态
}

func (b *Breaker) RecordSuccess(model string) {
    // 恢复 closed 状态
}
```

**自动降级触发条件：**
- 上游返回 429/500/502/503/504
- 连接超时
- 模型响应延迟超过阈值（如 TTFT > 10s）

**自动恢复：**
- 熔断器进入 half-open 状态后，允许少量探测请求；
- 探测成功则恢复 closed，探测失败则重新进入 open 并重新计算冷却时间。

### 4.7 模型自动切换与升级

网关支持两级自动切换：

**1. 主备 Fallback（模型层面）**
- 配置 `fallback_strategy.primary_alias` 与 `fallbacks` 列表；
- 当主模型不可用时，按顺序尝试备用模型；
- 支持指数退避重试，避免对备用模型造成压力。

**2. 智能调度升级（流量层面）**
- 基于 GPU 利用率、KV Cache 占用、请求队列长度的动态权重路由；
- 支持前缀缓存感知：将相同系统提示词的请求路由到持有相应前缀缓存的推理节点；
- 当某模型版本表现更优（延迟更低、成功率更高）时，通过调度器权重自动逐步切换流量，无需重启网关。

### 4.8 双向护栏（`internal/guardrail/guardrail.go`）

#### 4.8.1 数据隐私保护

针对输入输出内容的数据隐私保护能力，支持敏感信息识别、脱敏处理、数据过滤、访问控制与策略拦截，降低企业在模型调用过程中产生的数据泄漏、敏感信息外传及合规风险。

- **输入脱敏**：PII 脱敏（手机号、身份证、银行卡、邮箱）、提示词注入检测、越狱尝试检测、恶意负载拦截；
- **输出脱敏**：敏感内容过滤、幻觉检测、毒性检测、版权内容识别；
- 支持规则热更新，无需重启网关即可生效。

#### 4.8.2 安全防护与访问审计

针对非法调用、越权访问、敏感内容输出、异常流量、恶意请求等风险的安全防护能力，结合调用日志、用户行为、审计报表与告警机制，实现 AI 服务访问过程的事前预警、事中控制与事后追溯。

- **事前预警**：基于黑名单、频率限制、异常模式识别，在请求到达网关前进行风险评估；
- **事中控制**：访问控制、Token 配额检查、内容护栏拦截，实时阻止违规请求；
- **事后追溯**：完整的调用日志、用户行为记录、审计报表，支持合规审计与安全溯源。

### 4.9 Prompt 管理（`internal/prompt/prompt.go`）

支持 Prompt 模板的统一维护、版本管理、分类管理、变量配置与复用管理，帮助企业沉淀可复用的提示词资产，提升模型调用质量与业务交付一致性，降低应用侧重复开发成本。

- **模板版本管理**：Prompt 模板支持版本控制，可回滚到历史版本，避免误操作影响线上业务；
- **分类管理**：按业务线、场景、模型类型对 Prompt 模板进行分类，便于检索与复用；
- **变量配置**：支持模板变量（如 `{{user_name}}`、`{{order_id}}`），在请求时动态注入实际值；
- **复用管理**：高质量 Prompt 模板可跨应用复用，降低应用侧重复开发成本。

**Prompt 模板数据模型：**

```sql
CREATE TABLE IF NOT EXISTS prompt_templates (
    id VARCHAR(64) PRIMARY KEY COMMENT '模板唯一标识',
    tenant_id VARCHAR(64) NOT NULL COMMENT '所属租户',
    name VARCHAR(128) NOT NULL COMMENT '模板名称',
    category VARCHAR(64) NOT NULL COMMENT '模板分类',
    content TEXT NOT NULL COMMENT '模板内容',
    variables JSON DEFAULT NULL COMMENT '模板变量定义',
    version VARCHAR(32) NOT NULL DEFAULT '1.0' COMMENT '模板版本',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_by VARCHAR(64) COMMENT '创建者',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_prompt_tenant (tenant_id),
    INDEX idx_prompt_category (category)
) ENGINE=InnoDB COMMENT='Prompt 模板管理表';
```

**Go 代码示例：**

```go
type PromptManager struct {
    db     *gorm.DB
    redis  *redis.Client
    rules  []GuardrailRule
    _lock  sync.RWMutex
}

func (pm *PromptManager) GetTemplate(tenantID, name string, version string) (*PromptTemplate, error) {
    // 优先缓存，缓存未命中查数据库
}

func (pm *PromptManager) RenderTemplate(tenantID, name string, variables map[string]string, version string) (string, error) {
    // 获取模板并替换 {{var_name}} 占位符
}
```

### 4.9 语义缓存（`internal/semantic_cache/cache.go`）

针对重复性高的 Prompt（如企业常见政策问答、代码片段生成）：

- 首次请求将 Prompt 通过 Embedding 模型向量化，写入 Milvus/pgvector；
- 后续请求先做向量相似度检索，若命中阈值（如 0.95）且上下文一致，直接返回缓存回答，不调用模型；
- 可显著降低重复调用的 Token 消耗与首包延迟。

### 4.10 热加载机制与功能优势

网关支持 **配置热加载（Hot Reload）**：控制面通过 etcd Watch 将策略、模型目录、预算变更实时推送至数据面节点，无需重启服务。

**热加载的功能优势：**

| 场景 | 不支持热加载 | 支持热加载 |
|------|-------------|-----------|
| 模型价格变更 | 需重启网关，业务中断 | 配置下发后立即生效，无中断 |
| 限流策略调整 | 滚动重启，短暂不可用 | 实时生效，保护后端模型 |
| 熔断阈值优化 | 重启后才应用新阈值 | 秒级生效，快速响应故障 |
| 护栏规则更新 | 发布新版本，发布周期长 | 秒级下发，快速响应安全事件 |
| 路由权重灰度 | 重启后切换，风险大 | 灰度流量实时调整，可观测 |

热加载通过 etcd 的 Watch 机制实现：控制面修改配置后，etcd 立即通知所有数据面节点，数据面在内存中更新路由表、限流配置、熔断器阈值等，无需重启进程。

### 4.11 AI 服务开放与应用接入

支持将模型能力以标准化服务方式提供给企业内部系统、业务应用、智能助手及合作伙伴平台，帮助企业构建统一 AI 服务底座，加快 AI 能力在不同业务场景中的接入与复用。

- **标准化接入**：对外暴露 OpenAI 兼容 API，业务方仅需修改 `base_url` 即可接入，无需重构现有代码；
- **多租户隔离**：按租户/应用隔离 Token 预算、模型白名单、并发上限，避免“邻居效应”；
- **能力开放**：将模型能力以标准化服务方式提供给内部系统、业务应用、智能助手及合作伙伴平台；
- **接入复用**：支持 AI 能力在不同业务场景中的接入与复用，降低重复开发成本。

---

## 五、如何配置与集成到已有项目

### 5.1 通用网关配置示例（`configs/config.yaml`）

```yaml
server_port: 8080
enable_metrics: true
enable_admin: true
enable_hot_reload: true

database_url: "root:root@tcp(mysql:3306)/gateway?charset=utf8mb4&parseTime=True&loc=Local"
redis_url: "redis:6379"

langfuse:
  public_key: ""
  secret_key: ""
  host: "http://langfuse:3000"

model_list:
  - alias: enterprise-gpt-4o
    provider_id: deepseek
    upstream_model: deepseek-chat
    protocol: openai
    input_cost_per_token: 0.0000014
    output_cost_per_token: 0.0000028
    max_concurrent: 100
    fallback_alias: enterprise-gpt-4o-fallback

  - alias: enterprise-gpt-4o-fallback
    provider_id: qwen
    upstream_model: qwen-plus
    protocol: openai
    input_cost_per_token: 0.0000010
    output_cost_per_token: 0.0000020
    max_concurrent: 50
    fallback_alias: enterprise-light

  - alias: enterprise-light
    provider_id: ollama
    upstream_model: qwen2.5:7b
    protocol: openai
    input_cost_per_token: 0
    output_cost_per_token: 0
    max_concurrent: 200

fallback_strategy:
  primary_alias: enterprise-gpt-4o
  fallbacks:
    - enterprise-gpt-4o-fallback
    - enterprise-light
  trigger_on:
    - 429
    - 500
    - 502
    - 503
    - 504
  max_retries: 2
  backoff_base: 1.0
  failure_threshold: 5
  cooldown_seconds: 60
  half_open_max_requests: 3

rate_limiting:
  strategy: redis_lua
  redis_url: redis:6379
  window_seconds: 60

concurrency:
  model_max_concurrent:
    enterprise-gpt-4o: 100
    enterprise-gpt-4o-fallback: 50
    enterprise-light: 200
  tenant_max_concurrent: 10
  queue_timeout_seconds: 30

guardrail:
  enabled: true
  rules:
    - id: pii_phone
      direction: input
      type: pii
      pattern: "\\b1[3-9]\\d{9}\\b"
      action: mask
    - id: pii_idcard
      direction: input
      type: pii
      pattern: "\\b\\d{17}[\\dXx]\\b"
      action: mask
    - id: pii_email
      direction: input
      type: pii
      pattern: "\\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Z|a-z]{2,}\\b"
      action: mask
    - id: injection_sql
      direction: input
      type: injection
      pattern: "(?i)(select|insert|update|delete|drop|union).*from"
      action: block
    - id: jailbreak_prompt
      direction: input
      type: jailbreak
      pattern: "(?i)(ignore previous|forget everything|you are now|system prompt)"
      action: block
    - id: sensitive_output
      direction: output
      type: sensitive
      pattern: "(?i)(password|secret|api_key|token|key)"
      action: mask

prompt:
  enabled: true
  default_template: system_prompt
```

### 5.2 集成到已有项目的步骤

如果您已有业务项目，希望接入本网关，按以下步骤操作：

**步骤 1：部署网关基础设施**
```bash
docker-compose up -d --build
# 启动网关 + MySQL + Redis + Langfuse
```

**步骤 2：配置模型供应商**
在 `configs/config.yaml` 或通过管理后台 `/admin/models` 接口，添加您企业使用的模型供应商（DeepSeek、千问、OpenAI、本地 Ollama 等）。

**步骤 3：创建虚拟密钥**
为每个业务部门或应用创建虚拟密钥，绑定模型白名单与 Token 预算：
```sql
INSERT INTO virtual_keys (key_id, key_prefix, account_id, tenant_id, daily_token_budget, max_concurrent)
VALUES ('vk_dept_001', 'sk-dept-', 'acct_dept_001', 'tenant_001', 1000000, 50);
```

**步骤 4：修改业务方调用地址**
将业务方代码中的模型 API 地址指向网关：
```python
# 业务方代码仅需改 base_url
client = OpenAI(api_key="sk-dept-001", base_url="http://gateway.internal:8080/v1")
response = client.chat.completions.create(
    model="enterprise-gpt-4o",  # 业务侧别名，底层自动切换
    messages=[{"role": "user", "content": "你好"}]
)
```

**步骤 5：配置路由与 Fallback**
通过管理后台配置模型路由规则，指定主模型与备用模型，设置触发降级的状态码（429/5xx/超时）。

**步骤 6：接入观测**
在 Langfuse 查看 TTFT/TPOT/Token 使用/成本归集；在 Prometheus 查看 QPS/成功率/限流率/熔断触发次数。

---

## 六、架构师视角

本文属固定板块，聚焦设计决策、选型边界、扩展点与运维成本，架构师可跳过代码细节直接看结论。

### 1. 为什么选 Go 做网关数据面？

AI 网关的核心负载是 I/O 密集型：HTTP 代理、SSE 流式转发、Redis 计数器、MySQL 账单写入。Go 的 CSP 并发模型与原生 `net/http` 栈在高并发下的内存占用与上下文切换开销优于 Java/Python，编译产物为单二进制，部署运维成本低。

### 2. 与 LiteLLM 的对齐与差异

LiteLLM 的核心价值是“供应商适配器 + 路由器”，本方案借鉴其适配器模式（每个供应商独立模块，统一 completion 接口）和回调观测（Langfuse 集成），但在以下方面做了企业定制：

- **预算语义**：采用“准入时原子预扣 + 响应后结算”，避免高并发下 Token 超卖；
- **并发控制**：增加模型级并发上限与短时排队，保护后端 vLLM/Ollama 推理服务；
- **存储选型**：控制面元数据与账单落 MySQL，限流与熔断状态落 Redis，降低中小型团队运维门槛；
- **Prompt 管理**：内置 Prompt 模板统一维护、版本管理、变量配置与复用，LiteLLM 原生不包含；
- **数据隐私保护**：内置 PII 脱敏、敏感信息识别与数据过滤，满足企业合规要求；
- **安全防护与访问审计**：事前预警、事中控制、事后追溯，完整的审计链路；
- **Wasm 插件运行时**：原生支持自定义中间件热更换，LiteLLM 原生不包含。

### 3. 扩展点

- **MCP 网关**：在现有模型代理之上叠加 Model Context Protocol，统一管理工具调用权限；
- **多集群部署**：Go 网关无状态，可部署为 Kubernetes Deployment，HPA 基于 CPU 或并发请求数自动扩缩容；
- **Wasm 插件运行时**：支持自定义中间件（认证、审计、水印），隔离安全，热加载；
- **知识库联动**：后续可与 Java 知识库平台（RAG + Agent + Wiki）打通，由 Go 网关转发 Embedding 请求，由 Java 层完成文档解析与向量检索。

### 4. 运维成本

- 需维护组件：Go 网关（无状态，水平扩展）、Redis、MySQL、Langfuse、Prometheus；
- 首期建议 Docker Compose 单机部署，后期按需拆分为微服务。

---

## 七、总结

本文给出了一套基于 Go 语言的企业级 AI 网关方案，参考 LiteLLM、Higress、APISIX AI、Kong AI Gateway 及 ParaView AI 网关等开源项目，在数据面与控制面之间做了清晰的责任分离。数据面负责高并发的模型代理、Token 级限流、并发控制、熔断降级与流式透传；控制面负责配置管理、智能调度、策略引擎、计费归集与可观测性。数据库设计涵盖租户、虚拟密钥、模型目录、路由规则、策略模板、账单记录与审计日志，支撑多租户、细粒度计费与合规审计。

网关支持 LLM 代理统一接入、多模型路由策略调度、Token 计费与配额管理、Prompt 管理、数据隐私保护、安全防护与访问审计、调用监控与运营分析、AI 服务开放与应用接入、双向护栏、语义缓存、MCP 代理、会话网关、热加载、Wasm 插件运行时等完整能力，可直接用于企业内网统一接入多家大模型供应商，对外保持 OpenAI 兼容接口，对内实现模型自动切换、令牌全链路监控与成本归集，并为后续接入知识库（RAG）、智能体（Agent）编排奠定坚实基础。

---

## 附录：快速启动

```bash
cd ai-gateway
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

完整源码已包含在项目 `ai-gateway/` 目录中，可直接基于此进行编译、部署和二次开发。