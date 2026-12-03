# LahziCart Implementation Plan

Status: proposed roadmap
Last reviewed: 2026-11-29

## Objective

Evolve LahziCart from a working ecommerce microservice foundation into a reliable, searchable, AI-assisted commerce platform with:

- complete catalog and category management;
- product search, autocomplete, faceted filters, and ranking;
- AI query understanding, recommendations, comparison, and shopping assistance;
- correct order, inventory, payment, and delivery consistency;
- reliable event delivery, idempotent consumers, observability, and recovery;
- customer features expected from a Flipkart/Amazon-style shopping experience.

## Current Baseline

Implemented:

- Auth: registration, login, OTP login, refresh, logout, Redis token state, JWT, persisted roles, self-service seller upgrade, and gRPC validation.
- User: profile lifecycle and user lifecycle event consumers.
- Catalog: products, MinIO-backed images, reviews, ratings, pagination, basic filtering, seller profiles, seller-owned products, and scheduled product offers.
- Inventory: stock, adjustments, reservations, release, and commit.
- Cart: carts and cart items.
- Order: order/item persistence, status, cancellation, and order events.
- Payment: payment records, status updates, and payment events.
- Notification: persisted notifications and order/payment consumers.
- Delivery: shipment persistence and status APIs.
- Gateway: reverse proxy, JWT protection, caller identity enforcement, trusted role propagation, and role-protected product/seller/media routes.
- Shared: Kafka producer/consumer, retry/DLQ behavior, events, middleware, responses, metrics, auth proto, identity, and MinIO storage.
- Mobile: Expo client with auth, catalog, cart, checkout, orders, notifications, profile, delivery, and seller dashboard flows.

Important gaps:

- Order creation trusts client-provided prices and is not a complete inventory/payment workflow.
- Kafka publishing happens directly after database writes; there is no transactional outbox.
- Consumers do not yet have a shared inbox/idempotency table.
- There is no Saga coordinator connecting order, inventory, payment, and delivery.
- Catalog has no category CRUD, variants, normalized attributes, or dedicated search service.
- Payment has no provider adapter, webhook verification, authorization, capture, void, or refund flow.
- Notification providers, device-token registration, user preferences, and delivery retries are incomplete.
- Wishlist is local-only in the mobile client.
- Automated testing is service-level; CI, broad integration coverage, and production failure-injection checks are not established.

## Architecture Decisions

### Search and filtering

Create a dedicated search-service instead of placing search-specific behavior in catalog-service.

Initial implementation:

1. PostgreSQL full-text search and trigram matching.
2. pgvector for product and query embeddings.
3. Denormalized search documents built from catalog, inventory, rating, and promotion events.
4. Hybrid retrieval: lexical match plus vector similarity.
5. Exact filters and facet aggregation.
6. Ranking from text score, vector score, availability, price, rating, popularity, and business rules.
7. Move to OpenSearch only when traffic, facet complexity, or indexing latency requires it.

Bloom and Cuckoo filters are not product-filter engines. Product price, stock, category, and permission checks must use exact data stores or indexes.

### Bloom versus Cuckoo

Recommendation: use Cuckoo only as an optional dynamic membership accelerator.

Cuckoo is appropriate when membership changes frequently and deletion is needed. Bloom is appropriate for append-mostly or periodically rebuilt sets where deletion is not required. Both can return false positives, so a positive result must fall through to an authoritative lookup.

For LahziCart, a Cuckoo filter may protect hot product or availability-cache lookups. It must never authorize a purchase or decide exact stock. Inventory remains an atomic PostgreSQL update with a conditional quantity check.

### AI

Implement AI in increasing-risk order:

1. Query normalization, typo correction, synonyms, and attribute extraction.
2. Semantic product search using embeddings and hybrid ranking.
3. Autosuggest from popular, recent, trending, and session queries.
4. Similar products and frequently-bought-together recommendations.
5. Product comparison and a grounded shopping assistant.
6. Personalized ranking after enough click, cart, purchase, and conversion data exists.

AI must retrieve from approved catalog data and must not invent price, stock, delivery promises, review claims, or payment status. Every AI result needs an exact product and availability lookup before purchase.

### Object storage and image CDN

Use MinIO as the S3-compatible image store. Services upload through the shared storage package, persist the public CDN URL and object key in their own database, and serve images directly from the `lahzicart-media` bucket. `MINIO_PUBLIC_URL` can point to a CDN domain in production while MinIO remains the origin. Catalog replacements and deletions queue object removal in the same database transaction, and a retrying cleanup worker removes the stored objects. Generic media keys are scoped to the authenticated owner.

### Seller roles and ownership

The gateway is the authorization boundary. It verifies the JWT, strips client-supplied identity and role headers, and injects the authenticated user id, role, and session id. Catalog repeats ownership checks against seller-owned products and offers, so a valid seller token cannot manage another seller's catalog. Auth-service persists `user`, `seller`, and `admin` roles; an authenticated user can self-upgrade to seller and receives a replacement token pair. Seller routes require `seller` or `admin` at both the gateway and the service.

### Distributed transactions

Use an orchestrated Saga with local ACID transactions, transactional outboxes, inbox/idempotency handling, and compensating actions. Do not use two-phase commit across service databases and Kafka.

The order service should initially own checkout Saga coordination. It can later become a separate checkout-orchestrator service without changing participant contracts.

Saga:

    CREATED
      -> INVENTORY_RESERVING
      -> INVENTORY_RESERVED
      -> PAYMENT_AUTHORIZING
      -> PAYMENT_AUTHORIZED
      -> CONFIRMED
      -> FULFILLING
      -> SHIPPED
      -> DELIVERED

Compensation:

    inventory failure  -> cancel order
    payment failure    -> release inventory and cancel order
    payment timeout    -> retry, then expire and release inventory
    cancellation       -> release inventory and void/refund payment
    delivery failure   -> retry shipment or create an operations task

Every command and event must contain event_id, event_type, version, aggregate_id, saga_id, correlation_id, occurred_at, producer, and payload.

## Implementation Phases

### Phase 0: Foundation and correctness

Priority: P0

- [~] Add a shared event envelope and versioning. Implemented in `shared/events` and used by order events.
- [~] Add outbox_events tables and relay workers to event-producing services. Order service is the first vertical slice; remaining event producers still need rollout.
- [~] Add inbox_messages or equivalent idempotency tables to consumers. Implemented transactionally for the auth `user.created` -> user-service consumer path; remaining consumers still need adoption.
- [~] Add checkout Idempotency-Key storage. Order and payment services now persist an optional key and request hash atomically with the write; same-request replay returns the original record and conflicting reuse returns 409. The mobile checkout keeps one key per attempt in the checkout store so a retry cannot create a second order or payment.
- [~] Make Kafka brokers configurable in every consumer. User and notification consumers now use `KAFKA_BROKERS`; remaining consumer hosts still need migration.
- [~] Add readiness checks and graceful consumer shutdown. User and notification now expose database-backed `/ready` checks and graceful Kafka shutdown; remaining hosts and richer dependency checks still need work.
- [~] Add request, correlation, and Saga ID propagation. Gateway and shared HTTP middleware establish/propagate request and correlation IDs, preserve optional Saga IDs, and order-created envelopes carry both IDs. Active Kafka consumers now extract envelope IDs into handler context; legacy non-enveloped events still need migration.
- [~] Add OpenTelemetry tracing. Shared tracer initialization and Echo middleware are wired into API Gateway and all HTTP services; Kafka producers now inject W3C trace context and consumers create linked spans. Collector-backed integration verification remains.
- [x] Use one canonical user identifier across services. The user-service profile id is now the auth-service id from the JWT subject claim, so the cart, order, payment, notification and delivery rows are keyed by the same UUID. Existing rows were remapped by `scripts/remap-canonical-user-ids.sh` before migration `20261127120000_align_user_id_with_auth_id.sql` ran.
- [x] Enforce resource ownership on user scoped routes. The gateway strips any client supplied identity, injects the authenticated caller id and rejects a request that addresses another user. The downstream services repeat the check on the resources that are addressed by id, such as cart items, orders, payments, shipments, notifications and reviews.
- [x] Bootstrap the Kafka topics. The producer creates a topic on demand and retries a failed write, and `make kafka-topics` creates the full topic list for a fresh environment. A publish failure after a committed database write no longer turns the request into an error.
- [x] Make a revoked session effective right away. The auth-service keeps one server side session entry per token pair and removes it on a sign out and on a refresh. The gateway now reads that state, so a token that was revoked or already replaced is rejected with a 401 instead of staying usable until it expires. The key format is shared by the writer and the reader through `shared/session`, and the gateway falls back to the signature check alone when Redis cannot be reached.

Acceptance: database writes and event intent commit atomically; retries do not duplicate business effects; correlated logs follow checkout across services.

Current implementation slice: order creation and cancellation now persist their event intent in the same PostgreSQL transaction as the order mutation, and a retrying order outbox relay publishes the versioned envelope to Kafka. Consumer inbox/idempotency and rollout to the remaining producers are still pending.

### Phase 1: Catalog and search

Priority: P0

- [x] Add MinIO-backed image storage and CDN delivery for catalog images and reusable backend media uploads.
- [ ] Add category tree and category APIs.
- [ ] Add product variants/SKUs and normalized attributes.
- [ ] Add product change events.
- [ ] Create search-service.
- [ ] Implement lexical search, autocomplete, facets, filters, sort, and ranking.
- [ ] Add pgvector embeddings and hybrid search.
- [ ] Add reindexing and search relevance metrics.

Initial API:

    GET /api/search?q=&category_id=&brand=&min_price=&max_price=&rating=&in_stock=&sort=&page=&limit=
    GET /api/search/suggest?q=&session_id=
    POST /api/search/reindex

Media API:

    POST /api/products/{id}/images
    PUT /api/products/images/{id}/upload
    POST /api/media/images
    DELETE /api/media/images

Uploads use `multipart/form-data` with `file`; product uploads also accept `thumbnail`, and generic uploads accept `folder`. Generic media uploads and deletes require the gateway-authenticated caller identity.

Acceptance: exact terms, typo tolerance, category, brand, price, rating, stock filters, zero-result metrics, and zero-downtime reindexing work. Image uploads return stable CDN URLs, image reads bypass the application servers, each product has at most one primary image, and deleting a catalog image queues and retries removal of its stored object.

### Phase 2: Inventory and checkout Saga

Priority: P0

- [ ] Replace client prices with catalog price snapshots.
- [ ] Add order Saga state and transition tables.
- [ ] Add inventory reservation lease and expiry.
- [ ] Make reserve, release, and commit commands idempotent.
- [ ] Add payment authorization, capture, void, and refund interfaces.
- [ ] Add inventory/payment compensation.
- [ ] Create shipment only after the correct order state.
- [ ] Add last-unit concurrency tests.

Checkout:

    checkout intent -> validate price -> reserve inventory -> authorize payment
      -> confirm order -> capture payment -> create shipment

Acceptance: no overselling, same result for repeated idempotency keys, inventory release after payment failure, and restart-safe Saga recovery.

### Phase 3: Payments and post-order lifecycle

Priority: P1

- [~] Add provider adapter and sandbox provider. Razorpay test provider and COD are implemented.
- [~] Add signed, replay-protected payment webhooks. Razorpay webhook endpoint with HMAC signature verification is implemented.
- [ ] Add payment attempt history.
- [ ] Add refunds and partial refunds.
- [ ] Add cancellation windows and returns.
- [ ] Add return shipment and inspection states.
- [ ] Add customer order timeline.

### Phase 4: AI and recommendations

Priority: P1

- [ ] Add versioned product/review embedding pipeline.
- [ ] Add query intent and attribute extraction.
- [ ] Add semantic and hybrid search.
- [ ] Add similar-product and frequently-bought-together recommendations.
- [ ] Add personalized ranking with cold-start fallback.
- [ ] Add grounded comparison and shopping assistant.

AI API candidates:

    GET /api/recommendations/home
    GET /api/recommendations/products/:id/similar
    POST /api/assistant/product-help
    POST /api/compare

### Phase 5: Customer and marketplace features

Priority: P1/P2

- [ ] Server-side wishlist.
- [ ] Coupons, promotions, taxes, and shipping fees.
- [ ] Saved addresses.
- [ ] Push device-token registration and notification preferences.
- [ ] Product Q&A, review moderation, and abuse reporting. New reviews are created pending moderation by default; the moderation endpoint still needs an admin role.
- [~] Seller/merchant capabilities. Seller profile creation, product creation, product activation, offer creation, offer activation, offer deletion, role upgrade, and the mobile seller dashboard are implemented. Merchant approval, settlement, fulfillment, and analytics remain.
- [ ] Search, recommendation, analytics, and admin APIs.

Seller API:

    GET    /api/seller/profile
    POST   /api/seller/profile
    GET    /api/seller/products
    POST   /api/seller/products
    PATCH  /api/seller/products/{id}/status
    GET    /api/seller/offers
    POST   /api/seller/offers
    PATCH  /api/seller/offers/{id}/status
    DELETE /api/seller/offers/{id}
    POST   /api/auth/upgrade-role

Acceptance: seller records are scoped to the authenticated auth-service user, cross-seller mutations are rejected, inactive products disappear from public reads, and the effective sale price is returned by public product APIs. A scheduled replacement becomes effective when its start time is reached without disabling the current offer early. Mobile offer dates use local calendar days, reject impossible dates, and are sent as UTC timestamps. Sellers can upload product images from the mobile dashboard and see them on the product card and detail page.

### Phase 6: Production operations

Priority: P1

- [ ] Distributed tracing and Kafka lag metrics.
- [ ] Dashboards and alerts for outbox backlog, DLQ growth, reservation expiry, payment failures, and zero-result search spikes.
- [ ] Secrets management; remove development credentials from committed environment files. Local MinIO Compose no longer ships default credentials, but committed service `.env` files still contain development secrets.
- [ ] CI for formatting, tests, migration checks, security scanning, and container builds.
- [ ] Deployment manifests and environment-specific configuration.
- [ ] Load tests for search, reservation, and checkout.

## Testing Strategy

1. Unit tests for domain rules, state transitions, ranking, and compensation.
2. PostgreSQL repository integration tests.
3. Kafka event schema and compatibility tests.
4. Duplicate, out-of-order, and retry consumer tests.
5. Last-unit inventory concurrency tests.
6. Gateway end-to-end tests.
7. Search relevance evaluation with curated queries.
8. Failure injection between database commit and event relay.

## Recommended Order

1. Outbox, inbox, event envelope, idempotency, readiness, and tracing.
2. Correct checkout with exact price snapshots, inventory reservation, payment state, and Saga.
3. Catalog categories, variants, normalized attributes, and product events.
4. Search service with lexical search, facets, autocomplete, and ranking.
5. Payment provider, webhooks, refunds, returns, and delivery lifecycle.
6. Hybrid AI search, recommendations, comparison, and assistant.
7. Wishlist, promotions, saved addresses, Q&A, analytics, and admin.
8. Load testing, security hardening, deployment, and operations.

## Research References

- Amazon Search: The joy of ranking products: https://www.amazon.science/publications/amazon-search-the-joy-of-ranking-products
- Amazon ecommerce search and recommendations research: https://www.amazon.science/publications/challenges-and-research-opportunities-in-ecommerce-search-and-recommendations
- Flipkart personalized autosuggest: https://blog.flipkart.tech/building-personalized-autosuggestion-9e705d5bf5f8
- Flipkart distributed inventory tracing: https://blog.flipkart.tech/distributed-entity-tracing-9e293940b086
- Flipkart Commerce Cloud search: https://docs.flipkartcommercecloud.com/docs/digital-commerce/SEO/docs/overview
- Redis Cuckoo filter documentation: https://redis.io/docs/latest/data-types/probabilistic/cuckoo-filter/
- CMU Cuckoo Filter paper: https://www.cs.cmu.edu/~binfan/papers/conext14_cuckoofilter.pdf
- Microsoft Saga pattern: https://learn.microsoft.com/en-us/azure/architecture/patterns/saga
- AWS transactional outbox: https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html

## Definition of Done

A phase is complete only when its code, migrations, API contracts, events, tests, gateway registration, configuration, observability, and documentation are updated together. Happy-path endpoints alone are not production readiness; retry, duplicate, timeout, crash, and recovery behavior must also be verified.
