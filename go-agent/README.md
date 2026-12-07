# Go Agent

一个 Go 命令行 Agent。模型接入使用 `net/http` 和 `encoding/json`，通过 OpenAI 兼容的 Chat Completions 接口进行工具调用。

## 运行

需要 Go 1.25 或更新版本。进入 `go-agent` 后编辑 `config.yaml`。如果文件还未创建，运行 `cp config.example.yaml config.yaml`。`config.yaml` 已加入 Git 忽略规则。

```yaml
base_url: "https://api.openai.com/v1"
api_key: ""
model: "gpt-4.1-mini"
```

`base_url` 填服务的 API 基址，程序会拼接 `/chat/completions`。留空时使用 `https://api.openai.com/v1`。使用 OpenAI 官方服务时需要填写 `api_key`，无需认证的兼容服务可以留空。

`model` 填服务商提供的、支持 Chat Completions 工具调用的模型 ID。

程序从启动时的当前目录读取 `config.yaml`。`base_url` 和 `api_key` 均为空或配置文件缺失时，读取 `OPENAI_BASE_URL` 和 `OPENAI_API_KEY`。`model` 为空时，读取 `OPENAI_MODEL`。

```bash
cd go-agent

workdir="$(mktemp -d)"
printf '状态：待办\n' > "$workdir/task.txt"
go run . -workspace "$workdir" -trace '读取 task.txt，把“待办”改为“完成”，再读一遍确认结果。'
cat "$workdir/task.txt"
```

`-workspace` 默认为当前目录。文件读取结果会作为工具消息发送给配置的模型。`-max-steps` 限制执行或续跑一轮时发起的模型请求次数，默认 12 次。`-trace` 会把各步的工具名和执行结果状态输出到 stderr。

## 多轮会话和中断恢复

用 `-session` 指定本地会话文件。省略任务时进入交互模式，每行输入开启一轮，按 Ctrl+D 结束输入。也可以每次传一个任务，用同一个会话文件继续追问。

```bash
go run . -workspace "$workdir" -session ./session.json
go run . -workspace "$workdir" -session ./session.json '刚才改了什么？'
go run . -workspace "$workdir" -session ./session.json -resume
```

`-resume` 用于续跑未完成的一轮。恢复时使用原会话的工作目录，也无需重新输入任务。会话一次只允许一个进程打开，保存的历史可能包含工具读到的文件内容。

Agent 会保存已完成的工具结果。恢复时，所有缺少结果的调用都按原 `tool_call_id` 补上 `{"error":"aborted"}`，包括同一批里尚未开始的调用。补齐后的结果会先写入会话历史，再交给模型。`aborted` 表示调用的结果没有保存，实际效果可能已经发生。模型可以发起新的调用检查状态，再决定下一步。

## ReAct 循环

1. 将任务、对话历史和工具定义发给模型。
2. 如果模型返回 `tool_calls`，先保留该条 assistant 消息，再按顺序执行其中的工具。
3. 用相应的 `tool_call_id` 关联每个工具结果。成功和失败都写回历史，供模型下一步使用。
4. 模型返回没有工具调用的文字时，将其作为最终答案。如果先达到步数上限，程序报错并退出。

| 工具 | 参数 | 行为 |
| --- | --- | --- |
| `read_file` | `path` | 读取工作目录内的 UTF-8 文本文件，返回完整内容。 |
| `edit_file` | `path`、`old_text`、`new_text` | 精确替换唯一匹配的文本。`old_text` 为空时可新建文件或填充空文件，父目录须已存在。 |

工具使用工作目录相对路径，每个文件上限为 64 KiB。编辑采用整文件替换，匹配失败或有多处匹配时文件不会被改动。
模型配置只能手动编辑，文件工具无法读取或修改 `config.yaml`。

## 接入工具

每个 `tool` 提供名称、描述、JSON Schema 和一个 `func(context.Context, json.RawMessage) (string, error)` 执行函数。执行函数负责解析和校验参数。返回的文字或错误会作为工具消息发给模型。

定义好 `myTool` 后，在 `main.go` 使用 `newToolRegistry(append(fileTools(root), myTool)...)` 注册。注册表使用同一份注册信息生成模型请求并按名称分派调用。

## 代码入口

| 文件 | 内容 |
| --- | --- |
| `main.go` | 解析命令行参数，启动单轮、交互会话或恢复运行。 |
| `model.go` | 定义 API 消息和工具调用结构，发送请求并解析响应。 |
| `agent.go` | 执行 ReAct 循环，推进对话和工具调用。 |
| `session.go` | 读取和原子保存会话、对话历史和待处理的工具批次。 |
| `tool_registry.go` | 构建工具定义列表，按名称分派工具调用。 |
| `tools.go` | 定义文件工具，执行文本文件读取和编辑。 |

在本目录执行 `go test ./...` 可离线验证模型请求、工具结果回传、文件编辑和会话恢复。
