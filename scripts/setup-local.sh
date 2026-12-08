#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
mkdir -p .local/certs
if [[ ! -f .local/certs/ca.crt ]]; then
  openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 365 -subj '/CN=AI DevOps Local CA' -keyout .local/certs/ca.key -out .local/certs/ca.crt 2>/dev/null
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
printf '%s\n' 'Local certificates and private configuration are ready. No system trust settings changed.'
