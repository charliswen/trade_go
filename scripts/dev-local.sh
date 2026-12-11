#!/usr/bin/env bash
# ==============================================================================
# trade_go 本地联调与 Golang Delve (dlv) 一键启停脚本
#
# 用法：
#   ./scripts/dev-local.sh start [all|admin|core|服务名...]         # 编译并后台启动（默认 admin 组）
#   ./scripts/dev-local.sh debug [--wait] [all|admin|core|服务名...] # Delve Headless 调试启动（端口 +10000）
#   ./scripts/dev-local.sh stop [all|admin|core|服务名...]          # 优雅停止（默认 all）
#   ./scripts/dev-local.sh restart [all|admin|core|服务名...]       # 重启普通模式
#   ./scripts/dev-local.sh restart-debug [all|admin|core|服务名...] # 重启 Debug 模式
#   ./scripts/dev-local.sh status                                   # 查看全部服务状态、业务端口与 Debug 端口
#   ./scripts/dev-local.sh logs <服务名>                            # 实时查看日志（tail -f）
#   ./scripts/dev-local.sh sync-perms                               # 同步 acquiring.* 权限码至 platform_admin
#   ./scripts/dev-local.sh sync-menus                               # 同步 acquiring.menu.* 菜单树至 platform_admin
#   ./scripts/dev-local.sh sync-all                                 # 一键同步权限码 + 菜单树至 platform_admin
#
# IDE 远程挂载调试（GoLand: Go Remote / VSCode: attach remote）：
#   - 默认开启 --continue：服务直接跑通联调，随时 Attach 对应 2xxxx 端口打断点即命中；
#   - 如需在 main() 第一行即挂起等待挂载，追加 --wait 参数。
# ==============================================================================

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

GO_BIN="${GO_BIN:-/usr/local/go/bin/go}"
if [[ ! -x "$GO_BIN" ]]; then
  GO_BIN="$(command -v go)"
fi

DLV_BIN="${DLV_BIN:-/opt/homebrew/bin/dlv}"
if [[ ! -x "$DLV_BIN" ]]; then
  DLV_BIN="$(command -v dlv 2>/dev/null || true)"
fi

RUN_DIR="$ROOT_DIR/tmp/dev-local"
BIN_DIR="$RUN_DIR/bin"
PID_DIR="$RUN_DIR/pids"
LOG_DIR="$RUN_DIR/logs"
mkdir -p "$BIN_DIR" "$PID_DIR" "$LOG_DIR"

ALL_SERVICES=(
  merchant_rpc
  channel_rpc
  ledger_rpc
  payin_rpc
  payout_rpc
  risk_rpc
  notify_rpc
  im_rpc
  analytics_rpc
  ops_rpc
  admin_api
  gateway
  portal
  webhook
)

ADMIN_GROUP=(
  merchant_rpc
  channel_rpc
  ledger_rpc
  payin_rpc
  payout_rpc
  risk_rpc
  notify_rpc
  im_rpc
  analytics_rpc
  ops_rpc
  admin_api
)

CORE_GROUP=(
  merchant_rpc
  channel_rpc
  ledger_rpc
  payin_rpc
  payout_rpc
  ops_rpc
  admin_api
)

# 服务元信息：包路径 | 默认配置基名 | 业务端口 | Delve 端口
svc_meta() {
  case "$1" in
    merchant_rpc)  echo "./app/merchant/rpc|app/merchant/rpc/etc/merchant|19001|29001" ;;
    channel_rpc)   echo "./app/channel/rpc|app/channel/rpc/etc/channel|19002|29002" ;;
    ledger_rpc)    echo "./app/ledger/rpc|app/ledger/rpc/etc/ledger|19003|29003" ;;
    payin_rpc)     echo "./app/payin/rpc|app/payin/rpc/etc/payin|19004|29004" ;;
    payout_rpc)    echo "./app/payout/rpc|app/payout/rpc/etc/payout|19005|29005" ;;
    risk_rpc)      echo "./app/risk/rpc|app/risk/rpc/etc/risk|19006|29006" ;;
    notify_rpc)    echo "./app/notify/rpc|app/notify/rpc/etc/notify|19007|29007" ;;
    im_rpc)        echo "./app/im/rpc|app/im/rpc/etc/im|19008|29008" ;;
    analytics_rpc) echo "./app/analytics/rpc|app/analytics/rpc/etc/analytics|19009|29009" ;;
    ops_rpc)       echo "./app/ops/rpc|app/ops/rpc/etc/ops|19010|29010" ;;
    admin_api)     echo "./app/admin_api|app/admin_api/etc/admin_api|18090|28090" ;;
    gateway)       echo "./app/gateway|app/gateway/etc/gateway|18091|28091" ;;
    portal)        echo "./app/portal|app/portal/etc/portal|18092|28092" ;;
    webhook)       echo "./app/webhook|app/webhook/etc/webhook|18093|28093" ;;
    *) return 1 ;;
  esac
}

resolve_config() {
  local base="$1"
  if [[ -f "${base}.local.yaml" ]]; then
    echo "${base}.local.yaml"
  else
    echo "${base}.yaml"
  fi
}

expand_targets() {
  local default_group="$1"
  shift || true
  local raw=("$@")
  if [[ ${#raw[@]} -eq 0 ]]; then
    raw=("$default_group")
  fi

  local resolved=()
  local item
  for item in "${raw[@]}"; do
    case "$item" in
      all)   resolved+=("${ALL_SERVICES[@]}") ;;
      admin) resolved+=("${ADMIN_GROUP[@]}") ;;
      core)  resolved+=("${CORE_GROUP[@]}") ;;
      *)
        if ! svc_meta "$item" >/dev/null 2>&1; then
          echo "[ERROR] 未知服务或分组: $item" >&2
          echo "可选分组: all / admin / core" >&2
          echo "可选服务: ${ALL_SERVICES[*]}" >&2
          exit 1
        fi
        resolved+=("$item")
        ;;
    esac
  done

  # 保序去重
  local dedup=()
  local seen=" "
  for item in "${resolved[@]}"; do
    if [[ "$seen" != *" $item "* ]]; then
      dedup+=("$item")
      seen+="$item "
    fi
  done
  printf '%s\n' "${dedup[@]}"
}

is_running() {
  local svc="$1"
  local pid_file="$PID_DIR/${svc}.pid"
  if [[ -f "$pid_file" ]]; then
    local pid
    pid="$(cat "$pid_file" 2>/dev/null || true)"
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      return 0
    fi
  fi
  return 1
}

stop_one() {
  local svc="$1"
  local pid_file="$PID_DIR/${svc}.pid"
  local mode_file="$PID_DIR/${svc}.mode"
  if [[ ! -f "$pid_file" ]]; then
    return 0
  fi
  local pid
  pid="$(cat "$pid_file" 2>/dev/null || true)"
  if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
    # 独立会话（setsid）下使用负 PID 终止整个进程组（含 dlv / debugserver / 被调试目标），再补杀主进程
    kill -TERM -- "-$pid" 2>/dev/null || true
    pkill -TERM -P "$pid" 2>/dev/null || true
    kill -TERM "$pid" 2>/dev/null || true
    local i
    for i in $(seq 1 20); do
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -KILL -- "-$pid" 2>/dev/null || true
      pkill -KILL -P "$pid" 2>/dev/null || true
      kill -KILL "$pid" 2>/dev/null || true
    fi
    echo "[STOP]  $svc (pid=$pid)"
  fi
  rm -f "$pid_file" "$mode_file"
}

spawn_detached() {
  local log_file="$1"
  shift
  if command -v perl >/dev/null 2>&1; then
    perl -MPOSIX -e '
      my $log = shift @ARGV;
      my $pid = fork();
      die "fork failed: $!" unless defined $pid;
      if ($pid > 0) { print "$pid\n"; exit 0; }
      POSIX::setsid() or die "setsid failed: $!";
      open STDIN,  "<", "/dev/null";
      open STDOUT, ">", $log;
      open STDERR, ">&STDOUT";
      exec @ARGV or die "exec failed: $!";
    ' "$log_file" "$@"
  else
    nohup "$@" </dev/null >"$log_file" 2>&1 &
    echo "$!"
  fi
}

start_one() {
  local svc="$1"
  local mode="$2"       # run | debug
  local wait_flag="$3"  # 0 | 1

  local meta pkg cfg_base biz_port dlv_port
  meta="$(svc_meta "$svc")"
  IFS='|' read -r pkg cfg_base biz_port dlv_port <<< "$meta"
  local cfg_file
  cfg_file="$(resolve_config "$cfg_base")"
  local log_file="$LOG_DIR/${svc}.log"
  local bin_path="$BIN_DIR/${svc}"

  if is_running "$svc"; then
    local cur_pid cur_mode
    cur_pid="$(cat "$PID_DIR/${svc}.pid")"
    cur_mode="$(cat "$PID_DIR/${svc}.mode" 2>/dev/null || echo run)"
    echo "[SKIP]  $svc 已在运行 (mode=$cur_mode pid=$cur_pid port=$biz_port)"
    return 0
  fi

  # 前置检查业务端口与 Debug 端口是否被外部进程（例如 GoLand 调试进程）占用
  local occ_pid occ_cmd
  occ_pid="$(lsof -tiTCP:"$biz_port" -sTCP:LISTEN 2>/dev/null | head -n 1 || true)"
  if [[ -n "$occ_pid" ]]; then
    occ_cmd="$(ps -p "$occ_pid" -o comm= 2>/dev/null | xargs || echo unknown)"
    if [[ "${FORCE_KILL_PORT:-0}" == "1" ]]; then
      echo "[CLEAN] 清理占用 :$biz_port 的外部进程 (pid=$occ_pid cmd=$occ_cmd)"
      kill -TERM "$occ_pid" 2>/dev/null || true
      sleep 0.3
      kill -KILL "$occ_pid" 2>/dev/null || true
    else
      echo "[FAIL]  $svc 启动取消：端口 :$biz_port 已被外部进程占用 (pid=$occ_pid cmd=$occ_cmd)"
      echo "        请先停掉旧进程，或使用 FORCE_KILL_PORT=1 ./scripts/dev-local.sh ... 自动清理占用端口"
      return 1
    fi
  fi
  if [[ "$mode" == "debug" ]]; then
    occ_pid="$(lsof -tiTCP:"$dlv_port" -sTCP:LISTEN 2>/dev/null | head -n 1 || true)"
    if [[ -n "$occ_pid" ]]; then
      occ_cmd="$(ps -p "$occ_pid" -o comm= 2>/dev/null | xargs || echo unknown)"
      if [[ "${FORCE_KILL_PORT:-0}" == "1" ]]; then
        kill -TERM "$occ_pid" 2>/dev/null || true
        sleep 0.2
      else
        echo "[FAIL]  $svc 启动取消：Debug 端口 :$dlv_port 已被外部进程占用 (pid=$occ_pid cmd=$occ_cmd)"
        return 1
      fi
    fi
  fi

  if [[ "$mode" == "debug" ]]; then
    if [[ -z "$DLV_BIN" || ! -x "$DLV_BIN" ]]; then
      echo "[ERROR] 未找到 Delve (dlv)，请先执行: brew install delve 或 go install github.com/go-delve/delve/cmd/dlv@latest" >&2
      exit 1
    fi
    bin_path="$BIN_DIR/${svc}.debug"
    echo "[BUILD] $svc (debug -N -l)..."
    "$GO_BIN" build -gcflags="all=-N -l" -o "$bin_path" "$pkg"

    local dlv_args=(
      exec "$bin_path"
      --headless
      --listen="127.0.0.1:${dlv_port}"
      --api-version=2
      --accept-multiclient
    )
    if [[ "$wait_flag" != "1" ]]; then
      dlv_args+=(--continue)
    fi
    dlv_args+=(-- -f "$cfg_file")

    local pid
    pid="$(spawn_detached "$log_file" "$DLV_BIN" "${dlv_args[@]}")"
    echo "$pid" > "$PID_DIR/${svc}.pid"
    echo "debug" > "$PID_DIR/${svc}.mode"
    echo "[DEBUG] $svc 启动中 (pid=$pid port=:$biz_port dlv=127.0.0.1:$dlv_port cfg=$cfg_file)"
  else
    echo "[BUILD] $svc..."
    "$GO_BIN" build -o "$bin_path" "$pkg"
    local pid
    pid="$(spawn_detached "$log_file" "$bin_path" -f "$cfg_file")"
    echo "$pid" > "$PID_DIR/${svc}.pid"
    echo "run" > "$PID_DIR/${svc}.mode"
    echo "[START] $svc 启动中 (pid=$pid port=:$biz_port cfg=$cfg_file)"
  fi

  # 校验启动健康度（--wait 模式只校验 Delve 端口监听，其余模式校验业务端口真实监听）
  local check_port="$biz_port"
  if [[ "$mode" == "debug" && "$wait_flag" == "1" ]]; then
    check_port="$dlv_port"
  fi
  local ok=0 i
  for i in $(seq 1 30); do
    if ! kill -0 "$pid" 2>/dev/null; then
      break
    fi
    if lsof -nP -iTCP:"$check_port" -sTCP:LISTEN >/dev/null 2>&1; then
      ok=1
      break
    fi
    if grep -q "execution is paused because your program is panicking" "$log_file" 2>/dev/null; then
      break
    fi
    sleep 0.2
  done
  if [[ "$ok" != "1" ]]; then
    echo "[FAIL]  $svc 未能监听端口 :$check_port，最近日志："
    tail -n 15 "$log_file" 2>/dev/null | sed 's/^/        /'
    stop_one "$svc" >/dev/null 2>&1 || true
    return 1
  fi
  echo "[READY] $svc 已就绪 (listening :$check_port)"
}

print_status() {
  printf "%-15s %-8s %-7s %-8s %-16s %s\n" "SERVICE" "STATUS" "MODE" "PID" "PORT / DLV" "LOG"
  printf "%-15s %-8s %-7s %-8s %-16s %s\n" "---------------" "--------" "-------" "--------" "----------------" "---"
  local svc meta pkg cfg_base biz_port dlv_port
  for svc in "${ALL_SERVICES[@]}"; do
    meta="$(svc_meta "$svc")"
    IFS='|' read -r pkg cfg_base biz_port dlv_port <<< "$meta"
    if is_running "$svc"; then
      local pid mode port_info st
      pid="$(cat "$PID_DIR/${svc}.pid")"
      mode="$(cat "$PID_DIR/${svc}.mode" 2>/dev/null || echo run)"
      st="UP"
      if ! lsof -nP -iTCP:"$biz_port" -sTCP:LISTEN >/dev/null 2>&1; then
        st="WAIT/ERR"
      fi
      if [[ "$mode" == "debug" ]]; then
        port_info=":${biz_port} / :${dlv_port}"
      else
        port_info=":${biz_port}"
      fi
      printf "%-15s %-8s %-7s %-8s %-16s %s\n" "$svc" "$st" "$mode" "$pid" "$port_info" "tmp/dev-local/logs/${svc}.log"
    else
      printf "%-15s %-8s %-7s %-8s %-16s %s\n" "$svc" "DOWN" "-" "-" ":${biz_port}" "-"
    fi
  done
}

usage() {
  cat <<'EOF'
trade_go 本地联调与 Golang Delve 调试管理脚本

命令:
  start [all|admin|core|服务名...]          普通模式编译并后台启动（默认 admin 组）
  debug [--wait] [all|admin|core|服务名...] Delve Headless 调试启动（默认 admin 组，--wait 表示入口挂起等待断点）
  stop [all|admin|core|服务名...]           停止服务（默认 all）
  restart [all|admin|core|服务名...]        普通模式重启
  restart-debug [all|admin|core|服务名...]  Debug 模式重启
  status                                    查看全部 14 个服务运行态与调试端口
  logs <服务名>                             实时追踪指定服务日志
  sync-perms                                同步 acquiring.* 权限码到 platform_admin
  sync-menus                                同步 acquiring.menu.* 菜单树到 platform_admin
  sync-all                                  一键同步权限码与菜单树到 platform_admin

分组预设:
  admin  = admin_api + 全部 10 个 RPC（与 platform_admin 联调推荐）
  core   = admin_api + merchant/channel/ledger/payin/payout/ops（精简联调）
  all    = admin + gateway + portal + webhook（全部 14 个服务）
EOF
}

cmd="${1:-help}"
shift || true

case "$cmd" in
  start)
    targets=()
    while IFS= read -r line; do [[ -n "$line" ]] && targets+=("$line"); done < <(expand_targets "admin" "$@")
    failed=0
    for s in "${targets[@]}"; do
      start_one "$s" "run" "0" || failed=1
    done
    print_status
    exit "$failed"
    ;;
  debug)
    wait_flag="0"
    args=()
    for a in "$@"; do
      if [[ "$a" == "--wait" ]]; then
        wait_flag="1"
      else
        args+=("$a")
      fi
    done
    targets=()
    while IFS= read -r line; do [[ -n "$line" ]] && targets+=("$line"); done < <(expand_targets "admin" "${args[@]+"${args[@]}"}")
    failed=0
    for s in "${targets[@]}"; do
      start_one "$s" "debug" "$wait_flag" || failed=1
    done
    print_status
    exit "$failed"
    ;;
  stop)
    targets=()
    while IFS= read -r line; do [[ -n "$line" ]] && targets+=("$line"); done < <(expand_targets "all" "$@")
    for s in "${targets[@]}"; do
      stop_one "$s"
    done
    ;;
  restart)
    targets=()
    while IFS= read -r line; do [[ -n "$line" ]] && targets+=("$line"); done < <(expand_targets "admin" "$@")
    for s in "${targets[@]}"; do
      stop_one "$s"
    done
    for s in "${targets[@]}"; do
      start_one "$s" "run" "0"
    done
    sleep 0.5
    print_status
    ;;
  restart-debug)
    wait_flag="0"
    args=()
    for a in "$@"; do
      if [[ "$a" == "--wait" ]]; then
        wait_flag="1"
      else
        args+=("$a")
      fi
    done
    targets=()
    while IFS= read -r line; do [[ -n "$line" ]] && targets+=("$line"); done < <(expand_targets "admin" "${args[@]+"${args[@]}"}")
    for s in "${targets[@]}"; do
      stop_one "$s"
    done
    for s in "${targets[@]}"; do
      start_one "$s" "debug" "$wait_flag"
    done
    sleep 0.5
    print_status
    ;;
  status)
    print_status
    ;;
  logs)
    svc="${1:-}"
    if [[ -z "$svc" ]]; then
      echo "用法: $0 logs <服务名>" >&2
      exit 1
    fi
    exec tail -n 100 -f "$LOG_DIR/${svc}.log"
    ;;
  sync-perms)
    cfg="$(resolve_config "app/admin_api/etc/admin_api")"
    echo "[SYNC] 使用配置 $cfg 同步权限码到 platform_admin..."
    "$GO_BIN" run ./app/admin_api -f "$cfg" --sync-permissions
    ;;
  sync-menus)
    cfg="$(resolve_config "app/admin_api/etc/admin_api")"
    echo "[SYNC] 使用配置 $cfg 同步收单菜单树到 platform_admin..."
    "$GO_BIN" run ./app/admin_api -f "$cfg" --sync-menus
    ;;
  sync-all)
    cfg="$(resolve_config "app/admin_api/etc/admin_api")"
    echo "[SYNC] 使用配置 $cfg 同步权限码与收单菜单树到 platform_admin..."
    "$GO_BIN" run ./app/admin_api -f "$cfg" --sync-permissions --sync-menus
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    echo "[ERROR] 未知命令: $cmd" >&2
    usage
    exit 1
    ;;
esac
