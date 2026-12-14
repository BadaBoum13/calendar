# Calendar

Shared calendars with simple and periodic events. A periodic event adds *to be confirmed*
occurrences; confirming one with what really happened (date, duration) recalculates the next
one and feeds the statistics. Events can be timed or all-day. Works on phones.

Several calendars can be displayed at once: tick them in the dropdown at the top. Each user picks their **own color**
for every calendar (a personal preference, not shared with the other members). The selection is remembered per device.

| | |
|---|---|
| Backend | Go, hexagonal architecture, PostgreSQL (pgx) or in-memory |
| Frontend | React 19, TypeScript, Vite, Tailwind CSS 4, FullCalendar |
| Auth | OpenID Connect: Auth0 in production, Keycloak for local tests (Authorization Code + PKCE in the SPA, JWT access tokens checked by the API) |
| Deploy | Docker Compose (nginx + Go + Postgres, minimal resource limits) or a Helm chart for Kubernetes (external Postgres and identity provider) |

## 0. Quick local test with Keycloak (no account needed)

```bash
task keycloak:up      # web + api + postgres + a pre-configured Keycloak (about 500 MB of RAM for Keycloak alone)
```

Open http://localhost:8080 and log in as **alice / password** or **bob / password**. Share a calendar between
them to try the sharing. Keycloak's admin console is at http://localhost:8180 (admin / admin).

Everything is configured automatically from [keycloak/calendar-realm.json](keycloak/calendar-realm.json)
(realm, public client with PKCE, audience mapper, users) and [docker-compose.keycloak.yml](docker-compose.keycloak.yml).
The data is throwaway; this is for testing only. Stop it with `task keycloak:down`.
The client's redirect URIs are `localhost:8080` and `localhost:5173`: change the realm file if you use another port.

## 1. Set up Auth0 (production)

In the [Auth0 dashboard](https://manage.auth0.com):

1. **Applications → Create Application → Single Page Application.** Note its **Domain** and **Client ID**.
   In its settings, set *Allowed Callback URLs*, *Allowed Logout URLs* and *Allowed Web Origins* to the
   URL(s) where the app is served: `http://localhost:8080` for Docker, `http://localhost:5173` for `task web`.
2. **Applications → APIs → Create API.** Choose an *Identifier* (any URI, e.g. `https://calendar.example.com/api`):
   this is the **audience**. Keep the RS256 signing algorithm.
3. `cp .env.example .env` and fill in `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`, `AUTH0_AUDIENCE`, and a long random
   `POSTGRES_PASSWORD` (`openssl rand -hex 24`).

Users sign up through Auth0's login page. The first request of a new identity creates its local account and a
personal calendar; the email and name come from Auth0's `/userinfo`. A calendar can only be shared with a user
whose email Auth0 reports as **verified**.

## 2. Run with Docker Compose (Auth0)

```bash
task up            # = docker compose up --build -d   → http://localhost:8080
task logs          # follow logs
task stats         # CPU / memory against the limits
task psql          # SQL shell
task down          # stop (data kept)    |   task reset  # stop and delete the data
```

| Service | Role | Limits (CPU / RAM) | Typical use |
|---|---|---|---|
| `web` | nginx: serves the SPA, proxies `/api` | 0.10 / 16 MB | ~2 MB |
| `api` | Go server | 0.25 / 32 MB | ~3 MB |
| `db` | PostgreSQL 17, tuned small (16 MB shared buffers, ≤15 connections) | 0.50 / 96 MB | ~50 MB |

Hardening: read-only root filesystems, all capabilities dropped (Postgres keeps only what its entrypoint
needs), `no-new-privileges`, PID limits, capped logs, non-root users. Only `web` publishes a port; the database
sits on an internal network with no route to the internet.

Schema migrations (`backend/internal/adapters/postgres/migrations`) are embedded in the server and applied at start.

## 3. Develop

```bash
task backend       # API on :8080 (in-memory unless DATABASE_URL is set); needs the AUTH0_* variables in .env
task web           # SPA on :5173, proxies /api to :8080
task test          # Go unit tests (race detector)
task test:integration   # Postgres adapter tests in a throwaway container
task check         # lint + tests + builds
```

## Architecture (hexagonal)

| Package | Role |
|---|---|
| `internal/domain` | Entities and rules: `Calendar` (roles), `Event`, `Series` (history, prediction, stats), `Predict` strategies |
| `internal/ports/in` | Use cases offered to drivers (`CalendarService`) |
| `internal/ports/out` | Repositories, `TokenVerifier`, `IdentityProvider` |
| `internal/app` | Use case implementation + authorization |
| `internal/adapters/postgres` / `memory` | Repositories |
| `internal/adapters/auth0` | JWT validation (JWKS) + userinfo |
| `internal/adapters/httpapi` | JSON REST API, bearer-token auth |
| `web/` | React SPA |
| `deploy/helm/calendar` | Helm chart (web + api; Postgres and the identity provider are external) |

## How periodic events work

- Creating a series stores one **to be confirmed** event (the next prediction); further ones are
  *projected* on read, so they cost nothing and always reflect the latest history.
- **Confirm** records planned vs actual, stores the occurrence in the series history and creates the next pending event.
- Prediction, stats and a per-strategy backtest are all **derived from the history**, so editing or
  deleting a confirmed occurrence recalculates everything consistently.
- Strategies: `ema` (default, `alpha` 0.3), `sma`, `anchor` (last confirmed + nominal period).
- All-day occurrences are anchored on a UTC date and predicted in whole days.

## Identity provider settings (backend)

For Auth0, `AUTH0_DOMAIN`, `AUTH0_AUDIENCE` and `AUTH0_CLIENT_ID` are enough. Any other OpenID Connect provider:

| Variable | Meaning |
|---|---|
| `OIDC_ISSUER` | must equal the tokens' `iss` claim **exactly** (Auth0 ends with `/`, Keycloak does not) |
| `OIDC_AUDIENCE` | identifier of this API, checked against the token's `aud` |
| `OIDC_CLIENT_ID` | the single-page app's client (only passed on to the app) |
| `OIDC_JWKS_URL`, `OIDC_USERINFO_URL` | what the API itself calls; default to `issuer/.well-known/jwks.json` and `issuer/userinfo` (right for Auth0). Set them when the API reaches the provider under another address, e.g. a container name |
| `OIDC_PROVIDER` | `auth0` or `oidc`, guessed from the issuer; Auth0 needs its own `audience` and logout parameters |

The browser app gets the issuer, client ID and audience from `GET /api/config`.

## 4. Deploy on Kubernetes (Helm)

The chart in [deploy/helm/calendar](deploy/helm/calendar) deploys the web app and the API only: **PostgreSQL and the
identity provider (Auth0, Keycloak...) are external**, you pass their connection details as values. Build and push the
two images (`task docker:build IMAGE_PREFIX=ghcr.io/you/`), then:

```bash
helm install calendar deploy/helm/calendar -n calendar --create-namespace \
  --set api.image.repository=ghcr.io/you/calendar-api --set web.image.repository=ghcr.io/you/calendar-web \
  --set database.url='postgres://USER:PASSWORD@HOST:5432/calendar?sslmode=require' \
  --set auth.auth0.domain=my-tenant.eu.auth0.com --set auth.auth0.audience=https://calendar-api --set auth.auth0.clientId=XXXX \
  --set ingress.enabled=true --set ingress.host=calendar.example.com
helm test calendar -n calendar
```

See the [chart README](deploy/helm/calendar/README.md) for Keycloak/OIDC values, existing Secrets, TLS and all options.
`task helm:lint` validates the chart.

## 5. CI and releases (GitHub Actions)

The workflows are in [.github/workflows](.github/workflows).

**`ci`** (every push to `main` and every pull request):
- backend: `gofmt`, `go vet`, build, tests with the race detector **against a real PostgreSQL service** (and a guard that fails if those tests were skipped)
- frontend: `oxlint` (warnings denied), type-check and production build
- Helm chart: strict lint, render with every option, schema validation with kubeconform, the packaging script; Compose files
- both Docker images are built, started read-only and smoke-tested

**`release`** (a tag `vMAJOR.MINOR.PATCH`, optionally `-rc.1`...): runs the same checks first, then
1. builds and pushes `ghcr.io/<owner>/calendar-api` and `calendar-web` (linux/amd64 + arm64, with provenance and SBOM), tagged `X.Y.Z`, plus `X.Y` and `latest` for final releases
2. packages the Helm chart with `version` and `appVersion` = `X.Y.Z` and the image repositories pointing at GHCR, so **chart X.Y.Z deploys the images X.Y.Z**
3. pushes the chart to `oci://ghcr.io/<owner>/charts/calendar`, pulls it back and checks that it renders with those images
4. creates the GitHub release (marked pre-release for `-rc.1`...) with the chart attached and notes listing the commits since the previous release

```bash
task release VERSION=1.2.3                 # checks, then creates the tag locally (from a clean main)
git push origin v1.2.3            # pushing the tag publishes the release

helm install calendar oci://ghcr.io/<owner>/charts/calendar --version 1.2.3 -n calendar --create-namespace --set …
```

The `version` in `deploy/helm/calendar/Chart.yaml` is only a development placeholder: releases set it from the tag.
After the first release, make the three GHCR packages public (GitHub → your profile → Packages → *Package settings*) unless you
want to pull with an `imagePullSecret`. Dependabot keeps the Go, npm, Docker and Actions dependencies up to date.

## Notes and limits

- Write use cases are serialized by an in-process mutex: run **one** `api` replica.
- Repository calls use a 5 s timeout rather than the request context (the ports carry no `context`).
- No refresh tokens: when an access token expires the SDK renews it silently (hidden iframe); that needs the
  app and Auth0 to be able to set cookies (a custom Auth0 domain helps on strict browsers).
