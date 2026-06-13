# flowd — Frontend Plan (hand this to the frontend partner)

| | |
|---|---|
| **Version** | 0.1 — V1 |
| **Owner** | Frontend partner |
| **Reads with** | [API contract](03-api-contract.md) · [Data model](02-data-model.md) · [Roadmap](05-roadmap.md) |

This is your brief. The backend (Go, this repo) and the dashboard (Flutter, your
repo) meet at exactly one place: the **[API contract](03-api-contract.md)**.
Build against that document and the two halves will fit.

---

## 1. What you are building

The flowd **dashboard** — the app a business uses to run its WhatsApp commerce:
manage the catalogue, work the customer inbox, and move orders through delivery.
One Flutter codebase, shipped as a **web app** for V1 (mobile builds later from
the same code).

## 2. Tech stack

| Concern | Choice | Notes |
|---|---|---|
| Framework | Flutter (stable channel) | Single codebase, web target for V1. |
| Auth | `firebase_auth` | Email/password to start; same Firebase project as backend. |
| Live data | `cloud_firestore` | Realtime reads for inbox/threads/orders (see §4). |
| API calls | `dio` or `http` | For every mutation — against the API contract. |
| State management | Your call — **Riverpod recommended** | Pick one and be consistent. |
| Routing | `go_router` | |
| Hosting | Firebase Hosting | `flutter build web` → `firebase deploy`. |

You own a separate repo, suggested name **`flowd-frontend`**, created on the D
drive alongside this one.

## 3. Project setup

1. Get added to the shared **GCP/Firebase project** (backend owner will invite you).
2. `flutter create flowd_frontend` → register a Web app in Firebase →
   `flutterfire configure`.
3. Add `firebase_auth`, `cloud_firestore`, `go_router`, your state lib, `dio`.
4. Put the API base URL in build config (`--dart-define=API_BASE_URL=...`):
   `http://localhost:8080` for local, `https://api.flowd.app` for prod.
5. Every API call attaches the Firebase ID token:
   `Authorization: Bearer ${await user.getIdToken()}`.

## 4. Integration model — read this carefully

flowd uses **two channels** between dashboard and backend. Using the right one
per case is the single most important thing in this plan.

| You need to… | Use | Why |
|---|---|---|
| Show a **list/thread** that updates live (inbox, messages, orders, products) | `cloud_firestore` listeners, **read-only** | Realtime for free; no polling. |
| **Change** anything (send message, edit product, move order) | The **REST API** | All writes/business logic go through the backend. |

**The dashboard never writes to Firestore directly.** Firestore security rules
will reject it. Reads are scoped to your tenant automatically by those rules —
you query `tenants/{tenantId}/...` where `tenantId` comes from the signed-in
user's `users/{uid}` document.

Example split, the inbox screen:
- The conversation list and the open thread → Firestore `snapshots()` streams.
- Sending a reply, "take over", "mark read" → `POST` to the API.

## 5. Screens (V1)

| # | Screen | Summary | Phase |
|---|---|---|---|
| S1 | **Login** | Firebase Auth email/password; on success resolve `users/{uid}` → tenant. | 1 |
| S2 | **Onboarding** | If tenant `status = onboarding`: run the WhatsApp **Embedded Signup** popup, POST the result to `/onboarding/embedded-signup`. | 1 |
| S3 | **Catalogue** | Product grid/list (live from Firestore). Add/edit product form with image upload (`POST /media` then `POST /products`). Show per-product **sync badge** (`pending`/`synced`/`failed`) + a resync action. | 1 |
| S4 | **Inbox** | Two-pane: conversation list (live) + message thread (live). Status ticks per outgoing message (sent/delivered/read/failed). Composer to send agent messages. "Take over" / "Release to bot" controls. **The headline screen — give it the most polish.** | 2 |
| S5 | **Automations** | Toggle auto-reply + order flow. Edit the QnA rule list (keywords → reply). Edit fallback reply. `GET/PUT /automations`. | 3 |
| S6 | **Templates** | List templates with approval-status badges. Create-draft form. "Submit for approval" action. Explain *why* templates exist (proactive messages need them). | 3 |
| S7 | **Orders** | Kanban board by lifecycle (Placed→Packed→Shipped→Out for delivery→Delivered). Card detail: items, address, payment. "Advance status" action → `POST /orders/{id}/transition`; for **Out for delivery**, prompt for the tracking URL. | 4 |
| S8 | **Settings** | Business profile, connected WhatsApp number, billing status (read-only in V1). | 4 |

**App shell** (Phase 1): nav rail/drawer, auth guard, tenant context provider,
a shared API client, error/toast handling, loading states.

## 6. Frontend deliverables by phase

Phases mirror [the roadmap](05-roadmap.md) so both halves land together.

- **Phase 1 — Onboarding & Catalogue:** project setup, app shell, S1, S2, S3.
- **Phase 2 — Inbox:** S4 in full (live lists, composer, status ticks, takeover).
- **Phase 3 — Automation config:** S5, S6.
- **Phase 4 — Orders:** S7, S8.
- **Phase 5 — Hardening:** empty/error/loading polish, responsive layout, deploy to Firebase Hosting.

## 7. Dependencies & how we avoid blocking each other

You are **not blocked waiting for the backend** if we do this:

- The **[API contract](03-api-contract.md)** is agreed first and frozen per
  phase. You build forms and screens against the documented shapes.
- The backend exposes endpoints behind a feature flag and can return **seeded
  sample data** early so your screens have something to render.
- For live Firestore reads, the backend will **seed a demo tenant** with sample
  conversations/products/orders so S3/S4/S7 are testable before automations work.
- Any change to a request/response shape is a **contract change**: raised, agreed
  by both owners, and the contract doc updated *before* code changes.

What you need from the backend, per phase:

| Phase | You need from backend |
|---|---|
| 1 | Firebase project access; `users/{uid}` doc seeded; `/onboarding`, `/products`, `/media` live. |
| 2 | A seeded demo conversation + messages in Firestore; `/conversations/.../messages`, `takeover`, `read`. |
| 3 | `/automations`, `/templates` endpoints. |
| 4 | Seeded orders; `/orders`, `/orders/{id}/transition`. |

## 8. Shared conventions

- **Money** is integer paise — format `priceMinor / 100` for display, parse back on input.
- **Timestamps** are RFC 3339 UTC — convert to local for display.
- **Enums** are exactly the lowercase strings in the data model; render them
  with friendly labels, send them raw.
- Handle every API error using the documented `{ error: { code, message } }`
  shape; show `message`, branch on `code`.
- Treat `409 session_window_closed` specially on S4: disable the free-form
  composer and tell the agent a template is required (templates come in Phase 3).

## 9. Definition of done (per screen)

A screen is done when: it renders the loading / empty / error / populated
states; all reads/writes use the correct channel (§4); enums and money are
formatted correctly; it works at desktop and tablet widths; and it has been
demoed against the real backend (or seeded data) end-to-end.

---

### First steps for the partner

1. Read the [PRD](00-PRD.md) §1–§5 and the [API contract](03-api-contract.md) end-to-end.
2. Get Firebase project access from the backend owner.
3. Scaffold `flowd-frontend`, wire auth + the app shell.
4. Build S1 (Login) against real Firebase Auth — that unblocks everything else.
5. Sync with the backend owner at the end of each phase against the roadmap.
