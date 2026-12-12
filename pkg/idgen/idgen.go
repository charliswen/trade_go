// Package idgen 提供带业务前缀、按时间有序的分布式单号生成器。
// 单号格式为 <2位业务前缀><yyMMdd(UTC)><当天毫秒数8位><节点ID4位><同毫秒序号4位>，
// 嵌入 UTC 日期便于未来按月分表路由。
package idgen

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 全局统一的 2 位业务单号前缀，与 docs/architecture/总体技术开发方案.md 保持一致。
const (
	PrefixPayin               = "PI" // 代收单
	PrefixPayout              = "PO" // 代付单
	PrefixRefund              = "RF" // 代收退款单
	PrefixPreDispute          = "PD" // 预拒付单
	PrefixDispute             = "CB" // 正式拒付单
	PrefixLedgerJournal       = "LD" // 账务凭证流水
	PrefixWithdraw            = "WD" // 商户提现单
	PrefixDeposit             = "DP" // 商户内充单
	PrefixAdjust              = "AD" // 人工调账单
	PrefixCommissionStatement = "CS" // 代理/介绍人周期返佣结算单
	PrefixRiskEval            = "RK" // 风控评估流水
	PrefixRiskAlert           = "AL" // 运营预警事件
	PrefixNotifyWebhook       = "NT" // 商户 Webhook 通知任务（历史兼容前缀）
	PrefixNotifyPayin         = "NI" // 代收域（代收/退款/预拒付/拒付）商户 Webhook 通知任务
	PrefixNotifyPayout        = "NO" // 代付域（代付）商户 Webhook 通知任务
	PrefixEndUser             = "EU" // 商户终端用户平台统一编号（隔离商户原始用户号，上传上游使用）
	PrefixNotifyMock          = "MK" // 授权测试模拟回调
	PrefixNotifyIM            = "IM" // IM 群消息投递
	PrefixIMCommand           = "IC" // IM 群指令与审批流水
	PrefixExport              = "EX" // 异步报表导出任务
)

// Generator 线程安全的有序业务单号生成器。
// 支持最多 1024 个节点（nodeID 0~1023），单节点单毫秒最多生成 4096 个唯一单号。
type Generator struct {
	mu      sync.Mutex
	nodeID  uint16           // 节点编号（0~1023）
	lastMs  int64            // 上一次发号时的 Unix 毫秒时间戳
	seq     uint16           // 同一毫秒内的自增序列号（0~4095）
	nowFunc func() time.Time // 获取当前时间的函数（便于单元测试注入）
}

// NewGenerator 创建指定节点编号的单号生成器；nodeID 超出 [0, 1023] 时返回错误。
func NewGenerator(nodeID uint16) (*Generator, error) {
	if nodeID > 1023 {
		return nil, fmt.Errorf("idgen: nodeID %d out of range [0, 1023]", nodeID)
	}
	return &Generator{
		nodeID:  nodeID,
		nowFunc: func() time.Time { return time.Now().UTC() },
	}, nil
}

// NewServiceGenerator 为每个进程读取独立节点号。生产环境缺少节点号时拒绝启动，
// 避免多个副本静默使用同一个默认值。开发和测试环境保留单实例的默认值。
func NewServiceGenerator(defaultNode uint16, mode string) (*Generator, error) {
	raw := strings.TrimSpace(os.Getenv("TRADE_IDGEN_NODE_ID"))
	if raw == "" {
		if strings.EqualFold(strings.TrimSpace(mode), "pro") {
			return nil, fmt.Errorf("idgen: TRADE_IDGEN_NODE_ID is required in production")
		}
		return NewGenerator(defaultNode)
	}
	node, err := strconv.ParseUint(raw, 10, 10)
	if err != nil {
		return nil, fmt.Errorf("idgen: TRADE_IDGEN_NODE_ID must be an integer in [0, 1023]")
	}
	return NewGenerator(uint16(node))
}

// Next 生成带指定 2 位前缀的全局唯一单号（例如 PI261201...）。
func (g *Generator) Next(prefix string) string {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.nowFunc().UTC()
	ms := now.UnixMilli()
	if ms < g.lastMs {
		// 发生轻微 NTP 时钟回拨时沿用 lastMs，避免生成重复单号
		ms = g.lastMs
	}
	if ms == g.lastMs {
		g.seq = (g.seq + 1) & 0x0FFF // 单节点每毫秒最多 4096 个单号
		if g.seq == 0 {
			// 同毫秒序列号耗尽，等待进入下一毫秒
			for ms <= g.lastMs {
				time.Sleep(time.Millisecond)
				now = g.nowFunc().UTC()
				ms = now.UnixMilli()
			}
		}
	} else {
		g.seq = 0
	}
	g.lastMs = ms

	// 当天已过毫秒数（0 ~ 86399999），定长 8 位输出以保证字典序与时间序一致
	now = time.UnixMilli(ms).UTC()
	sodMs := (now.Hour()*3600+now.Minute()*60+now.Second())*1000 + now.Nanosecond()/1e6
	return fmt.Sprintf("%s%s%08d%04d%04d", prefix, now.Format("060102"), sodMs, g.nodeID, g.seq)
}
