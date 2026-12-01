---
name: chinese-comments
description: >-
  Write, audit, and maintain concise, idiomatic Chinese comments across Go source files
  (package docs, exported symbols, struct fields, business invariants, and unit tests)
  without altering behavior or touching generated code. Use this skill whenever writing
  new Go code, refactoring core logic, or when the user asks to add or improve Chinese
  comments.
---

# Go 中文注释编写规范与工作流

本 Skill 用于为 Go 项目（尤其是支付/收单类微服务仓库）编写清晰、克制、符合 GoDoc 习惯的中文注释，并确保在补充注释过程中零逻辑回归、不污染自动生成文件。

## 1. 适用范围与排除红线

- **必须覆盖的手写代码**：
  - 公共基础库（`pkg/`）
  - 入口与服务编排（`main.go`、`config/`、`svc/`、`handler/`、`routes.go`）
  - 领域核心逻辑与外部适配器（`logic/`、`adapter/`）
  - 工具脚本与测试代码（`scripts/`、`test/`）
- **严禁改动自动生成文件**：
  - 跳过 `*_gen.go`、`*.pb.go`、`*_server.go`
  - 跳过文件头部包含 `Code generated ... DO NOT EDIT.` 的任何文件

## 2. 中文注释编写规范

1. **包级注释（Package Doc）**
   - 每个包在核心入口文件顶部编写一次 `// Package <pkg> ...`，用 1~2 句话说明该包的职责边界与核心约束（同包其余文件不重复写包注释）。
2. **导出符号注释（符合 GoDoc 习惯）**
   - 所有导出的 `type`、`func`、`const`、`var` 注释均以符号名开头，例如：
     - `// NewVerifier 创建网关验签器实例，并对密钥切片做深拷贝以防外部篡改。`
     - `// StandardStatus 将各上游渠道异构的返回码与状态统一映射为平台标准状态。`
   - 优先写清楚**契约边界**（入参约束、返回值含义、失败错误码、并发安全性、幂等性）。
3. **结构体字段与枚举常量**
   - 重要配置项、状态码常量、协议头与模型字段使用简短的行尾注释，标明单位、枚举含义与默认值，例如：
     - `MaxClockSkewSeconds int64 // 允许的最大时钟偏移秒数（默认 60s）`
     - `StatusPending int8 = 1 // 待投递`
4. **关键业务逻辑：写“为什么（Why）”，不复述代码字面**
   - 避免无信息量的翻译式注释（如 `// 如果 err 不为 nil 返回 err`）。
   - 重点在关键分支处标注**架构约束、资金安全铁律与并发控制原因**，例如：
     - 金额与费率禁止浮点，统一使用 `decimal.Decimal`
     - 上游超时/5xx 必须映射为 `UNKNOWN`，严禁判为 `FINAL_FAIL` 触发误退回
     - 乐观锁 CAS 条件、事务性 Outbox 落盘点、脱敏与验签先后顺序
5. **单元测试注释**
   - 在每个 `TestXxx` 函数上方用 1~2 句中文概括测试覆盖的业务场景与核心不变量。
6. **排版细节**
   - 中文与英文/数字之间保留合理空格（如 `HMAC-SHA256 签名`、`默认 60 秒`），保持简洁统一。

## 3. 标准执行步骤

1. **盘点目标文件**：定位待处理的手写 `.go` 文件，显式过滤掉 `*_gen.go`、`*.pb.go`、`*_server.go` 及 `DO NOT EDIT` 生成文件。
2. **先读后改、零行为变更**：完整阅读目标文件后再编辑，只增改注释，不顺手修改函数签名、错误文案或业务逻辑。
3. **分批提交编辑**：按模块（如 `pkg/` -> 边缘服务 -> 领域 RPC -> `test/`）批量补充，避免遗漏。
4. **强制回归验证**：编辑完成后必须运行验证命令确认无语法错误、无 `vet` 告警、测试与编译全绿。

## 4. 验证清单

- 在 `trade_go` 或具备同类 `Makefile` 的仓库中执行：
  ```bash
  make test && make vet && make build-all
  ```
- 在通用 Go 仓库中执行：
  ```bash
  go test -race ./... && go vet ./...
  ```
- 确认 `git diff` 中：
  - 未修改任何自动生成文件；
  - 仅包含注释改动，无意外逻辑变更。
