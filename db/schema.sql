-- AI 网关 MySQL 数据库 Schema
CREATE DATABASE IF NOT EXISTS ai_gateway CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE ai_gateway;

-- 租户表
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

-- 服务账号表
CREATE TABLE IF NOT EXISTS service_accounts (
    id VARCHAR(64) PRIMARY KEY COMMENT '服务账号 ID',
    tenant_id VARCHAR(64) NOT NULL COMMENT '归属租户',
    name VARCHAR(128) NOT NULL COMMENT '账号名称',
    type VARCHAR(32) NOT NULL COMMENT 'user/system/machine',
    status VARCHAR(32) DEFAULT 'active' COMMENT 'active/disabled/deleted',
    created_by VARCHAR(64) COMMENT '创建者',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_accounts_tenant (tenant_id),
    INDEX idx_accounts_type (type)
) ENGINE=InnoDB COMMENT='服务账号表';

-- 虚拟密钥表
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
    last_used_at TIMESTAMP NULL DEFAULT NULL COMMENT '最后使用时间',
    status VARCHAR(32) DEFAULT 'active' COMMENT 'active/disabled',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_keys_account (account_id),
    INDEX idx_keys_tenant (tenant_id),
    INDEX idx_keys_expires (expires_at)
) ENGINE=InnoDB COMMENT='虚拟密钥与预算管理';

-- 模型供应商表
CREATE TABLE IF NOT EXISTS model_providers (
    id VARCHAR(64) PRIMARY KEY COMMENT '供应商 ID',
    name VARCHAR(128) NOT NULL COMMENT '供应商名称',
    base_url TEXT NOT NULL COMMENT '上游 API 基础地址',
    auth_type VARCHAR(32) DEFAULT 'bearer' COMMENT '认证类型',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB COMMENT='模型供应商信息';

-- 模型目录表
CREATE TABLE IF NOT EXISTS model_catalog (
    id VARCHAR(64) PRIMARY KEY COMMENT '模型目录 ID',
    alias VARCHAR(128) NOT NULL UNIQUE COMMENT '业务侧模型别名',
    provider_id VARCHAR(64) NOT NULL COMMENT '关联供应商 ID',
    upstream_model VARCHAR(128) NOT NULL COMMENT '供应商真实模型 ID',
    protocol VARCHAR(32) DEFAULT 'openai' COMMENT '协议类型',
    version VARCHAR(32) COMMENT '模型版本',
    context_window INT DEFAULT 4096 COMMENT '上下文窗口大小',
    supports_streaming TINYINT(1) DEFAULT 1 COMMENT '是否支持流式',
    supports_tools TINYINT(1) DEFAULT 0 COMMENT '是否支持工具调用',
    supports_multimodal TINYINT(1) DEFAULT 0 COMMENT '是否支持多模态',
    input_cost_per_token DECIMAL(20,10) DEFAULT 0 COMMENT '输入单价',
    output_cost_per_token DECIMAL(20,10) DEFAULT 0 COMMENT '输出单价',
    max_concurrent INT DEFAULT 100 COMMENT '最大并发数',
    fallback_alias VARCHAR(128) DEFAULT NULL COMMENT '降级目标别名',
    tags JSON DEFAULT NULL COMMENT '能力标签',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_catalog_provider (provider_id),
    INDEX idx_catalog_alias (alias),
    FOREIGN KEY (provider_id) REFERENCES model_providers(id)
) ENGINE=InnoDB COMMENT='模型目录与供应商映射';

-- 路由规则表
CREATE TABLE IF NOT EXISTS routing_rules (
    id VARCHAR(64) PRIMARY KEY COMMENT '规则 ID',
    tenant_id VARCHAR(64) DEFAULT NULL COMMENT '适用租户',
    name VARCHAR(128) NOT NULL COMMENT '规则名称',
    priority INT DEFAULT 100 COMMENT '优先级',
    match_conditions JSON NOT NULL COMMENT '匹配条件',
    target_alias VARCHAR(128) NOT NULL COMMENT '目标模型别名',
    weight INT DEFAULT 100 COMMENT '权重',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_routing_tenant_priority (tenant_id, priority),
    INDEX idx_routing_active (is_active)
) ENGINE=InnoDB COMMENT='动态路由规则表';

-- 策略模板表
CREATE TABLE IF NOT EXISTS policy_templates (
    id VARCHAR(64) PRIMARY KEY COMMENT '策略 ID',
    name VARCHAR(128) NOT NULL COMMENT '策略名称',
    type VARCHAR(32) NOT NULL COMMENT 'ratelimit/circuit_breaker/retry/cache/guardrail/budget',
    config JSON NOT NULL COMMENT '策略参数 JSON',
    scope VARCHAR(32) DEFAULT 'global' COMMENT '作用域',
    target_id VARCHAR(64) DEFAULT NULL COMMENT '作用对象 ID',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_policies_type (type),
    INDEX idx_policies_scope (scope, target_id)
) ENGINE=InnoDB COMMENT='流量治理策略模板';

-- LLM 账单表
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
    estimated_input_cost DECIMAL(20,10) DEFAULT 0 COMMENT '输入预估成本',
    estimated_output_cost DECIMAL(20,10) DEFAULT 0 COMMENT '输出预估成本',
    estimated_total_cost DECIMAL(20,10) DEFAULT 0 COMMENT '总预估成本',
    actual_cost DECIMAL(20,10) DEFAULT NULL COMMENT '实际结算成本',
    latency_ms INT COMMENT '端到端延迟',
    ttft_ms INT COMMENT '首 Token 时间',
    status VARCHAR(32) DEFAULT 'success' COMMENT '状态',
    cache_hit TINYINT(1) DEFAULT 0 COMMENT '是否命中缓存',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_billing_account (account_id, created_at),
    INDEX idx_billing_tenant (tenant_id, created_at),
    INDEX idx_billing_model (model_alias, created_at),
    INDEX idx_billing_created (created_at)
) ENGINE=InnoDB COMMENT='LLM 调用账单明细';

-- 会话表
CREATE TABLE IF NOT EXISTS sessions (
    id VARCHAR(64) PRIMARY KEY COMMENT '会话 ID',
    account_id VARCHAR(64) NOT NULL COMMENT '所属账号',
    tenant_id VARCHAR(64) NOT NULL COMMENT '所属租户',
    model_alias VARCHAR(128) NOT NULL COMMENT '默认模型',
    context_window_used INT DEFAULT 0 COMMENT '已用上下文窗口',
    context_window_limit INT DEFAULT 4096 COMMENT '上下文窗口上限',
    summary TEXT DEFAULT NULL COMMENT '历史对话摘要',
    status VARCHAR(32) DEFAULT 'active' COMMENT 'active/archived/expired',
    last_activity_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_sessions_account (account_id, last_activity_at)
) ENGINE=InnoDB COMMENT='会话状态表';

-- 会话消息表
CREATE TABLE IF NOT EXISTS session_messages (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL COMMENT '关联会话',
    role VARCHAR(16) NOT NULL COMMENT 'user/assistant/system/tool',
    content TEXT NOT NULL COMMENT '消息内容',
    token_count INT DEFAULT 0 COMMENT 'Token 数',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_messages_session (session_id, created_at)
) ENGINE=InnoDB COMMENT='会话消息历史表';

-- 响应缓存索引表
CREATE TABLE IF NOT EXISTS response_cache_index (
    id VARCHAR(64) PRIMARY KEY COMMENT '缓存条目 ID',
    request_hash VARCHAR(128) NOT NULL UNIQUE COMMENT '请求哈希',
    semantic_vector_id VARCHAR(128) DEFAULT NULL COMMENT '语义向量 ID',
    model_alias VARCHAR(128) NOT NULL COMMENT '模型别名',
    tenant_id VARCHAR(64) NOT NULL COMMENT '租户 ID',
    response_preview TEXT COMMENT '响应预览',
    hit_count INT DEFAULT 0 COMMENT '命中次数',
    last_hit_at TIMESTAMP NULL DEFAULT NULL COMMENT '最后命中时间',
    ttl_seconds INT DEFAULT 3600 COMMENT '过期时间',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_cache_hash (request_hash),
    INDEX idx_cache_tenant (tenant_id, created_at)
) ENGINE=InnoDB COMMENT='响应缓存索引表';

-- 护栏规则表
CREATE TABLE IF NOT EXISTS guardrail_rules (
    id VARCHAR(64) PRIMARY KEY COMMENT '规则 ID',
    name VARCHAR(128) NOT NULL COMMENT '规则名称',
    direction VARCHAR(16) NOT NULL COMMENT 'input/output',
    type VARCHAR(32) NOT NULL COMMENT 'pii/injection/jailbreak/toxicity/sensitive',
    pattern JSON DEFAULT NULL COMMENT '匹配模式',
    action VARCHAR(32) NOT NULL COMMENT 'block/mask/warn/allow',
    scope VARCHAR(32) DEFAULT 'global' COMMENT '作用域',
    target_id VARCHAR(64) DEFAULT NULL COMMENT '作用对象 ID',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_guardrail_direction (direction, type),
    INDEX idx_guardrail_scope (scope, target_id)
) ENGINE=InnoDB COMMENT='双向护栏规则表';

-- MCP 服务器表
CREATE TABLE IF NOT EXISTS mcp_servers (
    id VARCHAR(64) PRIMARY KEY COMMENT 'MCP Server ID',
    name VARCHAR(128) NOT NULL COMMENT '服务器名称',
    endpoint VARCHAR(512) NOT NULL COMMENT '端点地址',
    auth_type VARCHAR(32) DEFAULT 'none' COMMENT '认证类型',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB COMMENT='MCP 服务器注册表';

-- MCP 工具表
CREATE TABLE IF NOT EXISTS mcp_tools (
    id VARCHAR(64) PRIMARY KEY COMMENT '工具 ID',
    mcp_server_id VARCHAR(64) NOT NULL COMMENT '所属 MCP Server',
    name VARCHAR(128) NOT NULL COMMENT '工具名称',
    description TEXT COMMENT '工具描述',
    input_schema JSON NOT NULL COMMENT '输入参数 Schema',
    output_schema JSON DEFAULT NULL COMMENT '输出参数 Schema',
    is_active TINYINT(1) DEFAULT 1 COMMENT '是否启用',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_tools_server (mcp_server_id),
    FOREIGN KEY (mcp_server_id) REFERENCES mcp_servers(id)
) ENGINE=InnoDB COMMENT='MCP 工具注册表';

-- 审计日志表
CREATE TABLE IF NOT EXISTS llm_audit_log (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    request_id VARCHAR(128) NOT NULL COMMENT '关联请求 ID',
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

-- 插入示例数据
INSERT IGNORE INTO model_providers (id, name, base_url, auth_type, is_active) VALUES
    ('openai', 'OpenAI', 'https://api.openai.com/v1', 'bearer', 1),
    ('deepseek', 'DeepSeek', 'https://api.deepseek.com/v1', 'bearer', 1),
    ('qwen', '千问 (阿里云)', 'https://dashscope.aliyuncs.com/compatible-mode/v1', 'bearer', 1),
    ('ollama', '本地 Ollama', 'http://ollama:11434', 'bearer', 1);

INSERT IGNORE INTO model_catalog (id, alias, provider_id, upstream_model, protocol, input_cost_per_token, output_cost_per_token, max_concurrent, fallback_alias, is_active) VALUES
    ('mc_1', 'enterprise-gpt-4o', 'openai', 'gpt-4o', 'openai', 0.000005, 0.000015, 100, 'enterprise-gpt-4o-fallback', 1),
    ('mc_2', 'enterprise-gpt-4o-fallback', 'qwen', 'qwen-plus', 'openai', 0.000001, 0.000002, 50, 'enterprise-light', 1),
    ('mc_3', 'enterprise-light', 'ollama', 'qwen2.5:7b', 'openai', 0, 0, 200, NULL, 1);

-- Prompt 模板管理表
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

-- 插入示例 Prompt 模板
INSERT IGNORE INTO prompt_templates (id, tenant_id, name, category, content, variables, version, is_active, created_by) VALUES
    ('pt_1', 'tenant_001', '代码审查助手', '研发', '你是一名资深代码审查工程师，请对以下代码进行审查，指出潜在的bug、安全漏洞和性能问题：\n\n代码内容：{{code_content}}\n\n编程语言：{{language}}', '["code_content", "language"]', '1.0', 1, 'admin'),
    ('pt_2', 'tenant_001', '营销文案生成', '市场', '请为以下产品撰写一段营销文案，要求语言生动、突出卖点：\n\n产品名称：{{product_name}}\n产品特点：{{product_features}}\n目标受众：{{target_audience}}', '["product_name", "product_features", "target_audience"]', '1.0', 1, 'admin');
