#!/usr/bin/env bash

set -Eeuo pipefail
set +x
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
VAULT_DIR="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

NAMESPACE="${NAMESPACE:-team-04}"
APPROLE_NAME="${APPROLE_NAME:-team-04-demo}"
APPROLE_SECRET_NAME="${APPROLE_SECRET_NAME:-vault-demo-approle}"
OPERATOR_USERNAME="${VAULT_OPERATOR_USERNAME:-student-operator}"
DEMO_VALUE="${VAULT_DEMO_VALUE:-vault-integration-ok}"

cleanup() {
  unset role_id secret_id VAULT_OPERATOR_PASSWORD DEMO_VALUE VAULT_DEMO_VALUE
}
trap cleanup EXIT

required_commands=(vault kubectl jq)
for command_name in "${required_commands[@]}"; do
  command -v "${command_name}" >/dev/null 2>&1 || {
    echo "Required command not found: ${command_name}" >&2
    exit 1
  }
done

: "${VAULT_ADDR:?VAULT_ADDR must point to the port-forwarded Vault server}"
: "${VAULT_CACERT:?VAULT_CACERT must point to the generated public CA certificate}"
: "${VAULT_TLS_SERVER_NAME:?VAULT_TLS_SERVER_NAME must match the Vault service certificate}"
: "${VAULT_TOKEN:?VAULT_TOKEN must contain the temporary initial root token}"

if [[ -z "${VAULT_OPERATOR_PASSWORD:-}" ]]; then
  printf 'Vault operator password: ' >&2
  if ! IFS= read -r -s VAULT_OPERATOR_PASSWORD </dev/tty; then
    printf '\nUnable to read the operator password from the terminal.\n' >&2
    exit 1
  fi
  printf '\n' >&2
fi

if [[ -z "${VAULT_OPERATOR_PASSWORD}" ]]; then
  echo "Vault operator password must not be empty." >&2
  exit 1
fi

if [[ ! -r "${VAULT_CACERT}" ]]; then
  echo "VAULT_CACERT is not readable: ${VAULT_CACERT}" >&2
  exit 1
fi

status_json="$(vault status -format=json)"
jq -e '.initialized == true and .sealed == false and .storage_type == "raft"' \
  >/dev/null <<<"${status_json}" || {
  echo "Vault must be initialized, unsealed, and using Raft before configuration." >&2
  exit 1
}
unset status_json

if ! vault audit list -format=json | jq -e 'has("file/")' >/dev/null; then
  vault audit enable \
    -path=file \
    file \
    file_path=stdout \
    elide_list_responses=true >/dev/null
fi

if ! vault secrets list -format=json | jq -e 'has("kv/")' >/dev/null; then
  vault secrets enable -path=kv -version=2 kv >/dev/null
fi

if ! vault auth list -format=json | jq -e 'has("approle/")' >/dev/null; then
  vault auth enable approle >/dev/null
fi

if ! vault auth list -format=json | jq -e 'has("userpass/")' >/dev/null; then
  vault auth enable userpass >/dev/null
fi

vault policy write course-demo-read "${VAULT_DIR}/policies/course-demo-read.hcl" >/dev/null
vault policy write course-operator "${VAULT_DIR}/policies/course-operator.hcl" >/dev/null

vault write "auth/approle/role/${APPROLE_NAME}" \
  token_type=batch \
  token_policies=course-demo-read \
  token_ttl=15m \
  token_max_ttl=30m \
  secret_id_ttl=720h \
  secret_id_num_uses=10 >/dev/null

printf '%s' "${VAULT_OPERATOR_PASSWORD}" |
  vault write "auth/userpass/users/${OPERATOR_USERNAME}" \
    password=- \
    token_policies=course-operator \
    token_ttl=1h \
    token_max_ttl=8h >/dev/null

vault kv put kv/course-demo/test message="${DEMO_VALUE}" >/dev/null
unset VAULT_OPERATOR_PASSWORD DEMO_VALUE VAULT_DEMO_VALUE

role_id="$(vault read -field=role_id "auth/approle/role/${APPROLE_NAME}/role-id")"
secret_id="$(vault write -field=secret_id -force "auth/approle/role/${APPROLE_NAME}/secret-id")"

if [[ -z "${role_id}" || -z "${secret_id}" ]]; then
  echo "Vault did not return complete AppRole credentials." >&2
  exit 1
fi

env -u VAULT_TOKEN kubectl create secret generic "${APPROLE_SECRET_NAME}" \
  --namespace "${NAMESPACE}" \
  --from-literal=role-id="${role_id}" \
  --from-literal=secret-id="${secret_id}" \
  --dry-run=client \
  --output=yaml |
  env -u VAULT_TOKEN kubectl apply --filename=- >/dev/null

unset role_id secret_id

echo "Vault audit, KV v2, policies, AppRole, and the operator user are configured."
echo "Configured Secret/${APPROLE_SECRET_NAME} in namespace ${NAMESPACE}."
echo "Test the operator login in a separate shell before revoking the initial root token."
