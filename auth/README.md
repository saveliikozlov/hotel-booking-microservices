# Auth

## ApiGateway

The ApiGateway exposes the user entry point at:

`https://team-04.api.34.116.253.250.nip.io`

The gateway selects an authentication scheme per request:

- Request with `Authorization: Bearer <jwt>` -> validated as a Bearer token.
- Request without that header -> cookie/session scheme (browser).

### Bearer clients (API: Postman, curl, mobile)

The gateway validates the token against Keycloak discovery and JWKS:

- issuer: `https://keycloak.34.116.253.250.nip.io/realms/team-04`
- client: `shop-web`, checked through `aud` or Keycloak's `azp` claim
- signature, issuer, client identity, and expiry must pass

The original `Authorization` header is forwarded to the upstream service unchanged.

### Browser clients (OIDC + BFF / token handler)

The gateway is a Backend-for-Frontend: the browser never receives a JWT.

- A browser request without a valid session is redirected to Keycloak with an
  Authorization Code + PKCE (`S256`) challenge, using the `shop-web` confidential
  client. The client secret comes from the `gateway-oidc-secret` Kubernetes
  Secret via the `OIDC_CLIENT_SECRET` env var; it is never in source.
- Login scopes include `offline_access` so Keycloak issues a refresh token.
- Keycloak redirects back to `/signin-oidc`. The gateway exchanges the code for
  tokens, verifies the id token, and stores the access + refresh tokens
  server-side (in-memory).
- The browser receives only an `HttpOnly`, `Secure`, `SameSite=Lax` session
  cookie (`gw_session`) holding an opaque session id — no token material.
- For each cookie-authenticated request the gateway reads the server-side access
  token and adds `Authorization: Bearer <jwt>` to the upstream request. An
  expired session triggers a fresh OIDC challenge.
- `GET /login` starts a login, `GET /logout` clears the session and cookie.

Routes proxied behind the user-plane auth:

- `/api/hotels/**` -> `hotel-service`
- `/api/rooms/**` -> `hotel-service`
- `/api/bookings/**` -> `booking-service`

## AdminGateway

Admin traffic enters through:

`https://team-04.admin.34.116.253.250.nip.io`

AdminGateway imports the same shared dual-auth/BFF package as ApiGateway. It
uses the `shop-admin` confidential client and keeps a separate in-memory browser
session. Kubernetes injects the `admin-gateway-oidc-secret` value into
`OIDC_CLIENT_SECRET`; source code contains no client secret.

AdminGateway protects these routes:

- `/api/analytics/**` -> `analytics-service` as `/analytics/**`
- `/api/hotels/**` -> `hotel-service`
- `/api/rooms/**` -> `hotel-service`

### Getting tokens for testing

- User-plane Bearer (alice/bob): use password grant against `shop-web`, e.g.
  `curl -d grant_type=password -d client_id=shop-web -d client_secret=<secret>
  -d username=alice -d password=alice -d scope='openid offline_access'
  https://keycloak.34.116.253.250.nip.io/realms/team-04/protocol/openid-connect/token`,
  then send `Authorization: Bearer <access_token>` to the ApiGateway.
- Admin-plane Bearer (alice/bob): use the same request with
  `client_id=shop-admin` and the `admin-gateway-oidc-secret` value. Send
  `Authorization: Bearer <access_token>` to the AdminGateway.
- Browser: open either gateway's `/login` endpoint and sign in as alice/bob. The
  gateway sets the session cookie and keeps token material server-side.

Gateway RBAC boundary:

- Alice (`customer`) on `https://team-04.admin.34.116.253.250.nip.io/api/analytics/hotels-by-city`
  -> `403 Forbidden`.
- Bob (`admin`) on the same admin endpoint -> `200 OK`.

## Authorization (RBAC)

ApiGateway and AdminGateway both import `shared/auth` for dual auth, token
forwarding, and role checks. They do not copy auth setup.

Roles come from Keycloak's nested `realm_access.roles` claim. The gateway maps them into a request `Principal` for **both** authentication modes:

- Bearer requests: roles read from the validated access token.
- Cookie/OIDC sessions: roles read from the server-side access token.

Coarse, domain-blind policies are applied as two independent middleware layers:

- User plane (ApiGateway): `RequireUser` (authenticated, Bearer or cookie) + `RequireRole("customer")`.
- Admin plane (AdminGateway): `RequireUser` + `RequireRole("admin")`.

A request with no valid auth gets 401 (Bearer) or an OIDC challenge (browser); a valid token lacking the required role gets 403. These gateway checks are coarse only; each service still enforces its own authorization (see below).

## Service-level authorization (zero-trust)

Gateway role checks are coarse and domain-blind, so each service re-validates the forwarded JWT itself (issuer + signature + audience against the realm JWKS) and enforces its own rule. A service returns 401 for a request that arrives without a valid token, even though it normally sits behind a gateway.

- **BookingService — resource ownership.** The owner is the token `sub` (never a client-supplied id): `GET /api/bookings` returns only the caller's bookings, and another owner's booking returns 403.
- **AnalyticsService — role re-check.** It validates the JWT and requires the `admin` role independently of the AdminGateway. It uses `OIDC_AUDIENCE=account`, so any valid realm token passes the JWT layer and the role decides: no token → 401, customer → 403, admin → 200.

Both services reuse the shared `shared/auth` package (Bearer validation + `RequireRole`), so the gateway's coarse check and the service's own check are two independent layers.

## Dev Cluster TLS

The current Keycloak ingress serves the Kubernetes fake self-signed certificate. The gateway therefore sets:

`OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY=true`

This flag affects only the gateway-to-Keycloak backchannel: OIDC discovery, JWKS downloads, and the browser-flow token exchange. It does not change browser TLS or service proxy behavior.

Production should use a valid certificate for `keycloak.34.116.253.250.nip.io`, or mount and trust the issuing CA in the gateway image. After that, set `OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY=false`.

Other dev-only shortcuts and their production alternatives:

- The `Secure` session cookie relies on the HTTPS nginx ingress terminating TLS in front of the gateway. Production keeps that ingress TLS.
- Session and login state are stored in-memory in a single gateway replica (`replicaCount: 1`). Production should use a shared store (e.g. Redis) with refresh-token rotation, or pin browser sessions to a pod with nginx cookie session-affinity.
- The login `state` is tracked server-side rather than bound to a pre-auth cookie. Production should additionally bind `state` to a short-lived cookie.

## Status

Ready