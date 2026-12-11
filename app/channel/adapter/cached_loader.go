package adapter

import (
	"context"
	"fmt"
	"strings"
	"time"

	"trade_go/pkg/hotcache"
)

// 编译期断言：CachedCredentialLoader 同时满足 CredentialLoader、TokenCredentialLoader 与 hotcache.Invalidatable。
var (
	_ CredentialLoader       = (*CachedCredentialLoader)(nil)
	_ TokenCredentialLoader  = (*CachedCredentialLoader)(nil)
	_ hotcache.Invalidatable = (*CachedCredentialLoader)(nil)
)

// CachedCredentialLoader 为任意 CredentialLoader 增加「L1 进程内缓存 + SingleFlight + 热更新淘汰」能力。
// 设计亮点：
// 1. 每次热路径下单/回调直接命中进程内已解密的 ResolvedAccount，免去重复 Redis RTT 与 AES-256-GCM 解密开销；
// 2. 缓存中同时保留 Disabled 标记，同一份缓存既服务 checkStatus=true（拒发新单）又服务 checkStatus=false（查单/回调放行）；
// 3. 绑定到 hotcache.Manager 后，运营后台修改密钥或启停通道时可毫秒级跨副本淘汰 L1 缓存。
type CachedCredentialLoader struct {
	inner CredentialLoader
	cache *hotcache.Cache[*ResolvedAccount]
}

// NewCachedCredentialLoader 包装底层加载器并启用指定 TTL 的进程内 L1 缓存（默认 30s）。
func NewCachedCredentialLoader(inner CredentialLoader, ttl time.Duration) *CachedCredentialLoader {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &CachedCredentialLoader{
		inner: inner,
		cache: hotcache.New[*ResolvedAccount](hotcache.Options{
			L1TTL: ttl,
		}),
	}
}

// LoadAccount 优先命中进程内 L1 缓存；未命中时经 SingleFlight 回源加载（固定以 checkStatus=false 拉取全量含状态快照），
// 再在返回前按调用方 checkStatus 严格执行 ErrChannelDisabled 校验。
func (c *CachedCredentialLoader) LoadAccount(ctx context.Context, code string, checkStatus bool) (*ResolvedAccount, error) {
	if c == nil || c.inner == nil {
		return nil, fmt.Errorf("%w: credential loader not initialized", ErrInvalidCredentials)
	}
	normKey := strings.ToLower(strings.TrimSpace(code))
	if normKey == "" {
		return nil, fmt.Errorf("%w: empty channel/account code", ErrInvalidRequest)
	}

	resolved, err := c.cache.GetOrLoad(ctx, normKey, func(loadCtx context.Context) (*ResolvedAccount, error) {
		return c.inner.LoadAccount(loadCtx, strings.TrimSpace(code), false)
	})
	if err != nil {
		return nil, err
	}
	if checkStatus && resolved.Disabled {
		return nil, fmt.Errorf("%w: %q is disabled", ErrChannelDisabled, code)
	}
	// 返回浅拷贝，避免调用方意外篡改共享缓存结构体
	copied := *resolved
	return &copied, nil
}

// LoadAccountByToken 按防猜测回调 Token 命中进程内 L1 缓存（键前缀 "tok:"）并经 SingleFlight 回源底层 TokenCredentialLoader。
func (c *CachedCredentialLoader) LoadAccountByToken(ctx context.Context, token string, checkStatus bool) (*ResolvedAccount, error) {
	if c == nil || c.inner == nil {
		return nil, fmt.Errorf("%w: credential loader not initialized", ErrInvalidCredentials)
	}
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty callback token", ErrInvalidRequest)
	}
	tokLoader, ok := c.inner.(TokenCredentialLoader)
	if !ok {
		return nil, fmt.Errorf("%w: inner credential loader does not support token lookup", ErrNotSupported)
	}
	resolved, err := c.cache.GetOrLoad(ctx, "tok:"+trimmed, func(loadCtx context.Context) (*ResolvedAccount, error) {
		return tokLoader.LoadAccountByToken(loadCtx, trimmed, false)
	})
	if err != nil {
		return nil, err
	}
	if checkStatus && resolved.Disabled {
		return nil, fmt.Errorf("%w: channel %q is disabled", ErrChannelDisabled, resolved.Credentials.ChannelCode)
	}
	copied := *resolved
	return &copied, nil
}

// DeleteLocal 立即淘汰指定自定义通道/账号编码的 L1 缓存（供热更新广播回调调用）。
func (c *CachedCredentialLoader) DeleteLocal(key string) {
	if c == nil || c.cache == nil {
		return
	}
	c.cache.DeleteLocal(strings.ToLower(strings.TrimSpace(key)))
}

// ClearLocal 清空全部通道/账号的 L1 缓存（例如通道主表 t_channel 变更或密钥轮换时整域刷新）。
func (c *CachedCredentialLoader) ClearLocal() {
	if c == nil || c.cache == nil {
		return
	}
	c.cache.ClearLocal()
}
