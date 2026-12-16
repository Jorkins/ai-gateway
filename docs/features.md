# 核心功能详解

本文档详细描述企业级 AI 大模型网关的 8 大核心功能模块。

---

## 1. 模型代理与统一接入

**目标：** 以 OpenAI 兼容协议统一接入多家模型供应商，业务方无需关心底层差异。

### 设计要点

- **统一协议层：** 所有请求转换为 OpenAI Chat Completions 格式，响应也统一为 OpenAI 格式
- **适配器模式：** 每家供应商实现一个 Adapter（`gateway_ext/adapter/`），负责协议转换、参数映射、错误归一化
- **模型别名：** 通过 `model_alias` 表将业务模型名（如 `enterprise-gpt-4o`）映射到供应商真实模型名

### 支持的供应商

| 供应商 | 模型示例 | 协议 |
|--------|---------|------|
| DeepSeek | deepseek-chat | OpenAI 兼容 |
| 阿里千问 | qwen-plus, qwen-max | OpenAI 兼容 |
| OpenAI | gpt-4o, gpt-4-turbo | 原生 |
| Ollama / vLLM | qwen2.5:7b, llama3 | OpenAI 兼容 |
| Anthropic | claude-3-sonnet | 需 Adapter 转换 |

### 代码入口

```python
# gateway_ext/adapter/registry.py — 供应商注册与发现
# gateway_ext/adapter/openai.py   — OpenAI 兼容适配器
# gateway_ext/main.py             — FastAPI 路由入口
```

---

## 2. 多模型路由与策略调度

**目标：** 根据成本、延迟、可用性等多维度智能选择最优模型。

### 路由策略

| 策略 | 说明 | 适用场景 |
|------|------|---------|
| 轮询 (Round-Robin) | 均匀分配请求 | 默认策略 |
| 成本优先 | 选择单价最低的可用模型 | 成本敏感场景 |
| 延迟优先 | 选择 P99 延迟最低的模型 | 实时性要求高 |
| 权重路由 | 按配置权重分配 | 灰度发布、A/B 测试 |
| Fallback 链 | 主模型失败时自动降级 | 高可用要求 |

### Fallback 机制

```
请求 → 主模型 (deepseek-chat)
         ├─ 成功 → 返回
         └─ 失败 (429/5xx/Timeout) → 备用模型 (qwen-plus)
                                      ├─ 成功 → 返回
                                      └─ 失败 → 备用模型 (gpt-4o)
```

**代码入口：** `gateway_ext/fallback.py`

---

## 3. Token 计费与配额管理

**目标：** 精确到 Token 级别的计费与限流，防止成本失控。

### 限流维度

- **租户级 (Tenant)：** 按企业/部门限制 TPM（Tokens Per Minute）
- **密钥级 (Key)：** 按虚拟密钥限制调用频率和 Token 用量
- **模型级 (Model)：** 按模型限制并发数和 TPM

### Redis Lua 原子预扣

```lua
-- 核心逻辑：预扣 → 请求 → 结算
-- 1. 预扣：检查余额并预扣 estimated_tokens
-- 2. 请求：转发到模型供应商
-- 3. 结算：用实际 usage 回补差额
```

**优势：** 预扣防止超卖，结算保证精确，Lua 脚本保证原子性。

### 计费公式

```
费用 = input_tokens × input_price + output_tokens × output_price
```

价格存储在 `model_provider` 表，支持按模型、按供应商配置。

**代码入口：** `gateway_ext/rate_limit.py`, `gateway_ext/billing.py`

---

## 4. Prompt 管理

**目标：** Prompt 模板统一维护、版本管理、变量配置与复用。

### 功能特性

- **模板创建：** 支持变量占位符 `{{variable}}`，运行时注入
- **版本管理：** 每次修改生成新版本，支持回滚
- **分类管理：** 按业务场景分类（客服、翻译、代码生成等）
- **权限控制：** 模板归属租户，跨租户隔离

### 数据库表

```sql
CREATE TABLE prompt_templates (
    id          BIGINT PRIMARY KEY,
    name        VARCHAR(128) NOT NULL,
    category    VARCHAR(64),
    content     TEXT NOT NULL,
    version     INT DEFAULT 1,
    variables   JSON,          -- 变量定义
    tenant_id   VARCHAR(64),
    created_at  TIMESTAMP
);
```

**代码入口：** `gateway_ext/prompt.py`

---

## 5. 数据隐私保护

**目标：** 输入输出内容脱敏，PII 识别，敏感信息过滤。

### 双向护栏（Guardrail）

```
用户输入 → [输入护栏] → 模型 → [输出护栏] → 返回用户
              │                      │
              ├─ PII 脱敏            ├─ 敏感信息过滤
              ├─ 注入检测            ├─ 幻觉检测
              └─ 越狱检测            └─ 内容合规
```

### 检测能力

| 类型 | 检测项 | 处理方式 |
|------|--------|---------|
| PII | 手机号、身份证、银行卡、邮箱 | 脱敏替换为 `***` |
| 注入 | Prompt Injection、Jailbreak | 拦截并告警 |
| 输出 | 敏感词、违规内容 | 过滤或替换 |
| 幻觉 | 事实性错误 | 标记置信度 |

**代码入口：** `gateway_ext/guardrail.py`

---

## 6. 安全防护与访问审计

**目标：** 事前预警、事中控制、事后追溯，完整的安全审计链路。

### 三层防护

1. **事前（鉴权）：** 虚拟密钥校验、IP 白名单、租户隔离
2. **事中（控制）：** 限流、并发控制、熔断降级
3. **事后（审计）：** 全量请求日志、操作审计、异常告警

### 审计日志字段

```sql
CREATE TABLE llm_audit_log (
    id            BIGINT PRIMARY KEY,
    tenant_id     VARCHAR(64),
    virtual_key   VARCHAR(128),
    model         VARCHAR(128),
    prompt_tokens INT,
    completion_tokens INT,
    latency_ms    INT,
    status        VARCHAR(16),    -- success / failed / blocked
    ip_address    VARCHAR(64),
    user_agent    VARCHAR(256),
    created_at    TIMESTAMP
);
```

**代码入口：** `gateway_ext/auth.py`, `gateway_ext/audit.py`

---

## 7. 调用监控与运营分析

**目标：** Langfuse + Prometheus 全链路观测，掌握模型调用的每一个细节。

### 监控指标

| 指标 | 说明 | 工具 |
|------|------|------|
| TTFT | 首 Token 延迟 | Langfuse |
| TPOT | 每 Token 生成时间 | Langfuse |
| QPS | 每秒请求数 | Prometheus |
| 错误率 | 4xx/5xx 比例 | Prometheus |
| Token 用量 | 按租户/模型统计 | Langfuse + 自建 |
| 成本 | 按租户/模型/时间统计 | 自建 |

### Langfuse 集成

- **Trace：** 每次请求生成完整链路追踪
- **Span：** 记录各阶段耗时（鉴权、限流、模型调用、后处理）
- **成本归集：** 自动计算每次调用的 Token 成本

**代码入口：** `gateway_ext/langfuse_integration.py`

---

## 8. AI 服务开放与应用接入

**目标：** 通过虚拟密钥和多租户隔离，安全地向内部/外部应用开放 AI 能力。

### 虚拟密钥体系

```
真实 API Key（供应商）
    └── 虚拟密钥（租户 A）── sk-dept-001
    └── 虚拟密钥（租户 B）── sk-dept-002
```

- **隔离：** 每个租户独立的虚拟密钥，互不可见
- **配额：** 每个虚拟密钥独立的限流和计费
- **撤销：** 实时生效，无需重启服务

### 多租户架构

| 层级 | 隔离方式 |
|------|---------|
| 数据层 | tenant_id 字段隔离 |
| 缓存层 | Key 前缀隔离 |
| 配置层 | 租户级配置覆盖 |
| 计费层 | 独立账单和配额 |

**代码入口：** `gateway_ext/auth.py`, `gateway_ext/admin.py`

---

## 附加功能

### 模型并发控制

- Redis 分布式并发计数器
- 按模型限制最大并发数
- 超限请求排队等待或快速失败

### 熔断降级

```
Closed（正常）→ 错误率超阈值 → Open（熔断）
Open → 超时后 → Half-Open（半开）
Half-Open → 探测成功 → Closed（恢复）
Half-Open → 探测失败 → Open（继续熔断）
```

**代码入口：** `gateway_ext/concurrency.py`, `gateway_ext/circuit_breaker.py`
