# PLG Activity Service

WSO2's SaaS products have a low conversion rate from sign-ups to customers, so the PLG CS team helps new users experience each product's value. This Go service automates the first step of that work, validating each new sign-up and its early product activity, in three milestones:

1. **Classify** the email through the PLG email classification API. Disposable (including test and invalid addresses) and WSO2 emails are excluded straight away.
2. **Validate** product activity: read what the user did in their first days after sign-up (registration, quick start, onboarding) and decide whether they are **Eligible** or **Monitored**.
3. **Generate** a draft outreach email (an extra output) for a CS engineer to review and send.

The service only reads data and returns results. It never sends emails, stores data or changes anything.

**Products:** the service is built for **all WSO2 SaaS products**; each product is added as one entry selected by the `product` parameter. It is **currently live for Asgardeo** (`asgardeo`) **and API Platform** (`apim`); the remaining products will be added with their own Moesif keys and activity rules.

**Status (3 Nov 2026):** all three milestones run on Choreo **Stage**; sign-up validation is planned to go live in mid-November, after the security review and the open items below.

---

## Quick start

```bash
cp .env.example .env          # fill in your keys (see Configuration)
go run ./cmd/server/main.go   # listens on :8081
go test ./...
```

```bash
curl "http://localhost:8081/validate?product=apim&company_id=<id>&email=<email>"
curl "http://localhost:8081/generate-email?product=asgardeo&company_id=<id>&email=<email>"
curl "http://localhost:8081/activity?product=apim&company_id=<id>"
```

---

## API

| Route | Purpose |
|---|---|
| `GET /validate` | Milestones 01 and 02: the CSM PLG portal fields, including outcome, tags and email classification |
| `GET /generate-email` | Milestone 03: a draft email (runs 01 and 02 first) |
| `GET /activity` | The full activity list for the onboarding window, behind the portal fields (Moesif only, no classification) |
| `GET /health` | `{"status":"ok"}` |

**Parameters**

| Param | Required | Notes |
|---|---|---|
| `product` | Yes | The SaaS product: currently `asgardeo` or `apim`. Selects the Moesif key and the product's activity rules |
| `company_id` | Yes | Moesif company (organisation) identifier |
| `email` | Yes (not used by `/activity`) | Sent by the portal with the company ID, since cloud products do not store it. Classified first, so excluded emails skip Moesif |
| `first_email_date` | `generate-email` only | `YYYY-MM-DD`. Turns the draft into a follow-up |

### Which activity is used

The team is interested in what users do when they register, so validation, the portal fields and first emails use only the **onboarding window**: the first `ONBOARDING_WINDOW_DAYS` days (default 3) after the user's first event (their sign-up). Moesif is searched over the last 90 days, oldest event first, so the real sign-up is found; for validation and first emails the search stops at the end of the onboarding window. For a **follow-up**, the template depends on whether anything happened since `first_email_date`, and the next-step message uses the full history from sign-up to today.

### Email classification

The classifier's category is mapped to the four values the CSM PLG portal uses. It is returned as `Email Classification` in `/validate`'s `portalFields` and as `emailClassification` in `/generate-email` (a required portal field, always present):

| Classifier says | Returned as |
|---|---|
| `corporate` | corporate |
| `personal` | personal |
| `disposable`, `provider_testing` (e.g. `test@gmail.com`), `invalid` | disposable |
| `unknown`, or anything else | unknown |

### How the outcome is decided

| Order | Condition | Outcome | Tag | Moesif called? |
|---|---|---|---|---|
| 1 | Disposable email (including test and invalid addresses) | Excluded | Disposable Domain | No |
| 2 | WSO2 domain | Excluded | WSO2 Domain | No |
| 3 | Corporate email | Eligible | Corporate Domain | Yes (for the portal fields and draft) |
| 4 | Personal email with meaningful activity | Eligible | Meaningful Product Activities | Yes |
| 5 | Anything else (including unknown) | Monitored | — | Yes |

Rules 1–2 depend only on the email (`validation.ExcludeEarly`). "Meaningful activity" differs per product: Asgardeo counts an application created or an onboarding step reached; API Platform counts an API created, deployed, tested, promoted, a key generated or a gateway activated.

### Portal fields

`/validate` returns `portalFields`: everything the CSM PLG portal stores for a prospect, under the portal's own field names (`Email Classification`, `Outcome`, `Tags` and the five onboarding fields below). The activity level summarises the activity, so the full activity list is not in `/validate`; use `/activity` for it. The onboarding fields are absent when a prospect is excluded by email alone (Moesif is not called).

| Field | How it is worked out |
|---|---|
| Initial Session Duration (Minutes) | First login session. API Platform: first sign-in until the next sign-in or 30 minutes of inactivity. Asgardeo has no login events: first event until 30 minutes of inactivity |
| Onboarding Status | **Completed** (guided setup finished), **Skipped** (Skip pressed), **Dropped Off** (started, left without skipping), **Unknown** |
| Initial Activity Level | First match wins: **High** (API Platform only: building outside the quick start, or signing in again later), **Moderate** (setup completed), **Unknown** (no events; API Platform: skipped on the first step; Asgardeo: onboarding skipped at any step), **Low** (started and left), **None** (never used the guided setup) |
| Onboarding Exit Point | `Completed`, `Skipped` for a first-step skip, otherwise the last step reached |
| Onboarding Completion Time (Minutes) | First onboarding event to completion; null unless Completed |

### Email generation

- One of six reviewed templates is chosen from the prospect's progress (completed the guided setup, skipped it with or without activity, did nothing, and two follow-ups).
- Code works out the last step completed and the next step from real events; Claude only words that one paragraph (the stage tip). Without Claude, a fixed sentence is used and `note` says so.
- No draft for Excluded prospects. Templates live in `internal/email/templates/` and can be edited without code changes.

---

## Configuration

| Variable | Type in Choreo | Purpose |
|---|---|---|
| `ASGARDEO_MOESIF_API_KEY` | Secret | Asgardeo Moesif key |
| `APIM_MOESIF_API_KEY` | Secret | API Platform Moesif key |
| `CLASSIFICATION_API_AUTH_VALUE` | Secret | Classification API credential |
| `ANTHROPIC_API_KEY` | Secret | Claude key for the stage tip |
| `MOESIF_BASE_URL` | Config | `https://api.moesif.com` |
| `CLASSIFICATION_API_BASE_URL` | Config | Classification API base URL |
| `CLASSIFICATION_API_AUTH_HEADER` | Config | Header for the credential (`Test-Key` on Stage) |
| `ANTHROPIC_MODEL` | Config, optional | Overrides the default model |
| `ONBOARDING_WINDOW_DAYS` | Config, optional | Days after sign-up used for validation, portal fields and first emails (default 3) |
| `ENABLE_RAW_ACTIVITY_ROUTES` | Local only | `true` enables the debug routes `/asgardeo/events` and `/apim/events`; never set in deployments |

Never commit `.env`.

---

## Deployment (Choreo)

- **Component:** `plg-activity-service`, Customer Success project, Dockerfile build (Go 1.27.3, Alpine runtime, non-root user 10001), port 8081.
- **Pipeline:** On-prem to Az → **Stage** (live) → Production (pending).
- **Endpoint:** Public, OAuth2 on every route. `.choreo/component.yaml` (schema 1.2) points to `openapi.yaml`, so only `/validate`, `/generate-email`, `/activity` and `/health` are exposed.
- **Testing on Stage:** Test → Console → Stage → Get Test Key (valid for 10 minutes).

## Security

Keys are Choreo secrets; no emails or keys are logged (upstream error bodies are cut or dropped); inputs are length-checked; server and client timeouts are set; `gosec` and `govulncheck` are clean. Details and open risks are in the threat model ("[Threat Model] PLG Activity Service").

---

## Project layout

```
cmd/server/            server and route registration
internal/handler/      /validate, /generate-email, /activity; products.go maps `product` to its source
internal/portal/       portal field labels and session timing
internal/validation/   outcome rules (ExcludeEarly, Classify) shared by all products
internal/moesif/       Asgardeo activity (one package per product)
internal/apim/         API Platform activity
internal/classification/  classification API client
internal/email/        templates, template choice, stage tip (Claude)
internal/redact/       shortens upstream error bodies before logging
```

## Open items before Production

1. Production credential (or a Choreo connection) for the classification API; Stage uses a 10-minute sandbox key.
2. Read-only Asgardeo Moesif key; the current one can also create and delete data and expires on 1 Dec 2026.
3. CORS restricted to `GET`. Rate limiting is handled by Choreo (gateway throttling and Cloudflare), as in the PLG integration.
4. Confirm Asgardeo's "meaningful activity" definition with the team.
5. Activity rules for the remaining three SaaS products.