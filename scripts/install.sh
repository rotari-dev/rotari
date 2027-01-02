#!/bin/sh
# Installs the latest (or a pinned) rotari release binary.
#
#   curl -fsSL https://raw.githubusercontent.com/rotari-dev/rotari/main/scripts/install.sh | sh
#
# Environment variables:
#   ROTARI_VERSION      release tag to install, e.g. "v0.3.0" (default: latest)
#   ROTARI_INSTALL_DIR  directory to install the binary into (default: ~/.local/bin)
#   NO_COLOR            set to any value to print without colors

set -eu

repo="rotari-dev/rotari"
version="${ROTARI_VERSION:-latest}"
install_dir="${ROTARI_INSTALL_DIR:-$HOME/.local/bin}"

# Every message goes to stderr, in color only when that is a terminal.
bold='' dim='' red='' green='' yellow='' cyan='' reset=''
curl_progress='-sS'
if [ -t 2 ]; then
    curl_progress='--progress-bar'
    if [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != "dumb" ]; then
        esc=$(printf '\033')
        bold="${esc}[1m" dim="${esc}[2m" red="${esc}[31m" green="${esc}[32m"
        yellow="${esc}[33m" cyan="${esc}[36m" reset="${esc}[0m"
    fi
fi

say() { printf '%s\n' "$*" >&2; }
fail() {
    say "${red}✘ $*${reset}"
    exit 1
}

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')

if [ "$version" = "latest" ]; then
    url="https://github.com/${repo}/releases/latest/download/rotari-${os}-${arch}"
else
    url="https://github.com/${repo}/releases/download/${version}/rotari-${os}-${arch}"
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

say "Setting up ${bold}rotari${reset}..."
say "${dim}${url}${reset}"
curl -fL "$curl_progress" "$url" -o "$tmp" || fail "Could not download ${url}"

mkdir -p "$install_dir"
install -m 755 "$tmp" "$install_dir/rotari"

version_output=$("$install_dir/rotari" version) ||
    fail "Installed ${install_dir}/rotari, but 'rotari version' failed"
installed_version=$(printf '%s\n' "$version_output" | sed -n '1s/^rotari //p')

say ""
say "${green}✔ rotari successfully installed!${reset}"
say ""
say "  ${dim}Version:${reset}  ${cyan}${installed_version}${reset}"
say "  ${dim}Location:${reset} ${cyan}${install_dir}/rotari${reset}"
say ""
case ":$PATH:" in
*":${install_dir}:"*) ;;
*)
    say "  ${yellow}Add ${install_dir} to your PATH to run 'rotari' directly.${reset}"
    say ""
    ;;
esac
say "  Next: Run ${bold}'rotari completion install'${reset} to set up shell completion"
