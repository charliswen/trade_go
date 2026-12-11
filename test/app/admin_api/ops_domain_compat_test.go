package adminapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/svc"
	"trade_go/app/ops/rpc/ops"
	"trade_go/app/ops/rpc/pb"
	"trade_go/pkg/health"
)

type legacyDomainRPC struct {
	ops.Ops
	saved *pb.UpsertDomainReq
}

func (m *legacyDomainRPC) ListDomains(context.Context, *pb.ListDomainsReq, ...grpc.CallOption) (*pb.ListDomainsResp, error) {
	return &pb.ListDomainsResp{Total: 1, Items: []*pb.DomainInfo{
		{Id: 5, DomainName: "main", DomainUrl: "https://old.example.com", SslMode: "CUSTOM", Region: "EU", SslCertPem: "ops-cert"},
	}}, nil
}

func (m *legacyDomainRPC) UpsertDomain(_ context.Context, in *pb.UpsertDomainReq, _ ...grpc.CallOption) (*pb.UpsertDomainResp, error) {
	m.saved = in
	return &pb.UpsertDomainResp{Domain: &pb.DomainInfo{Id: 5, DomainName: in.DomainName, DomainUrl: in.DomainUrl}}, nil
}

// TestLegacyDomainRoutesUseOps 验证旧页面仍调用原路径，但查询和写入由 ops-rpc 接管且不暴露或覆盖运维证书字段。
func TestLegacyDomainRoutesUseOps(t *testing.T) {
	rpc := new(legacyDomainRPC)
	specs := handler.BuildRouteSpecs(&svc.ServiceContext{OpsRpc: rpc, HealthProbe: health.NewProbe("test", time.Second)})
	const path = "/v1/channels/domains"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		var route http.HandlerFunc
		for _, spec := range specs {
			if spec.Method == method && spec.Path == path {
				route = spec.Handler
			}
		}
		if route == nil {
			t.Fatalf("missing legacy route %s %s", method, path)
		}
		w := httptest.NewRecorder()
		route.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(
			`{"domain_name":"main","domain_type":1,"domain_url":"https://new.example.com","status":1}`)))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"domain_name":"main"`) || strings.Contains(w.Body.String(), "ops-cert") {
			t.Fatalf("%s returned %d: %s", method, w.Code, w.Body)
		}
	}
	if rpc.saved == nil || rpc.saved.Id != 5 || rpc.saved.SslMode != "CUSTOM" || rpc.saved.Region != "EU" {
		t.Fatalf("legacy update lost ops fields: %+v", rpc.saved)
	}
}
