// Package config 定义公网回调接入服务（webhook）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 HTTP 监听配置以及渠道验签、代收/代付回调处理和 IM 入站事件 RPC 客户端配置。
type Config struct {
	rest.RestConf
	ChannelRpc zrpc.RpcClientConf // 渠道回调验签与报文标准化解析
	PayinRpc   zrpc.RpcClientConf // 代收订单终态流转
	PayoutRpc  zrpc.RpcClientConf // 代付订单终态流转
	ImRpc      zrpc.RpcClientConf `json:",optional"` // 可选：IM 群机器人双向指令处理（生产模式 PCI 红线自动禁用）
}
