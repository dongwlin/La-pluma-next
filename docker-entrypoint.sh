#!/bin/sh
set -e

echo "=== MAA WebUI Docker 启动脚本 ==="

# 容器以 root 启动只为了修复挂载卷属主，随后 drop privileges；应用与 maa-cli 始终
# 以 PUID:PGID 运行。宿主机用户与容器用户不一致时，用 PUID/PGID 对齐即可。
PUID="${PUID:-1000}"
PGID="${PGID:-1000}"

case "$PUID" in *[!0-9]*|'') echo "❌ PUID 必须是数字：$PUID" >&2; exit 1 ;; esac
case "$PGID" in *[!0-9]*|'') echo "❌ PGID 必须是数字：$PGID" >&2; exit 1 ;; esac
# setpriv 会把超出 uid_t 的数值截断成 0，PUID=0 也等于不降权；两者都会让容器
# 以 root 运行，与镜像声明不符，因此只在需要降权时拒绝这些值。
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

# 旧版镜像把可变状态放在 /root 下并以 root 运行。新镜像不再写入这些路径，
# 检测到旧数据时直接失败，避免应用在空目录上启动后看起来“配置全部丢失”。
legacy_found=""
for legacy in /root/.config/maa /root/.local/share/maa /root/.local/state/maa /root/ScrcpyOverWebRTC; do
    if [ -d "$legacy" ] && [ -n "$(ls -A "$legacy" 2>/dev/null)" ]; then
        legacy_found="$legacy_found $legacy"
    fi
done

if [ -n "$legacy_found" ]; then
    cat >&2 <<EOF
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
EOF
    exit 1
fi

# 目录准备与属主修复只在 root 下有意义。
# 只看顶层属主不够：旧镜像以 root 运行时会在挂载卷里留下 root 所有的子目录，
# 顶层却是宿主机用户，跳过递归 chown 会让应用写不进去。因此把修复记录集中写在
# 应用数据卷里，按目标路径记录 PUID:PGID：记录缺失或不匹配就递归修复一次。
# 标记不写进 MAA 目录，避免被 maa-cli 或资源扫描当成未知文件。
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
    ensure_owned /app/server/data
    ensure_owned "${MAA_CONFIG_DIR:-/app/config/maa}"
    ensure_owned "${MAA_DATA_DIR:-/app/data/maa}"
    ensure_owned "${MAA_STATE_DIR:-/app/state/maa}"
    ensure_owned "${LA_PLUMA_WEBRTC_DIR:-/app/data/webrtc}"
    ensure_owned "${HOME:-/app/home}"
    echo "以 ${PUID}:${PGID} 身份运行"
else
    echo "以当前身份 $(id -u):$(id -g) 运行（未请求属主修复）"
fi

# 后续探测、安装与主进程都必须以目标身份执行：MaaCore 与资源要落在应用用户
# 可写的目录里，root 写入会在之后的非 root 运行中变成不可写文件。
if [ "$(id -u)" = "0" ]; then
    run_as_user() {
        setpriv --reuid="$PUID" --regid="$PGID" --clear-groups "$@"
    }
else
    run_as_user() {
        "$@"
    }
fi

# 注意：maa-cli 已在镜像构建时固定到具体 release，但首次 maa install 仍会从
# 上游解析并下载当前 MaaCore/资源；需要完全可复现时请预置 maa-data 与 maa-state 卷。
if ! run_as_user maa version 2>/dev/null | grep -q "MaaCore"; then
    echo "⚠️  MaaCore 未安装或损坏，开始安装..."
    echo "这可能需要几分钟时间，请耐心等待..."

    # 强制安装 MaaCore（避免残留文件导致的问题）
    if run_as_user node /app/apps/server/scripts/install-maa-core.ts; then
        echo "✅ MaaCore 安装成功"
    else
        echo "❌ MaaCore 安装失败，但服务仍会启动"
        echo "你可以稍后在 WebUI 中手动更新"
    fi
else
    echo "✅ MaaCore 已安装"
    run_as_user maa version
fi

# 参考数据不随镜像发布；缺失只提示，不自动联网生成。
training_data_dir="${LA_PLUMA_TRAINING_DATA_DIR:-/app/server/data}"
app_data_dir="/app/server/data"
missing_reference=""
for file in materials.json operator-materials.json; do
    if [ ! -f "$training_data_dir/$file" ]; then
        missing_reference="$missing_reference $file"
    fi
done
if [ ! -f "$app_data_dir/penguin-drop-data.json" ]; then
    missing_reference="$missing_reference penguin-drop-data.json"
fi
if [ -n "$missing_reference" ]; then
    echo "⚠️  参考数据缺失:$missing_reference"
    echo "   养成、掉落相关页面可能为空。请在宿主机生成后挂载到 /app/server/data，"
    echo "   或参考 docs/guides/deployment.md 的“参考数据与运行数据”。"
fi

echo "=== 启动 Node.js 服务器 ==="
if [ "$#" -eq 0 ]; then
    set -- node src/server.ts
fi
if [ "$(id -u)" = "0" ]; then
    exec setpriv --reuid="$PUID" --regid="$PGID" --clear-groups "$@"
fi
exec "$@"
