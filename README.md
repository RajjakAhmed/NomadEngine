# Nomad Engine
A self-hosted Go/PostgreSQL workflow studio: plan a task, review the AI-generated steps, approve execution, and inspect persisted results and attempts.

## Quick start (local MVP)
Requires Docker with Compose. Use a **fresh PostgreSQL database**. Do not point this version at an existing prototype database without a backup and schema review.

1. Copy `.env.example` to `.env`.
2. Generate two independent secrets (for example, run `openssl rand -hex 32` twice) and fill in `POSTGRES_PASSWORD` and `NOMAD_TOKEN`. The password must be URL-safe hex. Never commit these secrets.
3. Optionally set `GEMINI_API_KEY` for AI-generated plans, summaries and email drafts; set `BRAVE_SEARCH_API_KEY` for real web search.
4. Run `docker compose up --build`.
5. Open http://127.0.0.1:8080 and enter your Nomad access token.

Try the offline example, review the plan, and click **Approve & execute**. Without Gemini, summarization is a labeled excerpt and email drafting uses a labeled template, not AI. Offline planning supports `Summarize: text`, `Draft email: context`, a public HTTPS URL, and `Search: query` when a Brave key is configured. No email is actually sent.

## Architecture
Go / Gin HTTP API → validated planner → PostgreSQL transaction (workflow + steps) → bounded executor → tools → persisted outputs and execution attempts. The dashboard is embedded in the Go binary. SQL migrations are applied at startup. The process claims jobs atomically, executes up to four at a time, times out jobs, and marks interrupted jobs failed on restart instead of silently repeating side effects. This is a single-instance, single-user MVP, not a distributed queue.

## API
All /api endpoints require `Authorization: Bearer <NOMAD_TOKEN>`. The unauthenticated `GET /health` checks database connectivity.

- `POST /api/workflows` — create pending workflow using a goal or explicit steps
- `POST /api/autonomous` — alias for plan creation (approval is still required)
- `GET /api/workflows` — list latest 100 workflows
- `GET /api/workflows/:id` — workflow, ordered steps, outputs and attempts
- `POST /api/workflows/:id/execute` — atomically approve/start pending workflow
- `POST /api/workflows/:id/cancel` — request cancellation of a running workflow
- `GET /api/tools` — registered tools and required inputs

Example manual plan:
```json
{"goal":"Create an outreach email","steps":[{"action":"summarize_text","input":{"text":"Our team builds workflow automation."}},{"action":"generate_email","input":{"context":"$step.1.summary"}}]}
```
Output references must point to an earlier step and supported output field. CSV takes a JSON array of rows and is saved as workflow output, not as a shared server file.

## Development
Use Go 1.25 and PostgreSQL 16. Set `DATABASE_URL` and `NOMAD_TOKEN` in your shell; optionally set `NOMAD_ADDRESS` (default loopback port 8080), Gemini or Brave keys. Run `go run -mod=mod ./cmd/server`.
Tests: `go test -mod=mod ./...`. Set `TEST_DATABASE_URL` to an **isolated disposable test database** to enable the end-to-end integration test. CI runs unit/integration tests, race detection, vet and build. Never use your production database for tests.

## Security and limitations
The default installation binds only to localhost and uses a shared bearer token. Do not expose it directly to the internet; configure HTTPS, network egress policy, a reverse proxy with request rate limits and proper account/tenant authorization before a public or multi-user deployment. Fetching requires public HTTPS/IPv4, validates resolved IPs and redirects, and bounds response size. This is defense in depth, not an independent SSRF audit; restricted deployment egress remains important. Only read-only network tools, drafting and file export are provided. Provider credentials and raw model responses are not deliberately logged. User goals, outputs and tool errors are retained in PostgreSQL; backups/data retention are the operator's responsibility. External provider availability, quotas and charges are the operator's responsibility.

The old prototype endpoints are replaced by the authenticated /api version. Old local databases are not automatically converted; workflow memory is now persisted as per-step outputs. Running jobs are not automatically replayed after restart. The dashboard polls for changes. Full-text search over history, account ownership, distributed workers, OAuth and scheduled workflows are future work.
