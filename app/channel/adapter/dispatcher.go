package adapter

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"trade_go/pkg/httpx"
	"trade_go/pkg/payutil"
)

// ResolvedAccount 表示按自定义通道编码（channel_code 或 account_code）自动加载并解密后的可执行上下文。
type ResolvedAccount struct {
	AdapterCode string             // 绑定到 Go 侧注册表的适配器编码（t_channel.adapter_code）
	Credentials AccountCredentials // 已自动填充的通道域名、代理、白名单及解密后密钥配置
	Disabled    bool               // 该通道或子商户当前是否处于禁用/维护态（用于支持缓存层同时服务 checkStatus=true/false）
}

// CredentialLoader 抽象通道配置的动态加载与解密能力（对标 trade 的 ChannelLoader 配置装配层）。
// 生产实现从 trade_channel 数据库/Redis 读取 t_channel + t_channel_account 并解密 credentials_ciphertext；
// 单测与本地联调可使用 StaticCredentialLoader。
type CredentialLoader interface {
	// LoadAccount 根据自定义通道编码或子商户账号编码自动加载配置；
	// checkStatus=true 时校验通道与账号必须处于启用态（用于发起新交易）；
	// checkStatus=false 时允许已停用通道继续执行查单、退款、取消、回执与异步回调处理。
	LoadAccount(ctx context.Context, code string, checkStatus bool) (*ResolvedAccount, error)
}

// TokenCredentialLoader 为可选扩展接口，支持仅凭公网 /webhook/{token} 路径中的随机 Token 反查唯一通道配置，
// 避免在回调 URL 中暴露通道或适配器编码。
type TokenCredentialLoader interface {
	LoadAccountByToken(ctx context.Context, token string, checkStatus bool) (*ResolvedAccount, error)
}

// Dispatcher 是上游通道的统一调度门面（对标 trade 的 ChannelLoader）。
// 业务调用方只需传入自定义通道编码（account_code 或 channel_code），Dispatcher 自动完成：
// 加载通道与账号配置 -> 校验启停状态 -> 解密密钥 -> 查找 adapter_code 对应适配器 -> 执行目标接口。
type Dispatcher struct {
	registry *Registry
	loader   CredentialLoader
}

// NewDispatcher 创建通道统一调度门面。
func NewDispatcher(registry *Registry, loader CredentialLoader) *Dispatcher {
	return &Dispatcher{
		registry: registry,
		loader:   loader,
	}
}

// Registry 返回底层适配器注册表（供管理后台查询 ListMetadata 等静态声明）。
func (d *Dispatcher) Registry() *Registry {
	return d.registry
}

// Resolve 根据自定义通道编码加载配置并定位已注册的 ChannelAdapter 实例。
func (d *Dispatcher) Resolve(ctx context.Context, code string, checkStatus bool) (ChannelAdapter, AccountCredentials, error) {
	if d == nil || d.registry == nil {
		return nil, AccountCredentials{}, fmt.Errorf("%w: dispatcher registry is nil", ErrAdapterNotFound)
	}
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil, AccountCredentials{}, fmt.Errorf("%w: empty channel or account code", ErrInvalidRequest)
	}

	var resolved *ResolvedAccount
	if d.loader != nil {
		var err error
		resolved, err = d.loader.LoadAccount(ctx, trimmed, checkStatus)
		if err != nil {
			return nil, AccountCredentials{}, err
		}
	} else {
		// 未配置外部加载器时，允许直接以注册的 adapter_code 裸调（适配极简测试场景）
		resolved = &ResolvedAccount{
			AdapterCode: trimmed,
			Credentials: AccountCredentials{
				ChannelCode: trimmed,
				AccountCode: trimmed,
			},
		}
	}

	adp, ok := d.registry.Get(resolved.AdapterCode)
	if !ok {
		return nil, AccountCredentials{}, fmt.Errorf("%w: adapter_code=%q for code=%q", ErrAdapterNotFound, resolved.AdapterCode, trimmed)
	}
	return adp, resolved.Credentials, nil
}

// ResolveByToken 仅凭回调路径防猜测随机 Token 反查通道配置并定位对应的 ChannelAdapter 实例。
func (d *Dispatcher) ResolveByToken(ctx context.Context, token string, checkStatus bool) (ChannelAdapter, AccountCredentials, error) {
	if d == nil || d.registry == nil {
		return nil, AccountCredentials{}, fmt.Errorf("%w: dispatcher registry is nil", ErrAdapterNotFound)
	}
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, AccountCredentials{}, fmt.Errorf("%w: empty callback token", ErrInvalidRequest)
	}
	tokLoader, ok := d.loader.(TokenCredentialLoader)
	if !ok || tokLoader == nil {
		return nil, AccountCredentials{}, fmt.Errorf("%w: credential loader does not support token lookup", ErrNotSupported)
	}
	resolved, err := tokLoader.LoadAccountByToken(ctx, trimmed, checkStatus)
	if err != nil {
		return nil, AccountCredentials{}, err
	}
	adp, ok := d.registry.Get(resolved.AdapterCode)
	if !ok {
		return nil, AccountCredentials{}, fmt.Errorf("%w: adapter_code=%q for token lookup", ErrAdapterNotFound, resolved.AdapterCode)
	}
	return adp, resolved.Credentials, nil
}

// CreatePayin 仅凭自定义通道编码自动加载配置并发起代收下单（强制校验通道启用态）。
func (d *Dispatcher) CreatePayin(ctx context.Context, code string, req PayinRequest) (*PayinResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, true)
	if err != nil {
		return nil, err
	}
	if req.NotifyURL == "" {
		req.NotifyURL = cred.CallbackURL
	}
	if req.ReturnURL == "" {
		req.ReturnURL = cred.ReturnURL
	}
	return adp.CreatePayin(ctx, cred, req)
}

// QueryPayin 仅凭自定义通道编码自动加载配置并查询代收订单（允许停用通道继续查单）。
func (d *Dispatcher) QueryPayin(ctx context.Context, code string, req QueryPayinRequest) (*PayinResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.QueryPayin(ctx, cred, req)
}

// CapturePayin 仅凭自定义通道编码自动加载配置并执行预授权请款（要求通道实现 PreauthAdapter）。
func (d *Dispatcher) CapturePayin(ctx context.Context, code string, req CaptureRequest) (*PayinResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	pa, ok := adp.(PreauthAdapter)
	if !ok {
		return nil, fmt.Errorf("%w: %s does not support preauth capture", ErrNotSupported, adp.Code())
	}
	return pa.CapturePayin(ctx, cred, req)
}

// VoidPayin 仅凭自定义通道编码自动加载配置并执行预授权撤销（要求通道实现 PreauthAdapter）。
func (d *Dispatcher) VoidPayin(ctx context.Context, code string, req VoidRequest) (*PayinResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	pa, ok := adp.(PreauthAdapter)
	if !ok {
		return nil, fmt.Errorf("%w: %s does not support preauth void", ErrNotSupported, adp.Code())
	}
	return pa.VoidPayin(ctx, cred, req)
}

// CreateRefund 仅凭自定义通道编码自动加载配置并发起退款。
func (d *Dispatcher) CreateRefund(ctx context.Context, code string, req RefundRequest) (*RefundResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	if req.NotifyURL == "" {
		req.NotifyURL = cred.CallbackURL
	}
	return adp.CreateRefund(ctx, cred, req)
}

// QueryRefund 仅凭自定义通道编码自动加载配置并查询退款状态。
func (d *Dispatcher) QueryRefund(ctx context.Context, code string, req QueryRefundRequest) (*RefundResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.QueryRefund(ctx, cred, req)
}

// CreatePayout 仅凭自定义通道编码自动加载配置并发起代付出款（强制校验通道启用态）。
func (d *Dispatcher) CreatePayout(ctx context.Context, code string, req PayoutRequest) (*PayoutResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, true)
	if err != nil {
		return nil, err
	}
	if req.NotifyURL == "" {
		req.NotifyURL = cred.CallbackURL
	}
	return adp.CreatePayout(ctx, cred, req)
}

// QueryPayout 仅凭自定义通道编码自动加载配置并查询代付订单。
func (d *Dispatcher) QueryPayout(ctx context.Context, code string, req QueryPayoutRequest) (*PayoutResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.QueryPayout(ctx, cred, req)
}

// CancelPayout 仅凭自定义通道编码自动加载配置并请求取消代付订单。
func (d *Dispatcher) CancelPayout(ctx context.Context, code string, req CancelPayoutRequest) (*CancelPayoutResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.CancelPayout(ctx, cred, req)
}

// GetPayoutReceipt 仅凭自定义通道编码自动加载配置并获取代付回执单。
func (d *Dispatcher) GetPayoutReceipt(ctx context.Context, code string, req PayoutReceiptRequest) (*PayoutReceiptResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.GetPayoutReceipt(ctx, cred, req)
}

// ParseCallback 自动加载通道配置并解析上游异步通知：
// - 支持两种解析入口：显式传入自定义通道/账号编码（兼容旧路由），或 code 为空时仅凭 req.CallbackToken 反查（/webhook/{token}）；
// 在调用具体适配器前，框架层统一强制执行：
// 1. 回调路径防猜测 Token 常量时间比对（只要通道配置了 CallbackToken 就强制校验，空值一律 fail-closed 拦截）；
// 2. 回调来源 IP 白名单校验（只要通道配置了 WebhookIPWhitelist 就必检）；
// 避免任一上游适配器遗漏基础安全校验导致伪造回调穿透。
func (d *Dispatcher) ParseCallback(ctx context.Context, code string, req CallbackRequest) (*CallbackResult, error) {
	var (
		adp  ChannelAdapter
		cred AccountCredentials
		err  error
	)
	if strings.TrimSpace(code) != "" {
		adp, cred, err = d.Resolve(ctx, code, false)
	} else if strings.TrimSpace(req.CallbackToken) != "" {
		adp, cred, err = d.ResolveByToken(ctx, req.CallbackToken, false)
	} else {
		return nil, fmt.Errorf("%w: channel code or callback token is required", ErrInvalidRequest)
	}
	if err != nil {
		return nil, err
	}
	if expectedTok := strings.TrimSpace(cred.CallbackToken); expectedTok != "" {
		gotTok := strings.TrimSpace(req.CallbackToken)
		if gotTok == "" || subtle.ConstantTimeCompare([]byte(gotTok), []byte(expectedTok)) != 1 {
			return &CallbackResult{
				VerifyStatus:     VerifySignFailed,
				BizType:          req.BizType,
				AckHTTPStatus:    http.StatusForbidden,
				AckBody:          "FORBIDDEN",
				AckContentType:   "text/plain; charset=utf-8",
				MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
				ChannelCode:      cred.ChannelCode,
				AccountCode:      cred.AccountCode,
			}, fmt.Errorf("%w: callback token mismatch for channel %q", ErrWebhookSignInvalid, cred.ChannelCode)
		}
	}
	if strings.TrimSpace(cred.WebhookIPWhitelist) != "" && !payutil.VerifyIPWhitelist(req.SourceIP, cred.WebhookIPWhitelist) {
		return &CallbackResult{
			VerifyStatus:     VerifyIPRejected,
			BizType:          req.BizType,
			AckHTTPStatus:    http.StatusForbidden,
			AckBody:          "FORBIDDEN",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
			ChannelCode:      cred.ChannelCode,
			AccountCode:      cred.AccountCode,
		}, fmt.Errorf("%w: source ip %q not in channel %q whitelist", ErrWebhookIPDenied, req.SourceIP, cred.ChannelCode)
	}
	res, callErr := adp.ParseCallback(ctx, cred, req)
	if res != nil {
		if res.ChannelCode == "" {
			res.ChannelCode = cred.ChannelCode
		}
		if res.AccountCode == "" {
			res.AccountCode = cred.AccountCode
		}
	} else if callErr != nil {
		res = &CallbackResult{
			VerifyStatus:     VerifySignFailed,
			BizType:          req.BizType,
			MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
			ChannelCode:      cred.ChannelCode,
			AccountCode:      cred.AccountCode,
		}
	}
	return res, callErr
}

// QueryBalance 仅凭自定义通道编码自动加载配置并查询上游渠道余额。
func (d *Dispatcher) QueryBalance(ctx context.Context, code string, req BalanceRequest) (*BalanceResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	return adp.QueryBalance(ctx, cred, req)
}

// DownloadBill 仅凭自定义通道编码自动加载配置并拉取对账单（要求通道实现 ReconcileAdapter）。
func (d *Dispatcher) DownloadBill(ctx context.Context, code string, req BillRequest) (*BillResponse, error) {
	adp, cred, err := d.Resolve(ctx, code, false)
	if err != nil {
		return nil, err
	}
	ra, ok := adp.(ReconcileAdapter)
	if !ok {
		return nil, fmt.Errorf("%w: %s does not support reconcile bill download", ErrNotSupported, adp.Code())
	}
	return ra.DownloadBill(ctx, cred, req)
}

// StaticAccountEntry 用于内存配置加载器的单条自定义通道配置记录。
type StaticAccountEntry struct {
	Enabled     bool               // 是否启用（false 时 checkStatus=true 的调用将返回 ErrChannelDisabled）
	AdapterCode string             // 绑定的适配器编码
	Credentials AccountCredentials // 账号凭证与参数
}

// StaticCredentialLoader 基于并发安全内存 Map 的配置加载器，适用于单元测试、离线联调及静态沙盒演示。
type StaticCredentialLoader struct {
	mu      sync.RWMutex
	entries map[string]StaticAccountEntry
}

// NewStaticCredentialLoader 创建空的内存通道配置加载器。
func NewStaticCredentialLoader() *StaticCredentialLoader {
	return &StaticCredentialLoader{
		entries: make(map[string]StaticAccountEntry),
	}
}

// Put 注册或更新一条自定义通道编码对应的账号配置。
func (l *StaticCredentialLoader) Put(code string, entry StaticAccountEntry) {
	key := strings.ToLower(strings.TrimSpace(code))
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries[key] = entry
}

// LoadAccount 按自定义编码查找内存中的通道配置。
func (l *StaticCredentialLoader) LoadAccount(_ context.Context, code string, checkStatus bool) (*ResolvedAccount, error) {
	key := strings.ToLower(strings.TrimSpace(code))
	l.mu.RLock()
	entry, ok := l.entries[key]
	l.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: channel/account %q not configured", ErrOrderNotFound, code)
	}
	if checkStatus && !entry.Enabled {
		return nil, fmt.Errorf("%w: %q is disabled", ErrChannelDisabled, code)
	}
	return &ResolvedAccount{
		AdapterCode: entry.AdapterCode,
		Credentials: entry.Credentials,
		Disabled:    !entry.Enabled,
	}, nil
}

// LoadAccountByToken 按防猜测回调 Token 反查内存中的通道配置（使用常量时间比对防止计时侧信道）。
func (l *StaticCredentialLoader) LoadAccountByToken(_ context.Context, token string, checkStatus bool) (*ResolvedAccount, error) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil, fmt.Errorf("%w: empty callback token", ErrInvalidRequest)
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, entry := range l.entries {
		expected := strings.TrimSpace(entry.Credentials.CallbackToken)
		if expected != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(expected)) == 1 {
			if checkStatus && !entry.Enabled {
				return nil, fmt.Errorf("%w: channel %q is disabled", ErrChannelDisabled, entry.Credentials.ChannelCode)
			}
			return &ResolvedAccount{
				AdapterCode: entry.AdapterCode,
				Credentials: entry.Credentials,
				Disabled:    !entry.Enabled,
			}, nil
		}
	}
	return nil, fmt.Errorf("%w: callback token not found", ErrOrderNotFound)
}
