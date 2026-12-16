# 企业级 AI 大模型网关 - 文档

基于 LiteLLM、Higress、APISIX AI、Kong AI Gateway 等开源项目理念，使用 Python 语言构建的企业级大模型网关。

## 目录

| 文档 | 说明 |
|------|------|
| [核心功能详解](./features.md) | 8 大核心功能模块的详细设计与实现说明 |
| [架构设计](./architecture.md) | 控制面 + 数据面架构、数据流、部署拓扑 |
| [API 参考](./api.md) | OpenAI 兼容接口、管理接口 |
| [部署指南](./deployment.md) | Docker Compose 一键部署、配置说明 |

## 快速开始

```bash
# 克隆仓库
git clone https://github.com/Jorkins/ai-gateway-python.git
cd ai-gateway-python

# 启动服务
docker-compose up -d --build

# 验证
curl http://localhost:8080/health
```

## 核心特性一览

- **模型代理与统一接入** — OpenAI 兼容协议透传，适配 DeepSeek、千问、OpenAI、Ollama、vLLM 等多家供应商
- **多模型路由与策略调度** — 按成本、延迟、可用性多维度路由，支持主备 Fallback
- **Token 计费与配额管理** — Redis Lua 原子预扣 + 响应后结算，多维度限流
- **Prompt 管理** — 模板统一维护、版本管理、变量配置与复用
- **数据隐私保护** — 输入输出内容脱敏，PII 识别，敏感信息过滤
- **安全防护与访问审计** — 事前预警、事中控制、事后追溯
- **调用监控与运营分析** — Langfuse + Prometheus 全链路观测
- **AI 服务开放与应用接入** — 虚拟密钥、多租户隔离、OpenAI 兼容接口
