# flowd — API Contract (Backend ⇄ Flutter)

| | |
|---|---|
| **Version** | 0.1 — V1 |
| **Audience** | Backend + Frontend. **This is the shared contract — both sides build against it.** |
| **Base URL** | `https://api.flowd.app` (prod) · `http://localhost:8080` (local) |

> This contract is the source of truth for the frontend↔backend boundary.
> Changes are agreed by both owners before either side implements them.

---

## Conventions

- All endpoints are under `/v1`.
- Request and response bodies are JSON; `Content-Type: application/json`.
- **Auth:** every endpoint (except the health check) requires a Firebase Auth
  ID token: `Authorization: Bearer <idToken>`. The backend derives `tenantId`
  and `role` from the token — **the client never sends `tenantId`**.
- **Money:** integer minor units (paise). `priceMinor: 14900` ⇒ ₹149.00.
- **Timestamps:** RFC 3339 UTC strings, e.g. `2026-05-22T09:30:00Z`.
- **IDs:** opaque strings; do not parse them.
- **Pagination:** list endpoints take `?limit=` (default 25, max 100) and
  `?cursor=`; responses return `nextCursor` (null when exhausted).

### Error format

Non-2xx responses use a single shape:

```json
{ "error": { "code": "product_not_found", "message": "No product with that id." } }
```

| HTTP | When |
|---|---|
| 400 | Validation failed (`code: invalid_request`). |
| 401 | Missing/invalid token. |
| 403 | Authenticated but not allowed (e.g. agent hitting an owner-only route). |
| 404 | Resource not found. |
| 409 | Conflict (e.g. illegal order state transition). |
| 500 | Server error. |

### Roles

`owner` may call everything. `agent` may call inbox, messaging, and order
endpoints — **not** onboarding, catalogue writes, templates, or automations.
Owner-only routes are tagged 🔒 below.

---

## What the frontend reads directly from Firestore (not via this API)

To get a **live inbox** for free, the Flutter app subscribes to Firestore
directly (realtime listeners), gated by security rules to the caller's tenant:

| UI need | Firestore path (read-only) |
|---|---|
| Inbox / conversation list | `tenants/{tid}/conversations` ordered by `lastMessageAt` |
| Message thread (live) | `tenants/{tid}/conversations/{cid}/messages` ordered by `createdAt` |
| Product list (live sync status) | `tenants/{tid}/products` |
| Orders board (live) | `tenants/{tid}/orders` |

**Rule of thumb:** *reads of lists/threads* → Firestore SDK directly.
*Every mutation and every action* → the REST API below. The frontend never
writes to Firestore directly.

---

## Endpoints

### Health
`GET /v1/health` → `200 { "status": "ok" }` — no auth.

### Onboarding 🔒

**`POST /v1/onboarding/embedded-signup`** — exchange the Embedded Signup result.
```json
// request
{ "code": "<es-code>", "wabaId": "...", "phoneNumberId": "..." }
// response 200
{ "tenantId": "...", "status": "active", "displayPhoneNumber": "+91..." }
```

**`GET /v1/tenant`** — current tenant profile + onboarding status.
```json
{ "tenantId":"...", "displayName":"...", "status":"active",
  "waba": { "displayPhoneNumber":"+91...", "catalogId":"...", "billingEnabled":true } }
```

### Catalogue / products

**`GET /v1/products`** — list. → `{ "products": [Product], "nextCursor": null }`

**`GET /v1/products/{id}`** → `Product`

**`POST /v1/products`** 🔒 — create; backend kicks off Meta sync.
```json
// request
{ "name":"Cotton Kurta", "description":"...", "priceMinor":149900,
  "currency":"INR", "stock":20, "imageUrls":["https://.../a.jpg"], "retailerId":"KRT-001" }
// response 201 → Product (syncState starts "pending")
```

**`PUT /v1/products/{id}`** 🔒 — update; re-syncs to Meta.

**`DELETE /v1/products/{id}`** 🔒 — removes locally and from the Meta catalogue.

**`POST /v1/products/{id}/resync`** 🔒 — retry a failed sync.

```jsonc
// Product
{ "id":"...", "name":"...", "description":"...", "priceMinor":149900,
  "currency":"INR", "stock":20, "imageUrls":["..."], "retailerId":"KRT-001",
  "metaItemId":"...", "syncState":"synced", "syncError":"",
  "createdAt":"...", "updatedAt":"..." }
```

**`POST /v1/media`** 🔒 — upload a catalogue image. `multipart/form-data`, field
`file`. → `{ "url": "https://storage.googleapis.com/..." }`

### Conversations & messaging

> Conversation and message **lists** are read live from Firestore (see above).
> These endpoints cover **actions**.

**`POST /v1/conversations/{cid}/messages`** — send an agent (manual) message.
Allowed only inside the 24h session window; otherwise `409 session_window_closed`.
```json
// request
{ "type":"text", "text":"Hi! Your order ships today." }
// response 201
{ "messageId":"...", "status":"queued" }
```

**`POST /v1/conversations/{cid}/takeover`** — pause the bot; assign to the
calling agent. → `{ "assignedAgentUid":"...", "autoReplyPaused":true }`

**`POST /v1/conversations/{cid}/release`** — hand back to the bot.

**`POST /v1/conversations/{cid}/read`** — mark inbound messages read (zeroes `unreadCount`).

### Orders

**`GET /v1/orders`** — list; filter `?lifecycle=placed`. → `{ "orders":[Order], "nextCursor":null }`

**`GET /v1/orders/{id}`** → `Order`

**`POST /v1/orders/{id}/transition`** — advance the lifecycle. The backend
sends the matching template notification to the customer.
```json
// request
{ "to":"shipped" }                       // placed→packed→shipped→out_for_delivery→delivered
{ "to":"out_for_delivery", "trackingUrl":"https://track.flowd.app/o/..." }  // trackingUrl required here
{ "to":"cancelled", "reason":"out of stock" }
// response 200 → Order  ·  illegal transition → 409 invalid_transition
```

```jsonc
// Order
{ "id":"...", "conversationId":"...", "customerWaId":"91...",
  "items":[{ "productId":"...", "name":"Cotton Kurta", "qty":2, "unitPriceMinor":149900 }],
  "totalMinor":299800,
  "address":{ "line1":"...", "city":"Pune", "state":"MH", "pincode":"411001" },
  "paymentMethod":"cod", "paymentStatus":"pending",
  "lifecycle":"placed", "trackingUrl":"",
  "createdAt":"...", "updatedAt":"..." }
```

### Templates 🔒

**`GET /v1/templates`** → `{ "templates":[Template] }`

**`POST /v1/templates`** — create a draft.
```json
{ "name":"order_shipped", "category":"utility", "language":"en",
  "bodyText":"Hi {{1}}, your order {{2}} has shipped.", "purpose":"order_shipped" }
```

**`POST /v1/templates/{id}/submit`** — submit to Meta for approval.
→ `Template` with `approvalStatus:"pending"`.

```jsonc
// Template
{ "id":"...", "name":"order_shipped", "category":"utility", "language":"en",
  "bodyText":"...", "purpose":"order_shipped", "metaTemplateId":"...",
  "approvalStatus":"approved" }
```

### Automations 🔒

**`GET /v1/automations`** → `AutomationConfig`

**`PUT /v1/automations`** — replace the config.
```jsonc
// AutomationConfig
{ "autoReplyEnabled":true, "orderFlowEnabled":true,
  "qnaRules":[
    { "id":"r1", "enabled":true, "keywords":["price","cost"],
      "matchType":"contains", "replyText":"Prices are listed in our catalogue 📋" }
  ],
  "fallbackReply":"An agent will reply shortly." }
```

---

## Endpoint summary

| Method | Path | Role | Phase |
|---|---|---|---|
| GET | `/v1/health` | — | 0 |
| POST | `/v1/onboarding/embedded-signup` | owner | 1 |
| GET | `/v1/tenant` | any | 1 |
| GET/POST/PUT/DELETE | `/v1/products[...]` | owner (writes) | 1 |
| POST | `/v1/products/{id}/resync` | owner | 1 |
| POST | `/v1/media` | owner | 1 |
| POST | `/v1/conversations/{cid}/messages` | any | 2 |
| POST | `/v1/conversations/{cid}/takeover\|release\|read` | any | 2 |
| GET | `/v1/orders[...]` | any | 4 |
| POST | `/v1/orders/{id}/transition` | any | 4 |
| GET/POST | `/v1/templates[...]` | owner | 3 |
| GET/PUT | `/v1/automations` | owner | 3 |

Phases map to [the roadmap](05-roadmap.md).
