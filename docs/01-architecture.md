# flowd — Architecture (HLD + LLD)

| | |
|---|---|
| **Version** | 0.1 |
| **Status** | Draft |
| **Companion docs** | [PRD](00-PRD.md) · [Data model](02-data-model.md) · [API contract](03-api-contract.md) |

---

## 1. Design principles

1. **Infrastructure-agnostic core.** `internal/domain` and `internal/autoreply`
   contain business logic only. They know nothing about Firestore, HTTP, Pub/Sub,
   or the Meta SDK. Everything external is reached through an interface in
   `internal/ports`. (PRD NFR-5)
2. **Platform-agnostic messaging.** The auto-reply engine operates on a neutral
   **system message**, never on Meta's payload. A *translator* sits at the edge.
   Adding another channel later means writing one adapter, not touching the core.
   (PRD NFR-6)
3. **Decouple the webhook ACK from processing.** Meta must get a fast `200`;
   real work happens asynchronously. (PRD C-3, NFR-1)
4. **Idempotent everywhere.** Meta redelivers webhooks. Every handler is safe to
   run twice. (PRD NFR-2)
5. **Two deployables, not one.** The API service and the webhook service scale,
   fail, and deploy independently.

## 2. System context

```
   ┌────────────┐    REST/HTTPS     ┌──────────────────┐
   │  Flutter   │ ◀───────────────▶ │   API service    │
   │ dashboard  │                   │   (Cloud Run)    │
   │            │   realtime reads  └────────┬─────────┘
   │            │ ◀───────────────────────┐  │
   └────────────┘                         │  │
                                     ┌─────┴──┴──────┐        ┌──────────────┐
                                     │   Firestore    │       │ Cloud Storage│
                                     └─────┬──┬───────┘        └──────────────┘
   ┌────────────┐                          │  │                       ▲
   │    Meta     │   webhook (HTTPS)  ┌─────┴──┴─────────┐              │
   │  WhatsApp   │ ───────────────▶  │  Webhook service │──┐           │
   │ Cloud API   │ ◀───────────────  │   (Cloud Run)    │  │ Pub/Sub   │
   └────────────┘   Graph API calls  └──────────────────┘  ▼           │
                                          ┌──────────────────────┐     │
                                          │  Worker (Cloud Run /  │─────┘
                                          │  Pub/Sub-triggered)   │
                                          └──────────────────────┘
```

- The dashboard **reads** message/conversation lists **directly from Firestore**
  (realtime listeners, scoped by security rules) — see §6.
- The dashboard performs every **mutation** (send message, edit product, change
  order status) through the **API service**.

## 3. Components

### 3.1 API service (`functions/api.go`, `internal/api`)
Stateless HTTP service for the dashboard. Responsibilities:
- Tenant onboarding (Embedded Signup token exchange).
- Catalogue CRUD + triggering Meta catalogue sync.
- Sending agent (manual) messages.
- Order management (status transitions).
- Automation & template configuration.
Auth: Firebase Auth ID token in `Authorization: Bearer`. The token's `uid` maps
to a tenant via the `users` collection.

### 3.2 Webhook service (`functions/webhook.go`, `internal/webhook`)
Single public HTTPS endpoint registered with Meta. Responsibilities:
- `GET` — verification handshake (`hub.challenge`).
- `POST` — verify `X-Hub-Signature-256`, run the pipeline (§5), return `200` fast.
It does **not** call the Meta Graph API on the request path; it enqueues work.

### 3.3 Worker (`internal/autoreply`, Pub/Sub-triggered)
Consumes the `inbound-messages` Pub/Sub topic. Runs the auto-reply engine and
the order state machine, then sends outbound messages via the Meta client.
Slow or failing here never affects the webhook ACK.

### 3.4 Firestore
Primary datastore. Multi-tenant; structure in [data model](02-data-model.md).

### 3.5 Cloud Storage
Catalogue images and media files. Objects are served from a public bucket so
Meta can fetch catalogue images by URL.

## 4. The platform-neutral core

```
internal/
  domain/      entities + the SystemMessage type (pure Go, no deps)
  ports/       interfaces: Store, Messenger, Queue, Catalog, Clock
  platform/
    meta/      Meta adapter — implements the edges, owns all Meta-specific types
```

**SystemMessage** is the neutral currency. Meta payloads are translated into it
on the way in; it is translated back into Meta payloads on the way out. The
engine in the middle is channel-blind.

```
[Meta JSON] ──▶ Translator.In  ──▶ [SystemMessage] ──▶ engine
[SystemMessage] ◀── Translator.Out ◀── [SystemReply] ◀── engine
```

The `Messenger` port has one method, `Send(ctx, SystemReply) error`. The Meta
adapter implements it; a future channel implements the same interface.

## 5. Webhook pipeline (LLD)

The webhook service runs a fixed, ordered pipeline. Each layer is a small,
independently testable unit.

```
POST /webhook
   │
   ├─ L0  Verify signature (X-Hub-Signature-256)         ── reject on failure
   │
   ├─ L1  Translate    Meta payload ──▶ []SystemEvent     (platform → neutral)
   │                   SystemEvent = inbound message | status update
   │
   ├─ L2  Route        phone_number_id ──▶ tenantId        (§6)
   │
   ├─ L3  Persist      upsert message / update status      (idempotent, §10)
   │
   ├─ L4  Enqueue      publish inbound messages to Pub/Sub
   │
   └─ return 200  ◀──── fast ACK; nothing below blocks this
- - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - async - - -
Worker (Pub/Sub consumer):
   ├─ L5  Auto-reply engine   SystemMessage ──▶ SystemReply
   │         ├─ order state machine (guided order flow)
   │         └─ QnA rule engine (general queries)
   ├─ L6  Translate out       SystemReply ──▶ Meta payload
   └─ L7  Deliver             Meta Graph API send; persist outbound message
```

> Note: status updates (L3) do **not** flow to the worker — they only mutate the
> stored message's `status`. Only customer **messages** are enqueued.

**Why the split.** L0–L4 are bounded and fast, so the ACK is well within Meta's
timeout (PRD NFR-1). L5–L7 may call slow external APIs; isolating them behind
Pub/Sub means a slow Graph API call or an engine error cannot cause Meta to
retry the whole webhook.

### V1 simplification
V1 may run L5–L7 in-process in the webhook service *after* writing the `200`
response only if Cloud Run request-scoped CPU allows it; the **recommended and
default** path is the Pub/Sub worker, because it is the only one that is
genuinely safe under Meta retries. The pipeline interfaces are identical either
way — the engine does not know which deployment it is in.

## 6. Multi-tenancy & webhook routing

flowd is multi-tenant (PRD A2). One Meta app, many tenant WABAs onboarded via
**Embedded Signup**.

- **Onboarding.** The dashboard runs the Embedded Signup popup. flowd's API
  exchanges the returned code for a tenant access token, reads the WABA id and
  phone number id, encrypts the token (NFR-4), and writes a `tenants` document.
- **Routing.** Meta delivers *all* tenants' events to the *same* webhook URL.
  Each payload carries `entry[].changes[].value.metadata.phone_number_id`. L2
  resolves it to a tenant via the `phone_index` lookup collection
  (`phone_index/{phoneNumberId}` → `tenantId`), a single-document read.
- **Isolation.** Every Firestore document lives under `tenants/{tenantId}/...`.
  Firestore security rules pin dashboard reads to the caller's tenant; the API
  service always scopes queries by `tenantId` taken from the auth context, never
  from the request body. (PRD NFR-3)

## 7. Catalogue sync flow

Dashboard is the **source of truth**; the Meta catalogue is a projection.

```
Dashboard ──edit──▶ API service ──▶ Firestore (product, syncState=pending)
                          │
                          └──▶ Meta Catalog API (create/update/delete item)
                                     │
                          on success ▼
                              Firestore (product, syncState=synced, metaItemId set)
```

- `stock = 0` maps to catalogue `availability = "out of stock"`; `stock > 0` to
  `"in stock"`. WhatsApp does not display counts.
- Bulk edits use the catalogue **batch** endpoint.
- Meta is eventually consistent; `syncState` (`pending|synced|failed`) is shown
  per product in the dashboard. Failed syncs are retried.

## 8. Order workflow — state machine

The guided order flow (PRD FR-8/FR-9) is a per-conversation state machine. Its
state lives in the `conversations` document so the flow survives across messages
and across service restarts.

```
            customer picks product(s)
   (idle) ───────────────────────────▶ COLLECTING_ITEMS
                                              │ "done"
                                              ▼
                                       AWAITING_ADDRESS
                                              │ address captured
                                              ▼
                                       AWAITING_PAYMENT ──COD──▶ confirm button
                                              │ online paid          │
                                              ▼                      │
                                          ORDER_PLACED ◀──────────────┘
   ── order lifecycle (advanced by tenant in the dashboard) ──
   ORDER_PLACED ▶ PACKED ▶ SHIPPED ▶ OUT_FOR_DELIVERY ▶ DELIVERED
        └────────────────────▶ CANCELLED (from any pre-DELIVERED state)
```

- Conversation-flow states (`COLLECTING_ITEMS`…`ORDER_PLACED`) are driven by the
  **engine** reacting to customer messages.
- Order-lifecycle states (`PACKED`…`DELIVERED`) are driven by the **dashboard**
  via the API. Each transition emits a customer notification (§9).
- The state machine is pure logic in `internal/autoreply` — given `(currentState,
  event)` it returns `(nextState, []SystemReply)`. No I/O.

## 9. Outbound messaging & the session window

Two outbound paths, because of PRD C-1:

| Path | When | Mechanism |
|---|---|---|
| **Free-form** | Within the 24h session window | Plain text/interactive message. Used for auto-replies and agent messages. |
| **Template** | Outside the window (all proactive updates) | Pre-approved template message. Used for every delivery-status notification. |

The `Messenger.Send` implementation checks the conversation's
`lastInboundAt`. If now − `lastInboundAt` > 24h, a free-form send is rejected and
the caller must use a template. Delivery-status notifications **always** use
templates regardless, because they are proactive.

Template lifecycle: created/edited in the dashboard → submitted to Meta via the
API → Meta approves/rejects asynchronously → status surfaced per template. Only
`approved` templates are selectable for notifications.

## 10. Idempotency & retries

- **Inbound idempotency.** Every Meta message carries a unique `id`. L3 upserts
  the message document keyed by that id; a redelivery is a no-op write. Status
  updates only move `status` *forward* (`queued < sent < delivered < read`;
  `failed` is terminal), so out-of-order or duplicated status webhooks are safe.
- **Outbound idempotency.** Outbound sends carry a client-generated key; the
  worker records it before calling Meta so a Pub/Sub redelivery does not double-send.
- **Retries.** Pub/Sub redelivers on worker failure (bounded; then dead-letter).
  Catalogue sync failures are retried with backoff and surfaced as `syncState=failed`.

## 11. Security

- Webhook `POST` verifies `X-Hub-Signature-256` (HMAC-SHA256 with the app
  secret) before any parsing. (NFR-8)
- Webhook `GET` verifies `hub.verify_token` against `META_WEBHOOK_VERIFY_TOKEN`.
- API requests require a valid Firebase Auth ID token; tenant scope is derived
  server-side from the token.
- Per-tenant Meta access tokens are encrypted at rest (AES-GCM,
  `TOKEN_ENCRYPTION_KEY`). (NFR-4)
- Firestore security rules enforce tenant isolation for direct dashboard reads.
- Secrets come from environment / Secret Manager, never the repo.

## 12. Deployment & infrastructure

| Concern | Choice |
|---|---|
| Compute | Cloud Run services (Go). Cloud Functions gen-2 is Cloud Run underneath — plain `net/http` keeps us portable and avoids a framework dependency. |
| Datastore | Firestore (Native mode). |
| Async | Pub/Sub topic `inbound-messages` (+ dead-letter topic). |
| Object storage | Cloud Storage (public bucket for catalogue media). |
| Dashboard hosting | Firebase Hosting (serves the Flutter web build). |
| Secrets | Secret Manager (prod) / `.env` (local). |
| Auth | Firebase Auth for dashboard users. |

All within one GCP project; V1 volumes fit free / low-cost tiers (PRD NFR-7).

## 13. Package map

| Package | Responsibility | External deps |
|---|---|---|
| `internal/domain` | Entities, `SystemMessage`, state-machine types | none (stdlib) |
| `internal/ports` | Interfaces: `Store`, `Messenger`, `Queue`, `CatalogSync`, `Clock` | none |
| `internal/platform/meta` | Meta webhook types, translator, Graph API client | stdlib `net/http` |
| `internal/webhook` | L0–L4 pipeline | ports only |
| `internal/autoreply` | Engine, QnA rules, order state machine (L5) | ports only |
| `internal/store/firestore` | `Store` implementation | `cloud.google.com/go/firestore` |
| `internal/api` | Dashboard HTTP handlers | ports only |
| `internal/config` | Env configuration | stdlib |
| `functions/` | Cloud Run entrypoints wiring concrete impls to the core | all of the above |

The dependency rule: arrows point **inward**. `domain` and `ports` depend on
nothing; adapters depend on `ports`; `functions/` is the only place concrete
implementations are wired together.
