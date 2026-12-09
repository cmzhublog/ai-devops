#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
mkdir -p .local/certs
if [[ ! -f .local/certs/ca.crt ]]; then
  openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 365 -subj '/CN=AI DevOps Local CA' -keyout .local/certs/ca.key -out .local/certs/ca.crt 2>/dev/null
fi
if [[ ! -f .local/certs/database.crt ]]; then
  openssl req -newkey rsa:3072 -nodes -subj '/CN=database' -keyout .local/certs/database.key -out .local/certs/database.csr 2>/dev/null
  cat > .local/certs/database.ext <<'EOF'
subjectAltName=DNS:database,DNS:localhost,IP:127.0.0.1
extendedKeyUsage=serverAuth
keyUsage=digitalSignature,keyEncipherment
basicConstraints=CA:FALSE
EOF
  openssl x509 -req -in .local/certs/database.csr -CA .local/certs/ca.crt -CAkey .local/certs/ca.key -CAcreateserial -days 90 -sha256 -extfile .local/certs/database.ext -out .local/certs/database.crt 2>/dev/null
fi
if [[ ! -f .local/certs/server.crt ]]; then
  openssl req -newkey rsa:3072 -nodes -subj '/CN=localhost' -keyout .local/certs/server.key -out .local/certs/server.csr 2>/dev/null
  cat > .local/certs/server.ext <<'EOF'
subjectAltName=DNS:localhost,DNS:database,DNS:api,IP:127.0.0.1
extendedKeyUsage=serverAuth
keyUsage=digitalSignature,keyEncipherment
basicConstraints=CA:FALSE
EOF
  openssl x509 -req -in .local/certs/server.csr -CA .local/certs/ca.crt -CAkey .local/certs/ca.key -CAcreateserial -days 90 -sha256 -extfile .local/certs/server.ext -out .local/certs/server.crt 2>/dev/null
fi
# Agent server TLS and machine-signing CA are separate trust purposes.
if [[ ! -f .local/certs/agent-ca.crt && ! -f .local/certs/agent-ca.key ]]; then
  openssl genpkey -algorithm ED25519 -out .local/certs/agent-ca.key 2>/dev/null
  openssl req -new -x509 -key .local/certs/agent-ca.key -days 365 -subj '/CN=AI DevOps Local Machine CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign' -out .local/certs/agent-ca.crt 2>/dev/null
fi
if [[ ! -f .local/certs/agent-ca.crt || ! -f .local/certs/agent-ca.key ]]; then
  printf '%s\n' 'Agent CA is incomplete; recover the existing CA instead of replacing its identity.' >&2
  exit 1
fi
if [[ ! -f .local/certs/agent-server.crt ]]; then
  openssl req -newkey rsa:3072 -nodes -subj '/CN=localhost' -keyout .local/certs/agent-server.key -out .local/certs/agent-server.csr 2>/dev/null
  cat > .local/certs/agent-server.ext <<'EXT'
subjectAltName=DNS:localhost,DNS:agent-gateway,DNS:gateway,DNS:enroll.ops.local,DNS:agent.ops.local,IP:127.0.0.1
extendedKeyUsage=serverAuth
keyUsage=digitalSignature,keyEncipherment
basicConstraints=CA:FALSE
EXT
  openssl x509 -req -in .local/certs/agent-server.csr -CA .local/certs/ca.crt -CAkey .local/certs/ca.key -CAcreateserial -days 90 -sha256 -extfile .local/certs/agent-server.ext -out .local/certs/agent-server.crt 2>/dev/null
fi
if [[ ! -f .local/admin-password ]]; then
  openssl rand -hex 20 > .local/admin-password
fi
if [[ ! -f .env ]]; then
  db_password="$(openssl rand -hex 24)"
  cat > .env <<EOF
POSTGRES_PASSWORD=$db_password
DATABASE_URL='postgres://devops:$db_password@localhost:55432/devops?sslmode=verify-full&sslrootcert=$PWD/.local/certs/ca.crt'
TLS_CERT_FILE='$PWD/.local/certs/server.crt'
TLS_KEY_FILE='$PWD/.local/certs/server.key'
BOOTSTRAP_PASSWORD_FILE='$PWD/.local/admin-password'
ALLOWED_ORIGINS=https://localhost:5173,https://localhost:9443
API_ADDRESS=127.0.0.1:8443
EOF
fi
# Bind-mounted Compose secrets keep source permissions on Linux. Readable files
# stay inside an owner-only directory and are mounted only into their consumers.
mkdir -p .local/compose
chmod 700 .local .local/compose
. ./.env
POSTGRES_PASSWORD="$POSTGRES_PASSWORD" python3 - <<'PY'
from pathlib import Path
from urllib.parse import quote
import os, json, base64, secrets
keyring = Path('.local/cloud-keyring.json')
if not keyring.exists():
    keyring.write_text(json.dumps({'active': 'local-v1', 'keys': {'local-v1': base64.b64encode(secrets.token_bytes(32)).decode()}})+'\n')
    keyring.chmod(0o600)
root = Path('.local/compose')
url = 'postgres://devops:' + quote(os.environ['POSTGRES_PASSWORD'], safe='') + '@database:5432/devops?sslmode=verify-full&sslrootcert=/run/secrets/database_ca'
def save_secret(name, value):
    path = root/name
    if not path.exists() or path.read_bytes() != value:
        if path.exists():
            path.chmod(0o600)
        path.write_bytes(value)
    path.chmod(0o444)
save_secret('cloud-keyring.json', keyring.read_bytes())
save_secret('database-url', (url+'\n').encode())
save_secret('ca.crt', Path('.local/certs/ca.crt').read_bytes())
save_secret('agent-ca.crt', Path('.local/certs/agent-ca.crt').read_bytes())
save_secret('agent-ca.key', Path('.local/certs/agent-ca.key').read_bytes())
save_secret('agent-server.crt', Path('.local/certs/agent-server.crt').read_bytes())
save_secret('agent-server.key', Path('.local/certs/agent-server.key').read_bytes())
save_secret('admin-password', Path('.local/admin-password').read_bytes())
PY
printf '%s\n' 'Local certificates and private configuration are ready. No system trust settings changed.'
