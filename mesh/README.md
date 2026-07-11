# Linkerd HTTP Authorization

This directory contains the Linkerd `Server`, `MeshTLSAuthentication`, and
`AuthorizationPolicy` resources for the team-04 synchronous HTTP call graph.

## Allowed Calls

```text
api-gateway      -> booking-service
api-gateway      -> hotel-service
api-gateway      -> guest-score-service
admin-gateway    -> analytics-service
admin-gateway    -> hotel-service
booking-service  -> guest-score-service
guest-score      -> guest-service
guest-score      -> hotel-service
```

GuestScore no longer calls Analytics. It evaluates a booking request by calling
GuestService for account age and HotelService for room risk data.

## Protected Services

| Callee                | Allowed caller identities                             |
|-----------------------|-------------------------------------------------------|
| `booking-service`     | `api-gateway`                                         |
| `guest-score-service` | `api-gateway`, `cloud-sql-proxy`                      |
| `guest-service`       | `guest-score-service`                                 |
| `analytics-service`   | `admin-gateway`                                       |
| `hotel-service`       | `api-gateway`, `admin-gateway`, `guest-score-service` |

`booking-service` calls `guest-score-service` under the mesh identity
`cloud-sql-proxy`, not `booking-service`: the Workload Identity binding for the
Cloud SQL proxy ambassador lives on the `cloud-sql-proxy` ServiceAccount,
which is a shared cluster resource we cannot re-annotate. No other workload uses
that ServiceAccount, so the booking identity stays unique and least privilege
between services still holds.

## Policy Files

`mesh/http-authz.yaml` defines one policy triplet per protected service:

- `Server` selects the workload pods and HTTP port.
- `MeshTLSAuthentication` lists the caller ServiceAccount identities.
- `AuthorizationPolicy` binds the identities to the selected server.

Once a `Server` exists for a workload, Linkerd denies callers that do not match
the bound authentication policy.

## Apply

```bash
kubectl apply -f mesh/ -n team-04
```

## Inspect

```bash
kubectl get server,authorizationpolicy,meshtlsauthentication -n team-04
kubectl get pods -n team-04 -o custom-columns=NAME:.metadata.name,SA:.spec.serviceAccountName
```

AI assistance note: `mesh/http-authz.yaml` and this README were drafted with AI
assistance and reviewed against the service call graph, ServiceAccount names,
pod labels, and Linkerd policy API versions installed in the team cluster.