// Package impls 汇总全部内置与真实上游通道适配器实现，并提供全项目唯一的统一注册入口。
// 新增上游通道时，只需在本目录下新增子包（impls/<psp_name>）并在 RegisterAll 中追加一行注册即可。
package impls

import (
	"fmt"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/impls/payplus"
	"github.com/charliswen/trade_go/app/channel/adapter/impls/sandbox"
)

// RegisterAll 向指定注册表集中注册全部内置与真实上游适配器。
func RegisterAll(reg *adapter.Registry) error {
	if reg == nil {
		return fmt.Errorf("adapter registry is nil")
	}

	// 新增上游通道时，仅需在下方追加适配器实例即可同时在 channel_rpc 与 channel_job 生效。
	adapters := []adapter.ChannelAdapter{
		sandbox.New(),
		payplus.New(),
	}
	for _, adp := range adapters {
		if err := reg.Register(adp); err != nil {
			return fmt.Errorf("register adapter %q: %w", adp.Code(), err)
		}
	}
	return nil
}

// NewRegistry 创建并注册全部内置及真实上游通道适配器的标准注册表。
func NewRegistry() (*adapter.Registry, error) {
	reg := adapter.NewRegistry()
	if err := RegisterAll(reg); err != nil {
		return nil, err
	}
	return reg, nil
}

// MustNewRegistry 创建并注册全部上游适配器，注册失败（如 adapter_code 冲突）时直接 panic 以阻止服务带病启动。
func MustNewRegistry() *adapter.Registry {
	reg, err := NewRegistry()
	if err != nil {
		panic(err)
	}
	return reg
}
