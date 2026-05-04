---
Location: docs/adr/XXX-feature-name/PLAN.md
Status: DRAFT | APPROVED | REVISED
Created by: Architect Agent
Reviewed by: CTO Agent
Date: YYYY-MM-DD
---

# 🏗️ Implementation Plan: [Feature Name]

---

## 1. Architectural Context

### Files to be Modified
- `internal/[module]/core/domain/[file].go` - Domain entities
- `internal/[module]/core/port/[file].go` - Interfaces & DTOs
- `internal/[module]/core/service/[file].go` - Business logic
- `internal/[module]/adapter/pg_repo/[file].go` - Data access
- `internal/[module]/adapter/handler/rest/[file].go` - HTTP handlers
- `migrations/[schema]/XXXXX_description.{up,down}.sql` - Database changes

### Affected Layers
- [ ] Domain Layer (business entities & rules)
- [ ] Port Layer (interfaces & contracts)
- [ ] Service Layer (orchestration)
- [ ] Repository Layer (data persistence)
- [ ] Handler Layer (HTTP/API)
- [ ] Database Schema (migrations)

### Architecture Compliance Checklist
- [ ] Follows Clean Architecture (domain → service → repository → handler)
- [ ] Uses structured errors (`pkg/errors`)
- [ ] Context propagation through all layers
- [ ] No infrastructure tags in domain entities
- [ ] Parameterized queries with `Rebind()`

---

## 2. The Implementation Plan

### Phase 1: Database Schema
**Goal:** Define and migrate database structures

- [ ] **Step 1.1:** Create migration files
    - *Files:* `migrations/[schema]/XXXXX_[description].up.sql`, `XXXXX_[description].down.sql`
    - *Logic:* 
      - Define tables with proper constraints
      - Use TIMESTAMPTZ for time fields
      - Add indexes for performance
      - Test rollback with down.sql
    - *Reference:* CLAUDE.md § "Database Operations"

- [ ] **Step 1.2:** Apply migration
    - *Command:* `make migrate-up SCHEMA=[schema]`
    - *Verify:* Schema changes applied successfully

---

### Phase 2: Domain Layer
**Goal:** Implement core business entities and rules

- [ ] **Step 2.1:** Create domain entities
    - *File:* `internal/[module]/core/domain/[entity].go`
    - *Logic:*
      - Define struct with NO db: or json: tags
      - Implement validation methods
      - Add business rule methods
    - *Reference:* CLAUDE.md § "Domain Entities"

- [ ] **Step 2.2:** Add domain logic
    - *File:* Same as above
    - *Logic:*
      - Implement state transitions
      - Add helper methods
      - Document WHY, not WHAT
    - *Reference:* CLAUDE.md § "Code Quality & Organization"

---

### Phase 3: Port Layer
**Goal:** Define interfaces and data transfer objects

- [ ] **Step 3.1:** Define repository interface
    - *File:* `internal/[module]/core/port/[module]_port.go`
    - *Logic:*
      - Method signatures with ctx context.Context
      - Return domain entities or port structs
      - Document expected behaviors
    - *Reference:* CLAUDE.md § "Layer Separation & Models"

- [ ] **Step 3.2:** Define port structs (if needed)
    - *File:* Same as above
    - *Logic:*
      - Simple data transfer objects
      - No business logic
      - Used for cross-layer communication
    - *Reference:* CLAUDE.md § "Port Structs vs Domain Entities"

---

### Phase 4: Repository Layer
**Goal:** Implement data persistence

- [ ] **Step 4.1:** Create repository struct
    - *File:* `internal/[module]/adapter/pg_repo/[entity]_repository.go`
    - *Logic:*
      - Inject database connection and logger
      - Implement repository interface
    - *Reference:* CLAUDE.md § "Repository Best Practices"

- [ ] **Step 4.2:** Implement CRUD operations
    - *File:* Same as above
    - *Logic:*
      - Use parameterized queries with ?
      - Always call Rebind() before execution
      - Handle sql.ErrNoRows → ErrCodeNotFound
      - Use context-aware DB methods
    - *Reference:* CLAUDE.md § "Database Operations"

- [ ] **Step 4.3:** Add repository models (if complex mapping needed)
    - *File:* `internal/[module]/adapter/pg_repo/[entity]_models.go`
    - *Logic:*
      - Define structs with db: tags
      - Implement ToDomain() conversion
      - Only create if complex conversions needed
    - *Reference:* CLAUDE.md § "Repository Models - When to Use"

---

### Phase 5: Service Layer
**Goal:** Orchestrate business logic

- [ ] **Step 5.1:** Create service struct
    - *File:* `internal/[module]/core/service/[module]_service.go`
    - *Logic:*
      - Inject repository and logger
      - Implement service interface
    - *Reference:* CLAUDE.md § "Clean Architecture Structure"

- [ ] **Step 5.2:** Implement business operations
    - *File:* Same as above
    - *Logic:*
      - Validate business rules
      - Call repository methods
      - Use context-aware logging
      - Return structured errors
    - *Reference:* CLAUDE.md § "Error Handling"

---

### Phase 6: Handler Layer
**Goal:** Expose HTTP endpoints

- [ ] **Step 6.1:** Create handler models
    - *File:* `internal/[module]/adapter/handler/rest/[handler]_models.go`
    - *Logic:*
      - Define request/response structs with json: tags
      - Add binding validations
      - Implement conversion to/from domain
    - *Reference:* CLAUDE.md § "Handler Models"

- [ ] **Step 6.2:** Implement handler methods
    - *File:* `internal/[module]/adapter/handler/rest/[handler]_handler.go`
    - *Logic:*
      - Extract and validate input
      - Call service methods
      - Handle errors with proper HTTP status
      - Return formatted responses
    - *Reference:* CLAUDE.md § "Handler Organization"

- [ ] **Step 6.3:** Register routes
    - *File:* `internal/infrastructure/router/router.go`
    - *Logic:*
      - Add routes under correct handler
      - Apply appropriate middleware
      - Follow RESTful conventions
    - *Reference:* CLAUDE.md § "Handler Organization"

---

### Phase 7: Testing & Quality
**Goal:** Ensure reliability and maintainability

- [ ] **Step 7.1:** Write unit tests
    - *Files:* `*_test.go` files next to implementation
    - *Logic:*
      - Test domain logic (business rules)
      - Test service orchestration (mock repositories)
      - Aim for >80% coverage
    - *Commands:* `go test ./...`

- [ ] **Step 7.2:** Run quality checks
    - *Command:* `make quality-checks`
    - *Verify:*
      - gofumpt formatting passes
      - golangci-lint no warnings
      - No unused code or imports

- [ ] **Step 7.3:** Build verification
    - *Command:* `go build ./...`
    - *Verify:* No compilation errors

---

## 3. Verification Strategy

### Unit Tests
- [ ] Domain entity validation tests
- [ ] Service business logic tests
- [ ] Error handling tests
- [ ] Edge case tests

### Integration Tests (Future)
- [ ] Repository database tests
- [ ] Handler HTTP tests
- [ ] End-to-end workflow tests

### Manual Testing
- [ ] Test happy path scenarios
- [ ] Test error scenarios
- [ ] Test edge cases

---

## 4. Risk Mitigation

### Technical Risks
| Risk | Impact | Mitigation |
|------|--------|------------|
| [Risk description] | High/Medium/Low | [Strategy] |

### Implementation Risks
| Risk | Impact | Mitigation |
|------|--------|------------|
| [Risk description] | High/Medium/Low | [Strategy] |

---

## 🛑 CTO FEEDBACK

### Round 1 (if any)
[CTO feedback will be added here during review]

### Resolution
[Architect's response and changes made]

---

**Status Update:** 
- [ ] Plan created by Architect
- [ ] Under CTO review
- [ ] CTO approved (Status: APPROVED)
- [ ] Ready for Human commit
- [ ] Implementation started

**Next Step:** Architect to request CTO review. Upon approval, request Human commit before Implementor starts.
