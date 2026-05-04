---
Location: docs/adr/001-multi-tiered-refund-endpoint/PLAN.md
Status: APPROVED
Created by: Architect Agent
Reviewed by: CTO Agent
Date: 2026-05-04
---

# 🏗️ Implementation Plan: Multi-Tiered Refund Endpoint

---

## 1. Architectural Context

### Codebase Layout (as-is)

```
BE-Task_1-Go/
  cmd/api/main.go                          # entrypoint
  config/app.go                            # app config
  entrypoint/server.go                     # HTTP server bootstrap, wiring
  internal/
    domain/
      entities/agent.go                    # Agent entity (ID, Role, Region)
      entities/purchase.go                 # Purchase entity (ID, Region, Category, PurchasedAt)
      entities/refund.go                   # Refund entity (ID, PurchaseID, AgentID, Reason, Decision, CreatedAt)
      errors/errors.go                     # AppError with Code, Message, Status; factory functions
    logging/
      events.go                            # Event name constants (all 8 required events exist)
      logger.go                            # JSONLogger: stdout/stderr, sensitive field filtering
    repository/
      interfaces/                          # AgentRepository, PurchaseRepository, RefundRepository interfaces
      memory/                              # In-memory implementations + seed data + Store
    transport/
      http/
        router.go                          # Handler struct, NewRouter, GET /healthz
        middleware/
          error_mapping.go                 # WriteJSON, WriteAppError helpers
          request_context.go               # RequestContext middleware (X-Request-ID, X-Trace-ID)
```

### What Already Exists
- **Domain entities**: `Agent`, `Purchase`, `Refund` structs with relevant constants (`AgentRole`, `Region`, `PurchaseCategory`, `RefundDecision`).
- **Domain errors**: `AppError` with factory helpers for 400/401/403/404/422/500.
- **Repository interfaces**: `FindByID`, `ListAll` for agents/purchases; `Create`, `FindByID`, `ListAll` for refunds.
- **In-memory repositories**: Thread-safe implementations with seed data (4 agents, 10 purchases).
- **Logging**: `JSONLogger` with `Info`/`Error` (stdout/stderr), request context propagation, sensitive field filtering, and all 8 event constants.
- **HTTP layer**: `net/http` based router, `RequestContext` middleware, `WriteJSON`/`WriteAppError` helpers, health endpoint.
- **Server wiring**: `entrypoint.Run()` wires config → logger → store → seed → repositories → router → HTTP server.

### Files to be Modified
| File | Change |
|------|--------|
| `internal/domain/entities/refund.go` | Extend `Refund` entity with financial fields |
| `internal/domain/errors/errors.go` | Add specific error codes matching the API spec |
| `internal/repository/interfaces/refund_repository.go` | Add `NextID` method to interface |
| `internal/repository/memory/refund_repository.go` | Implement `NextID` (atomic counter producing `REF-XXXX`) |
| `internal/repository/memory/store.go` | Add refund counter to `Store` |
| `internal/transport/http/router.go` | Register `POST /api/v1/refunds`, add handler method |
| ~~`internal/transport/http/middleware/error_mapping.go`~~ | ~~No changes needed — refund handler writes `ErrorResponse` directly via `WriteJSON`~~ |

### Files to be Created
| File | Purpose |
|------|---------|
| `internal/domain/entities/refund_policy.go` | Pure-function policy engine: region check, override restriction, role limits, category rules, fee calculation |
| `internal/transport/http/middleware/auth.go` | Bearer token decoding (base64 JSON → `agent_id`) |
| `internal/transport/http/refund_handler.go` | `POST /api/v1/refunds` handler: decode request, orchestrate auth → validation → policy → persist → respond |
| `internal/transport/http/refund_models.go` | `RefundRequest` and `RefundResponse` JSON structs |

### Affected Layers
- [x] Domain Layer (extend `Refund` entity; add policy engine; add specific error codes)
- [ ] ~~Port Layer~~ (no separate port layer in this codebase; interfaces are in `repository/interfaces`)
- [ ] ~~Service Layer~~ (no service layer exists; logic will live in domain policy + handler orchestration)
- [x] Repository Layer (add `NextID` to refund repository)
- [x] Handler Layer (new refund handler, request/response models, auth middleware)

### Architecture Compliance Checklist
- [x] Follows existing architecture: domain → repository interfaces → memory repository → transport/http handler
- [x] Uses structured errors (`internal/domain/errors`)
- [x] Context propagation through all layers (existing `RequestContext` middleware)
- [x] Uses existing `JSONLogger` with event constants from `logging/events.go`
- [x] No external dependencies (stdlib only, in-memory storage)
- [x] Sensitive field filtering via existing `isSensitiveField` in logger

---

## 2. The Implementation Plan

### Phase 1: Domain Layer Extensions
**Goal:** Extend entities and error codes; create the refund policy engine.

- [x] **Step 1.1:** Extend `Refund` entity with financial fields
    - *File:* `BE-Task_1-Go/internal/domain/entities/refund.go`
    - *Logic:*
      - Add fields: `RequestedAmount float64`, `ProcessedAmount float64`, `RestockingFeeAmount float64`, `OverrideApplied bool`, `PurchaseCategory PurchaseCategory`, `ApprovedByRole AgentRole`, `Status string`
      - Keep existing fields (`ID`, `PurchaseID`, `AgentID`, `Reason`, `Decision`, `CreatedAt`)
      - Note: Refund ID counter is handled separately in Step 2.1 (repository layer)
    - *Rationale:* The `RefundResponse` schema requires these fields; they must live on the domain entity.

- [x] **Step 1.2:** Add specific error codes to match API spec
    - *File:* `BE-Task_1-Go/internal/domain/errors/errors.go`
    - *Logic:*
      - Add `ErrorCode` string type (distinct from internal `Code`) for API-facing error codes:
        `UNAUTHORIZED`, `INVALID_REASON_HTML`, `INVALID_OVERRIDE_TOKEN`, `PURCHASE_NOT_FOUND`, `REGION_MISMATCH`, `OVERRIDE_NOT_ALLOWED`, `ROLE_LIMIT_EXCEEDED`, `DIGITAL_WINDOW_EXPIRED`, `VALIDATION_FAILED`
      - Add `ErrorCode` field to `AppError` struct so each error carries both the internal code (for status mapping) and the API-facing error code (for response body)
      - Update factory functions to accept `ErrorCode` parameter
    - *Rationale:* The API spec requires specific `error_code` values in the `ErrorResponse` body that differ from the internal status-mapping codes.

- [x] **Step 1.3:** Create refund policy engine
    - *File (new):* `BE-Task_1-Go/internal/domain/entities/refund_policy.go`
    - *Logic:* Package `entities`. Pure functions, no I/O, no repository access. Lives alongside entity types so it can reference `Agent`, `Purchase`, `Region`, `AgentRole`, `PurchaseCategory` directly without import aliases. Imports `gotest/internal/domain/errors` for `*errors.AppError` return types (no stdlib `errors` conflict). Each function returns an `*errors.AppError` or `nil`:
      - `CheckRegion(agentRegion, purchaseRegion Region) *errors.AppError` — exact match check → `REGION_MISMATCH` / 403
      - `CheckOverrideRestriction(role AgentRole, overrideToken string) *errors.AppError` — L1 + any override → `OVERRIDE_NOT_ALLOWED` / 403
      - `CheckRoleLimit(role AgentRole, amount float64) *errors.AppError` — L1 ≤ 50, L2 ≤ 200, Manager unlimited → `ROLE_LIMIT_EXCEEDED` / 422
      - `CheckDigitalDownloadWindow(purchasedAt time.Time, now time.Time, reason string) *errors.AppError` — 24h default, 48h if reason == "defective" → `DIGITAL_WINDOW_EXPIRED` / 422
      - `CalculateElectronicsFee(amount float64, overrideToken string, role AgentRole) (processedAmount, feeAmount float64, overrideApplied bool)` — 10% fee, waived if WAIVE_FEE + not L1
      - `EvaluateRefund(agent Agent, purchase Purchase, amount float64, reason string, overrideToken string, now time.Time) (processedAmount, feeAmount float64, overrideApplied bool, err *errors.AppError)` — orchestrates all checks in the exact order specified in REQUIREMENTS §3 AC-16: region → override restriction → role limit → category rules → fee calc
    - *Rationale:* Placing in `package entities` follows the existing sub-package pattern (`entities/`, `errors/`) and avoids introducing a new top-level `domain` package. Entity types are referenced directly without import aliases.

---

### Phase 2: Repository Layer Extensions
**Goal:** Add refund ID generation capability.

- [x] **Step 2.1:** Add atomic refund counter to Store
    - *File:* `BE-Task_1-Go/internal/repository/memory/store.go`
    - *Logic:*
      - Add `refundCounter atomic.Int64` field to `Store`
      - Add `NextRefundID() string` method that atomically increments and returns `fmt.Sprintf("REF-%04d", counter)`
    - *Rationale:* Sequential `REF-XXXX` format per REQUIREMENTS §8 answer.

- [x] **Step 2.2:** Expose `NextID` on repository interface
    - *File:* `BE-Task_1-Go/internal/repository/interfaces/refund_repository.go`
    - *Logic:*
      - Add `NextID(ctx context.Context) string` to `RefundRepository` interface
    - *File:* `BE-Task_1-Go/internal/repository/memory/refund_repository.go`
    - *Logic:*
      - Implement `NextID` by delegating to `store.NextRefundID()`
    - *Rationale:* Keeps ID generation behind the repository interface.

---

### Phase 3: Transport Layer — Auth Middleware
**Goal:** Decode the base64 bearer token and extract `agent_id`.

- [x] **Step 3.1:** Create auth helper
    - *File (new):* `BE-Task_1-Go/internal/transport/http/middleware/auth.go`
    - *Logic:*
      - `DecodeAgentID(authHeader string) (string, error)` — strips `Bearer ` prefix, base64-decodes, JSON-unmarshals to extract `agent_id` field
      - Returns error for: missing header, missing `Bearer ` prefix, base64 decode failure, JSON unmarshal failure, empty `agent_id`
      - Does NOT look up the agent (that happens in the handler); this is purely token parsing
    - *Rationale:* Isolates token parsing for testability; the handler orchestrates the full auth flow including agent lookup.

---

### Phase 4: Transport Layer — Refund Handler
**Goal:** Implement the `POST /api/v1/refunds` endpoint.

- [x] **Step 4.1:** Create request/response models
    - *File (new):* `BE-Task_1-Go/internal/transport/http/refund_models.go`
    - *Logic:*
      - `RefundRequest` struct with `json` tags: `purchase_id`, `refund_amount`, `reason`, `override_token` (pointer or omitempty)
      - `RefundResponse` struct with `json` tags matching the API spec: `refund_id`, `purchase_id`, `purchase_category`, `decision`, `requested_amount`, `processed_amount`, `restocking_fee_amount`, `override_applied`, `approved_by_role`, `status`, `created_at`
      - `ErrorResponse` struct: `error_code`, `message`, `request_id`
      - `ValidateRefundRequest(req RefundRequest) *errors.AppError` — validates required fields, amount > 0, HTML/script tag check via regex `<[^>]+>`, override_token value check
    - *Rationale:* Separates HTTP serialization concerns from domain entities.

- [x] **Step 4.2:** Implement refund handler method
    - *File (new):* `BE-Task_1-Go/internal/transport/http/refund_handler.go`
    - *Logic:* `func (h *Handler) handleCreateRefund(w http.ResponseWriter, r *http.Request)`
      1. Record start time for `latency_ms`
      2. Log `refund_request_received` (INFO/stdout)
      3. **Auth**: Call `middleware.DecodeAgentID(r.Header.Get("Authorization"))`; on failure → log `refund_auth_failed` (ERROR/stderr) → write `ErrorResponse` 401 via `middleware.WriteJSON(w, 401, ErrorResponse{...})`
      4. **Agent lookup**: Call `h.dependencies.AgentRepository.FindByID(ctx, agentID)`; not found → log `refund_auth_failed` → write 401 (generic message, no existence leak)
      5. **Parse & validate body**: JSON-decode into `RefundRequest`; call `ValidateRefundRequest`; on failure → log `refund_validation_failed` → write 400
      6. **Purchase lookup**: Call `h.dependencies.PurchaseRepository.FindByID(ctx, req.PurchaseID)`; not found → log `refund_purchase_not_found` → write 404
      7. **Policy evaluation**: Call `entities.EvaluateRefund(agent, purchase, req.RefundAmount, req.Reason, req.OverrideToken, time.Now().UTC())`; on failure → log `refund_forbidden` or `refund_policy_rejected` (depending on error code) → write 403/422
      8. **Persist refund**: Build `entities.Refund` with all fields; call `h.dependencies.RefundRepository.Create(ctx, refund)`; on failure → log `refund_processing_error` → write 500
      9. **Success**: Log `refund_processed` (INFO/stdout) with all non-sensitive fields → write `RefundResponse` 200
    - *Error response construction:* The handler writes all errors directly using `middleware.WriteJSON(w, statusCode, ErrorResponse{ErrorCode: "...", Message: "...", RequestID: requestID})`. The `request_id` is extracted from `r.Context()` via `logging.RequestContext`. The existing `WriteAppError` helper is **not modified** — it remains available for other handlers but is not used by the refund handler, avoiding any signature changes or backward compatibility concerns.
    - *Log field assembly:* Build a `map[string]any` with the fields from REQUIREMENTS §3 NFR-4. Use `override_token_present: overrideToken != ""`, `override_applied`, `reason_is_defective: reason == "defective"`. Never include raw `Authorization`, `override_token`, or `reason`.
    - *Rationale:* Single handler method follows the exact evaluation order from REQUIREMENTS §3 AC-16. Writing `ErrorResponse` directly avoids modifying the shared `WriteAppError` signature.

- [x] **Step 4.3:** Register the route
    - *File:* `BE-Task_1-Go/internal/transport/http/router.go`
    - *Logic:*
      - Add `mux.HandleFunc("POST /api/v1/refunds", handler.handleCreateRefund)` in `NewRouter`
    - *Rationale:* Follows existing pattern (e.g., `GET /healthz`).

---

### Phase 5: Verification
**Goal:** Ensure all business rules are correct and all HTTP status codes are covered.

- [x] **Step 5.1:** Build and lint verification
    - *Commands:*
      - `cd BE-Task_1-Go && go build ./...` — no compilation errors
      - `cd BE-Task_1-Go && go test ./... -v` — all tests pass
      - `cd BE-Task_1-Go && go vet ./...` — no issues
    - *Rationale:* Ensures code compiles and passes basic static analysis.

---

## 3. Verification Strategy

### Integration Tests
- [ ] HTTP handler tests: 19+ cases covering every status code and business rule (Step 5.4)
- [ ] Response format: verify `error_code`, `message`, `request_id` in errors; all fields in success response
- [ ] Log output: verify structured JSON logs are emitted to correct stream (stdout vs stderr)

### Manual Testing
- [ ] Start server with `go run ./cmd/api`
- [ ] Use seeded bearer tokens from README to test each scenario via `curl`
- [ ] Verify log output on stdout/stderr matches expected event names and field shapes

---

## 4. Risk Mitigation

### Technical Risks
| Risk | Impact | Mitigation |
|------|--------|------------|
| Evaluation order drift from spec | High | `EvaluateRefund` encodes exact order; integration tests verify order-dependent scenarios (e.g., region checked before role limit) |
| Float precision in fee calculation | Medium | Use simple multiplication/subtraction; test with known values; Go `float64` is sufficient for 2-decimal currency in this test context |
| HTML regex bypass | Medium | Use `<[^>]+>` pattern matching the OpenAPI spec's `^(?!.*<[^>]+>).*$`; test with `<script>`, `<b>`, `<img>` variants |
| Sensitive data in logs | High | Logger already filters `authorization` and `override_token`; handler explicitly constructs log fields (allowlist, not passthrough) |

### Implementation Risks
| Risk | Impact | Mitigation |
|------|--------|------------|
| Breaking existing `/healthz` endpoint | Low | Integration tests include health check; route registration is additive |
| Store thread safety with new counter | Low | Use `atomic.Int64` (no mutex needed for counter); existing `sync.RWMutex` protects map operations |
| Extending `AppError` breaks existing usage | Medium | Add `ErrorCode` as optional field with default; update factory functions; existing callers continue to work |
| `WriteAppError` not used by refund handler | Low | Deliberate choice: handler writes `ErrorResponse` directly to avoid signature change; `WriteAppError` remains intact for other handlers |

---

## 5. Dependency Graph

```
Phase 1 (Domain) ──┐
                    ├── Phase 4 (Handler) ── Phase 5 (Testing)
Phase 2 (Repo)   ──┤
                    │
Phase 3 (Auth)   ──┘
```

Phases 1, 2, and 3 can be implemented in parallel. Phase 4 depends on all three. Phase 5 depends on Phase 4.

---

## 🛑 CTO FEEDBACK

### Round 1

**Decision: REJECTED — 3 issues to resolve before approval.**

#### Issue 1: `WriteAppError` signature cannot produce the required `ErrorResponse` (Step 4.3)

The plan says to update `WriteAppError` to include `request_id` from `r.Context()`, but the current signature is `WriteAppError(w http.ResponseWriter, err error)` — it has no access to `*http.Request` or `context.Context`.

**Required action:** Choose one approach and make it explicit in the plan:
- **(a)** Change the signature to `WriteAppError(w http.ResponseWriter, r *http.Request, err error)` and update all existing callers (check for any beyond `/healthz`), OR
- **(b)** Keep `WriteAppError` as-is for backward compatibility and have the refund handler write errors directly via `WriteJSON(w, status, ErrorResponse{...})` — then remove Step 4.3 entirely and move `ErrorResponse` construction into Step 4.2.

Either way, the plan must be unambiguous about which path the implementer takes.

#### Issue 2: Policy engine package creates a new package pattern (Step 1.3)

`internal/domain/refund_policy.go` with `package domain` introduces a new top-level package at the `internal/domain/` directory. The existing code uses only sub-packages: `internal/domain/entities/` and `internal/domain/errors/`. This is not wrong, but:

1. The policy functions will need to import both `gotest/internal/domain/entities` and `gotest/internal/domain/errors`, creating an import alias situation with the stdlib `errors` package.
2. It's a new pattern that differs from the existing codebase convention.

**Required action:** Acknowledge this explicitly and either:
- **(a)** Keep `package domain` and document the import alias convention (e.g., `domainerrors "gotest/internal/domain/errors"`), OR
- **(b)** Place the policy engine under `internal/domain/policy/refund_policy.go` with `package policy` to follow the existing sub-package pattern, OR
- **(c)** Place it alongside entities at `internal/domain/entities/refund_policy.go` since it operates directly on entity types (no aliasing needed; simplest option).

#### Issue 3: Step 1.1 description is misleading

Step 1.1 says *"Extend `Refund` entity with financial fields **and add `refund_id` counter**"* — but the counter is handled in Step 2.1 at the `Store` level, not in the entity file. The "Files to be Modified" table also lists `refund.go` as having the counter.

**Required action:** Remove the "add `refund_id` counter" language from Step 1.1 and the corresponding table entry. The counter belongs exclusively in Step 2.1.

---

*No issues found with: evaluation order logic, test coverage plan, dependency graph, auth middleware design, domain entity extensions, or risk mitigations. Those are solid.*

### Resolution

**All 3 issues resolved:**

1. **`WriteAppError` signature (Issue 1):** Chose option **(b)**. The refund handler writes `ErrorResponse` directly via `middleware.WriteJSON(w, statusCode, ErrorResponse{...})`, extracting `request_id` from request context. `WriteAppError` is left untouched — no signature change, no backward compatibility risk. Removed Step 4.3; error construction is now documented in Step 4.2.

2. **Policy engine package (Issue 2):** Chose option **(c)**. Moved policy engine to `internal/domain/entities/refund_policy.go` with `package entities`. This follows the existing sub-package convention, avoids creating a new top-level `domain` package, and lets policy functions reference entity types (`Agent`, `Region`, `AgentRole`, etc.) directly without import aliases. The only cross-package import is `gotest/internal/domain/errors` for `*errors.AppError`, which has no conflict with stdlib `errors`. Updated Files to Create table, Step 1.3, and Step 5.1 test file path.

3. **Misleading Step 1.1 (Issue 3):** Removed "add `refund_id` counter" from Step 1.1 description and the Files to Modified table. Added clarifying note that counter is handled in Step 2.1 (repository layer). Counter responsibility is now exclusively in Phase 2.

**Additional change:** Added implementation risk row for the `WriteAppError` non-usage decision.

---

### Round 2

**Decision: APPROVED**

All 3 Round 1 issues verified as resolved:

- **Issue 1 ✅** — Step 4.3 removed. Handler writes `ErrorResponse` directly via `WriteJSON`. Error construction with `request_id` is clearly documented in Step 4.2. `WriteAppError` untouched.
- **Issue 2 ✅** — Policy engine placed in `internal/domain/entities/refund_policy.go` (`package entities`). Follows existing sub-package convention. No import alias needed for entity types. Files to Create table, Step 1.3, and Step 5.1 updated consistently.
- **Issue 3 ✅** — Step 1.1 no longer mentions counter. Counter lives exclusively in Step 2.1. Files to Modified table corrected.

No new issues found. The plan is technically sound, matches codebase conventions, and the test matrix covers all acceptance criteria.

---

**Status Update:** APPROVED — Ready for implementation. Commit this plan before proceeding.
