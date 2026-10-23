# PLG Activity Service

The PLG CS team checks every new sign-up by hand: they classify the user's email and look up their product activity in Moesif to decide whether to reach out. This Go service automates that, in three milestones:

1. **Classify** the email through the PLG email classification API. Disposable, WSO2 and provider-testing emails are excluded straight away.
2. **Validate** product activity: read the last 30 days of events from Moesif and decide whether the prospect is **Eligible** or **Monitored**.
3. **Generate** a draft outreach email (an extra output) for a CS engineer to review and send.

The service only reads data and returns results. It never sends emails, stores data or changes anything. Products: **Asgardeo** and **API Platform** (`apim`).

**Status (23 Oct 2026):** all three milestones run on Choreo **Stage**. Production is waiting on the security review and the open items below.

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
```

---

## API

| Route | Purpose |
|---|---|
| `GET /validate` | Milestones 01 and 02: outcome, tags and activity summary |
| `GET /generate-email` | Milestone 03: a draft email (runs 01 and 02 first) |
| `GET /health` | `{"status":"ok"}` |

**Parameters**

| Param | Required | Notes |
|---|---|---|
| `product` | Yes | `asgardeo` or `apim`. Selects the Moesif key and the product's activity rules |
| `company_id` / `user_id` | At least one | Moesif identifiers |
| `email` | Recommended | Classified first, so excluded emails skip Moesif. If omitted, it is found from the activity data (Asgardeo: account owner; API Platform: earliest-seen user) |
| `first_email_date` | `generate-email` only | `YYYY-MM-DD`. Turns the draft into a follow-up based on activity since that date |

### How the outcome is decided

| Order | Condition | Outcome | Tag | Moesif called? |
|---|---|---|---|---|
| 1 | Disposable email | Excluded | Disposable Domain | No |
| 2 | WSO2 domain | Excluded | WSO2 Domain | No |
| 3 | `provider_testing` (e.g. `test@gmail.com`) | Excluded | Invalid Email | No |
| 4 | Corporate email | Eligible | Corporate Domain | Yes (for the activity summary and draft) |
| 5 | Personal email with meaningful activity | Eligible | Meaningful Product Activities | Yes |
| 6 | Anything else | Monitored | — | Yes |

Rules 1–3 depend only on the email (`validation.ExcludeEarly`). "Meaningful activity" differs per product: Asgardeo counts an application created or an onboarding step reached; API Platform counts an API created, deployed, tested, promoted, a key generated or a gateway activated.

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
| `ENABLE_RAW_ACTIVITY_ROUTES` | Local only | `true` enables the debug routes `/asgardeo/events` and `/apim/events`; never set in deployments |

Never commit `.env`.

---

## Deployment (Choreo)

- **Component:** `plg-activity-service`, Customer Success project, Dockerfile build (Go 1.27.3, Alpine runtime, non-root user 10001), port 8081.
- **Pipeline:** On-prem to Az → **Stage** (live) → Production (pending).
- **Endpoint:** Public, OAuth2 on every route. `.choreo/component.yaml` (schema 1.2) points to `openapi.yaml`, so only `/validate`, `/generate-email` and `/health` are exposed.
- **Testing on Stage:** Test → Console → Stage → Get Test Key (valid for 10 minutes).

## Security

Keys are Choreo secrets; no emails or keys are logged (upstream error bodies are cut or dropped); inputs are length-checked; server and client timeouts are set; `gosec` and `govulncheck` are clean. Details and open risks are in the threat model ("[Threat Model] PLG Activity Service").

---

## Project layout

```
cmd/server/            server and route registration
internal/handler/      /validate and /generate-email; products.go maps `product` to its source
internal/validation/   outcome rules (ExcludeEarly, Classify) shared by all products
internal/moesif/       Asgardeo activity
internal/apim/         API Platform activity
internal/classification/  classification API client
internal/email/        templates, template choice, stage tip (Claude)
internal/redact/       shortens upstream error bodies before logging
```

## Open items before Production

1. Production credential (or a Choreo connection) for the classification API; Stage uses a 10-minute sandbox key.
2. Read-only Asgardeo Moesif key; the current one can also create and delete data and expires on 1 Dec 2026.
3. A rate limit on the API (currently Unlimited on Stage) and CORS restricted to `GET`.
4. Confirm how `unknown` and `invalid` classifications should be treated (currently Monitored).
5. Confirm Asgardeo's "meaningful activity" definition with the team.