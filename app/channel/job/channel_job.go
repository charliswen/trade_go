// Command channel_job 运行渠道域后台守护任务：
//  1. trade_channel.t_outbox_event 异步中继投递（Outbox Relay Worker）；
//  2. 启用中上游通道子商户的四维余额定时巡检与低水位预警（BalanceSyncWorker）。
// 支持 `-once` 单轮模式（便于 K8s CronJob 或发布前冒烟验证）与常驻守护模式（优雅响应 SIGINT/SIGTERM）。
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/payplus"
	"github.com/charliswen/trade_go/app/channel/adapter/sandbox"
	"github.com/charliswen/trade_go/app/channel/job/internal/config"
	"github.com/charliswen/trade_go/app/channel/job/worker"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/httpx"
	"github.com/charliswen/trade_go/pkg/idgen"
	"github.com/charliswen/trade_go/pkg/outbox"
)

var (
	configFile = flag.String("f", "app/channel/job/etc/channel_job.yaml", "the channel_job config file")
	runOnce    = flag.Bool("once", false, "run one balance sync + outbox relay cycle and exit")
)

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	conn := sqlx.NewMysql(c.DB.DataSource)
	reg := adapter.NewRegistry()
	if err := reg.Register(sandbox.New()); err != nil {
		panic(err)
	}
	if err := reg.Register(payplus.New()); err != nil {
		panic(err)
	}

	aead, err := buildAEAD(c.CredentialCrypto)
	if err != nil {
		panic(err)
	}
	gen, err := idgen.NewGenerator(4)
	if err != nil {
		panic(err)
	}

	channelModel := model.NewTChannelModel(conn, c.Cache)
	accountModel := model.NewTChannelAccountModel(conn, c.Cache)
	proxyPoolModel := model.NewTChannelProxyPoolModel(conn, c.Cache)
	balanceModel := model.NewTChannelBalanceModel(conn, c.Cache)
	auditModel := model.NewTChannelAuditLogModel(conn, c.Cache)

	loader := &jobCredentialLoader{
		channelModel:   channelModel,
		accountModel:   accountModel,
		proxyPoolModel: proxyPoolModel,
		aead:           aead,
	}
	dispatcher := adapter.NewDispatcher(reg, loader)

	balWorker := worker.NewBalanceSyncWorker(
		conn, reg, dispatcher, balanceModel, auditModel, gen,
		worker.BalanceSyncConfig{
			Interval:       time.Duration(c.BalanceSync.IntervalSeconds) * time.Second,
			PerCallTimeout: time.Duration(c.BalanceSync.PerCallTimeoutSec) * time.Second,
			Concurrency:    c.BalanceSync.Concurrency,
		},
	)

	pub, closePub := buildPublisher(c)
	defer closePub()

	relayWorker := worker.NewChannelOutboxRelay(conn, pub, outbox.RelayConfig{
		BatchSize:      c.OutboxRelay.BatchSize,
		PollInterval:   time.Duration(c.OutboxRelay.PollIntervalSeconds) * time.Second,
		MaxRetries:     c.OutboxRelay.MaxRetries,
		PublishTimeout: time.Duration(c.OutboxRelay.PublishTimeoutSeconds) * time.Second,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *runOnce {
		if c.BalanceSync.Enabled {
			rep, rErr := balWorker.RunOnce(ctx)
			if rErr != nil {
				logx.Errorf("channel_job -once balance_sync error: %v", rErr)
				os.Exit(1)
			}
			logx.Infof("channel_job -once balance_sync: %+v", rep)
		}
		if c.OutboxRelay.Enabled {
			n, oErr := relayWorker.RunOnce(ctx)
			if oErr != nil {
				logx.Errorf("channel_job -once outbox_relay error: %v", oErr)
				os.Exit(1)
			}
			logx.Infof("channel_job -once outbox_relay processed=%d", n)
		}
		return
	}

	logx.Infof("Starting channel_job (balance_sync=%v, outbox_relay=%v, sink=%s)...",
		c.BalanceSync.Enabled, c.OutboxRelay.Enabled, c.OutboxRelay.SinkMode)

	var wg sync.WaitGroup
	if c.BalanceSync.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = balWorker.Run(ctx)
		}()
	}
	if c.OutboxRelay.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = relayWorker.Run(ctx)
		}()
	}

	<-ctx.Done()
	logx.Infof("Shutting down channel_job...")
	wg.Wait()
}

func buildPublisher(c config.Config) (outbox.Publisher, func()) {
	mode := strings.ToLower(strings.TrimSpace(c.OutboxRelay.SinkMode))
	switch mode {
	case "http_bridge":
		p := worker.NewHTTPBridgePublisher(
			c.OutboxRelay.BridgeEndpoint,
			c.OutboxRelay.BridgeBearerToken,
			time.Duration(c.OutboxRelay.PublishTimeoutSeconds)*time.Second,
		)
		return p, func() {}
	case "log":
		return worker.LogPublisher{}, func() {}
	default:
		if len(c.Cache) > 0 && strings.TrimSpace(c.Cache[0].Host) != "" {
			addrs := strings.Split(c.Cache[0].Host, ",")
			p := worker.NewRedisStreamPublisher(addrs, c.Cache[0].Pass, c.OutboxRelay.StreamPrefix)
			return p, func() { _ = p.Close() }
		}
		return worker.LogPublisher{}, func() {}
	}
}

func buildAEAD(conf config.CredentialCryptoConf) (*crypto.VersionedAEAD, error) {
	keys := make(map[string][]byte, len(conf.Keys)+1)
	for ver, raw := range conf.Keys {
		k, err := decodeKey(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid key %q: %w", ver, err)
		}
		keys[ver] = k
	}
	cur := strings.TrimSpace(conf.CurrentVersion)
	if len(keys) == 0 {
		if envKey := strings.TrimSpace(os.Getenv("CHANNEL_CRED_KEY_V1")); envKey != "" {
			k, err := decodeKey(envKey)
			if err != nil {
				return nil, err
			}
			keys["v1"] = k
			if cur == "" {
				cur = "v1"
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if cur == "" {
		for ver := range keys {
			cur = ver
			break
		}
	}
	return crypto.NewVersionedAEAD(cur, keys)
}

func decodeKey(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if len(s) == 32 {
		return []byte(s), nil
	}
	return nil, crypto.ErrInvalidKey
}

// jobCredentialLoader 为 channel_job 余额巡检任务提供通道凭据解密与 proxy_pool_id 出口代理自动解析。
type jobCredentialLoader struct {
	channelModel   model.TChannelModel
	accountModel   model.TChannelAccountModel
	proxyPoolModel model.TChannelProxyPoolModel
	aead           *crypto.VersionedAEAD
}

func (l *jobCredentialLoader) LoadAccount(ctx context.Context, code string, checkStatus bool) (*adapter.ResolvedAccount, error) {
	acc, err := l.accountModel.FindOneByAccountCode(ctx, strings.TrimSpace(code))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, fmt.Errorf("%w: account %q not found", adapter.ErrOrderNotFound, code)
		}
		return nil, err
	}
	ch, err := l.channelModel.FindOne(ctx, acc.ChannelId)
	if err != nil {
		return nil, err
	}
	disabled := ch.Status != 1 || acc.Status != 1
	if checkStatus && disabled {
		return nil, fmt.Errorf("%w: account %q disabled", adapter.ErrChannelDisabled, code)
	}
	envName := "production"
	if ch.Env == 1 {
		envName = "sandbox"
	}

	egress := strings.TrimSpace(acc.EgressProxy)
	if acc.ProxyPoolId > 0 && l.proxyPoolModel != nil {
		if p, pErr := l.proxyPoolModel.FindOne(ctx, acc.ProxyPoolId); pErr == nil && p != nil && p.Status == 1 {
			scheme := strings.ToLower(strings.TrimSpace(p.ProxyType))
			if scheme == "" {
				scheme = "http"
			}
			if ep := strings.TrimSpace(p.Endpoint); ep != "" {
				if p.AuthCiphertext.Valid && strings.TrimSpace(p.AuthCiphertext.String) != "" && l.aead != nil {
					if plain, dErr := l.aead.Decrypt(strings.TrimSpace(p.AuthCiphertext.String)); dErr == nil && len(plain) > 0 {
						egress = fmt.Sprintf("%s://%s@%s", scheme, strings.TrimSpace(string(plain)), ep)
					}
				} else {
					egress = fmt.Sprintf("%s://%s", scheme, ep)
				}
			}
		}
	}

	cred := adapter.AccountCredentials{
		ChannelCode: ch.ChannelCode,
		AccountCode: acc.AccountCode,
		MID:         acc.Mid,
		Environment: envName,
		APIBaseURL:  ch.ApiBaseUrl,
		EgressProxy: egress,
		TimeoutMs:   ch.TimeoutMs,
	}
	if acc.ExtraConfig.Valid && strings.TrimSpace(acc.ExtraConfig.String) != "" {
		if extra, jErr := httpx.DecodeJSONMap([]byte(acc.ExtraConfig.String)); jErr == nil {
			cred.ExtraConfig = extra
		}
	}
	if acc.CredentialsCiphertext.Valid && strings.TrimSpace(acc.CredentialsCiphertext.String) != "" {
		raw := strings.TrimSpace(acc.CredentialsCiphertext.String)
		if l.aead != nil {
			plain, decErr := l.aead.Decrypt(raw)
			if decErr != nil {
				return nil, fmt.Errorf("%w: decrypt account %q: %v", adapter.ErrInvalidCredentials, acc.AccountCode, decErr)
			}
			cred.ConfigJSON = plain
		} else if envName == "sandbox" && strings.HasPrefix(raw, "{") && json.Valid([]byte(raw)) {
			cred.ConfigJSON = []byte(raw)
		}
	}
	return &adapter.ResolvedAccount{
		AdapterCode: ch.AdapterCode,
		Credentials: cred,
		Disabled:    disabled,
	}, nil
}
