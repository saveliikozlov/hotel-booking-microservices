# RabbitMQ per-service permissions

Replaces the shared `admin` / `changeme` user with one least-privilege RabbitMQ
user per broker-using service, scoped to the team vhost `/team-04`.

RabbitMQ is a shared broker in the `messaging` namespace. Least privilege lives in
**AMQP permissions on our own `/team-04` vhost** (the layer that is per-team), not
in a mesh policy on the broker (which would be a single shared allow-list every
team would overwrite). Topology declaration stays with the ops / topology-migrator
credentials; runtime services get only the read/write they actually use.

## Users and permissions (vhost `/team-04`)

Usernames are **team-prefixed**. RabbitMQ users are cluster-global (only permissions
are per-vhost), so a bare `booking-service` collides with other teams' identically
named users - creating one overwrites theirs (confirmed on real example with team-02 🫠). `team-04-<service>` keeps them isolated,
matching the `team-04-ops` convention.

| User                            | configure | write (exchange)          | read (queue)                        |
|---------------------------------|-----------|---------------------------|-------------------------------------|
| `team-04-booking-service`       | `^$`      | `^team-04\.saga\.events$` | `^team-04\.booking\.replies$`       |
| `team-04-guest-service`         | `^$`      | `^team-04\.saga\.events$` | `^team-04\.guest\.commands$`        |
| `team-04-hotel-service`         | `^$`      | `^team-04\.saga\.events$` | `^team-04\.hotel\.commands$`        |
| `team-04-notification-service`  | `^$`      | `^team-04\.saga\.events$` | `^team-04\.notification\.commands$` |

- **configure `^$`** — services declare no topology. The topology-migrator (ops
  credentials) owns exchanges/queues/bindings.
- **write** — publish only to the `team-04.saga.events` exchange.
- **read** — consume only from this service's own queue.

RabbitMQ permission semantics: `write` is checked against the **exchange** you
publish to; `read` against the **queue** you consume from; `configure` against any
resource you declare/delete.

## Running the setup

`messaging/rabbitmq-create-service-users.sh` creates/updates the users and sets the
permissions above via the RabbitMQ management API. It is idempotent (uses `PUT`) and
runs **in-cluster** (it reaches `rabbitmq.messaging` on the internal DNS name — the
management API is not exposed and the cluster allows no port-forward). It targets the
management API on **port 15672** (not the 5672 AMQP port) and URL-encodes the vhost
(`/team-04` → `%2Fteam-04`) — permissions are **per vhost**, so setting them on `/`
silently does nothing.

Ops credentials always come from the environment (Secret `rabbitmq-ops-secret`,
user `team-04-ops`, which is `administrator`). Nothing secret is committed.

### Secrets-first (preferred)

Make the per-service k8s Secret the source of truth, then let the script conform the
RabbitMQ user password to it. **No password is ever printed.**

1. Create the four Secrets — passwords generated locally, straight into k8s:

   ```sh
   for s in booking guest hotel notification; do
     kubectl create secret generic ${s}-rabbitmq -n team-04 \
       --from-literal=username=team-04-${s}-service \
       --from-literal=password="$(openssl rand -hex 24)" \
       --dry-run=client -o yaml | kubectl apply -f -
   done
   ```

2. Run the script as an in-cluster Job with:
   - ops creds from `rabbitmq-ops-secret` → `RABBITMQ_ADMIN_USER` / `RABBITMQ_ADMIN_PASSWORD`,
   - `RABBITMQ_HOST=rabbitmq.messaging.svc.cluster.local`,
   - each service password from its Secret via `secretKeyRef` →
     `BOOKING_RABBITMQ_PASSWORD`, `GUEST_RABBITMQ_PASSWORD`,
     `HOTEL_RABBITMQ_PASSWORD`, `NOTIFICATION_RABBITMQ_PASSWORD`.

The script sets each RabbitMQ user's password to the Secret's value. The log shows
only `password sourced from Secret '<name>'` — no secret material. Dev B (Step 3b)
just references the Secret names; no password is copied anywhere.

### Generate (fallback)

If you run the script **without** the per-service password envs, it generates a
random password per user and prints a `kubectl create secret ... | kubectl apply -f -`
block for each. Those blocks contain secrets — apply them, and **do not commit or
share the log.**

Per-service Secrets (values not in git):
`booking-rabbitmq`, `guest-rabbitmq`, `hotel-rabbitmq`, `notification-rabbitmq`.

## Verifying the topology names

The permission regexes assume the exact names `team-04.saga.events`,
`team-04.<service>.commands`, `team-04.booking.replies`. A single wrong character
means a service is silently denied. **Confirm against the live vhost** once the
topology has been migrated to `/team-04`:

```sh
./messaging/rabbitmq-create-service-users.sh --verify-only
```

It lists the declared exchanges/queues and warns on any expected name that is
missing. (Permissions still apply as regex patterns before the names exist; they
just take effect once the topology is there.)