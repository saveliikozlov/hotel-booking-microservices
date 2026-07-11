#!/usr/bin/env bash
#
# Creates the per-service RabbitMQ users + least-privilege permissions on /team-04.
# Runs in-cluster (hits rabbitmq.messaging on the internal DNS name).
#
# Two modes:
#   secrets-first (preferred): each per-service password is passed in via env
#     (from the k8s Secret's secretKeyRef), so the Secret is the source of truth
#     and NOTHING secret is printed. The script just conforms the RabbitMQ user
#     to the Secret's password.
#   generate (fallback): if a per-service password env is unset, a random one is
#     generated and the command to create the Secret from it is printed.
#
# Required env:
#   RABBITMQ_ADMIN_USER      ops user, e.g. team-04-ops (must be 'administrator')
#   RABBITMQ_ADMIN_PASSWORD  ops password
#   RABBITMQ_HOST            e.g. rabbitmq.messaging.svc.cluster.local
# Optional env:
#   RABBITMQ_MGMT_PORT   (default 15672 — the management API, NOT the 5672 AMQP port)
#   RABBITMQ_VHOST       (default /team-04)
#   <SECRET>_PASSWORD    per-service password, e.g. BOOKING_RABBITMQ_PASSWORD
#                        (secrets-first). If unset, one is generated (fallback).
#
# Verify-only (no changes): pass --verify-only to just list/check topology names.
# Thank you AI for helping me with this holy language
set -euo pipefail

: "${RABBITMQ_ADMIN_USER:?set RABBITMQ_ADMIN_USER (e.g. team-04-ops)}"
: "${RABBITMQ_ADMIN_PASSWORD:?set RABBITMQ_ADMIN_PASSWORD}"
: "${RABBITMQ_HOST:?set RABBITMQ_HOST (e.g. rabbitmq.messaging.svc.cluster.local)}"

RABBITMQ_MGMT_PORT="${RABBITMQ_MGMT_PORT:-15672}"
RABBITMQ_VHOST="${RABBITMQ_VHOST:-/team-04}"
NAMESPACE="${NAMESPACE:-team-04}"

API="http://${RABBITMQ_HOST}:${RABBITMQ_MGMT_PORT}/api"
# Management API wants the vhost URL-encoded; the leading slash of "/team-04"
# becomes %2F, so /team-04 -> %2Fteam-04.
VHOST_ENC="$(printf '%s' "$RABBITMQ_VHOST" | sed 's|/|%2F|g')"

# Each row: service-user | k8s-secret-name | configure | write(exchange) | read(queue)
# Usernames are team-prefixed: RabbitMQ users are cluster-global (not per-vhost),
# so a bare "booking-service" collides with other teams' users. "team-04-<service>"
# keeps them isolated, matching the team-04-ops convention.
# Regexes are least-privilege: no configure (topology is owned by ops/topology-migrator),
# write only to the saga events exchange, read only from this service's own queue.
SERVICES='team-04-booking-service|booking-rabbitmq|^$|^team-04\.saga\.events$|^team-04\.booking\.replies$
team-04-guest-service|guest-rabbitmq|^$|^team-04\.saga\.events$|^team-04\.guest\.commands$
team-04-hotel-service|hotel-rabbitmq|^$|^team-04\.saga\.events$|^team-04\.hotel\.commands$
team-04-notification-service|notification-rabbitmq|^$|^team-04\.saga\.events$|^team-04\.notification\.commands$'

# Names we expect the topology-migrator to have declared on the vhost. Used only
# to warn: permissions are regex patterns and are valid even before these exist.
EXPECTED_EXCHANGES='team-04.saga.events'
EXPECTED_QUEUES='team-04.guest.commands team-04.hotel.commands team-04.notification.commands team-04.booking.replies'

api() { curl -fsS -u "${RABBITMQ_ADMIN_USER}:${RABBITMQ_ADMIN_PASSWORD}" "$@"; }

# JSON-escape a regex: a literal backslash in a JSON string must be doubled.
json_escape() { printf '%s' "$1" | sed 's/\\/\\\\/g'; }

gen_pw() { openssl rand -hex 24 2>/dev/null || (head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n'); }

verify_topology() {
  echo "== Verifying declared names on vhost ${RABBITMQ_VHOST} =="
  local have_ex have_q missing=0
  have_ex="$(api "${API}/exchanges/${VHOST_ENC}" | grep -oE '"name":"[^"]*"' | cut -d'"' -f4 || true)"
  have_q="$(api "${API}/queues/${VHOST_ENC}" | grep -oE '"name":"[^"]*"' | cut -d'"' -f4 || true)"
  for ex in $EXPECTED_EXCHANGES; do
    if printf '%s\n' "$have_ex" | grep -qx "$ex"; then echo "  ok   exchange $ex"
    else echo "  WARN exchange $ex NOT found (topology not migrated to ${RABBITMQ_VHOST} yet?)"; missing=1; fi
  done
  for q in $EXPECTED_QUEUES; do
    if printf '%s\n' "$have_q" | grep -qx "$q"; then echo "  ok   queue    $q"
    else echo "  WARN queue    $q NOT found (topology not migrated to ${RABBITMQ_VHOST} yet?)"; missing=1; fi
  done
  if [ "$missing" -ne 0 ]; then
    echo "  NOTE: permissions below still apply as regex patterns; they take effect"
    echo "        once these names exist. Re-run with --verify-only after migration."
  fi
}

if [ "${1:-}" = "--verify-only" ]; then
  verify_topology
  exit 0
fi

echo "== Creating per-service users + permissions on ${RABBITMQ_VHOST} =="
printf '%s\n' "$SERVICES" | while IFS='|' read -r user secret conf write read; do
  [ -n "$user" ] || continue

  # Resolve the password. Preferred (secrets-first): the per-service k8s Secret
  # already exists and its password is passed in via env (e.g. from secretKeyRef
  # booking-rabbitmq.password -> BOOKING_RABBITMQ_PASSWORD); the script conforms
  # the RabbitMQ user to it and prints nothing secret. Fallback: env unset ->
  # generate a password and print the command to create the Secret from it.
  pass_env="$(printf '%s' "$secret" | tr 'a-z-' 'A-Z_')_PASSWORD"   # booking-rabbitmq -> BOOKING_RABBITMQ_PASSWORD
  eval "pw=\${$pass_env:-}"
  if [ -n "$pw" ]; then pw_from_env=1; else pw="$(gen_pw)"; pw_from_env=0; fi

  # Create/update the user. Empty tags = no management access (AMQP-only, least privilege).
  api -X PUT "${API}/users/${user}" \
    -H 'content-type: application/json' \
    -d "{\"password\":\"${pw}\",\"tags\":\"\"}" >/dev/null
  echo "  user ${user} upserted"

  # Set scoped permissions on the team vhost.
  api -X PUT "${API}/permissions/${VHOST_ENC}/${user}" \
    -H 'content-type: application/json' \
    -d "{\"configure\":\"$(json_escape "$conf")\",\"write\":\"$(json_escape "$write")\",\"read\":\"$(json_escape "$read")\"}" >/dev/null
  echo "       perms configure='${conf}' write='${write}' read='${read}'"

  if [ "$pw_from_env" -eq 1 ]; then
    # secrets-first: nothing secret to print, the Secret is the source of truth.
    echo "       password sourced from Secret '${secret}' (env ${pass_env}); RabbitMQ user synced to it"
  else
    # fallback: we generated the password, so print how to persist it as a Secret.
    echo
    echo "  # --- ${secret} not provided via env; generated a password. Create the Secret: ---"
    echo "  kubectl create secret generic ${secret} -n ${NAMESPACE} \\"
    echo "    --from-literal=username=${user} \\"
    echo "    --from-literal=password=${pw} \\"
    echo "    --dry-run=client -o yaml | kubectl apply -f -"
  fi
done

echo
verify_topology

echo
echo "== Done. In secrets-first mode nothing secret is printed. If any password was"
echo "   generated above, the snippet contains a secret value — apply it, do NOT commit or share the log. =="
