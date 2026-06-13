# flowd — Data Model (Firestore)

| | |
|---|---|
| **Datastore** | Firestore (Native mode), multi-tenant |
| **Version** | 0.1 |

Every business-scoped document lives under `tenants/{tenantId}/…`. Two
collections are global because they are looked up *before* a tenant is known:
`phone_index` (webhook routing) and `users` (auth → tenant mapping).

```
tenants/{tenantId}                         business config
  ├─ products/{productId}                  catalogue items
  ├─ conversations/{conversationId}        one per customer (id = customer wa_id)
  │    └─ messages/{messageId}             id = Meta message id (idempotency key)
  ├─ orders/{orderId}
  ├─ templates/{templateId}                WhatsApp message templates
  └─ automations/config                    single doc — QnA rules + toggles

phone_index/{phoneNumberId}                → tenantId   (global routing lookup)
users/{firebaseUid}                        → tenantId + role  (global auth map)
```

Conventions: timestamps are Firestore `Timestamp`; money is **integer minor
units** (paise) — never floats; enums are lowercase snake_case strings.

---

## `tenants/{tenantId}`

The business. `tenantId` is a flowd-generated ULID.

| Field | Type | Notes |
|---|---|---|
| `displayName` | string | Business name. |
| `status` | string | `onboarding` \| `active` \| `suspended`. |
| `waba.wabaId` | string | WhatsApp Business Account id. |
| `waba.phoneNumberId` | string | Meta phone number id (also keyed in `phone_index`). |
| `waba.displayPhoneNumber` | string | Human-readable number. |
| `waba.accessTokenEnc` | bytes | Tenant access token, AES-GCM encrypted (NFR-4). |
| `waba.catalogId` | string | Meta catalogue id for this tenant. |
| `billingEnabled` | bool | Mirrors WABA billing state. |
| `createdAt` / `updatedAt` | Timestamp | |

## `phone_index/{phoneNumberId}` — global

Single-document routing lookup used by webhook layer L2.

| Field | Type | Notes |
|---|---|---|
| _document id_ | string | Meta `phone_number_id`. |
| `tenantId` | string | Owning tenant. |

## `users/{firebaseUid}` — global

Maps a Firebase Auth user to a tenant and role.

| Field | Type | Notes |
|---|---|---|
| _document id_ | string | Firebase Auth `uid`. |
| `tenantId` | string | |
| `role` | string | `owner` \| `agent`. |
| `email` | string | |

## `tenants/{tid}/products/{productId}`

Catalogue item. Source of truth — the Meta catalogue is a projection.

| Field | Type | Notes |
|---|---|---|
| `name` | string | |
| `description` | string | |
| `priceMinor` | int | Price in paise. |
| `currency` | string | ISO-4217, e.g. `INR`. |
| `stock` | int | Units on hand. `0` ⇒ out of stock. |
| `imageUrls` | []string | Public Cloud Storage URLs (Meta fetches these). |
| `metaItemId` | string | Catalogue item id once synced; empty until then. |
| `syncState` | string | `pending` \| `synced` \| `failed`. |
| `syncError` | string | Last sync error, if any. |
| `retailerId` | string | Stable SKU used as the catalogue retailer id. |
| `createdAt` / `updatedAt` | Timestamp | |

## `tenants/{tid}/conversations/{conversationId}`

One per customer. `conversationId` = the customer's `wa_id` (their WhatsApp
number) — stable and unique per tenant.

| Field | Type | Notes |
|---|---|---|
| `customerWaId` | string | Customer WhatsApp number. |
| `customerName` | string | Profile name from Meta, if available. |
| `lastMessagePreview` | string | For the inbox list. |
| `lastMessageAt` | Timestamp | Sort key for the inbox. |
| `lastInboundAt` | Timestamp | Drives the 24h session-window check (architecture §9). |
| `unreadCount` | int | Unread inbound messages. |
| `flowState` | string | Order-flow state: `idle` \| `collecting_items` \| `awaiting_address` \| `awaiting_payment` \| `order_placed`. |
| `flowContext` | map | Scratch data for the active flow (cart draft, captured address). |
| `assignedAgentUid` | string | Set when a human takes over; empty ⇒ bot-handled. |
| `autoReplyPaused` | bool | True while an agent is handling it. |
| `createdAt` / `updatedAt` | Timestamp | |

## `tenants/{tid}/conversations/{cid}/messages/{messageId}`

Every message, inbound and outbound. **`messageId` = the Meta message id** —
this is the idempotency key (architecture §10). Outbound messages use a
flowd-generated id until Meta returns its id, then it is reconciled.

| Field | Type | Notes |
|---|---|---|
| `direction` | string | `inbound` \| `outbound`. |
| `sender` | string | `customer` \| `bot` \| `agent`. |
| `type` | string | `text` \| `image` \| `interactive` \| `template` \| `order` \| `location`. |
| `text` | string | Body, for text/interactive. |
| `mediaUrl` | string | For media messages. |
| `templateName` | string | For template sends. |
| `status` | string | `queued` \| `sent` \| `delivered` \| `read` \| `failed`. |
| `statusHistory` | []map | `{status, at}` entries; status only moves forward. |
| `errorCode` | string | Meta error code when `status = failed`. |
| `idempotencyKey` | string | Outbound dedup key (architecture §10). |
| `createdAt` | Timestamp | |

## `tenants/{tid}/orders/{orderId}`

| Field | Type | Notes |
|---|---|---|
| `conversationId` | string | Owning conversation. |
| `customerWaId` | string | |
| `items` | []map | `{productId, name, qty, unitPriceMinor}`. |
| `totalMinor` | int | Order total in paise. |
| `address` | map | `{line1, line2, city, state, pincode, landmark}`. |
| `paymentMethod` | string | `cod` \| `online`. |
| `paymentStatus` | string | `pending` \| `paid` \| `failed`. |
| `lifecycle` | string | `placed` \| `packed` \| `shipped` \| `out_for_delivery` \| `delivered` \| `cancelled`. |
| `lifecycleHistory` | []map | `{state, at, byUid}`. |
| `trackingUrl` | string | Set at `out_for_delivery` (PRD FR-11). |
| `createdAt` / `updatedAt` | Timestamp | |

## `tenants/{tid}/templates/{templateId}`

WhatsApp message templates managed from the dashboard.

| Field | Type | Notes |
|---|---|---|
| `name` | string | Template name (Meta-unique per WABA). |
| `category` | string | `utility` \| `marketing` \| `authentication`. |
| `language` | string | e.g. `en` / `en_US`. |
| `bodyText` | string | Body with `{{n}}` placeholders. |
| `metaTemplateId` | string | Set after submission. |
| `approvalStatus` | string | `draft` \| `pending` \| `approved` \| `rejected`. |
| `purpose` | string | Internal tag, e.g. `order_shipped`, `out_for_delivery`. |
| `createdAt` / `updatedAt` | Timestamp | |

## `tenants/{tid}/automations/config` — single document

| Field | Type | Notes |
|---|---|---|
| `autoReplyEnabled` | bool | Master switch for the bot. |
| `orderFlowEnabled` | bool | Enables the guided order flow. |
| `qnaRules` | []map | `{id, enabled, keywords[], matchType, replyText}`. |
| `fallbackReply` | string | Sent when no rule matches. |
| `updatedAt` | Timestamp | |

---

## Indexes

Firestore single-field indexes cover most reads. Composite indexes needed:

| Collection | Fields | Used by |
|---|---|---|
| `conversations` | `lastMessageAt` desc | Inbox list. |
| `messages` | `createdAt` asc | Message thread. |
| `orders` | `lifecycle` asc, `createdAt` desc | Orders board / Kanban. |
| `products` | `syncState` asc, `updatedAt` desc | Sync-status filter + retry sweep. |

## Idempotency & integrity rules

- A `messages` write is an **upsert keyed by Meta message id** — redelivered
  webhooks are no-ops.
- `status` transitions only move forward; a stale/duplicate status webhook that
  would move backward is ignored.
- `stock` and order `lifecycle` transitions run inside Firestore transactions.
- Cross-tenant access is impossible by construction: there is no query that is
  not rooted at `tenants/{tenantId}`.
