package model

import (
	"fmt"

	sq "github.com/Masterminds/squirrel"
)

// MerchantListScope 构建列表与总数共用的主体类型和代理范围条件。
func MerchantListScope(merchantType int32, agentID, agentPathID uint64, directOnly, excludeReferrer bool) sq.And {
	cond := sq.And{}
	switch {
	case merchantType > 0:
		cond = append(cond, sq.Eq{"merchant_type": merchantType})
	case merchantType == 0 && excludeReferrer:
		cond = append(cond, sq.NotEq{"merchant_type": 3})
	}
	if directOnly {
		cond = append(cond, sq.Eq{"agent_id": 0})
	}
	if agentID > 0 {
		cond = append(cond, sq.Eq{"agent_id": agentID})
	}
	if agentPathID > 0 {
		cond = append(cond, sq.Or{
			sq.Eq{"agent_id": agentPathID},
			sq.Like{"agent_ids": fmt.Sprintf("%%,%d,%%", agentPathID)},
		})
	}
	return cond
}
