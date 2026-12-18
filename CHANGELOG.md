# Changelog

All notable changes to Model Shelf are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.2.1] — Unreleased

Maintenance release: no changes to features or the database.

### Added

- GitHub Releases from tags. Pushing `vX.Y.Z` checks the tag against
  `web/package.json` and a dated CHANGELOG entry, publishes the images, and
  creates the release with the CHANGELOG entry as its notes. See
  "Releasing" in the README.
- `scripts/check-version.sh`, run by `make gates`: `web/package.json` must
  match the top CHANGELOG entry.
- `make tools` installs gosec and govulncheck at the versions CI uses.
- Dependabot opens weekly grouped update PRs for GitHub Actions, npm, Go
  modules, Dockerfiles and compose images.

### Changed

- Go 1.27 everywhere. `go.mod` pins the 1.27.5 toolchain, and CI reads it
  from there.
- Images: alpine 3.25 (api), Node 26 LTS for the web build, nginx 1.30
  (web).
- Every web dependency is on its current major: vite 8, vitest 5, eslint 10,
  TypeScript 6.0 (7 waits for typescript-eslint support), three 0.187,
  jsdom 31, React Testing Library and jest-dom 8. Code flagged by the React
  Compiler lint rules was reworked to avoid syncing state in effects.
- CI publishes images only after the gates and the image builds pass;
  `images.yml` is folded into `ci.yml`. Image builds share a build cache.
- Every GitHub Action is on its latest major and pinned by commit SHA.
- Development: the test database runs as a `postgres:19-alpine` container,
  the same image CI uses. Agent instructions live in `AGENTS.md`, which
  `CLAUDE.md` and `GEMINI.md` import.

### Removed

- `.devbox.toml` is no longer tracked (personal manifest).

### Security

- `make gates` runs `npm audit --omit=dev`. Go dependencies were already
  checked by govulncheck.
- Updating to vitest 5 clears the dev-only audit findings in vitest 3: the
  tinypool prototype-pollution RCE gadget and the @vitest/mocker path
  traversal.

## [0.2.0] — Unreleased

### Added

- **Video playback in the preview box.** `.mp4`, `.m4v`, `.webm` and `.mov`
  files are a new `video` file kind. They are served inline with `video/*`
  content types and `Range` support, so seeking works without downloading the
  whole file. The details page lists videos first, then images, each in
  natural path order (`img2` before `img10`). It opens on the cover image.
  Videos load metadata only until played. A video the browser can't decode
  shows a message and a Download link.
- **Variants in the Files section.** Each first-level subfolder of a model
  (for example `supported/`, `unsupported/` or `option 2/`) is listed as its
  own variant, with a file count and total size. Files in the model root come
  first, with no heading. If only one group is left, the list looks as it did
  in v0.1.

### Changed

- The Files section leaves out images and videos, which are shown in the
  preview box. `Files (N)` counts the listed files only. The size line and
  **Download all (.zip)** still cover every file.
- Database migration `0002` widens the file-kind check to include `video`
  and re-classifies existing video files. A v0.1 database picks them up on
  upgrade, without a rescan.
- PostgreSQL 19 replaces 16 in compose, the Unraid instructions and CI. The
  compose volume now mounts `/var/lib/postgresql`: Postgres 18+ images keep
  data in a per-major subfolder.

### Upgrading from 0.1

- Postgres data directories don't carry across major versions. To keep an
  existing v0.1 database, back it up with `pg_dump`, start the new
  `postgres:19-alpine` container on the new volume path, and restore the
  backup. Alternatively, keep running your current Postgres 16 container;
  nothing in the schema needs 19.
- Videos are never thumbnailed and never become the cover. A folder holding
  only videos is still not a model.

## [0.1.0] — 2026-12-16

First release: a self-hosted catalogue and browser for 3D-printing model
libraries on a NAS or local disk.

### Added

- **Read-only libraries.** Mount shares read-only under `MOUNT_BASE` and pick
  them as libraries in the setup wizard or in **Settings → Libraries**.
  Libraries can't overlap. Model Shelf never writes, renames or deletes
  anything in them. Only `DATA_PATH` (the thumbnail cache) is writable.
- **Model detection.** A folder holding `.stl`, `.obj` or `.zip` files is a
  model. Generic subfolders (`files`, `stl`, `parts`, `supported`, …,
  configurable via `MODEL_SUBDIR_NAMES`) belong to the parent model.
  Junk files and symlinks are ignored.
- **Scanning.** Periodic and on-start scans (`SCAN_INTERVAL`,
  `SCAN_ON_START`), plus manual scans with a progress bar. Unchanged models
  are skipped incrementally. Scans hold a single Postgres advisory lock.
  A library whose share is unreachable or empty is marked unreachable
  instead of having its models marked missing.
- **Thumbnails** for image files, generated by a bounded worker pool
  (`SCAN_WORKERS`) with memory limits. The cover image is chosen
  automatically.
- **Model list.** Grid and table views, search, sorting, and filters by
  folder, tag, printed state and status (present or missing).
- **Model details.** Image gallery, file list with per-file download, a
  streaming uncompressed `.zip` **Download all**, display-name rename, tags
  and per-user printed history.
- **3D preview.** A lazy-loaded Three.js STL/OBJ viewer with a size guard
  (`PREVIEW_MAX_MB`). It releases its WebGL context on close.
- **Missing models review.** Folders that disappear are marked missing.
  Moved or renamed folders are matched by file fingerprint, and tags, printed
  history and display names can be migrated onto the new folder.
- **Settings.** Scanning and Access sections. Any app setting set by
  environment variable is locked in the UI. `DB_PASSWORD` is never returned.
- **Deployment.** `linux/amd64` and `linux/arm64` api and web images on
  `ghcr.io/bakaat`, Docker Compose, Unraid templates, and instructions for
  single-container NAS UIs. Two network modes: Docker mode (the web container
  proxies `/api/`) and Nginx Proxy Manager mode (separate hosts with
  `API_URL` and `CORS_ORIGINS`).

### Security

- Files are addressed by database id only. No endpoint takes a filesystem
  path, except the folder picker, which is confined to `MOUNT_BASE`.
  Symlinks are never followed.
- File responses set `Content-Type` from the extension only, plus
  `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`.
  Active formats (HTML, SVG, JS) are always downloaded, never rendered.
- Once `CORS_ORIGINS` is set, cross-origin writes from unlisted origins are
  refused, including while the database is down. Refusals carry CORS headers
  so the UI can explain them.
- `DB_PASSWORD` is redacted from connection errors.

[0.2.1]: https://github.com/bakaat/ModelShelf/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/bakaat/ModelShelf/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/bakaat/ModelShelf/releases/tag/v0.1.0
