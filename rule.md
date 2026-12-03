# LahziCart Engineering Rules

These rules apply to every change in this repository. They describe the required boundaries and the minimum verification for a production-ready change.

## 1. Architecture

- The API gateway is the only public HTTP entry point. Services own their own database and business rules.
- A service must not read another service's database or import another service's internals. Cross-service calls use the gateway, gRPC, or Kafka contracts.
- Shared code belongs in `shared/` only when at least two modules need it. Shared modules must not import service packages.
- The auth-service user UUID from the JWT `sub` claim is the canonical user identifier used by user-scoped records.
- Public reads must not expose private records. Seller records, inactive products, and deleted records are excluded unless the caller owns them or has the `admin` role.

## 2. Authentication and authorization

- The gateway verifies the JWT, strips client-supplied `X-User-Id`, `X-User-Role`, and `X-User-Jti` headers, and injects trusted values from the signed token.
- Downstream services may trust those headers only when they are reachable exclusively through the gateway. Do not expose service ports publicly in production.
- Never derive ownership, role, seller status, price, approval state, or order totals from request fields that the client controls.
- Seller and admin routes require the role check at the gateway and ownership checks in the owning service. Gateway authorization alone is not sufficient for resource ownership.
- Supported roles are `user`, `seller`, and `admin`. Role changes must be persisted by auth-service and reflected in newly issued tokens.
- Do not serialize password hashes. Authentication errors must not reveal whether an unrelated account exists.

## 3. API conventions

- JSON responses use the `shared/response` envelope: `message`, `data`, and optional `pagination`.
- Public APIs are versioned under `/api`. Gateway paths keep the public prefix and rewrite it to the service-local path.
- Validate path IDs, request bodies, pagination, and upload sizes at the HTTP boundary. Return consistent `400`, `401`, `403`, `404`, and `409` responses.
- List endpoints enforce a maximum page size and a safe maximum offset.
- Soft-deleted records are excluded from normal reads. Mutations and ownership checks must include `deleted_at IS NULL`.
- Write routes are idempotent where retries are possible. Use database constraints and transactional state transitions instead of process-local locks.

## 4. Database

- Schema changes use numbered Goose migrations in the owning service's `internal/db/migration/` directory.
- Migrations must be safe for the supported upgrade path and include a valid `Down` migration.
- Use transactions for multi-row invariants. Database constraints are the final authority for uniqueness and ownership.
- Store timestamps in UTC. Use `timestamptz` for instants that are compared with `NOW()` or sent across service boundaries.
- Use UUID foreign keys for cross-domain references and add indexes for every ownership, status, and lookup path used by a query.
- Do not weaken or drop a constraint in application code without an explicit migration and a documented reason.

## 5. Object storage and media

- Catalog and reusable media uploads use `shared/storage` with the MinIO/S3-compatible store.
- Product objects use `products/{productID}/...`. Generic media objects use `media/{authenticatedUserUUID}/...`.
- Generic media upload and delete operations require the gateway-authenticated owner.
- Persist the object key with the public URL. Never reconstruct a delete target from a client-supplied URL.
- Validate content type, extension, and size before upload. Enforce the configured maximum on both the request body and the stored object.
- Catalog image replacement and deletion queue cleanup in the same database transaction as the metadata change. A retrying worker removes stored objects.
- A product has at most one primary image. Primary-image changes and promotion must be atomic.
- `MINIO_PUBLIC_URL` is the delivery base URL and may point to a CDN. `MINIO_PUBLIC_BUCKET=false` keeps the bucket private.

## 6. Seller and offer rules

- A seller profile is keyed by the authenticated auth-service user UUID.
- Only an active seller can create or manage products and offers.
- Product and offer mutations are scoped to the owning seller. `admin` may bypass ownership.
- Inactive products are omitted from public lists and return `404` from public product details.
- Offer discount types are `percentage` and `fixed`. Percentages must be at most `100`; fixed discounts cannot exceed the product price at creation time.
- Offer windows use `starts_at < ends_at`. The effective offer is the enabled offer with the most recently started window that contains the current time. This allows a future replacement without removing the current offer early.
- A later product price reduction must not make a fixed discount produce a negative price.

## 7. Payment

- Supported payment providers: `cod` (Cash on Delivery) and `razorpay` (test mode).
- COD payments are created with status `pending` and are marked `succeeded` on delivery confirmation.
- Razorpay payments require `RAZORPAY_KEY_ID` and `RAZORPAY_KEY_SECRET`; test credentials must be suffixed with `_test_`.
- Razorpay webhooks use HMAC-SHA256 signature verification with `X-Razorpay-Signature` header; the webhook route bypasses JWT auth.
- Payment status transitions: `pending` → `succeeded`/`failed`. `succeeded` publishes `payment.succeeded`; `failed` publishes `payment.failed`.
- Idempotency keys prevent duplicate payment creation on retry.

## 8. Mobile client

- The mobile app uses Expo SDK `55`, Expo Router, React Query, Zustand, Axios, and React Hook Form. Do not replace these with another navigation or server-state pattern without an explicit plan.
- Before changing Expo or Expo Router APIs, read the exact SDK 55 documentation at `https://docs.expo.dev/versions/v55.0.0/` and the relevant versioned page.
- Keep route files under `mobile/src/app/` and use typed Expo Router hrefs.
- Server state belongs in React Query. Local session and UI state belong in Zustand.
- User-scoped query keys must include the authenticated account identifier, and account changes must not reuse another account's cached data.
- Store access and refresh tokens only through the token-storage service. Decode only claims needed by the client; never trust a client-decoded role for a privileged operation.
- Display server-provided sale prices and offer state. Do not calculate a different catalog price in the client.
- Keep forms usable on small screens and show actionable API errors.
- Pure mobile helpers are covered by `node:test` unit tests under `mobile/src`. Offer dates use local calendar days, reject impossible dates, and are sent as UTC timestamps.
- Product images are picked with `expo-image-picker` and converted to JPEG with `expo-image-manipulator` before upload, because the catalog only accepts JPEG, PNG, WebP, GIF and AVIF.
- Checkout supports `cod` and `razorpay` payment methods. Razorpay checkout is opened in the system browser; the backend verifies the signature and updates payment status.

## 8. Testing and verification

A change is not complete until the relevant checks pass:

```sh
# Go service or shared module
gofmt -w <changed-go-files>
go test ./...
go vet ./...

# Mobile
cd mobile
npm run typecheck
npm run lint
npm test

# Repository and configuration
git diff --check
docker compose config
```

- Add unit tests for authorization, ownership, validation, state transitions, and failure paths.
- Add handler or gateway tests for status codes and route registration.
- Use a real PostgreSQL/Redis/MinIO integration check for migrations, transactions, ownership, and object lifecycle behavior when the change depends on them.
- Verify both the allowed and denied path. A test that only proves the happy path is insufficient for authorization work.

## 9. Change discipline

- Keep changes scoped to the requested behavior. Preserve unrelated local work, especially pre-existing documentation edits.
- Update `Plane.md` and `memory.md` when an implementation phase changes.
- Update Swagger comments or API documentation when a public contract changes.
- Never commit secrets, local `.env` values, generated media, database dumps, or build artifacts.
- A phase is complete only when code, migrations, gateway registration, configuration, mobile integration, tests, and documentation are updated together.
