#!/bin/sh
set -e

echo "=== La Pluma Next 启动脚本 ==="

# 容器以 root 启动只为了修复挂载卷属主，随后 drop privileges；应用进程始终
# 以 PUID:PGID 运行。宿主机用户与容器用户不一致时，用 PUID/PGID 对齐即可。
PUID="${PUID:-1000}"
PGID="${PGID:-1000}"

case "$PUID" in *[!0-9]*|'') echo "❌ PUID 必须是数字：$PUID" >&2; exit 1 ;; esac
case "$PGID" in *[!0-9]*|'') echo "❌ PGID 必须是数字：$PGID" >&2; exit 1 ;; esac
if [ "$(id -u)" = "0" ]; then
    if [ "$PUID" -eq 0 ]; then
        echo "❌ PUID 不能为 0：容器以非 root 身份运行应用，0 等于不降权" >&2
        exit 1
    fi
    if [ "$PGID" -eq 0 ]; then
        echo "❌ PGID 不能为 0" >&2
        exit 1
    fi
    if [ "$PUID" -gt 4294967294 ] || [ "$PGID" -gt 4294967294 ]; then
        echo "❌ PUID/PGID 超出 uid_t 范围：PUID=$PUID PGID=$PGID" >&2
        exit 1
    fi
fi

# 旧版镜像把可变状态放在 /root 下并以 root 运行。检测到旧数据时直接失败，
# 避免应用在空目录上启动后看起来“配置全部丢失”。
legacy_found=""
for legacy in /root/.config/maa /root/.local/share/maa /root/.local/state/maa /root/ScrcpyOverWebRTC; do
    if [ -d "$legacy" ] && [ -n "$(ls -A "$legacy" 2>/dev/null)" ]; then
        legacy_found="$legacy_found $legacy"
    fi
done

if [ -n "$legacy_found" ]; then
    cat >&2 <<LEGACY
❌ 检测到旧版数据目录:$legacy_found

新镜像以非 root 身份运行，可变状态已迁出 /root，旧挂载点不再生效。请更新
docker run / compose 的挂载点后重新启动（原数据会保留，可先备份再移动）：

  /root/.config/maa         -> /app/config/maa
  /root/.local/share/maa    -> /app/data/maa
  /root/.local/state/maa    -> /app/state/maa
  /root/ScrcpyOverWebRTC    -> /app/data/webrtc
  /app/server/data          -> /app/server/data（路径不变）

同时按宿主机用户设置 PUID/PGID（示例取当前用户：PUID=\$(id -u) PGID=\$(id -g)）。
迁移步骤见 docs/guides/deployment.md 的“从旧挂载点升级”。
LEGACY
    exit 1
fi

OWNERSHIP_MARKERS="/app/server/data/.lapluma-ownership"
ensure_owned() {
    dir="$1"
    mkdir -p "$dir"
    expected="$PUID:$PGID"
    name="$(printf '%s' "$dir" | sed 's#^/##; s#/#_#g')"
    marker="$OWNERSHIP_MARKERS/$name"
    if [ -f "$marker" ] && [ "$(cat "$marker" 2>/dev/null)" = "$expected" ]; then
        return
    fi
    echo "修正目录属主：$dir -> $expected"
    chown -R "$PUID:$PGID" "$dir"
    mkdir -p "$OWNERSHIP_MARKERS"
    printf '%s' "$expected" > "$marker"
    chown "$PUID:$PGID" "$OWNERSHIP_MARKERS" "$marker"
}

if [ "$(id -u)" = "0" ]; then
    ensure_owned "${LA_PLUMA_DATA_DIR:-/app/server/data}"
    ensure_owned "${MAA_CONFIG_DIR:-/app/config/maa}"
    ensure_owned "${MAA_DATA_DIR:-/app/data/maa}"
    ensure_owned "${MAA_STATE_DIR:-/app/state/maa}"
    ensure_owned "${LA_PLUMA_WEBRTC_DIR:-/app/data/webrtc}"
    ensure_owned "${HOME:-/app/home}"
    echo "以 ${PUID}:${PGID} 身份运行"
else
    echo "以当前身份 $(id -u):$(id -g) 运行（未请求属主修复）"
fi

if [ "$#" -eq 0 ]; then
    set -- lpn-server
fi

core_dir="${LA_PLUMA_CORE_DIR:-${MAA_DATA_DIR:-/app/data/maa}}"
resource_dir="${LA_PLUMA_RESOURCE_DIR:-$core_dir}"
has_core=0
if [ -f "$core_dir/libMaaCore.so" ] || [ -f "$core_dir/lib/libMaaCore.so" ]; then
    has_core=1
fi
if [ "$1" = "lpn-server" ] && [ "$has_core" -eq 0 ]; then
    case "${2:-}" in
        core|resource)
            ;;
        *)
            echo "⚠️  未检测到 MaaCore：$core_dir"
            echo "   可运行：lpn-server core install --version <版本> --dir $core_dir"
            echo "   并运行：lpn-server resource install --dir $resource_dir"
            echo "   服务仍会启动，Core 安装/连接完成前执行准入保持关闭。"
            ;;
    esac
fi

data_dir="${LA_PLUMA_DATA_DIR:-/app/server/data}"
missing_reference=""
for file in materials.json material-formulas.json operator-materials.json penguin-drop-data.json; do
    if [ ! -f "$data_dir/$file" ]; then
        missing_reference="$missing_reference $file"
    fi
done
if [ -n "$missing_reference" ]; then
    echo "⚠️  参考数据缺失:$missing_reference"
    echo "   养成与掉落相关页面可能为空。请在宿主机准备并挂载到 $data_dir。"
fi

if [ "$(id -u)" = "0" ]; then
    exec setpriv --reuid="$PUID" --regid="$PGID" --clear-groups "$@"
fi
exec "$@"
