SHELL := /bin/zsh
GO ?= /usr/local/go/bin/go
NODE ?= node
PYTHON ?= python3
GOCTL ?= /opt/homebrew/bin/goctl
STYLE := go_zero

DATABASES := trade_merchant trade_channel trade_ledger trade_payin trade_payout trade_risk trade_notify trade_im trade_analytics trade_ops

.PHONY: help tidy test test-web vet fmt build-all build-admin-api run-admin-api gen-model gen-all-models gen-rpc up down

help:
	@echo "trade_go 常用命令："
	@echo "  make tidy                     # 整理 go.mod / go.sum"
	@echo "  make test                     # 运行全仓 Go 测试（含竞态检测）"
	@echo "  make test-web                 # 运行前端单元测试"
	@echo "  make vet                      # 运行 go vet 静态检查"
	@echo "  make build-all                # 编译 admin_api 与首批 RPC 服务到 bin/"
	@echo "  make run-admin-api            # 本地启动 admin_api (127.0.0.1:18090)"
	@echo "  make gen-model DB=trade_payin # 使用 goctl 为指定库生成 Model (自动转换 DECIMAL)"
	@echo "  make gen-all-models           # 使用 goctl 为全部 9 个库生成 Model"
	@echo "  make gen-rpc SVC=merchant     # 使用 goctl 根据 proto 生成指定 RPC 服务"
	@echo "  make up / make down           # 启动/停止本地中间件 (Redis / Kafka / Etcd)"

tidy:
	$(GO) mod tidy

test:
	GO="$(GO)" $(PYTHON) test/run_go_tests.py -race -count=1 ./...

test-web:
	$(NODE) --test test/web/admin/*.test.mjs

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

build-all: build-admin-api
	@mkdir -p bin
	$(GO) build -o bin/gateway ./app/gateway
	$(GO) build -o bin/portal ./app/portal
	$(GO) build -o bin/webhook ./app/webhook
	$(GO) build -o bin/merchant_rpc ./app/merchant/rpc
	$(GO) build -o bin/channel_rpc ./app/channel/rpc
	$(GO) build -o bin/channel_job ./app/channel/job
	$(GO) build -o bin/ledger_rpc ./app/ledger/rpc
	$(GO) build -o bin/payin_rpc ./app/payin/rpc
	$(GO) build -o bin/payout_rpc ./app/payout/rpc
	$(GO) build -o bin/risk_rpc ./app/risk/rpc
	$(GO) build -o bin/notify_rpc ./app/notify/rpc
	$(GO) build -o bin/im_rpc ./app/im/rpc
	$(GO) build -o bin/analytics_rpc ./app/analytics/rpc
	$(GO) build -o bin/ops_rpc ./app/ops/rpc

build-admin-api:
	@mkdir -p bin
	$(GO) build -o bin/admin_api ./app/admin_api

run-admin-api:
	$(GO) run ./app/admin_api -f app/admin_api/etc/admin_api.yaml

gen-rpc:
	@if [ -z "$(SVC)" ]; then echo "请指定 SVC，例如: make gen-rpc SVC=merchant"; exit 1; fi
	@PATH="/opt/homebrew/bin:/usr/local/go/bin:$$HOME/go/bin:$$PATH" \
		$(GOCTL) rpc protoc app/$(SVC)/rpc/$(SVC).proto \
		--go_out=app/$(SVC)/rpc \
		--go-grpc_out=app/$(SVC)/rpc \
		--zrpc_out=app/$(SVC)/rpc \
		--style $(STYLE)

# 按库名映射到 app/<domain>/model 目录，并自动将 DECIMAL 映射的 float64 替换为 shopspring/decimal.Decimal
gen-model:
	@if [ -z "$(DB)" ]; then echo "请指定 DB，例如: make gen-model DB=trade_merchant"; exit 1; fi
	@domain=$$(echo "$(DB)" | sed 's/^trade_//'); \
	echo "Generating go-zero models for $(DB) -> app/$$domain/model"; \
	mkdir -p app/$$domain/model; \
	$(GOCTL) model mysql ddl --src ./sql/$(DB).sql --dir ./app/$$domain/model --cache --style $(STYLE); \
	$(GO) run ./scripts/fix_decimal_models.go ./app/$$domain/model

gen-all-models:
	@for db in $(DATABASES); do \
		$(MAKE) gen-model DB=$$db || exit 1; \
	done

up:
	docker compose -f deploy/docker-compose.yaml up -d

down:
	docker compose -f deploy/docker-compose.yaml down
