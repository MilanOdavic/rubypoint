
## How to run

```bash
go run ./cmd/server
```

The service will star on port 8080 by default. You can configure it using environment variabels

## Environment variable

- `PORT` - server port (default: 8080)
- `DATABASE_PATH` - SQLite database file path (default: ./data.db)
- `AUTH_TOKEN` - bearer token for authentication (default: dev-token)


## how to test

```bash
go test ./...
```

## API Endpoints
  - `GET /healthz`
  - `POST /debug/reset`
  - `GET /debug/stats`
  - `GET /v1/parts`
  - `GET /v1/parts/{id}`
  - `PATCH /v1/parts/{id}/status`

## Implementation details

### Architecture

- `cmd/server/` - application entry point
- `internal/httpapi/` - HTTP handlers and middleware
- `internal/store/` - db layer

### Key features

1. **CRUD operations**: Basic CRUD operations
2. **status update**: written using db transactions
3. **Simple Auth**: static bearer token is used; production would use JWT/OAuth
4. **Logging**: JSON logs for each request


### next steps 

- add OpenAPI/Swagger documentation
- implement optional items (currently only second "Idempotency" is implemented)

