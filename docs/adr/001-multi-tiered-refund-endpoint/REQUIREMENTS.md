# 🎯 Requirements: Multi-Tiered Refund Endpoint

> **Location:** `docs/adr/001-multi-tiered-refund-endpoint/REQUIREMENTS.md`  
> **Created by:** Product Owner Agent  
> **Date:** 2026-05-04  
> **Status:** Draft  
> **Source:** atlasinan/123456  

---

## 1. Executive Summary

Build a single `POST /api/v1/refunds` endpoint that centralizes refund decisioning with role-based approval limits, region isolation, category-specific rules (digital downloads and electronics), and structured audit logging — enabling support teams to process refunds consistently and securely.

---

## 2. User Stories

### Primary User Stories
- [ ] As a **Support Agent (L1/L2/Manager)**, I want to **submit a refund request through a single API endpoint**, so that **refund decisions are consistent and I don't have to apply complex rules manually**.
- [ ] As a **Support Agent**, I want to **only process refunds for purchases in my assigned region**, so that **geographic access boundaries are enforced automatically**.
- [ ] As a **L2 Support Agent or Manager**, I want to **use an override token to waive restocking fees on electronics**, so that **I can handle exceptional customer situations**.
- [ ] As an **Audit/Compliance Reviewer**, I want to **see structured JSON logs for every refund decision**, so that **I can trace approvals, rejections, overrides, and processed amounts**.

### Secondary User Stories
- [ ] As a **Client System**, I want to **receive deterministic, machine-readable error responses with specific error codes**, so that **I can programmatically handle each failure scenario**.
- [ ] As a **Security Engineer**, I want to **ensure raw tokens and free-text reasons are never logged**, so that **sensitive data is not exposed in audit trails**.

---

## 3. Acceptance Criteria

The feature is considered "Done" when:

### Functional Requirements

#### Authentication & Authorization
1. [ ] **Auth token decoding**: The API decodes a base64-encoded JSON bearer token to extract `agent_id`. Missing, malformed, or undecodable tokens return `401 Unauthorized`.
2. [ ] **Agent lookup**: If the decoded `agent_id` does not exist in the Agents repository, return `401 Unauthorized` (generic message, no agent existence leak).
3. [ ] **Role & region from server**: Agent `role` and `region` are read from the Agents repository, not trusted from the token.
4. [ ] **Region isolation**: If `agent.region` does not exactly match `purchase.region`, return `403 Forbidden` with error code `REGION_MISMATCH`.
5. [ ] **L1 override restriction**: If `agent.role` is `L1_Support` and any `override_token` is present in the request, return `403 Forbidden` with error code `OVERRIDE_NOT_ALLOWED`.

#### Request Validation
6. [ ] **Required fields**: `purchase_id` and `reason` are required (non-empty strings); `refund_amount` must be strictly > 0.00. Missing/invalid fields return `400 Bad Request`.
7. [ ] **HTML/script rejection**: If `reason` contains HTML or script tags, return `400 Bad Request` with error code `INVALID_REASON_HTML`.
8. [ ] **Override token validation**: If `override_token` is present and is not exactly `WAIVE_FEE`, return `400 Bad Request`.
9. [ ] **Purchase lookup**: If `purchase_id` does not exist in the Purchases repository, return `404 Not Found` with error code `PURCHASE_NOT_FOUND`.

#### Business Rules
10. [ ] **Role-based limits** (evaluated against requested `refund_amount`, before fees):
    - `L1_Support`: up to $50.00
    - `L2_Support`: up to $200.00
    - `Manager`: no upper limit
    - Exceeding the limit returns `422 Unprocessable Entity` with error code `ROLE_LIMIT_EXCEEDED`.
11. [ ] **Digital download time window**: `digital_download` purchases are refundable only within 24 hours of `purchase_timestamp`. Exception: if `reason` is exactly `defective`, the window extends to 48 hours. Violation returns `422` with error code `DIGITAL_WINDOW_EXPIRED`.
12. [ ] **Electronics restocking fee**: A mandatory 10% restocking fee is deducted from `refund_amount`. If `override_token` is `WAIVE_FEE` and agent is not `L1_Support`, the fee is waived.
13. [ ] **Processed amount**: For electronics, `processed_amount = refund_amount - restocking_fee_amount` (or full `refund_amount` if fee is waived). For all other categories, `processed_amount = refund_amount`.

#### Response
14. [ ] **Success response**: On approval, return `200 OK` with the `RefundResponse` schema: `refund_id`, `purchase_id`, `purchase_category`, `decision` ("approved"), `requested_amount`, `processed_amount`, `restocking_fee_amount`, `override_applied`, `approved_by_role`, `status` ("processed"), `created_at`.
15. [ ] **Error response**: All errors return the `ErrorResponse` schema: `error_code`, `message`, `request_id`.

#### Evaluation Order
16. [ ] **Rule evaluation order**: Auth (step 2) → Validation (step 3) → Purchase lookup (step 4) → Region check (step 5) → Override restriction (step 6) → Role limit (step 7) → Category rules (step 8) → Process refund (step 9).

### Non-Functional Requirements
1. [ ] **Logging — stdout**: Successful request lifecycle events are logged to `stdout` as structured JSON.
2. [ ] **Logging — stderr**: Validation, authorization, policy rejection, and processing failures are logged to `stderr` as structured JSON.
3. [ ] **Log events**: Emit one structured JSON log per state transition: `refund_request_received`, `refund_auth_failed`, `refund_validation_failed`, `refund_purchase_not_found`, `refund_forbidden`, `refund_policy_rejected`, `refund_processed`, `refund_processing_error`.
4. [ ] **Log fields**: Each log line includes (when available): `timestamp`, `level`, `service`, `event`, `request_id`, `trace_id`, `agent_id`, `agent_role`, `agent_region`, `purchase_id`, `purchase_region`, `purchase_category`, `requested_amount`, `processed_amount`, `restocking_fee_amount`, `override_token_present`, `override_applied`, `reason_is_defective`, `decision`, `error_code`, `status_code`, `latency_ms`.
5. [ ] **Sensitive data redaction**: Never log raw `Authorization` header, raw `override_token` value, or raw free-text `reason`. Log only derived fields (`override_token_present`, `override_applied`, `reason_is_defective`).
6. [ ] **Security**: Return generic authentication failure messages (do not reveal whether an `agent_id` exists).
7. [ ] **UTC timestamps**: All timestamp comparisons use UTC.

### Quality Requirements
1. [ ] **Code Quality**: Passes existing project linting/formatting checks without warnings.
2. [ ] **Test Coverage**: All business rules covered by unit tests; all HTTP status codes covered by integration tests.
3. [ ] **Documentation**: API endpoint documented (OpenAPI spec provided in PRD).

---

## 4. Technical Constraints

### Must Have
* **Language**: Go (as per existing project structure)
* **Architecture**: Follow existing project layout (`internal/domain`, `internal/repository`, `internal/transport`)
* **Repositories**: Use in-memory Agents, Purchases, and Refunds repositories (repository pattern already in place)
* **Auth**: Base64-encoded JSON bearer token (simulated JWT for test purposes)
* **Error Handling**: Use structured domain errors (see `internal/domain/errors/`)

### Must Not Have
* **Token trust**: Do not trust `role` or `region` from the client token — always look up from the Agents repository
* **Raw logging**: Do not log raw tokens, override values, or free-text reasons
* **External dependencies**: No external monitoring/metrics systems (logging to stdout/stderr only)

### Out of Scope
* Signed JWT validation (production concern, not in scope for this phase)
* Idempotency-Key enforcement (recommended but not required)
* Rate limiting and anomaly detection (recommended but not required)
* Persistent database storage (using in-memory repositories)
* Monitoring dashboards, alerts, or distributed tracing infrastructure

---

## 5. Success Metrics

1. **Correctness**: All acceptance criteria pass with automated tests.
2. **Auditability**: Every refund request produces exactly one structured log entry with `request_id` traceability.
3. **Security**: Zero sensitive data leaks in logs or error responses.
4. **Code Quality**: Zero critical or high-severity issues from static analysis.

---

## 6. Dependencies

### Internal Dependencies
- `internal/domain/entities/agent.go` — Agent entity with `agent_id`, `role`, `region`
- `internal/domain/entities/purchase.go` — Purchase entity with `purchase_id`, `region`, `category`, `purchase_timestamp`
- `internal/domain/entities/refund.go` — Refund entity (exists, may need extension)
- `internal/repository/memory/` — In-memory repositories with seed data
- `internal/logging/` — Structured logger (exists)

### External Dependencies
- None (all in-memory, no external services)

---

## 7. Risks & Mitigations

| Risk | Impact | Probability | Mitigation |
|------|--------|-------------|------------|
| Rule evaluation order misimplemented | High | Medium | Encode explicit ordering in the policy engine; comprehensive test cases for each step |
| Digital download time window off-by-one | Medium | Medium | Use UTC consistently; test boundary conditions (exactly 24h, exactly 48h) |
| Fee calculation rounding errors | Medium | Low | Use consistent decimal arithmetic; test with known amounts |
| Sensitive data logged accidentally | High | Low | Structured logging with explicit field allowlist; no raw request body logging |
| Override token bypass via casing | Medium | Low | Exact string match only for `WAIVE_FEE`; reject all other values |

---

## 8. Open Questions

1. **Refund ID generation**: What format should `refund_id` follow? (PRD example: `REF-9001`)
   - **Answer**: Sequential `REF-XXXX` format from in-memory counter.
2. **Idempotency**: Should `Idempotency-Key` header be enforced or just accepted?
   - **Answer**: Accept but do not enforce in this phase (out of scope per PRD).
3. **Clock skew tolerance**: Should there be a tolerance window for digital download timestamp comparisons?
   - **Answer**: No tolerance in this phase; strict UTC comparison.
