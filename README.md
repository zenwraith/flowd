# flowd

**WhatsApp commerce automation for businesses.** flowd lets a business manage its
WhatsApp catalogue, automate customer conversations, and run the order lifecycle
(placement → payment → delivery tracking) — all from a single dashboard, on top
of the WhatsApp Business Platform (Cloud API).

This repository is the **backend** (Go). The Flutter dashboard lives in a
separate repository — see [`docs/04-frontend-plan.md`](docs/04-frontend-plan.md).

---

## What it does

| Capability | Summary |
|---|---|
| Catalogue & stock management | CRUD products in the dashboard; changes sync to the Meta catalogue. |
| Conversation automation | Incoming customer messages get auto-replies (QnA + guided order flow). |
| Order workflow | new order → address → payment/COD → delivery, driven by a state machine. |
| Delivery tracking | Placed → Packed → Shipped → Out for delivery, pushed over WhatsApp. |
| Agent (manual) messaging | Humans can send free-form messages from the dashboard. |
| Unified inbox | Every message (in/out) and its status (sent/delivered/read/failed) is stored and listed. |

## Architecture at a glance

flowd is **multi-tenant**: one deployment serves many businesses (tenants), each
with its own WhatsApp Business Account (WABA).

```
                      ┌───────────────────────── flowd backend ─────────────────────────┐
  Flutter dashboard ──▶│  API service (Cloud Run, Go)  ──────────────▶ Firestore         │
        │              │        │                                         ▲             │
        │              │        └────────────▶ Meta Graph API ◀───────────┘             │
        └─ live reads ─┼──────────────────────────────────▶ Firestore (realtime)        │
                       │                                                                │
  Meta (WhatsApp) ────▶│  Webhook service (Cloud Run, Go)  ──▶ Pub/Sub ──▶ Worker ──▶ Meta│
                       └────────────────────────────────────────────────────────────────┘
```

Two independent services so a slow auto-reply never delays the webhook ACK Meta
expects. Business logic is **infrastructure-agnostic** — see
[`docs/01-architecture.md`](docs/01-architecture.md).

## Documentation

Read in order:

1. [`docs/00-PRD.md`](docs/00-PRD.md) — product requirements, scope, constraints.
2. [`docs/01-architecture.md`](docs/01-architecture.md) — HLD/LLD, the layered webhook pipeline, the translator abstraction.
3. [`docs/02-data-model.md`](docs/02-data-model.md) — Firestore collections and documents.
4. [`docs/03-api-contract.md`](docs/03-api-contract.md) — REST contract between backend and the Flutter app. **Shared with the frontend partner.**
5. [`docs/04-frontend-plan.md`](docs/04-frontend-plan.md) — the frontend work plan. **Hand this to the frontend partner.**
6. [`docs/05-roadmap.md`](docs/05-roadmap.md) — phased delivery plan and task ownership.

## Repository layout

```
flowd/
├── docs/                 Product & engineering documentation
├── cloudbuild.yaml       Cloud Build pipeline for the three Cloud Run services
├── Dockerfile            Multi-stage build, parameterised by SERVICE arg
├── firestore.rules       Tenant-isolated Firestore security rules
├── cmd/
│   ├── apiserver/        Entrypoint for the dashboard API service
│   ├── webhook/          Entrypoint for the Meta webhook service
│   └── worker/           Entrypoint for the Pub/Sub push worker (auto-reply)
├── functions/            Concrete adapter wiring (Build assembles all deps)
└── internal/
    ├── domain/           Infra-agnostic core: entities + the platform-neutral system message
    ├── ports/            Interfaces the core depends on (Store, AdminStore, Messenger, Queue, ...)
    ├── platform/
    │   ├── meta/         WhatsApp adapter: webhook types, translator, Graph API + Catalog + Templates clients, Embedded Signup OAuth
    │   └── gcs/          Cloud Storage MediaUploader
    ├── webhook/          Layered webhook pipeline L0–L4
    ├── autoreply/        Auto-reply engine + order-workflow state machine (L5–L7)
    ├── queue/pubsub/     Pub/Sub publisher + push worker handler
    ├── store/
    │   ├── firestore/    Production AdminStore implementation
    │   └── memory/       In-memory AdminStore for local dev / tests
    ├── auth/             Firebase Auth verifier + dev verifier
    ├── secret/           AES-256-GCM at-rest encryption for tenant tokens
    ├── api/              Dashboard HTTP API handlers + auth middleware
    ├── idgen/            Random id generator (ord_*, prd_*, tpl_*, tnt_*)
    └── config/           Environment configuration
```

## Quick start (local)

Prerequisites: Go 1.24+, a GCP project with Firestore, a Meta developer app.

```sh
cp .env.example .env        # then fill in the values
go mod tidy                 # fetch dependencies
go run ./cmd/apiserver      # API service on :8080
go run ./cmd/webhook        # webhook service (separate terminal)
```

To expose the local webhook to Meta during development, tunnel it (e.g. `ngrok
http 8081`) and register the public URL in the Meta app's webhook settings.

## Status

✅ **V1 backend is code-complete.** All three services build and deploy via
[`cloudbuild.yaml`](cloudbuild.yaml). Implemented end-to-end:

- Multi-tenant Firestore store + Pub/Sub queue + Cloud Storage media + Firebase Auth.
- Meta adapter: Cloud API send, Catalog API upsert/delete, Embedded Signup OAuth
  exchange, phone-number/WABA-catalogue lookups, message-template submission.
- Webhook pipeline L0–L4 (signature verify, translate, route, persist, enqueue)
  with full idempotency on Meta message ids.
- Auto-reply engine + guided order-flow state machine that persists the Order on
  flow completion.
- Every endpoint in [`docs/03-api-contract.md`](docs/03-api-contract.md):
  onboarding, tenant, catalogue CRUD + Meta sync, media upload, conversations
  (send/takeover/release/read), orders (list/get/transition + template
  notification), templates (create/submit), automations (get/put).
- AES-256-GCM encryption of per-tenant access tokens at rest.
- Firestore security rules enforcing tenant isolation for direct dashboard reads.
- Tests for crypto, domain logic, state machine, and the API surface.

What's **not** done by code alone (these are people-with-credentials tasks per
[`docs/06-deployment.md`](docs/06-deployment.md)):

- GCP project, Meta developer app, WABA registration, Firestore + Pub/Sub +
  Storage provisioning, Secret Manager population, Pub/Sub push subscription
  bind to the worker URL, custom domain mapping, production-traffic tightening
  (CORS origin allowlist, monitoring, alerts, load test).

See [`docs/06-deployment.md`](docs/06-deployment.md) for the one-time setup +
repeatable deploy path.
