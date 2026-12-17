#!/bin/sh
# 同一入口用于源码目录、解压目录和 systemd 安装目录。
set -eu
umask 077
app=sslplatform
unit=$app.service
usage() {
    printf '%s\n' "用法: $app.sh {start|stop|restart|status|logs}"
    exit 2
}
fail() { printf '%s\n' "$*" >&2; exit 1; }
[ "$#" -eq 1 ] || usage
case "$1" in start|stop|restart|status|logs) ;; *) usage ;; esac

cd -P "$(dirname "$0")"
if [ "${PWD##*/}" = scripts ] && [ -f ../go.mod ]; then cd -P ..; fi
root=$PWD
bin=$root/$app
record=run/$app.pid
log=logs/$app.log

# 仅在确定没有同名服务时允许独立运行。容器可能只有 systemctl 客户端。
state=not-found
if command -v systemctl >/dev/null 2>&1; then
    if ! state=$(LC_ALL=C systemctl show "$unit" --property=LoadState --value 2>&1); then
        case "$state" in
            *"System has not been booted with systemd"*) state=not-found ;;
            *) fail "无法查询 $unit: ${state:-systemctl 调用失败}" ;;
        esac
    fi
elif [ -d /run/systemd/system ] || [ "$(cat /proc/1/comm)" = systemd ]; then
    fail "systemd 正在运行，但未找到 systemctl"
fi
case "$state" in
    not-found)
        for path in /etc/systemd/system /run/systemd/system /usr/lib/systemd/system; do
            if [ -e "$path/$unit" ] || [ -L "$path/$unit" ]; then
                fail "发现 $path/$unit，但服务未加载，请检查 systemd"
            fi
        done ;;
    loaded)
        dir=$(systemctl show "$unit" --property=WorkingDirectory --value) ||
            fail "无法查询 $unit 的 WorkingDirectory"
        [ "$dir" = "$root" ] || fail "$unit 指向 $dir，当前目录为 $root"
        case "$1" in
            logs) exec journalctl -u "$unit" -n 100 -f --no-pager ;;
            status) exec systemctl --no-pager status "$unit" ;;
            *) exec systemctl "$1" "$unit" ;;
        esac ;;
    *) fail "$unit 加载状态异常: $state" ;;
esac

[ -r /proc/self/stat ] || fail "独立运行需要 Linux /proc"
[ "$1" != logs ] || exec tail -n 100 -F -- "$log"
mkdir -p run
exec 9>"run/$app.lock"
flock -x 9

# /proc/PID/stat 的 comm 字段可以包含空格和括号。去掉它之后第 20 项是启动时钟。
identity() {
    ticks=$(awk '{sub(/^.*\) /,""); if ($1!="Z" && $20) print $20}' "/proc/$1/stat" 2>/dev/null) || return 1
    [ -n "$ticks" ] || return 1
    inode=$(stat -Lc '%d:%i' "/proc/$1/exe" 2>/dev/null) || return 1
    printf '%s %s %s\n' "$1" "$ticks" "$inode"
}

running() {
    [ -f "$record" ] || return 1
    saved=$(cat "$record") || fail "无法读取 $record"
    pid=${saved%% *}
    case "$pid" in ''|0*|1|*[!0-9]*) fail "无效的进程记录 $record" ;; esac
    [ -d "/proc/$pid" ] || return 1
    owner=$(stat -c %u "/proc/$pid" 2>/dev/null) || return 1
    [ "$owner" = "$(id -u)" ] || fail "请使用启动程序的账号管理进程"
    current=$(identity "$pid") || {
        if [ -d "/proc/$pid" ] && ! grep -q '^State:.*Z' "/proc/$pid/status" 2>/dev/null; then
            fail "无法确认进程 $pid 的身份"
        fi
        return 1
    }
    [ "$current" = "$saved" ] || return 1
    exe=$(readlink "/proc/$pid/exe") || return 1
    [ "$exe" = "$bin" ] || [ "$exe" = "$bin (deleted)" ] || fail "进程 $pid 的程序路径不匹配"
    [ "$(readlink "/proc/$pid/cwd")" = "$root" ] || fail "进程 $pid 的工作目录不匹配"
}

start() {
    if running; then echo "$app 已运行 PID=$pid"; return; fi
    [ -f "$bin" ] || fail "未找到 $bin"
    [ -x "$bin" ] || chmod u+x "$bin"
    [ -r configs/application.yaml ] || fail "缺少 configs/application.yaml"
    mkdir -p logs
    export APP_BASE_DIR="$root" APP_CONFIG_DIR="$root/configs"
    # 子进程不能继承锁，否则下一次管理操作会永远阻塞。
    nohup "$bin" 9>&- </dev/null >>"$log" 2>&1 &
    child=$!
    sleep 1
    if ! identity "$child" > "$record.tmp" || [ "$(readlink "/proc/$child/exe")" != "$bin" ]; then
        rm -f "$record.tmp"
        fail "启动失败，请检查 $log"
    fi
    mv -f "$record.tmp" "$record"
    echo "$app 已启动 PID=$child"
}

stop() {
    if ! running; then rm -f "$record"; echo "$app 已停止"; return; fi
    kill -TERM "$pid" || fail "无法发送 SIGTERM，保留 $record"
    remaining=30
    while running; do
        [ "$remaining" -gt 0 ] || fail "等待 PID=$pid 退出超时，保留 $record"
        sleep 1
        remaining=$((remaining - 1))
    done
    rm -f "$record"
    echo "$app 已停止"
}

case "$1" in
    start) start ;;
    stop) stop ;;
    restart) stop; start ;;
    status)
        if running; then echo "$app 运行中 PID=$pid"; exit 0; fi
        echo "$app 已停止"
        exit 3 ;;
esac
