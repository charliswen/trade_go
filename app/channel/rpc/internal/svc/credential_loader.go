package svc

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/config"
	"trade_go/pkg/crypto"
	"trade_go/pkg/httpx"
)

// DBCredentialLoader 实现 adapter.CredentialLoader 接口，按自定义通道编码（account_code 或 channel_code）
// 自动从 trade_channel 数据库（带 Redis 行缓存）加载 t_channel + t_channel_account，
// 校验启停状态并解密 credentials_ciphertext，组装为标准 adapter.ResolvedAccount。
type DBCredentialLoader struct {
	channelModel model.TChannelModel
	accountModel model.TChannelAccountModel
	registry     *adapter.Registry
	aead         *crypto.VersionedAEAD
	configCache  *ChannelConfigCache
}

// NewDBCredentialLoader 创建基于数据库与版本化 AEAD 的通道配置自动加载器，支持域名池热更新兜底。
func NewDBCredentialLoader(
	channelModel model.TChannelModel,
	accountModel model.TChannelAccountModel,
	registry *adapter.Registry,
	aead *crypto.VersionedAEAD,
) *DBCredentialLoader {
	return &DBCredentialLoader{
		channelModel: channelModel,
		accountModel: accountModel,
		registry:     registry,
		aead:         aead,
	}
}

// SetConfigCache 注入通道二级热更新缓存，使域名池变更可零重启即时生效于所有通道调用。
func (l *DBCredentialLoader) SetConfigCache(cc *ChannelConfigCache) {
	l.configCache = cc
}

func (l *DBCredentialLoader) effectiveDefaultDomains(ctx context.Context, countryCode string) EffectiveDomains {
	if l.configCache != nil {
		return l.configCache.ResolveDefaultDomains(ctx, countryCode)
	}
	return EffectiveDomains{}
}

// resolveEgressProxy 解析通道子商户的最终出口代理 URL：
//   - 优先级 1：若账户配置了 proxy_pool_id > 0，优先按 ID 从启用中的 t_channel_proxy_pool 关联解析并解密认证凭据；
//   - 优先级 2：直填代理 URL（如 http://host:port）或按名称引用代理池（pool:<name> / <name>）。
func (l *DBCredentialLoader) resolveEgressProxy(ctx context.Context, proxyPoolID int64, raw string) string {
	if proxyPoolID > 0 && l.configCache != nil {
		if proxies, err := l.configCache.GetActiveProxies(ctx); err == nil && len(proxies) > 0 {
			for _, p := range proxies {
				if p.Id == proxyPoolID {
					if resolved := l.formatProxyURL(p); resolved != "" {
						return resolved
					}
					break
				}
			}
		}
	}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.Contains(trimmed, "://") {
		return trimmed
	}
	if l.configCache == nil {
		return trimmed
	}
	name := strings.TrimSpace(strings.TrimPrefix(trimmed, "pool:"))
	if name == "" {
		return ""
	}
	proxies, err := l.configCache.GetActiveProxies(ctx)
	if err != nil || len(proxies) == 0 {
		return trimmed
	}
	p, ok := proxies[strings.ToLower(name)]
	if !ok {
		return trimmed
	}
	return l.formatProxyURL(p)
}

func (l *DBCredentialLoader) formatProxyURL(p model.TChannelProxyPool) string {
	scheme := strings.ToLower(strings.TrimSpace(p.ProxyType))
	if scheme == "" {
		scheme = "http"
	}
	endpoint := strings.TrimSpace(p.Endpoint)
	if endpoint == "" {
		return ""
	}
	if p.AuthCiphertext.Valid && strings.TrimSpace(p.AuthCiphertext.String) != "" && l.aead != nil {
		if plain, decErr := l.aead.Decrypt(strings.TrimSpace(p.AuthCiphertext.String)); decErr == nil && len(plain) > 0 {
			return fmt.Sprintf("%s://%s@%s", scheme, strings.TrimSpace(string(plain)), endpoint)
		}
	}
	return fmt.Sprintf("%s://%s", scheme, endpoint)
}

// LoadAccount 按自定义编码自动加载通道配置：
// 1. 优先按 account_code 查询 t_channel_account 并联动加载所属 t_channel；
// 2. 若未命中则按 channel_code 查询 t_channel；
// 3. 若数据库未录入但编码直接对应已注册的内置沙盒/模拟适配器，则在本地/开发联调时降级直连。
func (l *DBCredentialLoader) LoadAccount(ctx context.Context, code string, checkStatus bool) (*adapter.ResolvedAccount, error) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty channel/account code", adapter.ErrInvalidRequest)
	}

	var (
		acc *model.TChannelAccount
		ch  *model.TChannel
		err error
	)

	if l.accountModel != nil {
		acc, err = l.accountModel.FindOneByAccountCode(ctx, trimmed)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, fmt.Errorf("channel: load account %q: %w", trimmed, err)
		}
	}

	if acc != nil {
		if l.channelModel == nil {
			return nil, fmt.Errorf("channel: channelModel not initialized")
		}
		ch, err = l.channelModel.FindOne(ctx, acc.ChannelId)
		if err != nil {
			return nil, fmt.Errorf("channel: load parent channel id=%d for account=%q: %w", acc.ChannelId, trimmed, err)
		}
	} else if l.channelModel != nil {
		ch, err = l.channelModel.FindOneByChannelCode(ctx, trimmed)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, fmt.Errorf("channel: load channel %q: %w", trimmed, err)
		}
	}

	// 数据库均未配置时，仅允许对内置沙盒适配器做零配置降级（自动继承域名池/全局默认兜底域名）
	if ch == nil {
		if l.registry != nil {
			if adp, ok := l.registry.Get(trimmed); ok && adp.Metadata().ChannelType == adapter.ChannelTypeSandbox {
				defaults := l.effectiveDefaultDomains(ctx, "")
				return &adapter.ResolvedAccount{
					AdapterCode: adp.Code(),
					Credentials: adapter.AccountCredentials{
						ChannelCode:    adp.Code(),
						AccountCode:    trimmed,
						Environment:    "sandbox",
						CallbackURL:    buildCallbackURL(defaults.CallbackDomain, "", adp.Code()),
						ReturnURL:      defaults.ReturnDomain,
						CheckoutDomain: defaults.CheckoutDomain,
					},
				}, nil
			}
		}
		return nil, fmt.Errorf("%w: channel/account %q not found", adapter.ErrOrderNotFound, trimmed)
	}

	return l.assembleResolvedAccount(ctx, ch, acc, checkStatus)
}

// LoadAccountByToken 按回调防猜测随机 Token 反查唯一通道及其主子商户凭据（供 /webhook/{token} 边缘网关映射）。
func (l *DBCredentialLoader) LoadAccountByToken(ctx context.Context, token string, checkStatus bool) (*adapter.ResolvedAccount, error) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil, fmt.Errorf("%w: empty callback token", adapter.ErrInvalidRequest)
	}
	if l.channelModel == nil {
		return nil, fmt.Errorf("channel: channelModel not initialized")
	}
	ch, err := l.channelModel.FindOneByCallbackToken(ctx, tok)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, fmt.Errorf("%w: callback token not found", adapter.ErrOrderNotFound)
		}
		return nil, fmt.Errorf("channel: load channel by callback token: %w", err)
	}
	var acc *model.TChannelAccount
	if l.accountModel != nil {
		primaryAcc, accErr := l.accountModel.FindPrimaryByChannelId(ctx, ch.Id)
		if accErr != nil && !errors.Is(accErr, model.ErrNotFound) {
			return nil, fmt.Errorf("channel: load primary account for channel %q: %w", ch.ChannelCode, accErr)
		}
		acc = primaryAcc
	}
	return l.assembleResolvedAccount(ctx, ch, acc, checkStatus)
}

func (l *DBCredentialLoader) assembleResolvedAccount(ctx context.Context, ch *model.TChannel, acc *model.TChannelAccount, checkStatus bool) (*adapter.ResolvedAccount, error) {
	disabled := ch.Status != 1 || (acc != nil && acc.Status != 1)
	// 发起新交易时校验通道与账号必须处于启用态（status=1）；查单/回调允许已停用通道继续履约
	if checkStatus && disabled {
		if ch.Status != 1 {
			return nil, fmt.Errorf("%w: channel %q status=%d", adapter.ErrChannelDisabled, ch.ChannelCode, ch.Status)
		}
		return nil, fmt.Errorf("%w: account %q status=%d", adapter.ErrChannelDisabled, acc.AccountCode, acc.Status)
	}

	envName := "production"
	if ch.Env == 1 {
		envName = "sandbox"
	}

	defaults := l.effectiveDefaultDomains(ctx, "")
	cbDomain := ResolveDomain(ch.CallbackDomain, defaults.CallbackDomain)
	retDomain := ResolveDomain(ch.ReturnDomain, defaults.ReturnDomain)
	chkDomain := ResolveDomain(ch.CheckoutDomain, defaults.CheckoutDomain)

	cred := adapter.AccountCredentials{
		ChannelCode:        ch.ChannelCode,
		Environment:        envName,
		APIBaseURL:         ch.ApiBaseUrl,
		CallbackToken:      ch.CallbackToken,
		CallbackURL:        buildCallbackURL(cbDomain, ch.CallbackToken, ch.ChannelCode),
		ReturnURL:          retDomain,
		CheckoutDomain:     chkDomain,
		WebhookIPWhitelist: ch.WebhookIpWhitelist.String,
		TimeoutMs:          ch.TimeoutMs,
	}

	if acc != nil {
		cred.AccountCode = acc.AccountCode
		cred.MID = acc.Mid
		cred.EgressProxy = l.resolveEgressProxy(ctx, acc.ProxyPoolId, acc.EgressProxy)

		if acc.ExtraConfig.Valid && strings.TrimSpace(acc.ExtraConfig.String) != "" {
			extra, jErr := httpx.DecodeJSONMap([]byte(acc.ExtraConfig.String))
			if jErr != nil {
				return nil, fmt.Errorf("%w: invalid extra_config for account %q: %v", adapter.ErrInvalidCredentials, acc.AccountCode, jErr)
			}
			cred.ExtraConfig = extra
		}

		if acc.CredentialsCiphertext.Valid && strings.TrimSpace(acc.CredentialsCiphertext.String) != "" {
			rawCipher := strings.TrimSpace(acc.CredentialsCiphertext.String)
			if l.aead != nil {
				plain, decErr := l.aead.Decrypt(rawCipher)
				if decErr != nil {
					return nil, fmt.Errorf("%w: decrypt credentials for account %q: %v", adapter.ErrInvalidCredentials, acc.AccountCode, decErr)
				}
				cred.ConfigJSON = plain
			} else if envName == "sandbox" && strings.HasPrefix(rawCipher, "{") && json.Valid([]byte(rawCipher)) {
				// 仅限沙盒环境未配置 AEAD 时兼容明文 JSON 调试；生产环境严禁明文凭据
				cred.ConfigJSON = []byte(rawCipher)
			} else {
				return nil, fmt.Errorf("%w: credential AEAD key not configured for account %q", adapter.ErrInvalidCredentials, acc.AccountCode)
			}
		}
	}

	return &adapter.ResolvedAccount{
		AdapterCode: ch.AdapterCode,
		Credentials: cred,
		Disabled:    disabled,
	}, nil
}

// buildVersionedAEAD 从服务配置或环境变量（CHANNEL_CRED_KEY_V1）初始化版本化 AES-256-GCM 密钥环。
func buildVersionedAEAD(conf config.CredentialCryptoConf) (*crypto.VersionedAEAD, error) {
	keys := make(map[string][]byte, len(conf.Keys)+1)
	for ver, raw := range conf.Keys {
		k, err := decodeAES256Key(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid credential key %q: %w", ver, err)
		}
		keys[ver] = k
	}
	currentVer := strings.TrimSpace(conf.CurrentVersion)
	if len(keys) == 0 {
		if envKey := strings.TrimSpace(os.Getenv("CHANNEL_CRED_KEY_V1")); envKey != "" {
			k, err := decodeAES256Key(envKey)
			if err != nil {
				return nil, fmt.Errorf("invalid CHANNEL_CRED_KEY_V1: %w", err)
			}
			keys["v1"] = k
			if currentVer == "" {
				currentVer = "v1"
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if currentVer == "" {
		for ver := range keys {
			currentVer = ver
			break
		}
	}
	return crypto.NewVersionedAEAD(currentVer, keys)
}

func decodeAES256Key(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 64 {
		if decoded, err := hex.DecodeString(s); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	if len(s) == 32 {
		return []byte(s), nil
	}
	return nil, crypto.ErrInvalidKey
}

// ResolveDomain 按「通道专属域名 -> 平台全局默认兜底域名」优先级解析最终生效域名（自动剔除末尾斜杠）。
func ResolveDomain(channelDomain, defaultDomain string) string {
	if d := normalizeDomain(channelDomain); d != "" {
		return d
	}
	return normalizeDomain(defaultDomain)
}

func normalizeDomain(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func buildCallbackURL(domain, token, channelCode string) string {
	d := normalizeDomain(domain)
	if d == "" {
		return ""
	}
	t := strings.TrimSpace(token)
	if t == "" {
		t = strings.TrimSpace(channelCode)
	}
	return d + "/webhook/" + t
}
