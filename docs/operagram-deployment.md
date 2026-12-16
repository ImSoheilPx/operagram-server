# Ubuntu 22.04 deployment

The production server runs at `5.159.54.54`. DNS A records for the following names must point there:

- `https://operagram.nightwolf.shop`: public links, server discovery and secure WebSocket transport.
- `https://operaweb.nightwolf.shop`: the web client.
- `https://sopera.pxcommunity.ir`: the admin panel.

Native clients use the encrypted MTProto transport on TCP port 2398. Public HTTP services use HTTPS. TURN and SFU use their encrypted media protocols on UDP 12399, 12400 and 12500–12999. Live ingest uses `rtmps://operagram.nightwolf.shop:2443/live`; its internal plaintext listener binds only to loopback.

## First installation

1. Install `git`, `curl`, `nginx`, `certbot`, `python3-certbot-nginx` and `ffmpeg`. Install PostgreSQL 17 from the signed official PostgreSQL APT repository; Ubuntu 22.04's default PostgreSQL 14 is too old for the migrations.
2. Create the `operagram` system user and an `operagram` PostgreSQL database owned by a dedicated `operagram` database role. Keep PostgreSQL on loopback. Create the `pg_trgm` extension while acting as the application role (`SET ROLE operagram; CREATE EXTENSION pg_trgm;`), so the application owns it and can apply the dump metadata. As the database administrator, run `GRANT SET ON PARAMETER session_replication_role TO operagram;` for migration imports. The application role does not need superuser access. Ensure the PostgreSQL 17 cluster listens on the port in the private DSN; stop any unused default cluster first.
3. Copy `deploy/operagram.env.example` to `/etc/operagram/operagram.env`. Replace every placeholder with private values. The phone-code provider is temporarily `development`; keep its fixed login code private. Never commit the filled file.
4. Put the matching private RSA key in `/opt/operagram/data/server_rsa.pem`, readable only by the `operagram` service user. The public half is pinned in the clients. Do not regenerate this key after releasing the clients.
5. Install `deploy/nginx-operagram.conf` under `/etc/nginx/sites-available/operagram`, enable that site, and run `nginx -t`.
6. Issue TLS certificates with `certbot --nginx --redirect -d operagram.nightwolf.shop -d operaweb.nightwolf.shop -d sopera.pxcommunity.ir`. Check the automatic renewal timer.
7. Run `sudo bash deploy/install-release.sh v0.1.0` after GitHub Actions has published the release. The installer verifies the release checksum and clones the matching tag from this repository for source inspection.

Set up the Nginx stream TLS listener on port 2443 to proxy RTMP to `127.0.0.1:2400`, using the certificate issued for the public domains. Keep PostgreSQL, the admin API, admin UI, Bot API and public-link backend on loopback.

## Operations

```bash
sudo systemctl status operagram
sudo journalctl -u operagram -n 100
sudo systemctl restart operagram
sudo certbot renew --dry-run
```

Private runtime configuration is `/opt/operagram/.env`. Back up it, `data/server_rsa.pem`, media under `data/blobs/`, and PostgreSQL. Repository configuration contains no passwords or private keys.

The production service runs the GitHub Actions binaries. Upgrade with `sudo bash /opt/operagram/source/deploy/install-release.sh vX.Y.Z`; the installer retains existing configuration, keys and data. Source-based rebuilding from the admin panel is disabled for this release installation.
