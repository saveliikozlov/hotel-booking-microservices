# Week 10 Chaos Lab

GuestScoreService calls GuestService and HotelService in parallel. The traffic
generator sends authenticated requests through ApiGateway so each request uses
the same production path and mesh identities as normal customer traffic.

## Hypotheses and results

| Experiment                                             | Hypothesis                                                                                                                                                                                               | Experiment                                                     | Observed | Conclusion |
|--------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------|----------|------------|
| E1: kill one GuestService replica                      | Linkerd routes calls to the remaining replica. The in-process retry covers requests interrupted during termination, so GuestScore keeps returning HTTP 200 without an error-rate spike.                  | Run 2 RPS, then apply `chaos/podchaos-guest-kill.yaml`.        | Pending  | Pending    |
| E2: add 3 seconds of HotelService latency              | The 2-second per-attempt timeout ends each slow HotelService attempt. The GuestService leg completes independently, and GuestScore returns a degraded response within the 5-second total request budget. | Run 2 RPS, then apply `chaos/networkchaos-hotel-delay.yaml`.   | Pending  | Pending    |
| E3: return 5xx from GuestService for half of its calls | Retries handle a bounded number of transient failures. Sustained failures open the circuit breaker, after which GuestScore fails fast and returns degraded results without a retry flood.                | Run 2 RPS and inject 50% HTTP 5xx responses into GuestService. | Pending  | Pending    |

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
kubectl --context team-04 apply -f chaos/httpchaos-guest-50-percent.yaml
kubectl --context team-04 logs -n team-04 -l app=guest-score-service \
  -c guest-score-service --since=5m --prefix \
  | grep 'circuit breaker state changed'
kubectl --context team-04 delete -f chaos/httpchaos-guest-50-percent.yaml
```

The experiment selects one of the two GuestScoreService replicas and replaces
responses from GuestService with HTTP 503. This affects approximately half of
the front-door calls while preserving the other replica as the control group.
The affected replica should log the transition to `open`, return degraded
evaluations, and stop sending GuestService requests until the breaker recovers.

## Observe the experiments

```sh
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04 \
  --to deploy/guest-service
linkerd viz stat deploy/guest-score-service -n team-04 --context team-04 \
  --to deploy/hotel-service
```
