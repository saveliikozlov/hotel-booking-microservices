#!/usr/bin/env bash

set -Eeuo pipefail
set +x
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
VAULT_DIR="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

NAMESPACE="${NAMESPACE:-team-04}"
RELEASE_NAME="${RELEASE_NAME:-vault}"
TLS_SECRET_NAME="${TLS_SECRET_NAME:-vault-tls}"
CERT_DAYS="${CERT_DAYS:-365}"
OUTPUT_DIR="${VAULT_TLS_OUTPUT_DIR:-${VAULT_DIR}/.private/tls}"
APPLY_SECRET=false

usage() {
  cat <<'EOF'
Usage: vault/scripts/generate-tls.sh [--apply]

Generate a local course CA and a Vault server certificate below vault/.private/tls.
With --apply, also create or update Secret/vault-tls in the configured namespace.

Optional environment variables:
  NAMESPACE             Kubernetes namespace (default: team-04)
  RELEASE_NAME          Helm release/service name (default: vault)
  TLS_SECRET_NAME       Kubernetes TLS Secret name (default: vault-tls)
  CERT_DAYS             Certificate lifetime in days (default: 365)
  VAULT_TLS_OUTPUT_DIR  Private output directory
  KUBECONFIG            Kubeconfig used when --apply is supplied
EOF
}

case "${1:-}" in
  "") ;;
  --apply) APPLY_SECRET=true ;;
  -h|--help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

for command_name in openssl; do
  command -v "${command_name}" >/dev/null 2>&1 || {
    echo "Required command not found: ${command_name}" >&2
    exit 1
  }
done

case "${CERT_DAYS}" in
  ''|*[!0-9]*) echo "CERT_DAYS must be a positive integer" >&2; exit 1 ;;
esac
if (( CERT_DAYS < 1 )); then
  echo "CERT_DAYS must be a positive integer" >&2
  exit 1
fi

mkdir -p "${OUTPUT_DIR}"
chmod 700 "${OUTPUT_DIR}"

for path in ca.key ca.crt tls.key tls.csr tls.crt server.ext ca.srl; do
  if [[ -e "${OUTPUT_DIR}/${path}" ]]; then
    echo "Refusing to overwrite existing TLS material: ${OUTPUT_DIR}/${path}" >&2
    exit 1
  fi
done

cat >"${OUTPUT_DIR}/server.ext" <<EOF
authorityKeyIdentifier=keyid,issuer
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:${RELEASE_NAME},DNS:${RELEASE_NAME}.${NAMESPACE},DNS:${RELEASE_NAME}.${NAMESPACE}.svc,DNS:${RELEASE_NAME}.${NAMESPACE}.svc.cluster.local,DNS:${RELEASE_NAME}-0.${RELEASE_NAME}-internal.${NAMESPACE}.svc.cluster.local
EOF

openssl genpkey \
  -algorithm RSA \
  -pkeyopt rsa_keygen_bits:3072 \
  -out "${OUTPUT_DIR}/ca.key" >/dev/null 2>&1

openssl req \
  -x509 \
  -new \
  -sha256 \
  -days "${CERT_DAYS}" \
  -key "${OUTPUT_DIR}/ca.key" \
  -subj "/CN=${NAMESPACE} Vault Course CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -out "${OUTPUT_DIR}/ca.crt"

openssl genpkey \
  -algorithm RSA \
  -pkeyopt rsa_keygen_bits:3072 \
  -out "${OUTPUT_DIR}/tls.key" >/dev/null 2>&1

openssl req \
  -new \
  -sha256 \
  -key "${OUTPUT_DIR}/tls.key" \
  -subj "/CN=${RELEASE_NAME}.${NAMESPACE}.svc.cluster.local" \
  -out "${OUTPUT_DIR}/tls.csr"

openssl x509 \
  -req \
  -sha256 \
  -days "${CERT_DAYS}" \
  -in "${OUTPUT_DIR}/tls.csr" \
  -CA "${OUTPUT_DIR}/ca.crt" \
  -CAkey "${OUTPUT_DIR}/ca.key" \
  -CAserial "${OUTPUT_DIR}/ca.srl" \
  -CAcreateserial \
  -extfile "${OUTPUT_DIR}/server.ext" \
  -out "${OUTPUT_DIR}/tls.crt" >/dev/null

chmod 600 "${OUTPUT_DIR}/ca.key" "${OUTPUT_DIR}/tls.key"
chmod 644 "${OUTPUT_DIR}/ca.crt" "${OUTPUT_DIR}/tls.crt"

openssl verify -CAfile "${OUTPUT_DIR}/ca.crt" "${OUTPUT_DIR}/tls.crt" >/dev/null
openssl x509 -in "${OUTPUT_DIR}/tls.crt" -noout -checkend 86400 >/dev/null

if [[ "${APPLY_SECRET}" == true ]]; then
  command -v kubectl >/dev/null 2>&1 || {
    echo "Required command not found: kubectl" >&2
    exit 1
  }

  kubectl create secret generic "${TLS_SECRET_NAME}" \
    --namespace "${NAMESPACE}" \
    --from-file=ca.crt="${OUTPUT_DIR}/ca.crt" \
    --from-file=tls.crt="${OUTPUT_DIR}/tls.crt" \
    --from-file=tls.key="${OUTPUT_DIR}/tls.key" \
    --dry-run=client \
    --output=yaml |
    kubectl apply --filename=- >/dev/null

  echo "Configured Secret/${TLS_SECRET_NAME} in namespace ${NAMESPACE}."
fi

echo "TLS material generated under ${OUTPUT_DIR}."
echo "The CA private key remains local and must never be committed or uploaded."
