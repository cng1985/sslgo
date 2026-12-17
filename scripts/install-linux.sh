#!/bin/sh
# 安装可信发布包，或从源码目录安装本机编译的程序。
set -eu
umask 077
app=sslplatform
unit=$app.service
home=/opt/sslplatform
data=/var/lib/sslplatform
configs=$home/configs
envfile=$configs/$app.env
unitfile=/etc/systemd/system/$unit
legacy=/etc/sslplatform
here=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
source_root=
if [ "${here##*/}" = scripts ] && [ -f "$here/../go.mod" ]; then
    source_root=$(dirname "$here")
fi

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }
usage() {
    cat <<'HELP'
用法: sh install-linux.sh [install] [--addr HOST:PORT] [--bin PATH | --build]
      sh install-linux.sh status
      sh install-linux.sh uninstall [--purge]
默认校验并安装同目录发布包。--bin 和 --build 仅适用于源码目录。
--addr 仅首次安装使用，默认 127.0.0.1:8080。
卸载保留配置、备份和数据。--purge 同时删除安装目录和数据目录。
HELP
}

action=install
addr=127.0.0.1:8080
binary=
build=no
purge=no
case ${1:-} in install|uninstall|status) action=$1; shift ;; esac
while [ "$#" -gt 0 ]; do
    case "$1" in
        -h|--help) usage; exit 0 ;;
        --addr|--bin)
            if ! { [ "$action" = install ] && [ "$#" -ge 2 ] && [ -n "$2" ]; }; then fail "$1 需要参数"; fi
            if [ "$1" = --addr ]; then addr=$2; else binary=$2; fi
            shift ;;
        --build) [ "$action" = install ] || fail "仅安装时可构建"; build=yes ;;
        --purge) [ "$action" = uninstall ] || fail "仅卸载时可清除"; purge=yes ;;
        *) usage >&2; exit 2 ;;
    esac
    shift
done
if [ "$action" = status ]; then exec systemctl --no-pager status "$unit"; fi
[ "$(id -u)" = 0 ] || fail "请以 root 身份运行安装脚本"
[ "$(uname -s)" = Linux ] || fail "仅支持 Linux"
[ "$build" = no ] || [ -z "$binary" ] || fail "--bin 与 --build 不能同时使用"
[ "$here" != "$home" ] || fail "请从独立发布目录运行安装程序"
exec 8>"/run/$app-install.lock"
flock -n 8 || fail "已有安装操作正在进行"

state=$(systemctl show "$unit" --property=LoadState --value) || fail "无法查询 systemd"
old=no
case "$state" in
    not-found) [ ! -e "$unitfile" ] || fail "存在未加载的 Unit，请先检查 systemd" ;;
    loaded)
        if ! { [ -f "$unitfile" ] && [ ! -L "$unitfile" ]; }; then fail "同名 Unit 不属于本安装目录"; fi
        dir=$(systemctl show "$unit" --property=WorkingDirectory --value) || fail "无法查询服务目录"
        case "$dir" in
            "$home") grep -Fxq "ExecStart=$home/$app" "$unitfile" || fail "同名服务程序不匹配" ;;
            "$data")
                grep -Fxq "ExecStart=/usr/local/bin/$app" "$unitfile" || fail "同名服务程序不匹配"
                old=yes ;;
            *) fail "同名服务指向 $dir，拒绝覆盖" ;;
        esac ;;
    *) fail "无法操作该 Unit，LoadState=$state" ;;
esac

if [ "$action" = uninstall ]; then
    [ "$old" = no ] || fail "请使用旧版安装器卸载旧服务"
    if [ "$state" = loaded ]; then
        systemctl disable --now "$unit"
        rm -f "$unitfile"
        systemctl daemon-reload
    fi
    rm -f "$home/$app" "$home/$app.sh"
    if [ "$purge" = yes ]; then
        rm -rf "$home" "$data"
    else
        echo "已保留 $configs、$home/backups 和 $data"
    fi
    exit 0
fi

for tool in curl sha256sum od runuser; do command -v "$tool" >/dev/null || fail "缺少 $tool"; done
case "$(uname -m)" in
    x86_64|amd64) arch=amd64; machine='62 0' ;;
    aarch64|arm64) arch=arm64; machine='183 0' ;;
    armv[567]l) arch=$(uname -m | sed 's/l$//'); machine='40 0' ;;
    i?86) arch=386; machine='3 0' ;;
    *) fail "不支持的处理器架构" ;;
esac
if [ -z "$source_root" ]; then
    if ! { [ -z "$binary" ] && [ "$build" = no ]; }; then fail "发布包不能替换校验目标"; fi
    templates=$here/configs
    binary=$here/$app
    (
        cd "$here"
        for file in "$app" "$app.sh" install-linux.sh VERSION.txt configs/application.yaml configs/application-dev.yaml configs/application-pro.yaml; do
            if ! { [ -f "$file" ] && [ ! -L "$file" ]; }; then fail "缺少发布文件 $file"; fi
            digest=$(sha256sum -- "$file")
            grep -Fxq "$digest" SHA256SUMS.txt || fail "发布校验失败: $file"
        done
        grep -Fxq "platform=linux/$arch" VERSION.txt || fail "发布包架构与主机不匹配"
    )
else
    templates=$source_root/configs
    if [ -z "$binary" ]; then
        binary=$source_root/$app
        [ -f "$binary" ] || binary=$source_root/bin/$app
    fi
fi

if ! { [ ! -L "$home" ] && [ ! -L "$data" ] && [ ! -L "$configs" ]; }; then fail "安装目录不能是符号链接"; fi
[ -d "$home" ] || install -d -m 0755 "$home"
stage=$(mktemp -d "$home/.install.XXXXXXXX")
unit_tmp=
# shellcheck disable=SC2317 # EXIT trap
cleanup() {
    rm -rf "$stage"
    if [ -n "$unit_tmp" ]; then rm -f "$unit_tmp"; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
if [ "$build" = yes ]; then
    [ -s "$source_root/web/dist/index.html" ] || fail "请先在 web 目录执行 npm ci 和 npm run build"
    (
        cd "$source_root"
        commit=$(git rev-parse --verify HEAD)
        stamped=$(date -u +%Y-%m-%dT%H:%M:%SZ)
        info=sslplatform/internal/appinfo
        CGO_ENABLED=0 go build -trimpath -ldflags "-X $info.Commit=$commit -X $info.BuildTime=$stamped" -o "$stage/$app" ./cmd/server
    )
else
    [ -s "$binary" ] || fail "未找到 $binary，请先构建发布包"
    install -m 0755 "$binary" "$stage/$app"
fi
install -m 0755 "$here/$app.sh" "$stage/$app.sh"
chmod 0755 "$stage" "$stage/$app"
[ "$(od -An -N4 -tx1 "$stage/$app" | tr -d ' ')" = 7f454c46 ] || fail "需要 Linux ELF 程序"
[ "$(od -An -j18 -N2 -tu1 "$stage/$app" | xargs)" = "$machine" ] || fail "程序架构与主机不匹配"

if ! id "$app" >/dev/null 2>&1; then
    useradd --system --user-group --home-dir "$data" --no-create-home --shell /usr/sbin/nologin "$app"
fi
if ! { [ "$(id -u "$app")" != 0 ] && [ "$(id -gn "$app")" = "$app" ]; }; then fail "请检查专用服务账号和同名组"; fi
if [ ! -d "$data" ]; then install -d -o "$app" -g "$app" -m 0750 "$data"; fi
if [ ! -d "$configs" ]; then install -d -g "$app" -m 0750 "$configs"; fi
for file in application.yaml application-pro.yaml application-dev.yaml; do
    if [ ! -e "$configs/$file" ]; then
        template=$templates/$file
        if [ "$old" = yes ] && [ "$file" = application.yaml ]; then template=$legacy/config.yaml; fi
        install -g "$app" -m 0640 "$template" "$configs/$file"
    fi
    [ -s "$configs/$file" ] || fail "配置文件为空: $file"
done

validate_addr() {
    case "$1" in *[!a-zA-Z0-9.:_\[\]-]*) fail "非法监听地址" ;; esac
    printf '%s\n' "$1" | grep -Eq '^([a-zA-Z0-9.-]*|\[[0-9a-fA-F:]+\]):[0-9]{1,5}$' || fail "请检查 SSL_SERVER_ADDR"
    port=${1##*:}
    if [ "$port" -lt 1 ] || [ "$port" -gt 65535 ]; then fail "端口无效"; fi
}
random_hex() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
if [ ! -e "$envfile" ]; then
    if [ "$old" = yes ]; then
        [ -s "$legacy/$app.env" ] || fail "缺少旧版环境文件"
        sed '/^SSL_CONFIG=/d' "$legacy/$app.env" > "$stage/env"
    else
        validate_addr "$addr"
        jwt=$(random_hex)
        password=$(random_hex)
        if ! { [ "${#jwt}" = 64 ] && [ "${#password}" = 64 ]; }; then fail "随机凭据生成失败"; fi
        printf 'SSL_SERVER_ADDR=%s\nSSL_JWT_SECRET=%s\nSSL_ADMIN_USER=admin\nSSL_ADMIN_PASSWORD=%s\n' \
            "$addr" "$jwt" "$password" > "$stage/env"
    fi
    install -m 0600 "$stage/env" "$envfile"
fi
addr=$(awk -F= '$1=="SSL_SERVER_ADDR"{addr=$2} END{print addr}' "$envfile")
validate_addr "$addr"
case "${addr%:*}" in ''|0.0.0.0|'[::]') addr=127.0.0.1:$port ;; esac

# 预检不启动服务、不执行迁移。实际环境变量在 ExecStartPre 中再次校验。
run_candidate() {
    runuser -u "$app" -- env -i APP_BASE_DIR="$home" APP_CONFIG_DIR="$configs" \
        APP_DATA_DIR="$data" APP_PROFILE=pro "$stage/$app" "$1"
}
version=$(run_candidate --version) || fail "候选程序无法运行"
case "$version" in "sslplatform "*" commit="*" built="*) ;; *) fail "未知的程序版本格式" ;; esac
run_candidate --check-config || fail "候选配置无效"

unit_tmp=$(mktemp "$unitfile.XXXXXXXX")
cat > "$unit_tmp" <<UNIT
[Unit]
Description=SSLPlatform certificate manager
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$app
Group=$app
WorkingDirectory=$home
Environment=APP_PROFILE=pro APP_BASE_DIR=$home APP_CONFIG_DIR=$configs APP_DATA_DIR=$data
EnvironmentFile=$envfile
ExecStartPre=$home/$app --check-config
ExecStart=$home/$app
Restart=on-failure
RestartSec=3s
KillSignal=SIGTERM
TimeoutStopSec=45s
KillMode=mixed
UMask=0077
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
UNIT
chmod 0644 "$unit_tmp"

if [ "$old" = no ]; then
    runuser -u "$app" -- test -w "$data" || fail "服务账号不可写入 $data"
fi
# 发布目录可能是普通用户启动的；仍由记录所有者执行独立停机。
stop_standalone() {
    pid_file=$1/run/$app.pid
    [ -f "$pid_file" ] || return 0
    owner=$(stat -c %U "$pid_file")
    [ "$owner" != UNKNOWN ] || fail "找不到启动账号，请先手动停止 $pid_file 对应的实例"
    (cd "$1" && runuser -u "$owner" -- sh "$2" stop)
}
if [ "$state" = loaded ]; then
    install -d -m 0700 "$home/backups"
    backup=$(mktemp -d "$home/backups/$(date -u +%Y%m%dT%H%M%SZ).XXXXXXXX")
    previous=$home/$app
    if [ "$old" = yes ]; then previous=/usr/local/bin/$app; fi
    cp -p "$previous" "$backup/$app"
    cp -p "$unitfile" "$backup/$unit"
    if [ -f "$home/$app.sh" ]; then cp -p "$home/$app.sh" "$backup/"; fi
    cat > "$backup/RESTORE.txt" <<RESTORE
停止服务，先验证旧程序兼容迁移后的数据库；必要时使用匹配的离线备份和密钥恢复。
确认兼容后将 $backup/$app 还原到 $previous，将 $backup/$unit 还原到 $unitfile。
如有 $app.sh，一并还原到 $home。核对配置、数据目录权限及运行账号后执行
systemctl daemon-reload 和 systemctl restart $unit，再检查 /health/ready。
本目录不包含数据库备份，禁止未经验证直接回切旧程序。
RESTORE
    echo "旧程序和 Unit 恢复说明: $backup/RESTORE.txt"
    systemctl stop "$unit"
    if [ "$old" = yes ]; then
        chown -R -h "$app:$app" "$data"
        runuser -u "$app" -- test -w "$data" || fail "服务账号不可写入 $data"
    fi
else
    if [ -n "$source_root" ]; then
        stop_standalone "$source_root" "scripts/$app.sh"
    else
        stop_standalone "$here" "$app.sh"
    fi
fi
mv -f "$stage/$app" "$home/$app"
mv -f "$stage/$app.sh" "$home/$app.sh"
mv -f "$unit_tmp" "$unitfile"
unit_tmp=
systemctl daemon-reload
if [ "$state" = loaded ]; then systemctl restart "$unit"; else systemctl enable --now "$unit"; fi
attempt=0
while [ "$attempt" -lt 30 ]; do
    if systemctl is-active --quiet "$unit" &&
        [ "$(curl -q --noproxy '*' -s --max-time 2 -o /dev/null -w '%{http_code}' "http://$addr/health/ready")" = 200 ]; then
        echo "$version 已就绪，管理入口 $home/$app.sh"
        echo "初始凭据位于 $envfile，首次登录后请修改密码"
        exit 0
    fi
    attempt=$((attempt + 1))
    sleep 1
done
fail "服务未就绪，请执行 journalctl -u $unit -n 100 并在核对数据库兼容性后处理"
