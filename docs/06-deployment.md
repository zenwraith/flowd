# flowd — Deployment Guide

| | |
|---|---|
| **Targets** | Cloud Run (api, webhook, worker) · Firestore · Pub/Sub · Cloud Storage |
| **CI** | Cloud Build (`cloudbuild.yaml`) |
| **Region** | asia-south1 (Mumbai) — change via `_REGION` substitution |

This guide is the one-time setup + repeatable deploy path. Steps 1–6 happen
once; step 7 onward is the ongoing CI deploy.

---

## 1. GCP project & APIs

```sh
gcloud projects create flowd-prod --name="flowd"
gcloud config set project flowd-prod

# Enable APIs
gcloud services enable \
  run.googleapis.com \
  cloudbuild.googleapis.com \
  artifactregistry.googleapis.com \
  firestore.googleapis.com \
  pubsub.googleapis.com \
  storage.googleapis.com \
  secretmanager.googleapis.com \
  identitytoolkit.googleapis.com
```

## 2. Firestore

```sh
# Native mode, single database, your region.
gcloud firestore databases create --location=asia-south1
```

Then deploy the security rules (these forbid client writes; only the backend
service account writes):

```sh
gcloud firestore rules deploy firestore.rules
```

> If you use the Firebase CLI instead: `firebase deploy --only firestore:rules`.

## 3. Pub/Sub

```sh
gcloud pubsub topics create flowd-inbound-messages
gcloud pubsub topics create flowd-inbound-messages-dlq

# Push subscription to the worker (created after the worker is deployed — see step 8).
```

## 4. Cloud Storage (catalogue media)

```sh
gcloud storage buckets create gs://flowd-prod-flowd-media --location=asia-south1
# Make the bucket public-read so Meta can fetch catalogue images by URL.
gcloud storage buckets add-iam-policy-binding gs://flowd-prod-flowd-media \
  --member=allUsers --role=roles/storage.objectViewer
```

## 5. Secrets

Create the secrets the services consume at runtime:

```sh
# 32 random bytes, base64, for token encryption at rest.
openssl rand -base64 32 | gcloud secrets create token-encryption-key --data-file=-

# Meta credentials (from your Meta developer app).
echo -n "$META_APP_ID"     | gcloud secrets create meta-app-id            --data-file=-
echo -n "$META_APP_SECRET" | gcloud secrets create meta-app-secret        --data-file=-

# Webhook verify token — invent any random string; set the same value in Meta's
# webhook config when you subscribe the webhook URL.
openssl rand -hex 16       | gcloud secrets create meta-webhook-verify-token --data-file=-
```

Grant the Cloud Run runtime service account access to each:

```sh
PROJ_NUMBER=$(gcloud projects describe flowd-prod --format='value(projectNumber)')
RUN_SA="${PROJ_NUMBER}-compute@developer.gserviceaccount.com"
for s in token-encryption-key meta-app-id meta-app-secret meta-webhook-verify-token; do
  gcloud secrets add-iam-policy-binding $s --member="serviceAccount:${RUN_SA}" --role=roles/secretmanager.secretAccessor
done
```

## 6. Firebase Auth

Enable Email/Password (and any other providers you want) in the Firebase
console for this project. The backend uses Application Default Credentials to
verify ID tokens via the Firebase Admin SDK; no extra config is needed.

## 7. First deploy via Cloud Build

```sh
gcloud builds submit --config cloudbuild.yaml
```

This builds three Docker images, pushes them to GCR, and deploys three Cloud
Run services: `flowd-api`, `flowd-webhook`, `flowd-worker`.

After it finishes, capture the URLs:

```sh
gcloud run services describe flowd-api      --region=asia-south1 --format='value(status.url)'
gcloud run services describe flowd-webhook  --region=asia-south1 --format='value(status.url)'
gcloud run services describe flowd-worker   --region=asia-south1 --format='value(status.url)'
```

## 8. Wire the Pub/Sub push subscription to the worker

```sh
WORKER_URL=$(gcloud run services describe flowd-worker --region=asia-south1 --format='value(status.url)')

# Service account Pub/Sub uses to authenticate the push.
gcloud iam service-accounts create flowd-pubsub-pusher --display-name="flowd Pub/Sub pusher"
PUSHER_SA="flowd-pubsub-pusher@flowd-prod.iam.gserviceaccount.com"
gcloud run services add-iam-policy-binding flowd-worker \
  --region=asia-south1 --member="serviceAccount:${PUSHER_SA}" --role=roles/run.invoker

gcloud pubsub subscriptions create flowd-inbound-sub \
  --topic=flowd-inbound-messages \
  --push-endpoint="${WORKER_URL}/" \
  --push-auth-service-account="${PUSHER_SA}" \
  --ack-deadline=60 \
  --dead-letter-topic=flowd-inbound-messages-dlq \
  --max-delivery-attempts=5
```

## 9. Register the webhook with Meta

In the Meta developer app's WhatsApp settings:

- **Callback URL**: `https://<flowd-webhook-url>/`
- **Verify token**: the value of the `meta-webhook-verify-token` secret
- **Subscribed fields**: `messages` (covers messages + statuses)

The webhook service answers the GET handshake automatically.

## 10. Smoke test

```sh
curl https://<flowd-api-url>/v1/health
# → {"status":"ok"}
```

Then run the onboarding flow from the Flutter dashboard. The first user
authenticated via Firebase Auth who calls `POST /v1/onboarding/embedded-signup`
becomes the owner of a freshly-created tenant.

---

## Subsequent deploys

```sh
gcloud builds submit --config cloudbuild.yaml
```

Cloud Build runs `cloudbuild.yaml` which rebuilds, pushes, and redeploys all
three services. Cloud Run does zero-downtime revision swaps.

## Rollback

```sh
gcloud run services update-traffic flowd-api --region=asia-south1 --to-revisions=flowd-api-<prev>=100
```

(Repeat for `flowd-webhook` and `flowd-worker` as needed.)

## What is **not** automated by this guide

- Custom domains + DNS for `api.flowd.app` etc. — Cloud Run domain mapping
  (`gcloud run domain-mappings create`) handles that, but DNS records you own.
- Meta Tech Provider review / Embedded Signup configuration in the Meta app.
- Quality-rating monitoring & alerting.
- Production tightening of `Access-Control-Allow-Origin` (currently `*`).
- Load testing.

These are the post-launch hardening items in [`05-roadmap.md`](05-roadmap.md)
Phase 5.
