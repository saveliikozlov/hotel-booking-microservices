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

*AI helped with commands, writing helm manifests and testing/debigging, everything was verified.*
