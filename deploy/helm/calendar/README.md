# Calendar Helm chart

Deploys the **web app** (nginx + single-page app) and the **API** (Go).
It does **not** install PostgreSQL or an identity provider (Auth0, Keycloak...): give it the connection details of yours.

```
 Ingress ──▶ web (nginx) ──/api──▶ api (Go) ──▶ your PostgreSQL
                  │                  └── validates tokens from your identity provider
                  └── the browser logs in at the identity provider directly (OpenID Connect, PKCE)
```

## Prerequisites
- Kubernetes ≥ 1.25, Helm 3
- The two images in a registry your cluster can pull from (see below)
- An existing PostgreSQL database (the API creates and migrates its tables at start)
- An identity provider with a **public (PKCE) client** for the web app and an API **audience**
  (see the main [README](../../../README.md) for the Auth0 and Keycloak setup)

## Install a published release

Each release `vX.Y.Z` publishes this chart and the two images with the same version, so the chart's defaults already point at them:

```bash
helm install calendar oci://ghcr.io/<owner>/charts/calendar --version X.Y.Z -n calendar --create-namespace \
  --set database.url=… --set auth.auth0.domain=… --set auth.auth0.audience=… --set auth.auth0.clientId=…
```

## Build and push the images yourself
```bash
REGISTRY=ghcr.io/you
docker build -t $REGISTRY/calendar-api:0.1.0 backend
docker build -t $REGISTRY/calendar-web:0.1.0 web
docker push $REGISTRY/calendar-api:0.1.0 && docker push $REGISTRY/calendar-web:0.1.0
```
(`task docker:build IMAGE_PREFIX=ghcr.io/you/` does the first two.)

## Install

With Auth0:
```bash
helm install calendar deploy/helm/calendar -n calendar --create-namespace \
  --set api.image.repository=$REGISTRY/calendar-api --set web.image.repository=$REGISTRY/calendar-web \
  --set database.url='postgres://USER:PASSWORD@HOST:5432/calendar?sslmode=require' \
  --set auth.auth0.domain=my-tenant.eu.auth0.com \
  --set auth.auth0.audience=https://calendar-api \
  --set auth.auth0.clientId=XXXXXXXX \
  --set ingress.enabled=true --set ingress.host=calendar.example.com \
  --set ingress.tls.enabled=true --set ingress.tls.secretName=calendar-tls
```

With Keycloak (or any OpenID Connect provider), and a Secret you manage yourself:
```bash
kubectl -n calendar create secret generic calendar-db --from-literal=url='postgres://…'
helm install calendar deploy/helm/calendar -n calendar \
  --set database.existingSecret=calendar-db --set database.existingSecretKey=url \
  --set auth.oidc.issuer=https://keycloak.example.com/realms/calendar \
  --set auth.oidc.audience=calendar-api --set auth.oidc.clientId=calendar-web \
  --set auth.oidc.jwksUrl=https://keycloak.example.com/realms/calendar/protocol/openid-connect/certs \
  --set auth.oidc.userinfoUrl=https://keycloak.example.com/realms/calendar/protocol/openid-connect/userinfo
```
A values file works the same way: `helm install … -f my-values.yaml` (see [values.yaml](values.yaml)).

Then register the address of the ingress (`https://calendar.example.com`, no path, no trailing slash) as callback URL,
logout URL and web origin in the identity provider, and check the install with `helm test calendar -n calendar`.

## Values

| Key | Default | Meaning |
|---|---|---|
| `database.url` | `""` | PostgreSQL connection string, stored by the chart in a Secret |
| `database.existingSecret` / `existingSecretKey` | `""` / `DATABASE_URL` | a Secret you manage that holds the connection string |
| `auth.auth0.{domain,audience,clientId}` | `""` | Auth0 settings (enough on their own) |
| `auth.oidc.{issuer,audience,clientId}` | `""` | any other provider; wins over `auth0` when `issuer` is set. `issuer` must equal the tokens' `iss` exactly |
| `auth.oidc.{jwksUrl,userinfoUrl,provider}` | `""` | what the API calls (defaults are right for Auth0); `provider` is guessed when empty |
| `api.image.*`, `web.image.*` | `calendar-api` / `calendar-web`, tag = `appVersion` | images |
| `api.replicaCount` | `1` | **must stay 1** (the schema enforces it, see below) |
| `api.resources`, `web.resources` | tiny (API 32 Mi, web 16 Mi limit) | resource requests and limits |
| `api.dbMaxConns`, `api.goMemLimit` | `3`, `20MiB` | connection pool size, Go GC memory target |
| `ingress.*` | disabled | `enabled`, `className`, `annotations`, `host`, `tls.{enabled,secretName}` |
| `service.{type,port}` | `ClusterIP`, `80` | the web Service |
| `networkPolicy.enabled` | `false` | only web pods may reach the API (needs a CNI that enforces policies) |
| `imagePullSecrets`, `nodeSelector`, `tolerations`, `affinity`, `*.podAnnotations` | | usual knobs, per component |

The chart refuses to render (with a clear message) when the database or the identity provider is not configured.

## Design notes
- **One ingress rule, to the web pod.** nginx serves the app and proxies `/api` to the API Service, so the API is never
  exposed directly and the browser only talks to one origin. The proxy target is set by the chart (`API_UPSTREAM`).
- **Single API replica.** Write operations are serialized by an in-process lock; the Deployment uses the `Recreate`
  strategy so two API pods never run at the same time, even during an upgrade (a few seconds of downtime per upgrade).
- **Hardened pods.** Non-root users, read-only root filesystems, all capabilities dropped, `RuntimeDefault` seccomp,
  no service account token mounted. The web pod's only writable path is a small in-memory `/tmp`.
- **The database password** lives in a Secret. Changing `database.url` rolls the API pods (checksum annotation).
- **Startup:** the API does not contact the identity provider at boot, so the pods start even if it is briefly unreachable.
