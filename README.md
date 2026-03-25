# UniFi AdGuard Sync

Syncs active clients from a UniFi controller (UDR / UDM / UDM-Pro) into AdGuard Home so per-client DNS filtering rules stay up to date automatically.

![Architecture](architecture.svg)

Clients are identified by IP address. The sync only ever **adds or updates** — it never deletes AdGuard clients. Clients with no name or no IP are skipped.

## Configuration

All configuration is via environment variables (or a `.env` file in the working directory).

| Variable | Required | Description |
|---|---|---|
| `UNIFI_HOST` | ✓ | Controller URL, e.g. `https://192.168.1.1` |
| `UNIFI_USERNAME` | ✓ | Controller username |
| `UNIFI_PASSWORD` | ✓ | Controller password |
| `UNIFI_TOTP_SECRET` | | Base32 TOTP secret (if 2FA is enabled) |
| `UNIFI_SITE` | | Site name — defaults to `default` |
| `ADGUARD_HOST` | ✓ | AdGuard Home URL, e.g. `http://192.168.1.2:3000` |
| `ADGUARD_USERNAME` | ✓ | AdGuard Home username |
| `ADGUARD_PASSWORD` | ✓ | AdGuard Home password |

Copy `.env.example` to `.env` and fill in your values.

## Usage

```
./unifi-adguard-sync [flags]

  -debug   Set log level to debug — prints every client from both services before syncing
  -reset   Delete all existing AdGuard clients before syncing (clean slate)
```

## Docker + Ofelia

The image is published to GHCR on every push to `main` and on version tags.

Schedule with [Ofelia](https://github.com/mcuadros/ofelia):

```yaml
services:
  ofelia:
    image: mcuadros/ofelia:latest
    depends_on:
      - unifi-adguard-sync
    command: daemon --docker
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro

  unifi-adguard-sync:
    image: ghcr.io/rajkumaar23/unifi-adguard-sync:latest
    entrypoint: ["/bin/sh", "-c", "sleep infinity"]
    env_file: .env
    labels:
      ofelia.enabled: "true"
      ofelia.job-exec.sync.schedule: "@every 5m"
      ofelia.job-exec.sync.command: "/unifi-adguard-sync"
```
