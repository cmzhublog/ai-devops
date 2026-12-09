#!/usr/bin/env bash
set -euo pipefail
umask 077
if [[ "$(id -u)" != 0 || $# != 3 ]]; then
  printf '%s\n' 'Usage (root): install.sh /trusted/agent /private/enrollment.json EXPECTED_SHA256' >&2
  exit 1
fi
agent_binary="$1"
enrollment_bundle="$2"
expected_sha256="$3"
[[ "$expected_sha256" =~ ^[0-9a-f]{64}$ ]] || { printf '%s\n' 'Invalid expected digest' >&2; exit 1; }
[[ -f "$agent_binary" && ! -L "$agent_binary" && -f "$enrollment_bundle" && ! -L "$enrollment_bundle" ]] || exit 1
actual_sha256="$(sha256sum -- "$agent_binary")"
[[ "${actual_sha256%% *}" == "$expected_sha256" ]] || { printf '%s\n' 'Agent digest mismatch' >&2; exit 1; }
[[ ! -e /var/lib/ai-devops-agent/identity.json ]] || { printf '%s\n' 'Existing identity found; this bootstrap installer does not overwrite registered hosts.' >&2; exit 1; }
version="$("$agent_binary" --version)"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
command -v systemctl >/dev/null
if ! id ai-devops-agent >/dev/null 2>&1; then
  useradd --system --home-dir /var/lib/ai-devops-agent --shell /usr/sbin/nologin ai-devops-agent
fi
[[ "$(id -u ai-devops-agent)" != 0 ]] || exit 1
install -d -m 0755 /opt/ai-devops-agent/releases /etc/ai-devops-agent
install -d -m 0755 "/opt/ai-devops-agent/releases/$version"
install -m 0755 "$agent_binary" "/opt/ai-devops-agent/releases/$version/agent"
ln -sfn "releases/$version" /opt/ai-devops-agent/current
install -d -m 0700 -o ai-devops-agent -g ai-devops-agent /var/lib/ai-devops-agent
install -m 0600 -o ai-devops-agent -g ai-devops-agent "$enrollment_bundle" /var/lib/ai-devops-agent/enrollment.json
script_root="$(cd "$(dirname "$0")" && pwd)"
if [[ ! -f /etc/ai-devops-agent/config.json ]]; then
  install -m 0644 "$script_root/config.example.json" /etc/ai-devops-agent/config.json
fi
install -m 0644 "$script_root/ai-devops-agent.service" /etc/systemd/system/ai-devops-agent.service
systemctl daemon-reload
systemctl enable --now ai-devops-agent.service
printf '%s\n' 'Agent started. Verify its fingerprint in the asset Agent panel before confirming the binding.'
