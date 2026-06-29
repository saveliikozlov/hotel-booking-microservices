# Auth

## ApiGateway

The ApiGateway exposes the user entry point at:

`https://team-04.api.34.116.253.250.nip.io`

The gateway currently accepts Bearer requests. A client sends:

`Authorization: Bearer <jwt>`

The gateway validates the token against Keycloak discovery and JWKS:

- issuer: `https://keycloak.34.116.253.250.nip.io/realms/team-04`
- client: `shop-web`, checked through `aud` or Keycloak's `azp` claim
- signature, issuer, client identity, and expiry must pass

The gateway then forwards the original `Authorization` header to the upstream service.

Current routes:

- `/api/hotels/**` -> `hotel-service`
- `/api/rooms/**` -> `hotel-service`
- `/api/bookings/**` -> `booking-service`

## Dev Cluster TLS

The current Keycloak ingress serves the Kubernetes fake self-signed certificate. The gateway therefore sets:

`OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY=true`

This flag affects only the gateway-to-Keycloak backchannel used for OIDC discovery and JWKS downloads. It does not change browser TLS or service proxy behavior.

Production should use a valid certificate for `keycloak.34.116.253.250.nip.io`, or mount and trust the issuing CA in the gateway image. After that, set `OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY=false`.

## Planned Work

Browser login, PKCE, server-side token storage, and the HttpOnly secure session cookie still need implementation. Gateway role checks and service-side authorization also remain pending.
