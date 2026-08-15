# Scaling

## NotificationService: RabbitMQ queue depth

NotificationService consumes `team-04.notification.commands`. KEDA reads the queue length and controls the service replica count.

| Setting              |      Value |
|----------------------|-----------:|
| Minimum replicas     |          0 |
| Maximum replicas     |          6 |
| Messages per replica |          5 |
| Polling interval     |  5 seconds |
| Scale-down cooldown  | 30 seconds |

The `notification-rabbitmq` Secret supplies the RabbitMQ username and password through a `TriggerAuthentication`. Helm renders Secret references without credential values. The ScaledObject connects to `/team-04` and targets the NotificationService Deployment.

### Signal choice

Queue length measures commands that await processing. KEDA can observe queued work while NotificationService has zero pods, then create a consumer.

CPU measures work on running pods. A queue consumer spends much of its time waiting for RabbitMQ and downstream replies, so its CPU can stay low while messages accumulate. A CPU HPA has no pod metric at zero replicas. NotificationService uses KEDA. ApiGateway uses CPU HPA for HTTP traffic.

Helm fails rendering when one service enables both autoscalers. Two controllers writing the same Deployment replica count would issue competing decisions.

### Empty-queue test

```sh
kubectl get scaledobject notification-service -n team-04
kubectl get hpa keda-hpa-notification-service -n team-04
kubectl get deployment notification-service -n team-04
kubectl get pods -n team-04 -l app=notification-service
```

With an empty queue, the ScaledObject reported `READY=True` and `ACTIVE=False`. KEDA reduced the Deployment to `0/0`, leaving no NotificationService pods.

Evidence: ![`keda-scaledobject.png`](evidence/keda-scaledobject.png)

### Backlog test

Paused the ScaledObject at zero replicas so booking sagas could place notification commands on the queue:

```sh
kubectl annotate scaledobject notification-service \
  -n team-04 \
  autoscaling.keda.sh/paused-replicas="0" \
  --overwrite
```

Sent valid bookings through ApiGateway and waited for their sagas to reach `SendingNotification`, then removed the pause:

```sh
kubectl annotate scaledobject notification-service \
  -n team-04 \
  autoscaling.keda.sh/paused-replicas-
```

Use this watch command to record activation and replica changes:

```sh
watch -n 0.5 '
echo "=== KEDA ==="
kubectl get scaledobject notification-service -n team-04 \
  -o custom-columns="NAME:.metadata.name,READY:.status.conditions[0].status,ACTIVE:.status.conditions[1].status,LAST-ACTIVE:.status.lastActiveTime,MIN:.spec.minReplicaCount,MAX:.spec.maxReplicaCount"

echo
echo "=== HPA ==="
kubectl get hpa keda-hpa-notification-service -n team-04

echo
echo "=== DEPLOYMENT ==="
kubectl get deployment notification-service -n team-04

echo
echo "=== PODS ==="
kubectl get pods -n team-04 -l app=notification-service
'
```

KEDA updated `LAST-ACTIVE` and changed the Deployment from zero replicas to one. The new consumer drained the 50-message backlog before the HPA sampled an external metric, so the HPA returned to `<unknown>/5` after the queue emptied. KEDA owns the zero-to-one transition; the generated HPA controls scaling above one replica.

Evidence: ![`keda-queue-scale.png`](evidence/keda-queue-scale.png)

After the 30-second cooldown, KEDA returned NotificationService to zero replicas.

## NotificationService: consumer drain

NotificationService consumes with a stable consumer tag and prefetches one delivery. On SIGTERM it sends RabbitMQ `Basic.Cancel`, waits for the current handler to publish its confirmed reply and acknowledge the delivery, and only then closes the consumer channel. Stopping deliveries first prevents another message from becoming in-flight during shutdown.

The delivery context is independent from the canceled service context while draining. One 15-second deadline bounds in-flight processing and idle `Basic.Cancel` calls. If that deadline expires, processing is canceled and the delivery is left without an acknowledgement or rejection; closing the channel lets RabbitMQ requeue it instead of losing it or sending it to the dead-letter queue.

| Shutdown step                     |     Budget |
|-----------------------------------|-----------:|
| Consumer `preStop` sleep          |  0 seconds |
| Concurrent HTTP and consumer drain | 15 seconds |
| Telemetry provider cleanup        | 15 seconds |
| Maximum shutdown path             | 30 seconds |
| Kubelet termination grace         | 45 seconds |
| Remaining forced-shutdown margin  | 15 seconds |

The focused tests verify both paths:

```sh
go test ./services/notification/internal/adapters/rabbitmq \
  -run 'TestConsumer(CancelsThenAcksInFlightDeliveryBeforeClosing|WaitsForCancellationBeforeAcknowledging|IdleCancellationUsesDrainTimeout|DrainTimeoutClosesWithoutAcknowledging)'
```

## ApiGateway: HTTP drain under load

ApiGateway and its injected Linkerd proxy follow parallel shutdown timelines. The application waits ten seconds in `preStop` so the ingress controller can remove the terminating endpoint. It then gives the public server 15 seconds to drain active requests and the management server two seconds to stop. The application path takes at most 27 seconds, leaving eight seconds inside the pod's 35-second termination grace period.

The Linkerd injector adds a 30-second `preStop` sleep to the proxy. Without that delay, Linkerd receives `SIGTERM` while the application is still sleeping and refuses requests from ingress instances that have not received the endpoint update. Keeping the proxy available for 30 seconds removed the rollout 5xx responses while leaving five seconds before the kubelet's forced-kill deadline.

| Shutdown step                 |     Budget |
|-------------------------------|-----------:|
| Application `preStop` sleep   | 10 seconds |
| Public HTTP server drain      | 15 seconds |
| Management server shutdown    |  2 seconds |
| Maximum application path      | 27 seconds |
| Linkerd proxy `preStop` sleep | 30 seconds |
| Kubelet termination grace     | 35 seconds |

The load script sends authenticated `GET /api/rooms` requests through ApiGateway. It fails if a request does not return 200 or if any response has a 5xx status. Its summary includes p95 and p99 request latency.

### Prepare an access token

The test needs `kubectl`, `curl`, `jq`, and `k6`. Create a token from the repository root:

```sh
AUTH_TOKEN=$(./scaling/get-access-token.sh)
```

The access token expires after five minutes. Create a new token before each test run.

### Record the baseline

Run one minute without changing the Deployment:

```sh
BASE_URL=https://team-04.api.34.116.253.250.nip.io \
AUTH_TOKEN="$AUTH_TOKEN" \
VUS=30 \
RPS=8 \
DURATION=1m \
k6 run --insecure-skip-tls-verify scaling/k6/http-churn.js
```

The script schedules eight requests per second, below ApiGateway's ten-request-per-second limit for the shared token subject. `VUS` provides enough workers to maintain that rate while requests overlap. Record the `http_req_duration` p95 and p99 values. The `checks` rate must be 100%, while `http_429` and `http_5xx` must both be 0%.

### Delete a pod under load

Create a fresh token, then start the three-minute load test:

```sh
BASE_URL=https://team-04.api.34.116.253.250.nip.io \
AUTH_TOKEN="$AUTH_TOKEN" \
VUS=30 \
RPS=8 \
DURATION=3m \
k6 run --insecure-skip-tls-verify scaling/k6/http-churn.js
```

In a second terminal, watch the ApiGateway pods:

```sh
kubectl get pods -n team-04 -l app=api-gateway -w
```

In a third terminal, select one running pod and follow its application logs:

```sh
POD=$(kubectl get pods -n team-04 \
  -l app=api-gateway \
  --field-selector=status.phase=Running \
  -o jsonpath='{.items[0].metadata.name}')

kubectl logs -n team-04 "$POD" -c api-gateway -f
```

While k6 is running, delete the selected pod from a fourth terminal:

```sh
kubectl delete pod -n team-04 "$POD" --wait=false
```

The pod should enter `Terminating`. ApiGateway waits ten seconds and drains its servers, while Linkerd remains available for 30 seconds. The replacement pod should become ready before the kubelet removes the old pod, and k6 should report no failed requests.

### Roll out under load

Repeat the three-minute load test with a fresh token. Let the load run for 45 to 60 seconds so the request rate, caches, and HPA replicas settle. Then restart the Deployment:

```sh
kubectl rollout restart deployment/api-gateway -n team-04
kubectl rollout status deployment/api-gateway -n team-04 --timeout=3m
```

The rollout must finish while k6 continues to report 200 responses. Compare the final p95 and p99 values with the baseline, and watch the Grafana p95/p99 panels throughout the rollout. Investigate any sustained latency increase or any failed request before accepting the result.

A verified two-minute rollout run completed 20,670 requests with 100% successful checks and no 5xx responses. k6 reported p95 at 149.35 ms and p99 at 206.39 ms. Grafana reported a 0% 5xx rate throughout the rollout.

## GuestScoreService canary promotion and rollback

The `GuestScore canary` GitHub Actions workflow builds the selected commit and deploys it as `guest-score-service-canary`. The canary uses one replica, no HPA, no ingress, and the same service account as stable. The stable release keeps two replicas. Linkerd sends 20% of calls through the service's `HTTPRoute` to the canary.

The workflow waits for the canary rollout, enables the 80/20 route, and bakes for the configured period. Its health check requires one desired and one available canary replica. A healthy canary updates stable to the candidate image before removing the route and canary release. A failed check removes canary traffic and the canary release, then verifies that the stable image did not change.

### Run a healthy promotion

If you want to run both health/unhealty promotions sequentially, run the unhealthy rollback below first. Rollback leaves stable on the old image, so the same candidate can then be promoted.

1. Open GitHub and select **Actions → GuestScore canary → Run workflow**.
2. Select a commit or branch whose image is not already running on stable. The workflow stops before deployment if the candidate and stable images match.
3. Keep `bake_seconds` at `60` and `simulate_unhealthy` disabled.
4. Run the workflow and open **Bake, check, and promote or roll back**.
5. While **Bake canary** is running, keep sending valid booking creation requests through ApiGateway. BookingService evaluates every new booking through GuestScoreService, so Linkerd splits those internal calls between stable and canary.

The final `Promote healthy canary` log and workflow summary show the candidate image on stable, 100% traffic returned to stable, and both the canary Deployment and `HTTPRoute` removed.

### Run an unhealthy rollback

Run the workflow with `simulate_unhealthy` enabled and keep the same booking traffic active during the bake. After the bake, the workflow scales the canary to zero so the health check fails. The workflow summary prints the stable image before and after rollback and confirms removal of the route and canary release.

### Expand-contract during overlap

Stable and canary run against the same services, message contracts, database, and probe layout during the bake. A canary that removes a field, renames a message, drops a database column, or moves a shared probe before stable understands the change can break stable traffic. Expand-contract keeps both versions compatible: add the new shape first, deploy code that accepts old and new forms, migrate traffic and data, then remove the old shape after stable no longer uses it.

## Shared ApiGateway rate-limit counter

ApiGateway uses `github.com/ulule/limiter/v3` with its official `drivers/store/redis` store. Every replica connects to `redis-master.team-04.svc.cluster.local:6379` and reads the password from the `redis` Secret key `redis-password`. The chart contains only the Secret reference, never the credential.

All replicas use the Redis prefix `team-04:api-gateway:rate-limit`. Authenticated requests are partitioned by the JWT subject as `sub:<subject>`; the fallback key is `ip:<address>`. Ulule updates the prefixed Redis key atomically, so the configured `RATE_LIMIT` is one quota per client across the whole ApiGateway Deployment. Adding replicas increases capacity without multiplying the effective quota.

*AI helped with commands, writing helm manifests and testing/debigging, everything was verified.*
