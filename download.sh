#!/bin/sh
# 从 GitHub Release 下载插件包并校验 SHA-256，供不装 Go 的服务器（如 UAT）使用。
#
#   ./download.sh [插件 id] [版本]
#
# 默认下载 helloworld 1.0.3；版本可写 1.0.3 或 v1.0.3。架构按本机自动判断，也可用
# ARCH=amd64 或 ARCH=arm64 指定；REPO 可改仓库（默认 vndroid/iecho-plugins）。包与校验清单下载到
# 当前目录。需要 wget（GNU）、jq、sha256sum。默认仓库是公开的，不需要令牌；从私有仓库下载
# （如 iEcho 仓库里本仓库建立之前的插件 Release）时设置 GITHUB_TOKEN：细粒度令牌在
# Repository permissions 中把 Contents 设为 Read-only，经典令牌勾选 repo。
set -eu

REPO=${REPO:-vndroid/iecho-plugins}
ID=${1:-helloworld}
VERSION=${2:-1.0.3}
VERSION=${VERSION#v}
TAG="plugin/$ID/v$VERSION"
API="https://api.github.com/repos/$REPO"

die() { echo "Error: $*" >&2; exit 1; }

# 缺少任一命令（常见的是 jq）就提前退出，不发任何请求
for cmd in wget jq sha256sum; do
  command -v "$cmd" >/dev/null 2>&1 || die "required command not found: $cmd (install it first, e.g. apt install $cmd)"
done

# 未指定 ARCH 时按本机架构选择
if [ -z "${ARCH:-}" ]; then
  case $(uname -m) in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "unsupported machine architecture $(uname -m); set ARCH=amd64 or ARCH=arm64" ;;
  esac
fi
case $ARCH in amd64 | arm64) ;; *) die "ARCH must be amd64 or arm64, got $ARCH" ;; esac

PACKAGE="$ID-$VERSION-linux-$ARCH.tar.gz"
SUMS="$ID-$VERSION-SHA256SUMS"

# 设置了 GITHUB_TOKEN 才附加认证头，公开仓库不需要。
# wget 遇到 401 不输出内容、以 6 退出；其他错误靠 --content-on-error 保留 GitHub 的说明
rc=0
release=$(wget -q --content-on-error -O- ${GITHUB_TOKEN:+"--header=Authorization: Bearer $GITHUB_TOKEN"} \
  --header="Accept: application/vnd.github+json" "$API/releases/tags/$TAG") || rc=$?
if [ "$rc" -ne 0 ]; then
  [ "$rc" -ne 6 ] || die "the token is invalid or expired (GitHub returned 401)"
  message=$(printf '%s' "$release" | jq -r '.message // empty' 2>/dev/null || true)
  case $message in
    "Bad credentials") die "the token is invalid or expired (GitHub: $message)" ;;
    # 私有仓库在令牌无权读取时同样返回 Not Found，两种原因无法区分
    "Not Found") die "release $TAG not found: the tag does not exist, or $REPO is private and GITHUB_TOKEN is missing or cannot read it" ;;
    "") die "cannot reach the GitHub API (network error or no reason given): $API/releases/tags/$TAG" ;;
    *) die "cannot read release $TAG (GitHub: $message)" ;;
  esac
fi

# 按文件名取资产 ID，取不到说明 Release 中没有对应附件
asset_id() {
  printf '%s' "$release" | jq -r --arg name "$1" '.assets[] | select(.name == $name) | .id' | head -n 1
}

# 下载失败或得到空文件时删除残留，避免误用不完整的文件
download() {
  id=$(asset_id "$1")
  [ -n "$id" ] || die "release $TAG has no asset named $1"
  if ! wget -q ${GITHUB_TOKEN:+"--header=Authorization: Bearer $GITHUB_TOKEN"} --header="Accept: application/octet-stream" -O "$1" "$API/releases/assets/$id"; then
    rm -f "$1"
    die "failed to download $1"
  fi
  [ -s "$1" ] || { rm -f "$1"; die "downloaded $1 is empty"; }
}

download "$SUMS"
download "$PACKAGE"

grep -F -- "  $PACKAGE" "$SUMS" | sha256sum -c - || die "checksum verification failed for $PACKAGE"
echo "Downloaded and verified: $PWD/$PACKAGE"
