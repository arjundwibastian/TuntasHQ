# Go backend starter

A layered baseline for a new Go application. Start with one application, one `go.mod`, and one database. Replace `item` with your business feature, such as a ticket, product, or booking. All paths below are relative to the project root.

## 1. Folder structure

```text
my-project/
    cmd/server/main.go
    internal/
        config/config.go
        domain/
            item.go
            errors.go
        usecase/
            item_usecase.go
            item_types.go
            item_ports.go
            item_usecase_test.go
        handler/
            item_http.go
            item_http_test.go
            health.go
            errors.go
        dto/
            item_request.go
            item_response.go
            response.go
        middleware/auth.go
        transport/http/
            router.go
        repository/db/
            item_repository.go
            item_repository_test.go
        infrastructure/
            database/postgres.go
    migrations/001_init.sql
    .env.example
    .gitignore
    go.mod
    go.sum
    README.md
```

Keep the folders organized by layer as shown. Add files for each feature within those layers. Tests live beside the implementation they exercise.

## 2. What belongs in each layer?

| Location | Responsibility |
| --- | --- |
| `cmd/server/main.go` | Load configuration, open connections, inject dependencies, start the server, and coordinate shutdown. |
| `config/` | Parse and validate environment settings. Commit placeholder values in `.env.example`; ignore real credentials. |
| `domain/` | Business entities, statuses, and business errors. Keep these types independent of HTTP, protobuf, and database libraries. |
| `usecase/` | Business actions, application input/output types, and interfaces for dependencies those actions consume. |
| `handler/` | Parse HTTP requests, get the authenticated actor, call use cases, and construct public response DTOs. Define small interfaces for the use-case methods each handler needs. |
| `dto/` | HTTP request/response types, JSON tags, validation tags, and the standard response envelope. |
| `middleware/` | Authentication, request logging, panic recovery, and route-level access checks. |
| `transport/http/router.go` | Create the router, attach middleware, and register routes with already constructed handlers. |
| `handler/errors.go` | Translate application errors into consistent HTTP status codes and safe error responses shared by all handlers. |
| `repository/db/` | Implement persistence using SQL/GORM, including queries, database error translation, transactions, and concurrency protection. |
| `infrastructure/database/` | Open/configure the database connection pool. Keep feature queries in repositories. |
| `migrations/` | Versioned SQL schema changes, applied explicitly through the project's migration process. |

A **use case** is an application action such as `CreateItem`, `CancelBooking`, or `CloseTicket`. It checks business rules and coordinates persistence or external calls. A handler understands HTTP; a use case understands the action; a repository understands database operations.

## 3. Keep API types separate from application types

Use this mapping for every endpoint:

| Stage | Example type | Defined in |
| --- | --- | --- |
| Incoming HTTP JSON | `CreateItemRequest` | `dto/item_request.go` |
| Business action input | `CreateItemInput` | `usecase/item_types.go` |
| Stored business entity | `Item` | `domain/item.go` |
| Business action result | `CreateItemOutput` | `usecase/item_types.go` |
| Outgoing HTTP JSON | `ItemResponse` | `dto/item_response.go` |

The handler maps the request DTO to the application input and maps the application result to a response DTO. The use case constructs or changes entities and calls its dependencies.

```go
// internal/usecase/item_types.go
// Application types have no JSON, validation, or ORM tags.
type CreateItemInput struct {
    ActorID string
    Title   string
}

type CreateItemOutput struct {
    ID    string
    Title string
}
```

Take `ActorID` from verified authentication. Business ownership and role checks belong in the use case even when middleware also restricts a route.

Select public response fields explicitly. Avoid returning a database model or domain entity directly from a handler: adding a field to an internal struct must not silently expose it through the API. Keep database-specific model tags in repository-local persistence structs and map those structs to/from domain entities.

Validate request syntax and shape in the handler. Repeat business-critical checks in the use case, because workers and other transports can call it without an HTTP handler.

## 4. Interfaces and dependency injection

Dependency injection means constructing a dependency outside its consumer, then passing it through a constructor. Use ordinary Go constructors.

Define interfaces near the code that consumes them. An interface lists the methods required by that consumer; it does not implement those methods.

```go
// internal/usecase/item_ports.go
// Imports context and this project's internal/domain package.
type ItemRepository interface {
    Create(ctx context.Context, item domain.Item) (domain.Item, error)
}

// internal/usecase/item_usecase.go
type ItemService struct {
    repo ItemRepository
}

func NewItemService(repo ItemRepository) *ItemService {
    return &ItemService{repo: repo}
}
```

The service implements its `Create` method in `item_usecase.go`. The HTTP handler defines only the application methods it calls:

```go
// internal/handler/item_http.go
// Imports context and this project's internal/usecase package.
type ItemCreator interface {
    Create(context.Context, usecase.CreateItemInput) (usecase.CreateItemOutput, error)
}

type ItemHandler struct {
    items ItemCreator
}

func NewItemHandler(items ItemCreator) *ItemHandler {
    return &ItemHandler{items: items}
}
```

These snippets illustrate declarations, not a complete runnable application. Go satisfies interfaces implicitly when method signatures match; there is no `implements` keyword.

In `main.go`, after validating configuration and opening the database successfully:

```go
// apihttp aliases the internal/transport/http package.
// db aliases internal/repository/db; dbConn is the open database handle.
repo := db.NewItemRepository(dbConn)
service := usecase.NewItemService(repo)
itemHandler := handler.NewItemHandler(service)
router := apihttp.NewRouter(itemHandler, authMiddleware)
```

`authMiddleware` is constructed from the authentication configuration. `NewRouter` attaches it to protected routes and registers handler methods. `main.go` then starts and stops the server. Constructors for concrete adapters and services return concrete pointers; consumers accept the interfaces they need.

Keep interfaces small. Add methods as callers need them; split an interface when different consumers need distinct capabilities. Tests inject fakes implementing those contracts. Create shared connections at startup rather than inside each request.

## 5. External clients and dependency direction

When an action needs an external service, define its client interface and the application's required result type in `usecase/`. For example, `UserLookup.GetUser(ctx, id)` can return a small `UserInfo` with an ID and role.

Implement that interface in `infrastructure/grpcclient/` or `infrastructure/httpclient/`. The adapter converts provider/protobuf responses into `UserInfo` and translates provider failures into application errors. Generated messages, SDK response types, and gRPC status checks stay inside the adapter. A provider change should leave the use-case contract stable.

| Package | Dependencies it should use |
| --- | --- |
| `domain` | Standard library and necessary foundational value types. |
| `usecase` | `domain` and interfaces defined beside its consumers. |
| `handler` | `dto`, application input/output types and errors, and its own use-case interfaces. |
| `repository/db` | Domain entities, database libraries, and persistence models. |
| External adapters | Application contracts/data types plus provider libraries. |
| HTTP router | Handlers and middleware. |
| `main` | Concrete implementations needed for startup wiring. |

At runtime, handlers call use cases, which call repository/client interfaces. The use-case package does not import the concrete repository or client packages. The shared error mapper lives in the handler package. The router imports handlers; handlers do not import the router package.

## 6. Standard HTTP behavior

Define the response envelope in `dto/response.go` and reuse it across endpoints.

Successful single-resource response:

```json
{"data":{"id":"example-id","title":"Example"}}
```

List response, including an empty collection:

```json
{"data":[],"meta":{"page":1,"limit":20,"has_more":false}}
```

Error response:

```json
{"error":{"code":"invalid_input","message":"Title is required"}}
```

| Situation | HTTP status |
| --- | --- |
| Read/update with a response body, including an empty list | `200` |
| Resource created | `201` |
| Successful deletion with no response body | `204` |
| Malformed JSON, invalid fields, or invalid pagination | `400` |
| Missing or invalid authentication | `401` |
| Authenticated actor lacks permission | `403` |
| Requested individual resource does not exist | `404` |
| Duplicate resource or conflicting business state | `409` |
| Required dependency is temporarily unavailable | `503` |
| Unexpected internal failure | `500` |

Map wrapped application errors with `errors.Is` or `errors.As` in the shared HTTP error mapper. Repositories and external adapters translate implementation-specific errors before returning them. Log unexpected details once with request context; return a safe message rather than raw SQL, credentials, or provider errors.

For list endpoints, default `page=1` and `limit=20`; reject non-integers, page values below 1, and limits outside 1-100. Use deterministic ordering with an ID tie-breaker. Fetch one extra row to calculate `has_more`, return at most `limit` rows, and normalize an empty result to `[]` in the HTTP response mapping. Offset pagination is the starter convention; changing data can still shift later pages.

## 7. Where should new code go?

| Change | Location |
| --- | --- |
| Add an endpoint | DTOs and handler method, then route registration in `transport/http/router.go`. |
| Add a business rule or ownership check | Use case; preserve concurrent state rules atomically in the repository. |
| Add a database query | Repository implementation; extend the consuming use-case interface as needed. |
| Prevent overlapping updates from consuming the same resource | Repository transaction/conditional update plus database constraints. A prior read alone is insufficient. |
| Call an outside API | Use-case dependency interface and application result type, infrastructure adapter, then startup wiring. |
| Change HTTP response/error formatting | DTOs, handler mapping, and shared HTTP error mapper. |
| Add a column/index/table | New numbered migration plus affected persistence/domain mappings. |

Pass `context.Context` through use cases, repositories, and clients. Bound external calls with deadlines. Use-case orchestration determines which writes must succeed together; repositories implement local transaction boundaries without leaking database transaction objects into HTTP handlers.

## 8. Build and verify a feature

1. Describe its actor, rules, inputs, outputs, and failure cases.
2. Define domain data/errors, application input/output types, and focused dependency interfaces.
3. Add the migration, persistence implementation, and explicit model mappings.
4. Implement business rules in the use case.
5. Add request/response DTOs, handler mapping, shared error handling, and route registration.
6. Inject dependencies in `main.go`; handle startup failures and close resources during graceful shutdown.
7. Test use-case rules with fakes, HTTP status/DTO/auth behavior with handler tests, and constraints/transactions with a disposable real database.

Run `go test ./...` and `go vet ./...` from the module root. Document the exact database-test setup in `README.md`; a skipped integration suite is not evidence that database behavior passed. Keep unit tests independent of a running database and keep test credentials separate from real configuration.
