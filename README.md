<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/web/logo-horizontal-dark.png">
    <img src="assets/web/logo-horizontal-light.png" alt="Model Shelf" width="420">
  </picture>
</h1>

Self-hosted, read-only catalogue and browser for 3D-printing model libraries (STL and OBJ models, zip archives, render images, and videos) stored on a NAS or local disk.

<img width="1596" height="829" alt="Screenshot_20261219_091402" src="https://github.com/user-attachments/assets/2faddb58-d7af-4681-9ca3-c3ab1d5d3901" />

## Key principles

- **Strictly read-only on your model folders:** Model Shelf never modifies, renames, or deletes anything under your libraries or `MOUNT_BASE`. Only `DATA_PATH` (thumbnail cache) is writable.
- **No path exposure:** Files are addressed by database ID only; symlinks are never followed.
- **Browser-friendly 3D preview & downloads:** Lazy-loaded Three.js STL/OBJ preview (with a configurable size guard) for files in any folder, shown over the whole window, HTTP `Range` support, and streaming uncompressed `.zip` download of whole model folders.
- **Media preview:** The details page plays `.mp4`, `.m4v`, `.webm` and `.mov` videos next to the model's images (videos first, then the cover, then the other images). Videos stream with `Range` requests and are never thumbnailed. The frame button on an image makes it the model's cover; rescans keep that choice. The previous and next buttons, or the Left and Right arrow keys, step through the media. Click a picture, or the expand button, for a large view.
- **Model detection:** A folder that directly holds `.stl`, `.obj` or `.zip` files is a model; everything beneath it belongs to it. Generic subfolders (`Dragon/files/*.stl`) are promoted to their parent model: by exact name (`MODEL_SUBDIR_NAMES`) or, since 0.4.1, by name fragment (`MODEL_SUBDIR_CONTAINS`, e.g. `support` merges `model_x/model_x_pre_supported_stl` and `model_x/model_x_no_supports` into `model_x`). Both lists are in **Settings → Scanning**; changes apply at the next scan.
- **Folder browser:** The Files section opens on the model root and lists its files and subfolders; click a subfolder to open it, **Up** to go back. **Download current folder** zips the files in view, **Download all files** zips every model file. Zips and the list leave out images and videos, which appear in the preview box.
- **Phone-friendly filters:** On narrow screens the header and a one-line **Filters** summary stay at the top; tap it to open the folder, printed, tag and status filters in a slide-in panel. The back gesture closes it.
- **Collapsible folder tree:** In the filter sidebar, the chevron next to a folder shows or hides its subfolders; the name filters the list to that folder. The browser remembers which folders are open.
- **Move & rename recovery:** Missing folders are detected on scan, matched by file fingerprint, and can migrate their tags, printed history, and custom display names onto the renamed folder.

---

## Quick start (Docker Compose)

Works on Linux, Unraid Compose Manager, Synology Container Manager, and QNAP Container Station. Images are published for `linux/amd64` and `linux/arm64`.

1. Create a `.env` file next to `deploy/docker-compose.yml` (or pass `--env-file`):
   ```env
   DB_PASSWORD=<choose-a-strong-password>
   LIBRARIES_PATH=/path/to/your/prints
   PUID=99
   PGID=100
   WEB_PORT=8080
   # Only to pull images from a fork instead of ghcr.io/bakaat:
   # GHCR_OWNER=<your-lowercase-github-owner>
   ```
   To mount multiple folders, add more `:ro` entries under `/libraries/<name>` in [`deploy/docker-compose.yml`](deploy/docker-compose.yml).
2. Build locally and start the stack:
   ```bash
   docker compose -f deploy/docker-compose.yml up -d --build
   ```
   Local builds need BuildKit (the default builder since Docker 23); the legacy builder is not supported.
   *(To pull prebuilt images from `ghcr.io/bakaat` instead of building locally, run `docker compose -f deploy/docker-compose.yml pull && docker compose -f deploy/docker-compose.yml up -d`.)*
3. Open `http://<host>:8080` and walk through the **Setup Wizard** to choose which mounted folders to index as libraries.

---

## Unraid

### Option A — Community Applications–style templates

Templates are in [`deploy/unraid/`](deploy/unraid/):

1. Create a custom Docker bridge network (for example `modelshelf`):
   ```bash
   docker network create modelshelf
   ```
2. Start a `postgres:19-alpine` container on network `modelshelf` with `POSTGRES_DB=modelshelf`, `POSTGRES_USER=modelshelf`, and a strong `POSTGRES_PASSWORD`. Map its data path to `/var/lib/postgresql` (not `/var/lib/postgresql/data`), for example `/mnt/cache/appdata/modelshelf/postgres`.
3. Import [`deploy/unraid/modelshelf-api.xml`](deploy/unraid/modelshelf-api.xml) and [`deploy/unraid/modelshelf-web.xml`](deploy/unraid/modelshelf-web.xml).
4. Map `/data` (`rw`) to `/mnt/user/appdata/modelshelf/data` and one or more shares (`ro`) under `/libraries/<name>`.
5. Open the WebUI (`http://<unraid-ip>:8080`) and complete the setup wizard.

### Option B — Unraid Compose Manager

Copy [`deploy/docker-compose.yml`](deploy/docker-compose.yml) into a new Compose stack, set `.env`, adjust `/mnt/user/...:/libraries/...:ro`, and click **Compose Up**.

---

## Single-container NAS UIs (Synology, QNAP, Portainer)

1. Create a user-defined bridge network named `modelshelf`.
2. Start **`postgres:19-alpine`** on `modelshelf` with a persistent data volume at `/var/lib/postgresql` and `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`.
3. Start **`ghcr.io/bakaat/modelshelf-api:latest`** on `modelshelf` with `/data` (read-write) and read-only share mounts under `/libraries/<name>`, plus the bootstrap env vars below.
4. Start **`ghcr.io/bakaat/modelshelf-web:latest`** on `modelshelf`, publishing port `8080` and setting `API_UPSTREAM=http://modelshelf-api:8080`.

### Environment variables

#### `modelshelf-api` — Bootstrap (env only; read-only in Settings)

| Variable | Default | Notes |
|---|---|---|
| `DB_HOST` | `postgres` | Postgres host |
| `DB_PORT` | `5432` | Postgres port |
| `DB_NAME` | `modelshelf` | Database name |
| `DB_USER` | `modelshelf` | Database user |
| `DB_PASSWORD` | *(empty)* | Database password (never returned by API or UI) |
| `DB_SSLMODE` | `disable` | Postgres SSL mode |
| `DATABASE_URL` | *(empty)* | Overrides all `DB_*` vars when set |
| `MOUNT_BASE` | `/libraries` | Mount read-only shares below this directory |
| `DATA_PATH` | `/data` | Writable directory for thumbnail cache |
| `PUID` / `PGID` / `UMASK` | `99` / `100` / `022` | Owner/umask of `DATA_PATH` only |
| `LISTEN_ADDR` | `:8080` | HTTP listen address |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

#### `modelshelf-api` — App settings (UI-editable; setting env var locks field)

| Variable | Default | Notes |
|---|---|---|
| `SCAN_INTERVAL` | `1h` | Go duration; `0` disables periodic scans |
| `SCAN_ON_START` | `true` | Run a scan at startup once setup is completed |
| `SCAN_WORKERS` | `2` | Thumbnail generation concurrency (`1`–`16`) |
| `PREVIEW_MAX_MB` | `150` | Max STL/OBJ size in MB for browser 3D preview |
| `MODEL_SUBDIR_NAMES` | `files,stl,stls,obj,parts,supported,unsupported,presupported,models` | Generic subfolders promoted to parent model |
| `MODEL_SUBDIR_CONTAINS` | *(empty)* | Comma-separated text; subfolders whose name contains any of it (ignoring case) are also promoted to parent model. Matches anywhere in a name, model folders included: `stl` also matches `Castle` |
| `CORS_ORIGINS` | *(empty)* | Comma-separated allowed origins (NPM mode only) |
| `ALLOW_SIGNUP` | `false` | `true` lets visitors create a standard account from the login popup |

#### `modelshelf-web`

| Variable | Default | Notes |
|---|---|---|
| `API_UPSTREAM` | `http://modelshelf-api:8080` | Internal API proxy target (Docker mode). Clear when using `API_URL`. |
| `API_URL` | *(empty)* | Public API URL (NPM mode). When set, the browser calls the API directly. |

---

## Choosing libraries

Mount one or more host/NAS directories read-only anywhere under `MOUNT_BASE` (`/libraries`), then open **Setup** (first run) or **Settings → Libraries** to pick which folders to index. Settings shows the size of each library and of the whole collection, as of the last scan, without missing models. Libraries cannot overlap. Removing a library hides its models while preserving tags, printed records, and custom names; **Remove and delete data** permanently removes those database records after confirming exact counts (disk files are never touched).

---

## Accounts

Model Shelf has user accounts: a username (1–32 letters and digits, not case-sensitive), an optional name and a 4-digit PIN. Sessions last a year.

| Who | Can |
|---|---|
| Not logged in | Browse, search, filter, view, download, see the missing list |
| Standard | Also mark/unmark models printed (their own record), add/remove tags, edit their own name, username and PIN (click your username in the header) |
| Admin | Also rename models, set covers, review missing models, Rescan, Settings (libraries, access, server address), manage users, switch sign-up on or off |

The **owner** is the admin created during setup. The owner cannot be demoted or deleted, and nobody can delete their own account.

**These are guard rails, not security.** A PIN has four digits and there is no lockout or rate limit. Keep Model Shelf on a trusted network.

**First run:** the last setup step creates the owner. **Upgrading from 0.3:** the wizard opens prefilled and asks for the owner account; libraries, tags and prints are kept (the old `Local` user becomes the owner).

**Sign-up:** off by default. Turn on **Allow sign-up from the login popup** in **Settings → Users**, or set `ALLOW_SIGNUP=true` (which locks the switch). Visitors then see **Create account** in the login popup and get standard accounts.

---

## Network modes: Docker mode vs. Nginx Proxy Manager (NPM) mode

- **Docker mode (default):** `modelshelf-web` serves the SPA and proxies `/api/` to `API_UPSTREAM` (`http://modelshelf-api:8080`) on the same origin with buffering disabled for large downloads. Leave `API_URL` and `CORS_ORIGINS` empty.
- **NPM mode (separate hosts):** Put `modelshelf-web` and `modelshelf-api` behind two proxy hosts (for example `https://models.example.com` and `https://models-api.example.com`):
  1. On `modelshelf-web`, set `API_URL=https://models-api.example.com` and `API_UPSTREAM=` (empty).
     NPM must reach `modelshelf-api`: either attach it to NPM's Docker network, or publish its port (for example `ports: ["8081:8080"]` in compose, or the **API Port** field in the Unraid template) and point the proxy host at `http://<host>:8081`. Publish the api only on a trusted LAN.
  2. Until setup completes (and `CORS_ORIGINS` is empty), the API allows any origin so the setup wizard can connect from the browser.
  3. On step 4 (**Access**) of the setup wizard, your current web origin (`https://models.example.com`) is pre-filled in **Allowed CORS origins**. Once saved, only listed origins can write to the API.
  4. The session cookie is `SameSite=Lax`, so the web and api hostnames must be **same-site** (for example `shelf.home.lan` and `api.home.lan`, not unrelated domains), and the allowed origins must include the web origin (**Settings → Access** or `CORS_ORIGINS`, either works). Otherwise login appears to succeed but the next request is logged out.
  5. If `API_URL` is not set and `/api/` is not proxied, the browser prompts once for the API server address and stores it in `localStorage`.

---

## Troubleshooting

- **"Can't reach the database":** Verify `postgres` is healthy, attached to the same Docker network as `modelshelf-api`, and `DB_HOST` / `DB_PORT` / `DB_NAME` / `DB_USER` / `DB_PASSWORD` (or `DATABASE_URL`) match. The UI retries automatically every 5 seconds.
- **"Library unreachable":** The mounted share is missing, unreadable, or completely empty (common when an NFS/SMB share unmounts). Model Shelf marks the library unreachable and **does not** mark its models missing until the share returns.
- **Permission denied in `/data`:** Ensure `PUID` and `PGID` match the owner of your host appdata directory (on Unraid: `99` / `100`). Never set `MOUNT_BASE` inside `DATA_PATH`.
- **Writes blocked (`403 Origin not allowed`) in NPM mode:** Add the exact web origin (`https://models.example.com`, no trailing slash) to `CORS_ORIGINS` (or update it in Settings → Access).
- **Forgot the owner PIN:** Run `modelshelf reset-pin` inside the api container. It resets the owner's PIN (add `--user <username>` for someone else; omit the PIN to be prompted twice). Existing sessions stay logged in.
  - Docker Compose, from `deploy/`: `docker compose exec modelshelf-api modelshelf reset-pin 1234`
  - Unraid: click the `modelshelf-api` container icon, choose **Console**, run `modelshelf reset-pin 1234`; or from the Unraid terminal: `docker exec -it modelshelf-api modelshelf reset-pin 1234`

---

## Development

Requires Go 1.27+, Node 26+ and Docker (for the test database).

```bash
# Test database, same image as CI (database tests are skipped without TEST_DATABASE_URL;
# make sets it to this container by default)
docker run -d --name modelshelf-testdb -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=modelshelf -e POSTGRES_PASSWORD=modelshelf -e POSTGRES_DB=modelshelf_test \
  postgres:19-alpine
cd web && npm ci && cd ..
make tools   # gosec and govulncheck, at the versions CI uses

# Run all checks (version check, gofmt, go vet, gosec, govulncheck, tsc, eslint,
# npm audit, Go tests, Vitest)
make gates

# Build production web bundle
cd web && npm run build
```

## Releasing

Merging to `main` releases a version when the top `CHANGELOG.md` entry has a date and its tag `vX.Y.Z` (Semantic Versioning) does not exist yet. `web/package.json` must carry the same number; `make gates` checks that they match.

1. In the pull request, bump `web/package.json` and write the top entry as `## [X.Y.Z] — YYYY-MM-DD`.
2. Merge it. CI runs the gates, publishes `ghcr.io/bakaat/modelshelf-{api,web}` as `X.Y.Z`, `X.Y` and `latest` (a pre-release such as `X.Y.Z-rc.1` gets only its full version), then creates the tag and the GitHub Release with the CHANGELOG entry as its description.

To merge without releasing, write the entry as `## [X.Y.Z] — Unreleased`. When it is time to release, `make release-prep` puts today's date on it and commits `CHANGELOG.md`; get that commit onto `main`.

If a run fails before the last step, there is no tag to clean up: re-run the failed jobs, or merge a fix. If only the last step fails, the images are already out: re-run it, or create the release `vX.Y.Z` on that commit by hand. A tag or release created by hand publishes no images.

Start the next entry as `## [X.Y+1.0] — Unreleased` and bump `web/package.json` to match (`cd web && npm version X.Y+1.0 --no-git-tag-version`).

## License

[MIT](LICENSE). Third-party libraries keep their own licenses (MIT and BSD-3-Clause).
