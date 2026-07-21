#!/usr/bin/env bash

set -Eeuo pipefail
set +x

NAMESPACE="${NAMESPACE:-team-04}"
RELEASE_NAME="${RELEASE_NAME:-vault}"

required_commands=(vault kubectl jq)
for command_name in "${required_commands[@]}"; do
  command -v "${command_name}" >/dev/null 2>&1 || {
    echo "Required command not found: ${command_name}" >&2
    exit 1
  }
done

: "${VAULT_ADDR:?VAULT_ADDR must point to Vault}"
: "${VAULT_CACERT:?VAULT_CACERT must point to the generated public CA certificate}"
: "${VAULT_TLS_SERVER_NAME:?VAULT_TLS_SERVER_NAME must match the Vault service certificate}"

vault token lookup >/dev/null 2>&1 || {
  echo "Authenticate with the non-root operator before running verification." >&2
  exit 1
}

status_json="$(vault status -format=json)"
jq -e '.initialized == true and .sealed == false and .storage_type == "raft"' \
  >/dev/null <<<"${status_json}"
unset status_json

vault audit list -format=json | jq -e 'has("file/")' >/dev/null
vault secrets list -format=json | jq -e '."kv/".options.version == "2"' >/dev/null
vault auth list -format=json | jq -e 'has("approle/") and has("userpass/")' >/dev/null
vault policy read course-demo-read >/dev/null
vault policy read course-operator >/dev/null
vault read auth/approle/role/team-04-demo >/dev/null

kubectl get statefulset "${RELEASE_NAME}" --namespace "${NAMESPACE}" >/dev/null
kubectl get service "${RELEASE_NAME}" --namespace "${NAMESPACE}" >/dev/null
kubectl get service "${RELEASE_NAME}-internal" --namespace "${NAMESPACE}" >/dev/null
kubectl get persistentvolumeclaim "data-${RELEASE_NAME}-0" --namespace "${NAMESPACE}" >/dev/null

echo "Vault server state: OK"
echo "Vault configuration: OK"
echo "Kubernetes resources: OK"
