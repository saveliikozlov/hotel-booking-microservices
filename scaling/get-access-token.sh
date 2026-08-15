#!/usr/bin/env bash

set -euo pipefail

for dependency in kubectl curl jq; do
  if ! command -v "$dependency" >/dev/null 2>&1; then
    echo "Missing required command: $dependency" >&2
    exit 1
  fi
done

CLIENT_SECRET="$(kubectl get secret gateway-oidc-secret -n team-04 \
  -o go-template='{{ index .data "Oidc__ClientSecret" | base64decode }}')"
trap 'unset CLIENT_SECRET TOKEN_RESPONSE AUTH_TOKEN' EXIT

TOKEN_RESPONSE="$(printf '%s' "$CLIENT_SECRET" | curl -skS -X POST \
  https://keycloak.34.116.253.250.nip.io/realms/team-04/protocol/openid-connect/token \
  -d grant_type=password \
  -d client_id=shop-web \
  --data-urlencode client_secret@- \
  -d username=alice \
  -d password=alice \
  -d scope='openid offline_access')"

AUTH_TOKEN="$(printf '%s' "$TOKEN_RESPONSE" | jq -r '.access_token // empty')"
if [ -z "$AUTH_TOKEN" ]; then
  ERROR_DESCRIPTION="$(printf '%s' "$TOKEN_RESPONSE" | jq -r '.error_description // .error // "unknown response"')"
  echo "Failed to obtain access token: $ERROR_DESCRIPTION" >&2
  exit 1
fi

echo "Access token obtained successfully" >&2
printf '%s\n' "$AUTH_TOKEN"
