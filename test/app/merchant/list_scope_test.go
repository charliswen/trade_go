package merchant_test

import (
	"slices"
	"testing"

	"trade_go/app/merchant/model"
)

// TestMerchantListScope 验证列表和总数共用的主体条件，显式查询介绍人不受排除开关影响。
func TestMerchantListScope(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		merchantType                int32
		agentID, agentPathID        uint64
		directOnly, excludeReferrer bool
		sql                         string
		args                        []any
	}{
		{name: "旧请求不限主体", sql: "(1=1)"},
		{name: "直属且排除介绍人", directOnly: true, excludeReferrer: true, sql: "(merchant_type <> ? AND agent_id = ?)", args: []any{3, 0}},
		{name: "显式筛选介绍人", merchantType: 3, excludeReferrer: true, sql: "(merchant_type = ?)", args: []any{int32(3)}},
		{name: "代理条件叠加", agentID: 7, agentPathID: 9, directOnly: true, sql: "(agent_id = ? AND agent_id = ? AND (agent_id = ? OR agent_ids LIKE ?))", args: []any{0, uint64(7), uint64(9), "%,9,%"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := model.MerchantListScope(tc.merchantType, tc.agentID, tc.agentPathID, tc.directOnly, tc.excludeReferrer).ToSql()
			if err != nil || query != tc.sql || !slices.Equal(args, tc.args) {
				t.Fatalf("got SQL %q args %v err %v, want %q args %v", query, args, err, tc.sql, tc.args)
			}
		})
	}
}
