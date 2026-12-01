# syntax=docker/dockerfile:1.7
# 通用多阶段镜像：通过 --build-arg SERVICE_PATH=./app/<svc> 构建全仓任意服务
# 示例：docker build --build-arg SERVICE_PATH=./app/admin_api -t trade-admin-api:latest .

FROM golang:1.25.8-alpine AS builder

ARG SERVICE_PATH=./app/admin_api
ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/app ${SERVICE_PATH}

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/app /app/app

ENV TZ=UTC
USER nonroot:nonroot

ENTRYPOINT ["/app/app"]
