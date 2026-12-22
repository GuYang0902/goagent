# goagent

一个用 Go 标准库从零实现的最小 **ReAct Agent** 骨架：推理 → 调用工具 → 观察结果 → 再推理，直到给出最终答案。不依赖任何第三方库，可直接对接任意 OpenAI 兼容的模型服务。

适合用来从代码层面理解 Agent 内核（LLM 流式交互、Tool Calling、ReAct 循环），也适合作为自研 Agent 框架的起点。

## 特性

- **零第三方依赖**：仅用 Go 标准库，协议细节全部可见，离线可编译。
- **OpenAI 兼容流式客户端**：解析 SSE `data:` 帧，按 `index` 累积分片到达的 `tool_calls` 与参数，实时回调文本增量。
- **清晰的最小内核**：`Model` 接口 + `tool.Registry` 注册表，`context` 贯穿取消与超时，依赖接口而非具体实现，易于注入假对象测试。
- **可运行的测试**：表驱动 + 命名子测试、`httptest` 模拟 HTTP、两轮 ReAct 端到端集成测试。
- **工具错误回填**：工具执行失败时把错误信息回填给模型，让模型自行纠正，而不是直接中断循环。

## 目录结构

```text
.
├── cmd/agent/
│   └── main.go                    # 命令行入口，环境变量配置
├── internal/
│   ├── agent/
│   │   ├── loop.go                # ReAct 核心循环、Model 接口、Option
│   │   ├── loop_test.go           # 循环单元测试
│   │   └── integration_test.go    # httptest 两轮 ReAct 端到端测试
│   ├── llm/
│   │   ├── client.go              # OpenAI 兼容 SSE 流式客户端
│   │   └── client_test.go         # 解析与 HTTP 客户端测试
│   └── tool/
│       ├── registry.go            # 工具注册表与 JSON Schema 转换
│       ├── calc.go                # 示例工具：四则运算计算器
│       └── registry_test.go       # 注册表与工具处理器测试
├── .github/workflows/go.yml       # CI：gofmt / vet / build / test -race -cover
├── .env.example                   # 环境变量模板
├── go.mod
└── Makefile
```

## 快速开始

### 环境要求

- Go 1.25 或更高版本

### 配置

复制配置模板并填入自己的 API Key：

```bash
cp .env.example .env
```

本程序在启动时读取环境变量（不会自动加载 `.env` 文件，请自行 source 或设置）：

| 环境变量 | 必填 | 默认值 | 说明 |
|---|---|---|---|
| `OPENAI_API_KEY` | 是 | 空 | 模型服务 API Key |
| `OPENAI_BASE_URL` | 否 | `https://api.openai.com/v1` | OpenAI 兼容接口前缀，不含 `/chat/completions` |
| `OPENAI_MODEL` | 否 | `gpt-4o-mini` | 模型名称 |

**Linux / macOS**：

```bash
export OPENAI_API_KEY="sk-..."
export OPENAI_BASE_URL="https://api.openai.com/v1"
export OPENAI_MODEL="gpt-4o-mini"
```

**Windows CMD**：

```bat
set OPENAI_API_KEY=sk-...
set OPENAI_BASE_URL=https://api.openai.com/v1
set OPENAI_MODEL=gpt-4o-mini
```

**Windows PowerShell**：

```powershell
$env:OPENAI_API_KEY = "sk-..."
$env:OPENAI_BASE_URL = "https://api.openai.com/v1"
$env:OPENAI_MODEL = "gpt-4o-mini"
```

> 安全提示：`.env` 已在 `.gitignore` 中，切勿把真实 Key 提交到仓库。

### 运行

```bash
go run ./cmd/agent "12 乘以 7 等于多少？"
```

不带参数运行时会执行默认示例问题。文本增量会实时打印，循环结束后输出 `--- final answer ---`。

### 接入其他 OpenAI 兼容服务

只需替换 `OPENAI_BASE_URL` 和 `OPENAI_MODEL`（模型名以服务商当前文档为准）：

| 服务商 | `OPENAI_BASE_URL` 示例 | `OPENAI_MODEL` 示例 |
|---|---|---|
| OpenAI | `https://api.openai.com/v1` | `gpt-4o-mini` |
| DeepSeek | `https://api.deepseek.com/v1` | `deepseek-chat` |
| 智谱 AI | `https://open.bigmodel.cn/api/paas/v4` | `glm-4-flash` |
| SiliconFlow | `https://api.siliconflow.cn/v1` | `Qwen/Qwen2.5-7B-Instruct` |

## ReAct 循环如何工作

```text
用户提问
   ↓
调用模型 Chat()（携带 messages 与 tools 定义）
   ↓
有 tool_calls？ ── 否 ──→ 返回最终答案
   ↓ 是
执行工具 Registry.Invoke()
   ↓
把工具结果以 role=tool 回填 messages
   ↓
回到调用模型（最多 maxTurns 轮）
```

核心实现见 `internal/agent/loop.go`：

- `Run` 每轮开始时先检查 `ctx.Err()`，保证取消/超时能及时退出。
- 模型返回无 `tool_calls` 即视为最终答案；超过 `WithMaxTurns` 轮返回 `ErrMaxTurns`。
- `llm.Client.Chat` 始终以 `stream: true` 请求，工具调用参数按 `index` 分片拼接，避免 JSON 截断导致解析失败。

## 自定义工具

实现 `tool.Tool` 并注册到 `Registry` 即可，模型会通过 JSON Schema 自动获知工具定义：

```go
tools := tool.NewRegistry()
err := tools.Register(tool.Tool{
    Name:        "echo",
    Description: "Echo back the given text",
    Parameters: json.RawMessage(`{
        "type": "object",
        "properties": {"text": {"type": "string"}},
        "required": ["text"]
    }`),
    Handler: func(ctx context.Context, args json.RawMessage) (string, error) {
        var in struct{ Text string `json:"text"` }
        if err := json.Unmarshal(args, &in); err != nil {
            return "", err
        }
        return in.Text, nil
    },
})
```

默认已注册 `calculator` 工具（见 `internal/tool/calc.go`），支持加减乘除。若希望其他项目通过 `go get` 引用本仓库，需要将 `go.mod` 中的 `module goagent` 改为完整模块路径 `github.com/GuYang0902/goagent` 并同步更新 `internal` 包的 import 路径。

## 测试与质量检查

```bash
gofmt -s -l .          # 格式化检查（无输出即通过）
go vet ./...           # 静态检查
go build ./...         # 编译
go test ./...          # 全部测试
go test -cover ./...   # 覆盖率
go test -race ./...    # 竞态检测（需 C 编译器，Windows 需 mingw-w64）
```

也可使用 `make build` / `make test` / `make vet` / `make cover` / `make fmt`。

实测覆盖率（本机 Go 1.27.5）：`agent` 100%、`llm` 90.3%、`tool` 94.4%。CI 在 Linux 环境下执行 `go test -race -cover ./...`。

## 后续扩展方向

| 层次 | 可扩展内容 |
|---|---|
| 状态与恢复 | checkpoint 持久化、断点续跑、人工审批中断（interrupt / HITL） |
| 工具与协议 | 接入 MCP 工具、工具权限确认、沙箱执行 |
| 记忆与知识 | 会话历史管理、RAG 检索、上下文压缩 |
| 多 Agent | supervisor / handoff / sequential / parallel 协作模式 |
| 工程底座 | OpenTelemetry 链路追踪、评估集、结构化日志、并发工具调用 |

## License

[MIT](LICENSE)
