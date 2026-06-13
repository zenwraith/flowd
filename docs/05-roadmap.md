# flowd — Roadmap & Task Breakdown

| | |
|---|---|
| **Version** | 0.1 — V1 |
| **Team** | **BE** = backend owner (Abhishek) · **FE** = frontend partner |

V1 is delivered in **6 phases**. Each phase is independently demoable. Backend
and frontend work the *same* phase at the same time so the halves land together;
the [API contract](03-api-contract.md) is the seam that lets them work in
parallel.

---

## How we work in parallel

1. At the start of a phase, both owners agree the slice of the
   [API contract](03-api-contract.md) that phase needs, and **freeze** it.
2. BE ships endpoints behind a flag and **seeds sample data** in Firestore so FE
   screens have something real to render before the logic is finished.
3. Any shape change mid-phase is a **contract change**: agree → update
   [03-api-contract.md](03-api-contract.md) → then code.
4. End of phase = a **joint demo** against the real backend before moving on.

---

## Phase 0 — Foundations

**Goal:** both repos build, deploy a "hello world", and external accounts exist.

| # | Task | Owner |
|---|---|---|
| 0.1 | This repo scaffolded; `go build ./...` green; CI runs build + test. | BE |
| 0.2 | Create GCP project; enable Firestore, Cloud Run, Pub/Sub, Cloud Storage, Secret Manager. | BE |
| 0.3 | Create Meta developer app; add WhatsApp + Catalog products; note app id/secret. | BE |
| 0.4 | Register a test WABA + test phone number; enable billing. | BE |
| 0.5 | Deploy the webhook service skeleton to Cloud Run; complete Meta's webhook verification handshake. | BE |
| 0.6 | `flowd-frontend` repo scaffolded; Flutter web "hello world" deploys to Firebase Hosting. | FE |
| 0.7 | Firebase Auth enabled; FE owner invited to the GCP/Firebase project. | BE + FE |

**Exit:** webhook URL verified by Meta; both apps deploy from a clean checkout.

## Phase 1 — Onboarding & Catalogue

**Goal:** a business connects its WABA and manages a catalogue that syncs to Meta.

| # | Task | Owner |
|---|---|---|
| 1.1 | `config` + `ports` + `domain` (tenant, product) — finalise. | BE |
| 1.2 | Firestore store: `tenants`, `phone_index`, `users`, `products`. | BE |
| 1.3 | Embedded Signup token exchange; encrypt + store tenant token; write `phone_index`. | BE |
| 1.4 | `POST /onboarding/embedded-signup`, `GET /tenant`. | BE |
| 1.5 | Catalogue CRUD endpoints + `POST /media` (Cloud Storage upload). | BE |
| 1.6 | Meta Catalog API client; create/update/delete item; `syncState` lifecycle + retry. | BE |
| 1.7 | App shell: auth guard, tenant context, API client, nav, error/toast. | FE |
| 1.8 | S1 Login. | FE |
| 1.9 | S2 Onboarding (Embedded Signup popup → POST result). | FE |
| 1.10 | S3 Catalogue: live product list, add/edit form, image upload, sync badges, resync. | FE |

**Exit:** onboard a tenant; add a product in the dashboard; see it appear in the
Meta catalogue with `syncState = synced`.

## Phase 2 — Messaging core (the inbox)

**Goal:** customer messages are received, stored, and visible live; agents can reply.

| # | Task | Owner |
|---|---|---|
| 2.1 | `domain`: `SystemMessage`, `SystemEvent`, conversation, message. | BE |
| 2.2 | Meta webhook payload types + **translator** (L1, platform → neutral). | BE |
| 2.3 | Webhook pipeline L0–L4: signature verify, translate, route, persist, enqueue. | BE |
| 2.4 | Idempotent message upsert + forward-only status updates. | BE |
| 2.5 | Meta Graph API send client; `Messenger` port implementation. | BE |
| 2.6 | `POST /conversations/{cid}/messages` (agent send) + `takeover`/`release`/`read`. | BE |
| 2.7 | Session-window (24h) check on free-form sends. | BE |
| 2.8 | Firestore security rules: tenant-scoped read-only for the dashboard. | BE |
| 2.9 | S4 Inbox: live conversation list + live thread. | FE |
| 2.10 | S4: composer, outgoing status ticks, takeover/release, mark-read. | FE |

**Exit:** a real WhatsApp message from a phone appears live in the inbox; an
agent reply from the dashboard is delivered to that phone.

## Phase 3 — Automation (auto-reply, QnA, templates)

**Goal:** routine messages get answered with no human; templates are managed.

| # | Task | Owner |
|---|---|---|
| 3.1 | Pub/Sub worker; auto-reply engine wired as L5–L7. | BE |
| 3.2 | QnA rule engine (keyword/contains matching + fallback). | BE |
| 3.3 | `automations/config` storage; `GET/PUT /automations`. | BE |
| 3.4 | Template management: storage, `GET/POST /templates`, submit-to-Meta. | BE |
| 3.5 | Honour `autoReplyPaused` (no bot reply while an agent owns the conversation). | BE |
| 3.6 | S5 Automations config UI. | FE |
| 3.7 | S6 Templates UI (drafts, submit, approval-status badges). | FE |

**Exit:** an incoming "what are your prices?" gets an automatic reply; a template
can be created and submitted, and its approval status shows in the dashboard.

## Phase 4 — Orders & delivery

**Goal:** an order can be placed in chat and tracked through delivery.

| # | Task | Owner |
|---|---|---|
| 4.1 | Order domain + **conversation state machine** (collecting → address → payment → placed). | BE |
| 4.2 | Guided order flow wired into the engine; interactive messages for product pick / COD. | BE |
| 4.3 | Payment-link / COD handling (provider per [PRD OQ-1](00-PRD.md)). | BE |
| 4.4 | Order storage; `GET /orders`, `GET /orders/{id}`. | BE |
| 4.5 | `POST /orders/{id}/transition` — lifecycle transitions, each fires a template notification. | BE |
| 4.6 | Tracking link generation for "out for delivery". | BE |
| 4.7 | S7 Orders Kanban board + card detail + advance-status (tracking-URL prompt). | FE |
| 4.8 | S8 Settings. | FE |

**Exit:** place an order end-to-end in WhatsApp; advance it in the dashboard;
the customer receives each status update on WhatsApp.

## Phase 5 — Hardening & launch

**Goal:** V1 is reliable and deployed.

| # | Task | Owner |
|---|---|---|
| 5.1 | Idempotency + Pub/Sub dead-letter handling verified under redelivery. | BE |
| 5.2 | Webhook signature, token encryption, security-rules audit. | BE |
| 5.3 | Structured logging, error alerting, basic metrics. | BE |
| 5.4 | Catalogue-sync retry sweep; failure surfacing. | BE |
| 5.5 | Empty/error/loading polish; responsive layout; deploy to Firebase Hosting. | FE |
| 5.6 | Joint end-to-end test on a real device; bug-fix pass. | BE + FE |

**Exit:** a pilot business runs a real order through flowd start to finish.

---

## Critical path & dependencies

```
Phase 0 ──▶ Phase 1 ──▶ Phase 2 ──▶ Phase 3 ──▶ Phase 4 ──▶ Phase 5
            (onboard)   (inbox)     (autoreply)  (orders)    (launch)
```

- Phase 2 depends on Phase 1's tenant + auth being real.
- Phase 3's worker (3.1) depends on Phase 2's translator + persistence.
- Phase 4's notifications (4.5) depend on Phase 3's templates (3.4).
- FE is never blocked: seeded data + the frozen contract let FE build a phase's
  screens while BE finishes that phase's logic.

## Risk register

| Risk | Mitigation |
|---|---|
| Template approval by Meta is slow | Submit Phase-4 templates during Phase 3. |
| Embedded Signup / Tech Provider review delays onboarding | Start Meta app review in Phase 0. |
| "Live tracking" scope creep | V1 = tracking **link** only (PRD C-4); courier integration is post-V1. |
| Webhook retries cause double processing | Idempotency built in from Phase 2 (2.4), verified in 5.1. |
| WhatsApp messaging costs | Tenant billing enabled in Phase 0; keep automations transactional. |

## Definition of done — V1

All six phases' exit criteria met; the [API contract](03-api-contract.md)
matches the implementation; no cross-tenant data access; a pilot tenant has
completed a real order end-to-end.
