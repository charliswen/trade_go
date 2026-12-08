package health

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
)

// GRPCConnChecker 检查下游 gRPC 连接状态：仅当连接明确处于 TransientFailure 或 Shutdown 时报告不健康，
// 避免 NonBlock 懒连接在空闲态（Idle）或建连中（Connecting）引发误摘流。
func GRPCConnChecker(name string, conn *grpc.ClientConn) Checker {
	return func(_ context.Context) error {
		if conn == nil {
			return fmt.Errorf("%s grpc conn is nil", name)
		}
		st := conn.GetState()
		if st == connectivity.TransientFailure || st == connectivity.Shutdown {
			return fmt.Errorf("%s grpc state=%s", name, st.String())
		}
		return nil
	}
}

// ZRPCClientChecker 为 go-zero zrpc.Client 构造就绪检查器。
func ZRPCClientChecker(name string, cli zrpc.Client) Checker {
	if cli == nil {
		return func(_ context.Context) error {
			return fmt.Errorf("%s zrpc client is nil", name)
		}
	}
	return GRPCConnChecker(name, cli.Conn())
}
