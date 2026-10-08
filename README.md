# PLG Activity Service

A Go HTTP service that retrieves and interprets product activity from Moesif, classifies prospect emails, and decides whether they are worth CS outreach, across multiple SaaS products, for use in the PLG (Product-Led Growth) outreach tool.

**Status (2026-10-07):** Asgardeo and APIM are both fully built for activity retrieval, real email classification, and validation. Both support `company_id`-only lookups, so the caller does not need to supply an email (confirmed with the team as the real PLG-insights usage). Email generation (Phase 03) is built and tested with mocks for both products, uses the same real classification flow and `company_id`-only lookup as the validate endpoints, and is blocked only on a real Claude API key. Deployment of the two validate endpoints to Choreo was approved on 2026-10-07 (see [Choreo deployment](#choreo-deployment)).

---

## Quick start

```bash
go mod tidy
cp .env.example .env   # then fill in your real keys, see "Environment variables" below
go run ./cmd/server/main.go
```

The server starts on port 8081 by default.

```bash
curl "http://localhost:8081/asgardeo/validate?company_id=<a-real-company-id>"
```

Run the tests:
```bash
go test ./...
```

---

## Public API (exposed to the PLG portal)

Per team decision (2026-09-16, refined 2026-09-29), the public surface is `/asgardeo/validate`, `/apim/validate`, `/asgardeo/generate-email` and `/apim/generate-email`. The raw activity endpoints are internal-only (see below).

The first Choreo deployment exposes only the two validate endpoints and `/health`. The `generate-email` endpoints will be exposed once a Claude key is available (see [Choreo deployment](#choreo-deployment)).

### `GET /asgardeo/validate` and `GET /apim/validate`

| Param | Required? | Notes |
|---|---|---|
| `company_id` | One of `company_id`/`user_id` | Moesif company identifier |
| `user_id` | One of `company_id`/`user_id` | Moesif user identifier. Not always a UUID. |
| `email` | Optional | If omitted, the service discovers one itself (below). Real PLG-insights usage gives only `company_id`. |

**How the email is discovered when none is given:**

- **Asgardeo** uses `company.metadata.account_owner_email`, a dedicated field on Moesif's company data. It correctly identifies the true account owner even for companies with several users. For example `wayfinderenterprise` has 2-3 different user emails in its raw events, but only one is the owner; the others are collaborators (that company appears in their `associated_companies` but not their `owned_companies`).
- **APIM** has no equivalent field. The company record was checked directly via Moesif's Companies API (`GET /v1/search/~/companies/{id}`) and contains no owner or primary-contact field. Per team decision it falls back to the email on the company's chronologically earliest event in the lookback window. This is a heuristic, not an authoritative field.

If neither an explicit email nor a discoverable one exists, the endpoint returns a `400` explaining why.

**Classification rules, applied in this order** (shared by both products via `internal/validation.Classify`):

1. **Disposable email → Excluded**, unconditionally, even for accounts with strong real engagement.
2. **`provider_testing` → Excluded**, tagged `Invalid Email`.
3. **WSO2 domain (`wso2.com`) → Excluded.** Runs before the corporate check.
4. **Corporate → Eligible**, unconditionally, regardless of activity (confirmed 2026-10-02).
5. **Personal → Eligible only with meaningful activity** (the product-specific signal below).
6. **Everything else → Monitored.**

**Reading an all-false `productActivity`:** if every activity signal is false, the account has no recorded product activity and the block should be disregarded. A corporate email is still Eligible in that case (rule 4).

#### Asgardeo `productActivity`

| Field | Meaning |
|---|---|
| `applicationCreated` | At least one onboarding step was completed |
| `hasCompletedOnboarding` | The entire wizard finished (a real `Onboarding-Completed` event), distinct from `applicationCreated` |
| `skippedStepName` | Name of the step onboarding was abandoned at, if any. The step *number* was removed from the public response (2026-10-01, team feedback); it is kept internally because `Classify()` needs the nil-vs-zero distinction to detect a genuine skip. |
| `onboardingSetupType` | `"full_setup"` or `"preview"` |

#### APIM `productActivity`

| Field | Meaning |
|---|---|
| `quickStartCompleted` | `true` only when there is positive evidence of quick-start progress **and** no `QuickStart-Skipped` event. Progress means any of `QuickStart-Selected-Product`, `-Attempted-Source`, `-Selected-Source`, `-Validated-Source`, `-Selected-Gateway`. **Redefined 2026-10-05:** it used to be `true` whenever no skip was found, which also made it true for accounts that never touched the quick start. A failed validation attempt (`malformed-url`, `not-a-spec`) still counts as progress. |
| `quickStartSelectedProduct` | They picked a product during quick-start |
| `deploymentModel` | `"saas"` or `"gateway"`, from the product-selection event. Real data is overwhelmingly `"saas"`. |
| `context` | Planned metadata on the same event. **Not live in the product yet** (confirmed 2026-09-24). |
| `apiCreated` | `true` only when both `Component-Created-Start` and `Component-Created-End` are present |
| `attemptedSourceMethod` | e.g. `"sample"`, `"uploaded"` |
| `selectedSource` | e.g. `"sample"`, `"own"` |
| `gatewayActivated`, `componentDeployed`, `componentTested`, `componentPromoted`, `componentKeyGenerated` | Lifecycle stages, each confirmed against live accounts |
| `selfHostedApiInvokedCount` | Count of `API-Invoked` events. Self-hosted only, and **not used for eligibility** (see Design decisions). |
| `hasMeaningfulActivity` | `true` if any of `apiCreated`, `gatewayActivated`, `componentDeployed`, `componentTested`, `componentPromoted`, `componentKeyGenerated` is true |

`quickStartCompleted` and `hasMeaningfulActivity` can legitimately disagree. The first asks whether the user went through the guided quick start; the second asks whether they did anything real in the product. An account can build things without ever using the quick start.

### `GET /asgardeo/generate-email` and `GET /apim/generate-email`

Build a personalized outreach email with Claude from the prospect's activity, using the shared template. Generation is skipped for `Excluded` prospects. For APIM, the activity summary sent to Claude only states quick-start completion when `quickStartCompleted` is true, because `false` can mean either "skipped" or "never started".

**Status:** built and tested with mocks for both products. A live call reaches the real Claude request and fails gracefully because there is no `ANTHROPIC_API_KEY` (not available to interns directly; a shared team key or a Choreo GenAI connection may be needed). Not yet listed in `openapi.yaml`, so not exposed by the Choreo deployment.

Parameters are the same as the validate endpoints (`company_id`/`user_id`, optional `email`). The email is classified by the real classification API and discovered the same way when omitted (updated 2026-10-05).

---

## Internal/debug endpoints

`GET /asgardeo/events` and `GET /apim/events` return the raw per-product activity summary with no classification or decision. They are not meant to be publicly exposed. They are registered only when this is set:
```
ENABLE_RAW_ACTIVITY_ROUTES=true
```
Useful locally because they don't call the classification API, so the short-lived sandbox token doesn't matter.

---

## Lookback window

Every Moesif request uses a fixed 30-day window (`from=-30d&to=now`). This is intentional: the system targets new signups, so older activity is out of scope (confirmed 2026-09-29).

Side effect: an older account's visible history shrinks as events age out. For example `aloyayribedding` went from 120 visible events (Sep 30) to 5 (Oct 5). Test accounts whose last activity was Sep 22 (`jetbrains`, `unlimitechstore`) will leave the window around Oct 22.

---

## The classification API

**Endpoint (staging):** `POST https://apis-stg.wso2.com/llkq/plg-email-classifier/v1.0/classify-email`

Confirmed response shape (verified via Postman and curl, 2026-09-29/30):
```json
{
  "email": "jane@acme.com",
  "domain": "acme.com",
  "category": "corporate",
  "rating": 97,
  "confidence": 0.92,
  "source": "llm",
  "signals": {
    "syntaxValid": true,
    "mxValid": true,
    "disposable": false,
    "freeProvider": false,
    "roleBased": false
  },
  "reasoning": "..."
}
```

`signals` uses **camelCase**, not the snake_case assumed from early examples. This was caught by testing before any code depended on it.

**Authentication is unresolved for real use.** The only credential tested is a `Test-Key` header carrying a JWT marked `"keytype": "SANDBOX"`, which expires about 10 minutes after it is issued. The header name and value are configurable (`CLASSIFICATION_API_AUTH_HEADER`/`_VALUE`), so switching to the production method is a config change, not a code change. Until production access exists, a deployed `/validate` works only for about 10 minutes after a fresh sandbox token is set.

---

## Design decisions

- **Shared rules, product-specific activity.** The classification rules are identical across products; only the meaningful-activity signal differs (confirmed 2026-09-22).
- **One WSO2 check for all products.** APIM's raw data has an `isWSO2User` flag (on users, and an `is_wso2_user` flag in some event metadata). It is deliberately not used, so every product has the same fields and the same domain-only WSO2 check (2026-09-24, reconfirmed 2026-10-05).
- **`company_id` over `user_id` for APIM searches.** Most detailed console events carry `company_id`, and some carry no `user_id` at all (2026-09-22). Accepted limitation: for some accounts (e.g. `aloyayribedding`) certain real events carry no `company_id`, so a `company_id` search can miss their activity. Its `productActivity` can therefore read all-false even though the account is real; the outcome was still correct only because its email was corporate.
- **`selfHostedApiInvokedCount` is not used for eligibility (2026-09-29).** In 50 real deployment-choice events, every one was `"saas"`, and all 5 accounts tested returned 0, including clearly engaged ones. Eligibility uses lifecycle signals instead.
- **Why the two products find the email differently.** Asgardeo has a real owner field; APIM does not.
- **Only approved routes are exposed in Choreo.** `component.yaml` points to an OpenAPI schema so the deployment publishes exactly the approved routes rather than every path the server registers.

---

## Confirmed real findings

- **`eventsFound` was misleading (resolved).** Raw counts were dominated by duplicate events, bot/monitoring traffic and tracking pings, which is why eligibility no longer relies on raw volume.
- **The validation event had a different name than assumed (resolved 2026-10-05).** For weeks we believed the validation step never fired, because we searched for `QuickStart-Validation`. The real event is `QuickStart-Validated-Source`. It fires often, with `source` (e.g. `spec-url`, `endpoint`) and `outcome` (`success`, `malformed-url`, `not-a-spec`) metadata. The team confirmed it adds little for eligibility beyond showing the user progressed, so `validationSource`/`validationOutcome` were dropped and the event now counts as quick-start progress evidence.
- **Other quick-start events exist and are not tracked as fields:** `QuickStart-Selected-ImportFrom`, `QuickStart-Input-Mismatch`, `QuickStart-Opened-MoreOptions`. `QuickStart-Selected-Gateway` is used only as progress evidence.
- **No dedicated "quick start completed" event exists.** Completion is inferred from progress events, as described above.
- **An Asgardeo company can have several real users** with different emails (see the owner-email section).
- **`context` is a planned feature, not shipped.**
- **Pagination cap.** `Search()` fetches up to 1000 events (10 pages of 100), newest first. Older lifecycle events can fall outside it for high-volume accounts.
- **Classification `signals` are camelCase.**

---

## Real data details

**Asgardeo**
- No authentication/login tracking, confirmed across Prod/Dev/Staging/Test.
- `session_token` is the request IP, not a session ID.
- Real `action_name` values: `organization_created`, `user_created`, `organization_subscribed`, `Onboarding-Step-Completed`, `Onboarding-Started`, `Onboarding-Skipped`, `Onboarding-Completed`, `Onboarding-Step-Back`.
- Test companies for the owner-email fallback: `wayfinderenterprise` (multi-user, WSO2-internal owner), `roadsidecoderytt` (single user, personal gmail owner), `orgsacma` (personal gmail owner).

**APIM (api-platform / "Bijira")**
- Product URLs are `console.bijira.dev`; the company name is at `company.metadata.name`.
- Has real auth tracking (`Landing-SignIn-Succeeded`).
- Real `action_name` values: `Landing-SignIn-Succeeded`, `QuickStart-Skipped`, `QuickStart-Selected-Product`, `QuickStart-Attempted-Source`, `QuickStart-Selected-Source`, `QuickStart-Validated-Source`, `QuickStart-Selected-Gateway`, `QuickStart-Selected-ImportFrom`, `QuickStart-Input-Mismatch`, `QuickStart-Opened-MoreOptions`, `Component-Created-Start`/`-End`, `Gateway-Activated`, `Component-Deployed`, `Component-Tested`, `Component-Promoted`, `Component-Generated-Key`, `API-Invoked`.
- Test accounts: `shopwaveorg` (WSO2-internal), `jetbrains`, `unlimitechstore`, `aloyayribedding`.

---

## Architecture

```
cmd/server/main.go        HTTP server, route registration (public vs. gated)
internal/moesif/          Asgardeo integration
internal/apim/            APIM integration (its own package: the data shape differs)
internal/classification/  Real email classification API client
internal/validation/      Shared classification rules (Classify, Outcome, Tag, IsWSO2Domain)
internal/email/           Email generation (built, blocked on Claude access)
internal/handler/         HTTP handlers
```

**Data flow (`/asgardeo/validate`, `/apim/validate`):** `company_id` → Moesif `Search()` → `Normalize()` (also finds a fallback email) → classification API → `Classify()` → JSON response.

---

## Choreo deployment

**Status (2026-10-07):** the deployment files are in the repo. Deployment of the two validate endpoints was approved on 2026-10-07. The component is being created in the **Customer Success** project; the first target environment (OnPrem-Stage or Azure-Staging) is being confirmed with the team. Production access to the classification API is still pending (see [Open items](#open-items)).

**Files**

| File | Purpose |
|---|---|
| `Dockerfile` | Two-stage build: compile with Go, run on Alpine. Installs CA certificates and `tzdata`, and runs as numeric user `10001`. |
| `.dockerignore` | Keeps `.env`, `.git`, test binaries and the README out of the build. |
| `.choreo/component.yaml` | Declares one REST endpoint on port 8081, visible within the organization, and points to `openapi.yaml` via `schemaFilePath`. |
| `openapi.yaml` | OpenAPI schema at the repo root listing the routes Choreo exposes: `/asgardeo/validate`, `/apim/validate` and `/health`. |
| `.env.example` | Template of every variable the service reads (placeholders only). |

**Why a Dockerfile build instead of Choreo's Go buildpack:** the main package is in `cmd/server`, and Choreo's documented Go sample has `main.go` at the project root. The docs don't say how the Go buildpack finds a main package elsewhere. A Dockerfile also installs timezone data explicitly. `time.LoadLocation("Asia/Colombo")` silently falls back to UTC when an image has no timezone database, so timestamps would show UTC with no error.

**Choreo rules for Dockerfile builds:** the `USER` must be a numeric ID between 10000 and 20000. `component.yaml` goes in `.choreo/` at the build context root. The build fails on CRITICAL CVEs in the image. A private repo needs the Choreo Apps GitHub authorization (grant access to this repository only), and Auto Deploy on Commit is on by default.

**Component settings:** Service, name `plg-activity-service`, buildpack Dockerfile, Dockerfile path `/Dockerfile`, component directory `/`, port `8081`, branch `main`, **Auto Deploy on Commit off** (so pushes don't redeploy automatically). Location: the Customer Success project.

**Configs & Secrets** (set in the Choreo console, per environment):

| Type | Variables |
|---|---|
| Secret | `ASGARDEO_MOESIF_API_KEY`, `APIM_MOESIF_API_KEY`, `CLASSIFICATION_API_AUTH_VALUE`, `ANTHROPIC_API_KEY` (when available) |
| ConfigMap | `MOESIF_BASE_URL`, `CLASSIFICATION_API_BASE_URL`, `CLASSIFICATION_API_AUTH_HEADER` |

Do not set `PORT` or `ENABLE_RAW_ACTIVITY_ROUTES`.

**Routes in a deployment:** `component.yaml` sets `schemaFilePath: openapi.yaml`, so only the routes in `openapi.yaml` are exposed: `/asgardeo/validate`, `/apim/validate` and `/health`. The `generate-email` routes exist in the code but are not exposed until they are added to `openapi.yaml`. The raw `/events` routes are not registered.

**After the first deploy:**
1. `/health` should return `{"status":"ok"}`.
2. Run the same validate request locally and on Choreo: `firstSeen`/`lastActivity` must match. A difference means timezone data is missing.
3. Anything that reaches classification needs a valid token. Sandbox tokens last about 10 minutes.

**Assumptions to verify:** `basePath: /` is a first guess; if deployed paths return 404, adjust it. `Organization` visibility should be confirmed with the team. Also to confirm on the first deploy: outbound network access to Moesif and the classification API from the target environment, that the `golang:1.27-alpine` builder image tag resolves, the required Choreo permissions, and how the PLG portal authenticates to the deployed API.

---

## Open items

1. Production authentication for the classification API (only a ~10-minute sandbox key exists), or access through a Choreo connection.
2. A Claude API key or a Choreo GenAI connection.
3. Confirm the first Choreo environment (OnPrem-Stage or Azure-Staging). The project (Customer Success) is confirmed.
4. A read-only Asgardeo Moesif key (the current one can also create and delete data; the service only reads).
5. The CS-engineer review flow for generated emails (likely a portal concern).
6. APIM email discovery is a heuristic; revisit if a better field appears.

---

## Testing

All packages pass with `go test ./...`. Mocks cover every external dependency (Moesif, the classification API, Claude), so no real keys are needed. Tests include the tricky cases: step 0 versus never-skipped, WSO2-domain-beats-corporate ordering, `apiCreated` requiring both start and end events, and the `quickStartCompleted` evidence rules.

---

## Environment variables (`.env`)

| Var | Purpose |
|---|---|
| `ASGARDEO_MOESIF_API_KEY` | Asgardeo's Moesif key (expires 2026-12-01) |
| `APIM_MOESIF_API_KEY` | APIM's separate Moesif key (verified working 2026-10-05) |
| `MOESIF_BASE_URL` | `https://api.moesif.com` |
| `CLASSIFICATION_API_BASE_URL` | e.g. `https://apis-stg.wso2.com/llkq/plg-email-classifier/v1.0` |
| `CLASSIFICATION_API_AUTH_HEADER` | e.g. `Test-Key` (sandbox; the production header is unconfirmed) |
| `CLASSIFICATION_API_AUTH_VALUE` | The credential (sandbox tokens last ~10 minutes) |
| `ANTHROPIC_API_KEY` | Claude API key (pending access) |
| `PORT` | Local port (default `8081`) |
| `ENABLE_RAW_ACTIVITY_ROUTES` | `true` locally to enable the `/events` debug routes; omit in deployments |

Never commit `.env`.