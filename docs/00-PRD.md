# flowd — Product Requirements Document

| | |
|---|---|
| **Product** | flowd — WhatsApp commerce automation |
| **Version** | 0.1 (V1 scope) |
| **Status** | Draft |
| **Owners** | Backend: _Abhishek_ · Frontend: _partner_ |
| **Last updated** | 2026-05-22 |

---

## 1. Overview

flowd is a multi-tenant service that lets a business run its WhatsApp commerce
operation from one dashboard: manage a product catalogue, automate customer
conversations, and drive orders from placement through delivery — all over the
official **WhatsApp Business Platform (Cloud API)**.

A business installs flowd by connecting its WhatsApp Business Account (WABA).
From then on, customer messages are answered automatically, orders are captured
through a guided chat flow, and delivery updates are pushed back to the customer
on WhatsApp. Human agents can step in at any time from the dashboard.

## 2. Problem & goals

Small and mid-size sellers run real commerce over WhatsApp but do it manually:
copy-pasting catalogues, answering the same questions, and tracking orders in
spreadsheets. flowd removes that manual load.

**Goals (V1)**

- G1 — A business can manage its catalogue once and have it reflected on WhatsApp.
- G2 — Routine customer queries are answered without a human.
- G3 — An order can be placed end-to-end inside a WhatsApp conversation.
- G4 — The customer is kept informed of delivery status automatically.
- G5 — A human agent has full visibility (unified inbox) and can take over anytime.

**Non-goals (V1)** — see §5.

## 3. Glossary

| Term | Meaning |
|---|---|
| **Tenant / Client** | A business using flowd. Owns one WABA. |
| **Customer** | An end user messaging the business on WhatsApp. |
| **WABA** | WhatsApp Business Account — the Meta entity that owns the phone number. |
| **Incoming message** | A customer message **or** a message-status update from Meta. |
| **Outgoing message** | A message flowd sends — bot auto-reply or agent message. |
| **System message** | flowd's internal, platform-neutral representation of a message (see architecture doc). |
| **Session window** | The 24-hour period after a customer's last message during which free-form replies are allowed. |
| **Template message** | A pre-approved message format required to message a customer outside the session window. |

## 4. Personas

- **Owner / Admin** — connects the WABA, manages catalogue, configures automations, sees everything.
- **Agent** — handles the inbox, replies manually, updates order status. No config rights.
- **Customer** — never touches flowd directly; only experiences it through WhatsApp.

## 5. Scope

### In scope (V1)

| ID | Functional requirement |
|---|---|
| **FR-1** | Onboard a tenant by connecting their WABA via Meta Embedded Signup. |
| **FR-2** | Catalogue CRUD in the dashboard (product name, description, price, images, stock). |
| **FR-3** | Sync catalogue changes to the Meta catalogue; surface per-product sync status. |
| **FR-4** | Stock is the source of truth in flowd; `stock = 0` marks the item out-of-stock on WhatsApp. |
| **FR-5** | Receive all incoming customer messages and status updates via a single webhook. |
| **FR-6** | Persist every message (in/out) with delivery status: queued, sent, delivered, read, failed. |
| **FR-7** | Auto-reply to general queries / FAQs using a configurable rule-based QnA engine. |
| **FR-8** | Guided order flow in chat: select product → capture address → choose payment (online/COD) → confirm. |
| **FR-9** | Order lifecycle states: Placed → Packed → Shipped → Out for delivery → Delivered (+ Cancelled). |
| **FR-10** | Push delivery-status updates to the customer on WhatsApp using approved templates. |
| **FR-11** | "Out for delivery" includes a tracking link the customer can open. |
| **FR-12** | Agents can send free-form messages from the dashboard (within the session window). |
| **FR-13** | Unified inbox: list conversations and full message history per customer in the dashboard. |
| **FR-14** | Owner can configure automations: which QnA rules are active, auto-reply on/off. |
| **FR-15** | Manage WhatsApp message templates: create, submit for approval, view approval status. |

### Out of scope (V1) — deferred

- Continuous GPS "live map" tracking (see §6, C-4). V1 ships a tracking **link/page**, not a live map.
- Multi-agent assignment, routing, and SLAs.
- Marketing broadcast campaigns and segmentation.
- Multi-language conversation handling.
- LLM-based conversational AI (V1 QnA is rule-based; LLM is a later upgrade).
- Analytics & reporting dashboards beyond basic counts.
- Multi-currency / international shipping.

## 6. Constraints & platform realities

These are hard constraints from the WhatsApp Business Platform. They shape the
design — they are **not** optional.

- **C-1 — 24-hour session window.** Free-form messages are only allowed within
  24h of the customer's last message. Outside it, only **approved template
  messages** may be sent. Because delivery updates (Packed/Shipped/etc.) are
  proactive and usually land outside the window, **FR-10 is entirely
  template-driven** and depends on FR-15.
- **C-2 — Paid messaging.** Meta bills per message/conversation (utility,
  marketing, authentication, service categories priced differently). The tenant
  must have billing enabled on their WABA. flowd does not subsidise this.
- **C-3 — Webhook contract.** Meta expects a fast `200` acknowledgement and
  **retries** on timeout or error. Processing must therefore be decoupled from
  the ACK, and all processing must be **idempotent** on Meta message IDs.
- **C-4 — No pushable live location.** The Business API cannot stream a live
  map. "Live tracking" in V1 means a tracking **link/page**; richer tracking
  depends on a courier integration or a driver app (post-V1).
- **C-5 — Opt-in.** A customer must have messaged the business (or opted in)
  before flowd can message them. The order flow naturally satisfies this; any
  proactive non-transactional messaging needs explicit opt-in.
- **C-6 — Number eligibility.** The WABA phone number must not be tied to a
  consumer WhatsApp / WhatsApp Business app account.
- **C-7 — Quality rating.** Spammy behaviour lowers the number's quality rating
  and can throttle or block messaging. Automations must stay transactional.

## 7. Non-functional requirements

| ID | Requirement |
|---|---|
| **NFR-1** | Webhook acknowledges Meta within 5 s (target < 1 s); processing is async. |
| **NFR-2** | Idempotent ingestion — a redelivered webhook never double-processes. |
| **NFR-3** | Tenant isolation — no tenant can read or write another tenant's data. |
| **NFR-4** | Per-tenant Meta access tokens encrypted at rest. |
| **NFR-5** | Business logic is infrastructure-agnostic (no DB/HTTP/SDK types in `internal/domain`). |
| **NFR-6** | Platform-agnostic core — adding a non-WhatsApp channel later needs only a new adapter. |
| **NFR-7** | Runs within free / low-cost tiers (Firestore, Cloud Run, Cloud Storage) at V1 volumes. |
| **NFR-8** | Webhook signature (`X-Hub-Signature-256`) verified on every request. |

## 8. Assumptions & open questions

**Assumptions**

- A1 — Each tenant has exactly one WABA and one phone number in V1.
- A2 — flowd operates as a Meta **Tech Provider**; tenants onboard via Embedded Signup.
- A3 — Online payments use WhatsApp-supported payment links / WhatsApp Pay (India); COD is confirmed via interactive buttons.
- A4 — Delivery status is advanced **manually** by the tenant in V1 (no courier API yet).

**Open questions**

- OQ-1 — Which payment provider backs the online-payment option (Razorpay link, WhatsApp Pay, other)?
- OQ-2 — Does the tracking link point to a flowd-hosted page or a courier page?
- OQ-3 — Pricing model of flowd itself to the tenant (out of engineering scope for now).

## 9. Success metrics

- ≥ 70% of incoming customer messages handled without a human.
- A customer can complete an order in chat in under 2 minutes.
- 100% of delivery state changes produce a customer notification.
- Zero cross-tenant data exposure.
