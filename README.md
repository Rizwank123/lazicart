# LahziCart

LahziCart is an ecommerce backend built with Go microservices. Each business capability owns its application code, database schema, migrations, and HTTP API. The API Gateway is the public entry point, while Kafka is used for asynchronous business events.

## Technology

- Go 1.24.12
- Echo HTTP services
- PostgreSQL with pgx
- Goose database migrations
- Redis for authentication token and OTP state
- Kafka through the shared segmentio/kafka-go abstraction
- Zap logging and Prometheus metrics
- Go workspace with service-local modules and a shared module
- Expo SDK 55, React Native 0.83 and expo-router for the client
- React Query for server state, Zustand for client state and Axios for HTTP

## Architecture

LahziCart is a set of Go microservices behind a single HTTP edge. Every business capability owns its
application code, its PostgreSQL database and its migrations. The API Gateway is the only public
entry point. Synchronous work travels over HTTP through the gateway, asynchronous work travels over
Kafka as domain events.

The diagrams in this section describe the system **as it runs today**. The orchestrated gRPC checkout
saga is a target design and is documented separately in
[Target Service Communication Design](#target-service-communication-design).

### System context

```mermaid
flowchart TB
    subgraph Clients["Clients"]
        direction LR
        Web["Web build<br/>Expo React Native Web"]
        Native["iOS / Android build<br/>Expo"]
    end

    Edge["API Gateway :7070<br/>Echo reverse proxy<br/>JWT - revocation - identity"]

    Web --> Edge
    Native --> Edge

    Services["Go microservices<br/>one module and one database each"]

    Edge --> Services

    PG[("PostgreSQL :5432<br/>one database per service")]
    Redis[("Redis :6379<br/>sessions, OTP, revocation")]
    Kafka[("Kafka :9092<br/>domain events")]

    Services -->|"owns its rows"| PG
    Services <-->|"domain events"| Kafka
    Services -->|"sessions and OTP"| Redis
    Edge -->|"revocation check"| Redis
```

### Service map

Every service is a separate Go module with its own database and its own migrations. The gateway is
the only component that talks to more than one of them.

```mermaid
flowchart TB
    Edge["API Gateway :7070<br/>Echo reverse proxy"]

    Edge --> Auth["Auth :7700<br/>user_auth"]
    Edge --> User["User :7701<br/>user-service"]
    Edge --> Catalog["Catalog :7702<br/>catalog"]
    Edge --> Inventory["Inventory :7703<br/>inventory"]
    Edge --> Cart["Cart :7704<br/>cart"]
    Edge --> Order["Order :7705<br/>orders"]
    Edge --> Payment["Payment :7706<br/>payment"]
    Edge --> Notification["Notification :7707<br/>notification"]
    Edge --> Delivery["Delivery :7708<br/>delivery"]
```

Three rules hold the system together:

1. **One writer per data set.** A service only writes its own tables. A cross-service read is an HTTP
   call through the gateway or a Kafka event, never a shared database.
2. **The gateway is the only door.** Services listen on their own ports and trust nothing that arrives
   from outside. The gateway verifies the token, checks that the session is still live, and replaces
   any client-supplied user id with the authenticated caller.
3. **The database is the source of truth, the event bus is the notification.** A command writes local
   state first and publishes afterwards, so a lost event can be replayed but a lost write cannot.

### Request lifecycle at the gateway

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant R as Redis
    participant S as Service

    C->>G: request + Authorization: Bearer JWT
    G->>G: verify signature, expiry, HS256
    G->>R: GET access:JTI
    alt session revoked or rotated
        R-->>G: missing
        G-->>C: 401 Unauthorized
    else session live
        R-->>G: session state
        G->>G: X-User-Id := JWT sub
        G->>G: reject a path or body id that is not the caller
        G->>S: proxy request
        S-->>G: response
        G-->>C: response + X-Request-ID, X-Correlation-ID
    end
```

Every protected route runs the same three middleware in order: JWT validation, session revocation,
then caller identity. The services repeat the ownership check on their own rows, so a bug in the
gateway cannot expose another user's data.

### Data ownership

A service reads and writes only its own database. The auth-service owns the credential and the
token state, the user-service owns the profile, the catalog owns products and reviews, the
inventory-service owns stock and reservations, the cart-service owns carts, the order-service owns
orders and the outbox, the payment-service owns payments, the notification-service owns stored
notifications, and the delivery-service owns shipments. The [Services](#services) table lists the
port, the responsibility and the database of each one.

The one deliberate exception is the **user id**. The auth-service creates the identity, publishes
`user.created`, and the user-service creates the profile with the same id, so one person is one
uuid in both databases and in every user-scoped row.

### Event topology

```mermaid
flowchart LR
    subgraph Publishers["Publishers"]
        direction TB
        Auth["auth-service"]
        UserPub["user-service"]
        Order["order-service<br/>outbox relay"]
        Payment["payment-service"]
        Inventory["inventory-service"]
    end

    Kafka[(Kafka)]

    Publishers --> Kafka

    subgraph Consumers["Consumers"]
        direction TB
        UserSub["user-service<br/>creates the profile"]
        Notif["notification-service"]
    end

    Kafka --> Consumers

    Auth -->|"user.created"| Kafka
    UserPub -->|"user.updated<br/>user.deleted"| Kafka
    Order -->|"order.created<br/>order.cancelled"| Kafka
    Payment -->|"payment.succeeded<br/>payment.failed"| Kafka
    Inventory -->|"inventory.reserved<br/>inventory.released<br/>inventory.adjusted"| Kafka

    Kafka -->|"user.created"| UserSub
    Kafka -->|"order.created<br/>payment.succeeded<br/>payment.failed"| Notif
```

| Topic | Producer | Consumer | Purpose |
| --- | --- | --- | --- |
| user.created | auth-service | user-service | create the profile with the auth id |
| user.updated | user-service | none yet | synchronise auth data |
| user.deleted | user-service | none yet | clean up auth data |
| order.created | order-service | notification-service | start downstream work and notify the customer |
| order.cancelled | order-service | none yet | release or cancel downstream work |
| payment.succeeded | payment-service | notification-service | confirm a successful payment |
| payment.failed | payment-service | notification-service | report a failed payment |
| inventory.reserved | inventory-service | none yet | confirm a stock reservation |
| inventory.released | inventory-service | none yet | confirm a stock release |
| inventory.adjusted | inventory-service | none yet | publish stock changes |

Order events use the transactional outbox: the order, its items and the outbox row commit in one
transaction, and a relay worker publishes the row to Kafka afterwards, retrying until the broker
accepts it. Consumers retry a failed handler five times with exponential backoff and then send the
message to `<topic>.dlq`. The user-service records every consumed event id in an inbox table before
it applies the effect, so a redelivered `user.created` cannot create a second profile.

### Authentication flow

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant A as auth-service
    participant R as Redis
    participant K as Kafka
    participant U as user-service

    C->>G: POST /api/auth/login
    G->>A: proxy
    A->>A: compare the password hash
    A->>R: SET access:JTI and refresh:JTI
    A-->>C: access token + refresh token
    C->>G: GET /api/carts/:user_id (Bearer token)
    G->>R: GET access:JTI
    G->>G: replace X-User-Id with JWT sub
    G-->>C: the cart of the caller
```

Registration follows the same path, but the auth-service writes the credential and then publishes
`user.created`. The user-service consumes that event and creates the profile with the **same** user
id, so one identity spans both databases and every user-scoped row.

### Checkout flow

Checkout is client orchestrated today: the client creates the order, creates the payment and clears
the cart, each step idempotent. The orchestrated saga in the target design moves this into the
order-service.

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant Order as order-service
    participant DB as Orders DB
    participant Rel as Outbox relay
    participant K as Kafka
    participant N as notification-service
    participant Pay as payment-service

    C->>G: POST /api/orders (Idempotency-Key)
    G->>Order: proxy
    Order->>DB: one transaction: order, items, outbox row
    Order-->>C: 201 the order
    Rel->>K: publish order.created
    C->>G: POST /api/payments (Idempotency-Key)
    G->>Pay: proxy
    Pay-->>C: 201 the payment
    C->>G: DELETE /api/carts/:user_id
    K->>N: order.created
    N->>N: store the notification
```

The `Idempotency-Key` header is what makes a retry safe. The order and payment services store the
key with a hash of the request body, so the same key and body return the original record, and the
same key with a different body returns `409 Conflict`.

### Frontend

The client is an Expo application in `mobile/`, built with React Native 0.83 and expo-router. The
same source runs on iOS, Android and the web.

```mermaid
flowchart TB
    Screens["Expo Router screens<br/>app/(auth), app/(tabs), product, checkout, order"]
    Hooks["React Query hooks<br/>use-products, use-cart, use-orders"]
    Stores["Zustand stores<br/>auth, checkout, wishlist"]
    Endpoints["api/endpoints.ts<br/>one function per backend call"]
    Client["api/client.ts (Axios)<br/>single-flight refresh, one replay, 20s timeout"]
    Storage["Token storage<br/>SecureStore on native, localStorage on web"]

    Screens --> Hooks
    Screens --> Stores
    Hooks --> Endpoints
    Stores --> Client
    Endpoints --> Client
    Client --> Storage
```

- **React Query** owns server state. Every list screen paginates and pulls to refresh.
- **Zustand** owns client state: the session, the address of the checkout in progress and the
  wishlist. The checkout key lives in the store, so a retry of the same checkout reuses the same
  idempotency key.
- **The Axios client** refreshes an expired access token once, replays the original request once
  and fails loudly instead of looping.
- **Protected screens** redirect to sign-in and remember where the user was going.

On the web the browser cannot call the gateway directly, because the gateway does not answer the
CORS preflight that the browser sends before a request with a body. `mobile/scripts/dev-api-proxy.js`
answers the preflight and forwards the request to the gateway, and `npm run web` starts it together
with the web server. A native build talks to the gateway directly. In production the web build and
the API are served from one origin, so neither the proxy nor CORS is needed.

## Target Service Communication Design

This section is the **planned** design, not the running system. Today every service-to-service call
is an HTTP request from the client, and the checkout is orchestrated by the client rather than by
the order-service. The order-service owns the outbox, the envelope and the idempotency handling
that this design builds on.

LahziCart uses gRPC for synchronous service-to-service commands and queries, and Kafka for asynchronous domain events. PostgreSQL remains the source of truth inside each service.

### Communication Topology

```mermaid
flowchart LR
    Client[Client] --> Gateway[API Gateway]
    Gateway -->|gRPC validation / HTTP proxy| Auth[Auth Service]
    Gateway --> User[User Service]
    Gateway --> Catalog[Catalog Service]
    Gateway --> Cart[Cart Service]
    Gateway --> Order[Order Service]
    Order -->|gRPC price/product validation| Catalog
    Order -->|gRPC reserve/release/commit| Inventory[Inventory Service]
    Order -->|gRPC authorize/capture/refund| Payment[Payment Service]
    Order -->|gRPC create shipment| Delivery[Delivery Service]
    Auth --> AuthDB[(Auth DB)]
    Catalog --> CatalogDB[(Catalog DB)]
    Inventory --> InventoryDB[(Inventory DB)]
    Order --> OrderDB[(Order DB)]
    Payment --> PaymentDB[(Payment DB)]
    Auth --> Outbox1[Outbox]
    Order --> Outbox2[Outbox]
    Inventory --> Outbox3[Outbox]
    Payment --> Outbox4[Outbox]
    Outbox1 --> Kafka[(Kafka)]
    Outbox2 --> Kafka
    Outbox3 --> Kafka
    Outbox4 --> Kafka
    Kafka --> Notification[Notification Service]
    Kafka --> Search[Future Search Indexer]
    Kafka --> Analytics[Future Analytics]
```

### Protocol Responsibilities

| Operation | Protocol | Reason |
| --- | --- | --- |
| JWT validation | gRPC | Immediate response is required |
| Product price validation | gRPC | Checkout needs current catalog data |
| Inventory reservation | gRPC command | Checkout needs success or failure immediately |
| Payment authorization | gRPC command | Order needs a payment decision |
| Shipment creation | gRPC command | Order needs a creation result |
| Order created | Kafka event | Multiple services may consume it |
| Payment succeeded/failed | Kafka event | Notifications and fulfillment consume it |
| Inventory reserved/released | Kafka event | Audit and downstream workflows consume it |
| Search index update | Kafka event | Indexing should not block catalog writes |
| Notification delivery | Kafka consumer | Delivery needs retry and DLQ handling |

Do not use a probabilistic filter as the source of truth for stock, price, authorization, or order validation. Exact decisions must be made by the owning service.

### Checkout Saga Sequence

```mermaid
sequenceDiagram
    participant C as Client
    participant O as Order
    participant P as Catalog
    participant I as Inventory
    participant Pay as Payment
    participant D as Delivery
    participant K as Kafka
    C->>O: Create checkout with Idempotency-Key
    O->>P: Validate products and prices
    P-->>O: Product snapshots and prices
    O->>I: Reserve inventory
    I-->>O: Reserved or rejected
    alt Inventory rejected
        O->>O: Mark order cancelled
        O-->>C: Out of stock
    else Inventory reserved
        O->>Pay: Authorize payment
        Pay-->>O: Authorized or failed
        alt Payment failed
            O->>I: Release inventory
            O->>O: Mark order cancelled
            O-->>C: Payment failed
        else Payment authorized
            O->>Pay: Capture payment
            Pay-->>O: Captured
            O->>I: Commit inventory
            O->>D: Create shipment
            O->>O: Mark order confirmed
            O-->>C: Order confirmed
            O->>K: Publish order.confirmed
        end
    end
```

### Saga State Machine

```mermaid
stateDiagram-v2
    [*] --> CREATED
    CREATED --> PRICING_VALIDATED
    PRICING_VALIDATED --> INVENTORY_RESERVING
    INVENTORY_RESERVING --> INVENTORY_RESERVED
    INVENTORY_RESERVING --> ORDER_CANCELLED: reserve failed
    INVENTORY_RESERVED --> PAYMENT_AUTHORIZING
    PAYMENT_AUTHORIZING --> PAYMENT_AUTHORIZED
    PAYMENT_AUTHORIZING --> ORDER_CANCELLED: payment failed
    PAYMENT_AUTHORIZED --> PAYMENT_CAPTURED
    PAYMENT_CAPTURED --> INVENTORY_COMMITTED
    INVENTORY_COMMITTED --> ORDER_CONFIRMED
    ORDER_CONFIRMED --> SHIPMENT_CREATED
    SHIPMENT_CREATED --> DELIVERED
    ORDER_CONFIRMED --> ORDER_CANCELLED: cancellation
    ORDER_CANCELLED --> [*]
    DELIVERED --> [*]
```

Compensating actions:

- Inventory failure: cancel the order.
- Payment failure: release inventory and cancel the order.
- Payment timeout: retry, then expire and release inventory.
- Cancellation after authorization: void or refund payment and release inventory.
- Delivery failure: retry shipment or create an operations task.

### Transactional Outbox Flow

```mermaid
flowchart LR
    Command[Service Command] --> LocalTx[Local DB Transaction]
    LocalTx --> Aggregate[Update Aggregate]
    LocalTx --> Outbox[Insert Outbox Event]
    Outbox --> Relay[Outbox Relay Worker]
    Relay --> Kafka[Kafka]
    Kafka --> Consumer[Consumer]
    Consumer --> Inbox[Inbox / Idempotency Table]
    Inbox --> ConsumerTx[Consumer Local Transaction]
    ConsumerTx --> ConsumerDB[Consumer Database]
    Relay -. retry on failure .-> Outbox
    Consumer -. duplicate event .-> Inbox
```

The aggregate update and outbox insert commit together. A relay publishes the event later. Consumers record the event ID before applying business effects, so Kafka redelivery does not duplicate the operation.

### Event Envelope

All Kafka events should use a common envelope:

```json
{
  "event_id": "uuid",
  "event_type": "inventory.reserved",
  "version": 1,
  "aggregate_type": "order",
  "aggregate_id": "order-uuid",
  "saga_id": "saga-uuid",
  "correlation_id": "request-uuid",
  "producer": "inventory-service",
  "occurred_at": "2026-11-25T12:00:00Z",
  "payload": {}
}
```

Use the aggregate ID as the Kafka message key. For order events, the key should be order_id so events for one order remain ordered within a Kafka partition.

### gRPC Contract Rules

Every gRPC request should propagate:

    authorization
    x-request-id
    x-correlation-id
    x-saga-id
    x-idempotency-key

Every method must define timeout, retry policy, error mapping, idempotency behavior, ownership checks, and whether retry is safe. Retry only transient failures such as Unavailable, ResourceExhausted, and idempotent DeadlineExceeded operations.

Recommended status mapping:

| gRPC status | Meaning |
| --- | --- |
| InvalidArgument | Invalid request |
| Unauthenticated | Missing or invalid authentication |
| PermissionDenied | User lacks permission |
| NotFound | Entity does not exist |
| AlreadyExists | Duplicate resource |
| FailedPrecondition | Business state prevents operation |
| Aborted | Concurrency conflict |
| ResourceExhausted | Out of stock or rate limited |
| Unavailable | Temporary service failure |
| DeadlineExceeded | Timeout |

### Required gRPC Contracts

Catalog:

    GetProduct(product_id)
    GetProductPrice(product_id)
    ValidateProducts(product_ids)
    GetProductSnapshot(product_ids)

Inventory:

    ReserveInventory(order_id, items, idempotency_key)
    ReleaseInventory(order_id)
    CommitInventory(order_id)
    CheckAvailability(product_id, quantity)

Payment:

    AuthorizePayment(order_id, amount, idempotency_key)
    CapturePayment(payment_id, idempotency_key)
    VoidPayment(payment_id, idempotency_key)
    RefundPayment(payment_id, amount, idempotency_key)
    GetPaymentStatus(payment_id)

Delivery:

    CreateShipment(order_id, address, idempotency_key)
    GetShipment(order_id)

## Services

| Service | Port | Responsibility | Database |
| --- | ---: | --- | --- |
| api-gateway | 7070 | Public routing, reverse proxy, JWT validation | None |
| auth-service | 7700 | Registration, login, OTP, refresh, logout, JWT validation | user_auth |
| user-service | 7701 | User profiles and lifecycle | user-service |
| catalog-service | 7702 | Products, images, reviews, ratings, filtering | catalog |
| inventory-service | 7703 | Stock, adjustments, reservations, releases | inventory |
| cart-service | 7704 | Carts and cart items | cart |
| order-service | 7705 | Orders, order items, status, cancellation | orders |
| payment-service | 7706 | Payment records and payment status | payment |
| notification-service | 7707 | Notification persistence and event consumers | notification |
| delivery-service | 7708 | Shipments, tracking, and delivery status | delivery |

The implemented delivery service is delivery-service. The older delivery-serivce directory is an unused misspelled scaffold.

## End-to-End Flow

### Authentication

1. The client calls /api/auth/* on the gateway.
2. The gateway forwards the request to auth-service.
3. Auth stores credentials in PostgreSQL and token/OTP state in Redis.
4. Login returns access and refresh tokens.
5. Protected gateway routes validate the access JWT using JWT_SECRET.

Auth endpoints:

    POST /api/auth/register
    POST /api/auth/login
    POST /api/auth/send-otp
    POST /api/auth/login-with-phone
    POST /api/auth/refresh-token
    GET  /api/auth/logout

### Catalog, Cart, and Checkout

1. Product reads go through GET /api/products or GET /api/products/:id.
2. Catalog reads products, images, and reviews from its own database.
3. An authenticated user creates or reads a cart through /api/carts.
4. Cart stores cart ownership and item quantities without duplicating catalog ownership.
5. Checkout creates an order through POST /api/orders. Clients should send an `Idempotency-Key` header; repeated requests with the same key and body return the original order, while reusing a key with a different body returns `409 Conflict`.
6. The order service writes the order, its items and an outbox row in one transaction, and a relay worker publishes `order.created` to Kafka.
7. The client creates the payment through POST /api/payments with its own `Idempotency-Key`, then clears the cart. The payment stays `pending` until a status update moves it to `succeeded` or `failed`.
8. A payment status change publishes `payment.succeeded` or `payment.failed`.
9. The notification service consumes the order and payment events and stores notification records.
10. The inventory service owns stock, adjustments and reservations, and publishes `inventory.reserved`, `inventory.released` and `inventory.adjusted`. No service consumes those topics yet.
11. The delivery service manages shipment creation, tracking, and delivery status.

### Kafka Topics

The topic catalogue with its producer and its consumer is listed under
[Event topology](#event-topology).

The shared Kafka consumer retries failed handlers with exponential backoff and publishes failed messages to <topic>.dlq. Kafka metrics are exposed through the shared observability package.

## Gateway Routes

The gateway listens on http://localhost:7070.

Service health endpoints use `/health` for process liveness and `/ready` for dependency readiness. User-service and notification-service currently verify PostgreSQL connectivity before returning `200 READY`.

Tracing is available through OpenTelemetry. Set `OTEL_EXPORTER_OTLP_ENDPOINT` to enable OTLP HTTP export; set `OTEL_EXPORTER_OTLP_INSECURE=true` for a local plaintext collector. Without an endpoint, services still create local spans but do not export them. Kafka producers and consumers propagate W3C trace context through message headers.

## Request Correlation

The API Gateway establishes `X-Request-ID` and `X-Correlation-ID` at the edge and forwards them through reverse-proxy requests. Shared service middleware accepts or generates the same correlation ID and returns it in the response. Checkout requests may provide `X-Saga-ID`; when absent, order-service creates one and returns it. The resulting correlation and Saga IDs are included in the versioned `order.created` event envelope.

| Gateway route | Authentication |
| --- | --- |
| /api/auth/* | Public/auth endpoints |
| GET /api/products and GET /api/products/* | Public |
| /api/users/* | JWT required |
| Product mutations under /api/products/* | JWT required |
| /api/inventory/* | JWT required |
| /api/carts/* | JWT required |
| /api/orders/* | JWT required |
| /api/payments/* | JWT required |
| /api/notifications/* | JWT required |
| /api/deliveries/* | JWT required |
| /health | Public |
| /swagger/* | Public |

The gateway removes the public prefix and forwards requests to the service-local route prefix using httputil.NewSingleHostReverseProxy.

## Project Structure

    LahziCart/
    ├── Services/
    │   ├── api-gateway/
    │   ├── auth-service/
    │   ├── user-service/
    │   ├── catalog-service/
    │   ├── inventory-service/
    │   ├── cart-service/
    │   ├── order-service/
    │   ├── payment-service/
    │   ├── notification-service/
    │   └── delivery-service/
    ├── shared/
    │   ├── cache/
    │   ├── config/
    │   ├── events/
    │   ├── messaging/kafkaBroker/
    │   ├── middleware/
    │   ├── observability/
    │   ├── response/
    │   ├── session/
    │   └── proto/
    ├── mobile/
    │   ├── src/app/            expo-router screens
    │   ├── src/api/            axios client and endpoint functions
    │   ├── src/hooks/          react-query hooks
    │   ├── src/store/          zustand stores
    │   ├── scripts/            web dev server and API proxy
    │   └── metro.config.js
    ├── scripts/
    │   ├── run-all-services.sh
    │   └── <service>/migration.sh
    ├── go.work
    └── Makefile

The service implementation pattern is:

    cmd/server/main.go
      config -> database/cache/kafka -> repository -> service -> handler -> router -> Echo

Most services use config, db/migration, models, repository, service, handler, and router packages under internal.

## Prerequisites

- Go 1.24.12
- PostgreSQL
- Redis
- Kafka at localhost:9092
- Goose CLI
- Bash, Git Bash, WSL, or another Bash-compatible shell

The sample local configuration uses PostgreSQL user postgres and password root. Change the service .env files for your environment.

## Configuration

Each service loads .env from its own directory. A database-backed service uses:

    APP_NAME=Catalog
    APP_PORT=7702
    DB_HOST=localhost
    DB_PORT=5432
    DB_USER=postgres
    DB_PASSWORD=root
    DB_NAME=catalog

Kafka-enabled services also use:

    KAFKA_BROKERS=localhost:9092

Auth additionally requires SECRET_KEY, REFRESH_KEY, REDIS_HOST, REDIS_PORT, GRPC_PORT, and EXPIRE_IN.

The gateway must have URLs for all routed services:

    APP_PORT=7070
    JWT_SECRET=change-me
    AUTH_SERVICE_URL=http://localhost:7700
    USER_SERVICE_URL=http://localhost:7701
    PRODUCT_SERVICE_URL=http://localhost:7702
    INVENTORY_SERVICE_URL=http://localhost:7703
    CART_SERVICE_URL=http://localhost:7704
    ORDER_SERVICE_URL=http://localhost:7705
    PAYMENT_SERVICE_URL=http://localhost:7706
    NOTIFICATION_SERVICE_URL=http://localhost:7707
    DELIVERY_SERVICE_URL=http://localhost:7708

## Migrations

Each service owns its migrations. Use the repository scripts:

    make migrate SERVICE=catalog-service ACTION=up
    make migrate SERVICE=catalog-service ACTION=down

To create a new migration, run Goose from the target service:

    cd Services/catalog-service
    goose -dir internal/db/migration create add_catalog_field sql

Then add SQL to the generated -- +goose Up and -- +goose Down sections.

## Running the Project

Start every service:

    make run-all

This runs scripts/run-all-services.sh, starts each cmd/server process from its service directory, staggers startup, and stops all child processes when Ctrl+C is pressed.

Start one service:

    cd Services/catalog-service
    go run ./cmd/server

Health checks:

    curl http://localhost:7070/health
    curl http://localhost:7702/health

### The client

The Expo app lives in `mobile/`. It needs Node.js and npm.

    cd mobile
    npm install
    npm run web          # web build on :8081, with the API proxy on :7071

For a device, start the bundler and point it at the gateway:

    cd mobile
    npx expo start

The address of the gateway is `EXPO_PUBLIC_API_BASE_URL` for a device and
`EXPO_PUBLIC_WEB_API_BASE_URL` for the browser. See `mobile/.env.example`.

    npm run typecheck    # tsc --noEmit
    npm run lint         # expo lint

## Observability

The shared middleware package provides request IDs, structured logging, panic recovery, timeout handling, CORS, rate limiting, validation, and Prometheus HTTP metrics. Auth also starts a Prometheus endpoint on port 9090.

Responses use the shared format:

    {
      "message": "product found",
      "data": {}
    }

Paginated endpoints include a pagination object.

## Development Checks

    gofmt -w Services shared
    go test ./...

Individual modules can also be tested from their service directory:

    cd Services/order-service
    go test ./...

The project currently has compile coverage and limited unit-test coverage. Full integration testing requires PostgreSQL, Redis, Kafka, applied migrations, and running services.

## Current Scope

Implemented capabilities include authentication, users, catalog, inventory, cart, orders, payments, notifications, delivery, gateway routing, database migrations, Kafka abstractions, shared middleware, and the Expo client in `mobile/`, which runs on iOS, Android and the web.

The checkout is orchestrated by the client today. The order-service owns the outbox, the envelope and
the idempotency handling that the orchestrated saga in the
[Target Service Communication Design](#target-service-communication-design) builds on, but it does
not yet call the catalog, inventory, payment or delivery service itself.

The gateway configuration also contains reserved fields for future wishlist, search, recommendation, analytics, admin, and standalone review services. Those services are not currently implemented or routed.
