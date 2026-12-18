# api

The Go HTTP service of OpenParallax: the whole domain (events, accounts, proposals, voting engine,
notifications) and the only service with state. It exposes the HTTP API under `/api/v1` plus
`GET /health`. Its place in the product is in `_jflow/prd/architecture/services.md`; its contract is
`_jflow/apis/api.openapi.yaml` and its schema `_jflow/db-schemas/api.md`.

Code, comments, identifiers and test names are in English; the texts and error messages the service
shows its users are in the product language (`language` in `_jflow/project.yaml`; see the root
`AGENTS.md`). Today the api answers error `code`s plus English messages, and the web translates the
codes; the emails are in Spanish (`internal/email/templates.go`).

## Stack

| Concern | Choice | Version | Why |
|---|---|---|---|
| Language | Go | 1.26.6 (`go.mod`, same as the Dockerfile image) | — |
| HTTP | Gin, `gin.Default()` (its logger and recovery), gin-contrib/cors | 1.10.1 / 1.7.6 | DEC-T03 |
| Validation | Gin binding tags on the request structs, plus manual checks in the handlers | — | — |
| Persistence | GORM with the pgx Postgres driver; PostgreSQL 15; rules also in plpgsql triggers | 1.30.2 / 1.6.0 | DEC-T01, DEC-T03, DEC-T04 |
| Migrations | Own Go migrations in `internal/storage/migrations/`, applied at startup and by `cmd/migrate` | — | — |
| Auth | golang-jwt (HS256 sessions), bcrypt (`x/crypto`) | 5.3.0 / 0.58.0 | — |
| Object storage | aws-sdk-go-v2 S3 against Garage (or local disk) | s3 1.114.10 | DEC-T10 |
| Email | `net/smtp`, STARTTLS or TLS, AUTH LOGIN | stdlib | — |
| Logging | charmbracelet/log, text to stderr (not JSON, no OpenTelemetry) | 0.4.2 | — |
| Tests | `testing` + testify; testcontainers (Garage) for the S3 test; gotestsum for JUnit | 1.12.1 / 0.45.0 / 1.13.0 | — |

Chosen before the adoption; versions from `go.mod`. Before adding or upgrading a dependency, check
the official documentation for the stable version and its recommended practices.

## Commands

| Command | Runs |
|---|---|
| `make test S=api` | unit (`go test -race ./...`), integration (`-tags=integration`, against the Compose database `openparallax_test`) and end to end (`-tags=e2e ./e2e/...` against the product up); JUnit in `reports/junit/api-*.xml` |
| `make lint S=api` | `go vet` for the default, `integration` and `e2e` build tags |
| `make typecheck S=api` | `go build ./...` |
| `make fmt S=api` | `go fmt ./...` (the code is not gofmt-clean today) |
| `make migrate` | `go run ./cmd/migrate` against the Compose database |
| `make dev S=api` | `go run ./cmd/api` with the environment that points at `make infra` |
| `VOTE_SIMULATION=full go test ./internal/domain/vote/ -run TestEngineValidation -v -count=1` | The extended run of the voting engine validation (GAR-27): ten times the trials of the unit run, logging every measured value. Its tolerances are the constants at the top of `internal/domain/vote/engine_validation_test.go` |

## Structure

- `cmd/api/main.go`: config, wiring and every route (groups decide auth: a route outside a group with `JWTAuthMiddleware` is public). After migrating it repairs the events left in results without results (`repairResultsStage`, 658-AC-01).
- `cmd/migrate/`: the standalone migration runner (`-rollback`).
- `internal/domain/{event,participant,attachment,vote,notification}/`: entities and pure rules (stages, MBC, Q, G′, the assignment algorithm in `vote/voting_service.go`, the rules of a declared conflict of interest in `vote/conflict.go`, the quality levels and their thresholds in `vote/quality_level.go` (#779: the deploy sets them with `QUALITY_*_THRESHOLD`, read and validated in `internal/config`, and a configuration stores the thresholds it opened with), the proposal type recognized by content in `attachment/filetype.go`, INS-11). `vote/engine_validation_test.go` simulates whole events on the real engine (the audit's simulation, RES-10 to RES-13) and `vote/paper_reference_test.go` holds the hand-computed cases of the paper: an engine change that breaks the mechanism fails there (GAR-27).
- `internal/handlers/`: HTTP handlers per module, with their unit tests and the hand-written mocks (`mocks_*_test.go`).
- `internal/middleware/auth/`: JWT and the permission middlewares (`permissions.go`). The order is identifiers' format → event → permission → stage. On the participant's own operations `RequireWellFormedIDs` goes first (a missing or malformed event id answers `400 INVALID_EVENT_ID`, a participant id `400 BAD_REQUEST`, EVE-E21); then the event of the URL is checked before the permission: `RequireEventOwner` and `RequireVisibleEvent` (mounted before `RequireSelfParticipant`) answer a missing event, another's event in creation and a private event without access with the same `404 EVENT_NOT_FOUND` (EVE-E22). Who sees an event is decided in one place, `auth.EventVisibleTo`: a private event is visible to its author, admins, whoever brings its current code in the `X-Invitation-Code` header, and the accounts registered or with their verified email in its invitees (`SetEventAccessStore`, read from `postgres.InvitationRepository`, #156). `JWTAuthMiddleware` reads the account's `sessions_valid_from` on every request (`SetSessionStore`, GAR-20): a session issued before it answers 401.
- `internal/middleware/ratelimit/`: in-memory fixed-window limit per client (`gin.Context.ClientIP`, honoring only `TRUSTED_PROXIES`), one `Limiter` per operation: the email verification routes share one (ACC-E24); login, registration and password recovery have one each (ACC-E25 to ACC-E27).
- `internal/storage/postgres/`: repositories and their integration tests (`*_integration_test.go`).
- `internal/storage/migrations/`: numbered migrations, registered in order in `migrations.go`; `004_constraints_and_triggers.go` holds the triggers. A migration that deletes records with a stored file sets `UpRemovingFiles` instead of `Up` and returns their storage keys; the runner deletes the files after the commit and only logs the ones it cannot delete (029, DEC-10). That is why `cmd/api` opens the file storage before migrating.
- `internal/storage/`: file storage (S3 and local).
- `internal/email/`: SMTP service and the email templates.
- `e2e/`: end-to-end tests (build tag `e2e`) and `e2e/fakegoogle/`, the fake Google of the tests. `participantSignUp` verifies the email with the link read from Mailpit, and `registerIn` registers with the participant's session (#639). Every request goes through `send` in `e2e/client_test.go`, which makes it as the test's own client (`clientOf(t)`: a random `X-Forwarded-For`, which the test stack trusts), so the suite runs again against the same stack (`make -C services/api test-e2e E2E_UP=1` once `make test-e2e` brought it up).

## Canonical examples

| Kind | File |
|---|---|
| Endpoint with validation and error mapping | `internal/handlers/event_handler.go` (`CreateEvent`) |
| Transaction with a guarantee | `internal/storage/postgres/voting_setup_repository.go` (`OpenVoting`, GAR-07; `PublishResults`, GAR-17, with the event row under `FOR UPDATE` and the calculation passed in as a `ResultsCalculator`); `event_repository.go` (`RegisterParticipant` and `UpdateDetails`, with the event row under `FOR UPDATE` and the registered participants counted again there, GAR-12; the registration also checks the stage and the pause again there, and `PauseEvent` and `OpenVoting` take the same lock, GAR-25); `vote_repository.go` (ranking replacement with the event row under `FOR SHARE` and the stage checked again, GAR-23, then the assignment under `FOR UPDATE`, GAR-08, then the touched proposals in id order so their vote counters never deadlock, GAR-14; `DeclareConflict`, with the event row under `FOR SHARE`, a per-event advisory lock and the assignment under `FOR UPDATE`, GAR-29); `user_verification_repository.go` (an SMTP send inside the transaction that commits only if it was sent, GAR-21) |
| Rule in the database | `internal/storage/migrations/004_constraints_and_triggers.go` |
| Unit test of a handler | `internal/handlers/event_handler_test.go` |
| Integration test | `internal/storage/postgres/vote_triggers_integration_test.go` |
| End-to-end test | `e2e/main_path_test.go` |

## Recurring errors

One line per mistake that showed up twice (in verification, in CI or in review).

- A rule enforced both in Go and in a trigger (conflict of interest, assignment size: m minus the conflicts declared without a replacement, migration 037) must change in both places in the same change; a trigger violation reaches the client as a generic 500.
- Adding a method to a repository interface means adding it to the mock in `mocks_repository_test.go`, or the package stops compiling.
- An e2e request to the api goes through `do`, `doFrom` or `send` (`e2e/client_test.go`), never `httpClient` alone: there every test is a client of its own for the per-client limits on verifying the email, signing in, signing up and recovering (ACC-E24 to ACC-E27). A request without its `X-Forwarded-For` shares one client with the rest of the suite, and running the suite again within a minute fails its sign-ups with 429.
- An error response never carries `err.Error()` of an internal error (database, storage, email, token parsing, a library): log it with `"error", err` and answer the code and a fixed message (NFR-04). Only the validation detail of the request (Gin binding, domain `Validate`) goes in `details`.
