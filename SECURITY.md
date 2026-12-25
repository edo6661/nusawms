# Security Policy

## Supported Versions

NusaWMS is a portfolio demonstration project. Only the latest commit on `main` is maintained.

| Version / Branch | Supported |
| :--- | :--- |
| `main` (latest) | Yes |
| Older commits | No |

## Reporting a Vulnerability

If you discover a security issue in this repository, please **do not** open a public GitHub issue with exploit details.

Instead, report it privately via GitHub Security Advisories (**Security -> Advisories -> Report a vulnerability**) on this repository. Include:
- A clear description of the issue and affected component (`backend/`, `frontend/`, `deploy/`).
- Steps to reproduce or a minimal proof-of-concept.
- Potential impact.

## Security Design Notes (Demo Scope)

- **Zero-Friction Public Demo:** NusaWMS intentionally exposes a single-warehouse (`WH-JKT`) demo without authentication (`demo-operator`) for instant interactive evaluation. Do not deploy this demo configuration with sensitive or real-world inventory data.
- **Public-Demo Abuse Guards:** High-concurrency chaos endpoints (`POST /api/v1/chaos/battle-test`, `POST /api/v1/chaos/dlq/poison-pill`) enforce a 10-second in-memory cooldown (`429 COOLDOWN_ACTIVE`), and simulated courier fault modes auto-revert to `HEALTHY` after 2 minutes.
- **Production Hardening:** Production deployments bind only to loopback (`127.0.0.1`) or a private Tailscale interface behind a reverse proxy, keep Postgres and RabbitMQ unexposed, and require hex secrets in `.env.prod` (`chmod 600`).
