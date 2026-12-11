package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// SimulateRouteLogic 提供无副作用的智能路由模拟演练服务：
// 使用与真实下单完全一致的 4 级裁决顺序与 8 种调度算法，但绝不修改熔断半开探活计数、限额累计或轮询状态。
type SimulateRouteLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSimulateRouteLogic 创建路由模拟演练处理器。
func NewSimulateRouteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SimulateRouteLogic {
	return &SimulateRouteLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// SimulateRoute 试算给定模拟请求参数的选路裁决链路与候选排序明细。
func (l *SimulateRouteLogic) SimulateRoute(in *pb.SimulateRouteReq) (*pb.SimulateRouteResp, error) {
	evalTime := time.Now().UTC()
	if simT := strings.TrimSpace(in.SimTime); simT != "" {
		parsed, err := time.Parse("15:04", simT)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid sim_time %q (expect HH:mm)", in.SimTime)
		}
		// 按服务器本地时钟替换时分后再转为 UTC，便于直观测试本地营业窗口
		localNow := time.Now()
		simLocal := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), parsed.Hour(), parsed.Minute(), 0, 0, localNow.Location())
		evalTime = simLocal.UTC()
	}

	selLogic := NewSelectRouteLogic(l.ctx, l.svcCtx)
	simRes, minorUnit, err := selLogic.evaluateRouteCore(&pb.SelectRouteReq{
		TraceId:     "SIMULATE",
		BizType:     in.BizType,
		MerchantId:  in.MerchantId,
		AppId:       in.AppId,
		MethodCode:  in.MethodCode,
		CountryCode: in.CountryCode,
		Currency:    in.Currency,
		Mcc:         in.Mcc,
		Amount:      in.Amount,
		CardBin:     in.CardBin,
		GroupIds:    in.GroupIds,
		AgentChain:  in.AgentChain,
	}, evalTime, true)
	if err != nil {
		return nil, err
	}

	cands := make([]*pb.RouteCandidate, 0, len(simRes.Candidates))
	for _, s := range simRes.Candidates {
		cands = append(cands, &pb.RouteCandidate{
			ChannelCode:              s.ChannelCode,
			AccountCode:              s.AccountCode,
			AdapterCode:              s.AdapterCode,
			CallbackDomain:           s.CallbackDomain,
			ReturnDomain:             s.ReturnDomain,
			SupportPartialAutoRefund: s.SupportPartialAutoRefund,
			AllowFailover:            s.AllowFailover,
			MinorUnit:                minorUnit,
			ProductId:                uint64(s.ProductID),
			ProductCode:              s.ProductCode,
			ProductName:              s.ProductName,
			PolicyScope:              s.PolicyScope,
			DrainPriority:            s.DrainPriority,
			MaxFailoverRetries:       s.MaxFailoverRetries,
			MatchedPolicyCode:        s.MatchedPolicyCode,
			MatchedRuleCode:          s.MatchedRuleCode,
		})
	}

	steps := make([]*pb.RouteTraceStepInfo, 0, len(simRes.TraceSteps))
	for _, st := range simRes.TraceSteps {
		stepCands := make([]*pb.RouteTraceCandidateInfo, 0, len(st.Candidates))
		for _, c := range st.Candidates {
			stepCands = append(stepCands, &pb.RouteTraceCandidateInfo{
				ProductId:   uint64(c.ProductID),
				ProductCode: c.ProductCode,
				ProductName: c.ProductName,
				ChannelCode: c.ChannelCode,
				AccountCode: c.AccountCode,
				Passed:      c.Passed,
				Reason:      c.Reason,
				Detail:      c.Detail,
			})
		}
		steps = append(steps, &pb.RouteTraceStepInfo{
			Step:       st.Step,
			Title:      st.Title,
			Summary:    st.Summary,
			Candidates: stepCands,
		})
	}

	return &pb.SimulateRouteResp{
		HitSource:          simRes.HitSource,
		HitPolicyCode:      simRes.HitPolicyCode,
		HitPolicyName:      simRes.HitPolicyName,
		HitRuleCode:        simRes.HitRuleCode,
		HitRuleName:        simRes.HitRuleName,
		DispatchStrategy:   int32(simRes.DispatchStrategy),
		AutoFailover:       simRes.AutoFailover,
		MaxFailoverRetries: simRes.MaxFailoverRetry,
		Candidates:         cands,
		TraceSteps:         steps,
	}, nil
}
