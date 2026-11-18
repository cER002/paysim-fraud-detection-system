# Setup

## Stack

| Part | Technology | Version |
| --- | --- | --- |
| Database | PostgreSQL | 18.x.x (postgres:18-alpine) |
| Backend | Golang | 1.27.x (golang:1.27-alpine) |
| Frontend | React + shadcn/ui + Vite | ^19.3.1 + ^4.23.0 + ^8 |
| ML | Python + Scikit-learn + ONNX | >=3.11.0 + >=1.9.1 + >=1.23.2 |
| Containerization | Docker | 29.9.3, build 5457199aa5 |
| Orchestration | Docker Compose | 5.7.0 |
| Caching | Redis (currently deferred) | 8.x.x (redis:8-alpine) |

## Requirements

- Docker, Docker Compose
- Node.js (dev only)
- The PaySim dataset CSV located at `data/raw/PS_log.csv`

## Running

### Development

```bash
cp .env.example .env # set POSTGRES_USER, PASSWORD, DB
```

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up
```

- Backend port: localhost:8080
- Database port: localhost:5432
- Redis port: localhost:6379

Frontend dev server on host:

```bash
cd frontend && npm run dev
```

To stop the container(s)

```bash
docker compose down
```

To stop and remove all presistent container data

```bash
docker compose down -v
```

### Production

> [!NOTE]
> production version not ready

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up --build
```

- Frontend URL: TODO (not ready yet)
