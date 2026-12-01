# `test/` 测试目录规范

全仓所有单元测试与集成测试统一收口在 `test/` 目录下，业务源码目录（`app/`、`pkg/`）中不散落 `*_test.go` 文件（由 CI 自动校验）。

## 目录结构

```text
test/
├── pkg/            # pkg/* 公共基础库黑盒单元测试
├── app/            # 各业务服务与插件单元测试（按服务名分目录）
└── integration/    # 跨服务/MySQL/Redis 集成测试（建议使用 //go:build integration）
```

## 常用运行命令

```bash
# 运行全部单元测试（带竞态检测）
make test

# 运行单个测试包
/usr/local/go/bin/go test -race -v ./test/pkg/money
/usr/local/go/bin/go test -race -v ./test/app/admin_api
```
