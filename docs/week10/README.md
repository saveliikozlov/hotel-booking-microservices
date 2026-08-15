# Week 10 Chaos Lab

GuestScoreService calls GuestService and HotelService in parallel. The traffic
generator sends authenticated requests through ApiGateway so each request uses
the same production path and mesh identities as normal customer traffic.

## Hypotheses and results

| Experiment                                             | Hypothesis                                                                                                                                                                                               | Experiment                                                     | Observed | Conclusion |
|--------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|----------|------------|
| E1: kill one GuestService replica                      | Linkerd routes calls to the remaining replica. The in-process retry covers requests interrupted during termination, so GuestScore keeps returning HTTP 200 without an error-rate spike.                  | Run 2 RPS, then apply `chaos/podchaos-guest-kill.yaml`.        | One GuestService pod terminated and its replacement became 2/2 Ready in 11 seconds. Linkerd reported 100% GuestScore-to-GuestService success at 1.6 RPS during the replacement. | Held: replica loss did not reduce mesh success. Add a PodDisruptionBudget with `maxUnavailable: 1` to preserve capacity during voluntary disruptions. |
| E2: add 3 seconds of HotelService latency              | The 2-second per-attempt timeout ends each slow HotelService attempt. The GuestService leg completes independently, and GuestScore returns a degraded response within the 5-second total request budget. | Run 2 RPS, then apply `chaos/networkchaos-hotel-delay.yaml`.   | The trace returned HTTP 200 in 3.01 seconds. The HotelService attempt ended at 2 seconds with `context canceled`, while the GuestService leg completed in 4.9 ms. | Held: the slow leg was bounded and did not block the parallel call. Reduce the timeout retry budget so latency faults complete below 3 seconds. |
| E3: return 5xx from GuestService for half of its calls | Sustained downstream failures open the circuit breaker, after which GuestScore fails fast and returns degraded results without a retry flood.                                                             | Run 2 RPS and route 50% of GuestService calls to an always-503 backend. | The breakers opened after 5–6 executions once failures reached at least 50%. k6 kept receiving HTTP 200 degraded responses. GuestService traffic fell to 0.3 RPS while GuestScore handled 3.2 RPS. | Held: the breaker bounded downstream calls and the evaluator failed fast. Add a concurrency bulkhead around GuestService calls to cap work while the breaker recovers. |

## Start in-cluster traffic

The k6 pod is mesh-injected, so Linkerd Viz records its connection to
ApiGateway. ApiGateway then calls GuestScoreService with its allowed mesh
identity.

```sh
kubectl --context team-04 create configmap k6-traffic-script \
  -n team-04 \
  --from-file=chaos/k6-generate-traffic.js

kubectl --context team-04 apply -f chaos/k6-traffic-job.yaml
kubectl --context team-04 logs -n team-04 -f job/k6-traffic -c k6
```

If `k6-traffic-script` already exists, replace it before the next run:

```sh
kubectl --context team-04 delete job/k6-traffic -n team-04 --ignore-not-found
kubectl --context team-04 delete configmap/k6-traffic-script -n team-04 --ignore-not-found
```

## E1: kill one GuestService replica

```sh
kubectl --context team-04 get pods -n team-04 -l app=guest-service -w
kubectl --context team-04 apply -f chaos/podchaos-guest-kill.yaml
kubectl --context team-04 delete -f chaos/podchaos-guest-kill.yaml
```

Expect k6 to keep reporting HTTP 200 while Kubernetes replaces the killed pod.

## E2: delay HotelService

```sh
kubectl --context team-04 apply -f chaos/networkchaos-hotel-delay.yaml
kubectl --context team-04 delete -f chaos/networkchaos-hotel-delay.yaml
```

Expect traces to show the HotelService attempt timing out near 2 seconds. The
GuestService leg should still complete, and k6 should record HTTP 200 degraded
responses within the total request budget.

## E3: return 5xx from GuestService for half of calls

```sh
kubectl --context team-04 apply -f chaos/error-injector.yaml
kubectl --context team-04 rollout status -n team-04 deployment/error-injector
kubectl --context team-04 apply -f chaos/faultinject-guest-httproute.yaml
kubectl --context team-04 logs -n team-04 -l app=guest-score-service \
  -c guest-score-service --since=5m --prefix \
  | grep 'circuit breaker state changed'
kubectl --context team-04 apply -f chaos/guest-service-route-restore.yaml
kubectl --context team-04 delete -f chaos/error-injector.yaml
```

The temporary HTTPRoute sends half of GuestService calls to a backend that
always returns HTTP 503 and leaves the other half on the real service. The route
does not enable mesh retries, so the application circuit breaker observes the
failures. GuestScoreService should log the transition to `open`, return
degraded evaluations, and stop
sending GuestService requests until the breaker recovers.

## Observe the experiments

```sh
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04 \
  --to deploy/guest-service
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04 \
  --to deploy/hotel-service
```
