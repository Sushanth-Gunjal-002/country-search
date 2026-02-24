# Golang Country Search API

REST API that returns country information by leveraging the [REST Countries API](https://restcountries.com/), with a custom in-memory cache and high unit-test coverage.

## Run

```bash
go run ./cmd/server
```

Server listens on `:8000` by default.

Environment variables:
- `PORT` (default: `8000`)

## API

### `GET /api/countries/search?name=<country>`

Example:

```bash
curl -s "http://localhost:8000/api/countries/search?name=India"
```

Response:

```json
{
  "name": "India",
  "capital": "New Delhi",
  "currency": "₹",
  "population": 1380004385
}
```

### Health

```bash
curl -s "http://localhost:8000/healthz"
```

## Test

```bash
go test ./... -race
go test ./... -cover
```

