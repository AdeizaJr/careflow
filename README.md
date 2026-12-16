# CareFlow

Mobile-responsive, multi-tenant SaaS web application for hospital & clinic operations and patient care.

## Overview

- **Multi-Tenant Architecture:** One global patient login across participating hospitals and clinics, with strictly **hospital-scoped medical records** enforced at both the API (RBAC) and PostgreSQL Row-Level Security (`FORCE ROW LEVEL SECURITY`) layers.
- **Role-Based Workspaces:** Dedicated views and least-privilege permissions for **Platform Admins**, **Hospital Admins**, **Receptionists**, **Nurses**, **Doctors**, **Lab Technicians**, **Pharmacists**, and **Patients**.
- **Core v1 Workflows:**
  - Hospital & department setup, staff role management, and immutable append-only PHI audit logs (with filtering & CSV export)
  - Walk-in & portal patient registration with MRN generation, allergy alerts, and global profile linking
  - Weekly doctor schedules, timezone-aware slot availability, online booking, daily check-in queue, and DB-enforced double-booking prevention
  - Nurse triage vitals, doctor SOAP clinical notes, database-locked signing, append-only addenda, and structured prescriptions
  - Priority-sorted laboratory queues, multi-parameter structured results (`normal` / `abnormal` / `critical`), and explicit release-to-patient privacy controls
  - Auto-generated internal hospital pharmacy orders on encounter sign, prominent allergy safety banners, item-level dispensing, and counseling notes

## Tech Stack

- **Backend:** Go (`chi` + `pgx/v5`), Argon2id password hashing, opaque `HttpOnly` cookie sessions, CSRF protection, rate limiting, and PHI-free structured JSON logs
- **Database:** PostgreSQL 16+ with `FORCE ROW LEVEL SECURITY`, separated migration owner (`hospital_owner`) and restricted runtime role (`app_user`, `NOBYPASSRLS`)
- **Frontend:** React + TypeScript + Vite + Tailwind CSS + TanStack Query with lazy route-level code splitting

## Project Structure

```text
careflow/
├── backend/              # Go API, embedded SQL migrations, RBAC/RLS tests, and production Dockerfile
├── frontend/             # Mobile-responsive React SPA (Staff Workspace + Patient Portal) + Nginx Dockerfile
├── docker-compose.yml    # Local PostgreSQL 16 setup
└── .env.example          # Environment variable template
```

## Local Development

```bash
# 1. Start PostgreSQL 16 (Docker Compose) OR run the local Postgres setup script
docker compose up -d
# (Alternative for local system Postgres: ./backend/scripts/setup-local-db.sh)

# 2. Apply embedded SQL migrations & seed demo accounts (development only)
cd backend && go run ./cmd/seed

# 3. Start Go API (terminal 1)
cd backend && go run ./cmd/api --auto-migrate

# 4. Start mobile-accessible frontend dev server (terminal 2)
cd frontend && npm run dev
```

## Verification & Testing

```bash
# Backend unit, RBAC, CSRF, security-header, and rate-limiter tests
cd backend && go vet ./... && go test -v ./...

# Live PostgreSQL cross-tenant RLS isolation & full 7-role E2E RBAC workflow (run as restricted app_user)
cd backend && TEST_DATABASE_URL="postgres://app_user:hospital_dev_app_pw@localhost:5432/hospital_app?sslmode=disable" \
  go test -v ./internal/database ./internal/httpapi

# Frontend TypeScript check & production build
cd frontend && npm run build
```

## Production Deployment

Production multi-stage containers are provided in `backend/Dockerfile` and `frontend/Dockerfile` (non-root, health-checked, with Nginx gzip compression, strict CSP, and immutable asset caching).

Required production environment variables:
- `ENV=production`
- `COOKIE_SECURE=true` (enforced by config loader in production)
- `APP_ORIGIN=https://your-domain.example`
- `DATABASE_URL` connected as restricted `app_user` (`NOBYPASSRLS`) with `sslmode=require`
- Run schema migrations separately via `./api --migrate` with `MIGRATION_DATABASE_URL` (`hospital_owner`).
