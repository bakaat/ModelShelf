# Changelog

All notable changes to Model Shelf are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.7.0] — 2026-12-22

### Added

- **Buttons and a large view in the gallery.** On a model's details page,
  previous and next buttons sit on the picture, next to the arrow keys that
  already worked. Click a picture, or the expand button in its corner, to see
  it over the whole window; videos open with the expand button. The same
  buttons and keys work there. The ✕, Escape or the browser's Back close it,
  and the gallery stays on the last item you viewed.
- **Library sizes in Settings.** Each library shows the size of its models
  next to their number, and a line above the list adds up the whole
  collection. Sizes come from the last scan. Missing models and removed
  libraries are left out.

### Changed

- **3D preview opens over the whole window** instead of replacing the
  gallery.

### Fixed

- **3D preview for files in subfolders.** Preview was offered only for files
  directly in the model's folder. It now works in every folder.

## [0.6.0] — 2026-12-21

### Added

- **Bulk actions on Missing models.** Admins can tick several missing models
  (or **Select all**) and apply one action to all of them: **Accept renames**
  moves each ticked model with a suggestion onto its suggested model,
  **Dismiss suggestions** marks those suggestions as not the same model, and
  **Remove records** deletes every ticked record after one confirm. An action
  skips ticked models it does not fit; they stay ticked. Models are handled
  one at a time; any that fail stay ticked and the page shows how many failed.
  The buttons on each card work as before.

## [0.5.2] — 2026-12-20

### Added

- **Collapsible folders in the sidebar.** A folder with subfolders has a
  chevron next to its name. Click the chevron to show or hide its
  subfolders; click the name to show the models in that folder, as before.
  Libraries start open and the folders below them closed. The folders
  leading to the one you picked open, so a selection deep in the tree stays
  visible. The browser remembers which folders you opened or closed.

## [0.5.1] — 2026-12-20

### Added

- **Arrow keys in the gallery.** On a model's details page, the Left and
  Right arrow keys show the previous and next image or video, in strip
  order, wrapping at both ends. The strip scrolls to keep the selected
  thumbnail in view. The keys do nothing while you type in a field, while a
  video has focus (its own seeking keys win), while a dialog is open, or with
  a modifier held, so Alt+Left still goes back.

### Changed

- **Back to the list keeps your place.** Going back from a model's details
  page, with the browser's Back or the **Back to catalogue** link, returns to
  where you were scrolled in the list. **Back to catalogue** now goes back in
  history instead of opening a fresh list; on a details page opened directly
  it goes to `/`.

## [0.5.0] — 2026-12-20

### Changed

- **Filters on phones.** On narrow screens (760px and below) the filter
  sidebar no longer sits above the models. A **Filters** bar under the header
  shows how many filters are on and which ones (folder, printed, tags,
  missing). The header and that bar stay at the top while you scroll. Tap the
  bar to open the filters in a panel that slides in from the left, from
  anywhere on the page. Filters apply as you pick them; **Show N models**, the
  ✕, a tap outside the panel or the back gesture close it, and **Clear all**
  resets them. A whole visit to the panel is one step back in history.
  Reloading the page never reopens it. Wider screens are unchanged.

## [0.4.3] — 2026-12-19

### Changed

- **Dependencies refreshed.** The web lockfile is updated to the newest
  versions its ranges allow, including `@tanstack/react-query` 5.108.9. Go
  modules, Go tools (gosec, govulncheck), Docker base images and pinned
  GitHub Actions were already the newest releases.
- TypeScript stays on 6.0.x: typescript-eslint 8.76.0 does not support
  TypeScript 7 yet.

## [0.4.2] — 2026-12-19

### Changed

- **Your account moved to the username.** Click your username in the header
  to open **Your account** (`/account`): name, username and PIN. **Settings**
  now holds only the admin tabs, **General** and **Users**, and opens on
  General. Standard users no longer see a Settings link. Old
  `/settings?tab=account` links, and standard users opening `/settings`, go
  to `/account`. Logout works as before: on Settings or Your account it goes
  to the catalogue, elsewhere the page stays.

## [0.4.1] — 2026-12-19

### Added

- **Generic subfolder "contains" list.** Settings → Scanning has a second
  list, **Generic subfolder name contains** (or `MODEL_SUBDIR_CONTAINS`,
  which locks the field). A subfolder whose name contains any entry, ignoring
  case, is promoted to its parent model like an exact generic name. For
  example `support` turns `model_x/model_x_pre_supported_stl` and
  `model_x/model_x_no_supports` into one model `model_x`. It is empty by
  default, so existing libraries scan as before. An entry matches anywhere in
  a folder name, model folders included: `stl` would also match `Castle` and
  merge it, with its sibling models, into the parent folder.
- After you add an entry, the next scan (scheduled or **Scan now**; saving
  does not start one) merges the matching models. The old split models move
  to **Missing models**, and their tags, notes and print records stay there.
  An old model that held most of the merged files gets a rename suggestion;
  for the others, pick the merged model in **Missing models** to migrate
  them.

## [0.4.0] — 2026-12-19

### Added

- **User accounts.** Each user has a username (1–32 letters and digits), an
  optional name and a 4-digit PIN, and is either an admin or a standard user.
  The first admin is the owner: the owner cannot be demoted or deleted.
  Sessions use the `modelshelf_session` cookie (one year, `HttpOnly`,
  `SameSite=Lax`, `Secure` over HTTPS).
- **Login, logout and optional sign-up.** Login is in the header; sign-up is
  a **Create account** link in the login popup. Sign-up creates a
  standard account and is off by default; the `allow_signup` setting (or
  `ALLOW_SIGNUP`, which locks the field) turns it on.
- **Settings tabs: General, Account and Users.** On Account everyone can
  change their own name, username and PIN. On Users admins create users,
  change PINs and types, and delete users. General holds libraries, app
  settings and the read-only environment; standard users see only Account.
- **Printed by me / by anyone.** The Printed filter can show models you
  printed or models anyone printed.
- **Remembered view.** Sort, list view and filters are saved per user and
  restored at login.
- **`modelshelf reset-pin [--user <username>] [<pin>]`** resets the owner's
  PIN (or another user's) from the container, for a forgotten PIN.
- **Larger logotype** in the setup wizard.

### Changed

- **Without a login the app is browse-only**: no printed toggle, no tags.
  Settings, Libraries, Rescan, rename, cover and missing-model review are
  admin-only.
- **Printed records show the logged-in user** instead of `Local`.
- **CORS:** once setup is done, cross-origin reads need a configured origin
  (Settings → Access or `CORS_ORIGINS`); before 0.4 any origin could read
  while none was configured. While setup is needed, any origin may read and
  write, with credentials. A refused write answers
  `403 origin_not_allowed`. The web container's nginx
  passes `X-Forwarded-Proto` through.
- **Releases come from GitHub Releases.** Publishing a release `vX.Y.Z`
  publishes the images (`X.Y.Z`, `X.Y`, `latest`) and fills an empty
  description from this file. Pushing a tag no longer does anything, and
  pushes to `main` only run the gates and image builds: the `main` and
  `sha-…` image tags are no longer published.

### Upgrading from 0.3

- Migration `0005` adds the user fields (`name`, `is_owner`, case-insensitive
  `username`) and a `sessions` table. The existing `Local` user becomes the
  owner, with its prints.
- After upgrading, the setup wizard opens prefilled and asks for the owner
  account. Libraries, tags and prints are kept.
- In NPM mode the web and api hostnames must be same-site; see the README.

## [0.3.0] — 2026-12-18

### Added

- **Choose the cover.** A picture-frame button on the image shown in the
  preview box sets it as the model's cover (`PUT /api/models/{id}/cover`);
  the current cover shows a filled frame with a check mark. Rescans keep
  your choice while the image exists, and migrating a renamed folder carries
  it over. The preview box now lists videos, then the cover, then the other
  images.
- **AVIF images.** `.avif` files count as model images (served as
  `image/avif`). Go can't decode AVIF, so they get no server thumbnail: the
  thumbnail URL serves the original, and the browser displays it.
- **Logo and icons.** The app has a favicon, home-screen icons and a web
  manifest. The header shows the mark and a two-colour name; a footer under
  every page shows them with the version and build date. The README shows the logo, and
  the Unraid templates show the icon. Sources are in `assets/`.
- Model Shelf is licensed under the [MIT License](LICENSE). `web/package.json`
  and both images (`org.opencontainers.image.licenses`) say so, and the images
  link back to the repository (`org.opencontainers.image.source`).

### Changed

- Every page's top bar has the same height. The sort menu's arrow sits next
  to its text. The sidebar's Printed and Status filters span the sidebar and
  stay on one line.

### Upgrading from 0.2

- Database migration `0003` adds `models.cover_pinned`. Covers chosen
  automatically stay as they are until you pick one.
- Migration `0004` re-classifies existing `.avif` files as images, without a
  rescan, and gives models that had no cover the automatic choice. AVIF
  files then leave the Files list and zips, like other images.

## [0.2.0] — 2026-12-18

### Added

- **Video playback in the preview box.** `.mp4`, `.m4v`, `.webm` and `.mov`
  files are a new `video` file kind. They are served inline with `video/*`
  content types and `Range` support, so seeking works without downloading the
  whole file. The details page lists videos first, then images, each in
  natural path order (`img2` before `img10`). It opens on the cover image.
  Videos load metadata only until played. A video the browser can't decode
  shows a message and a Download link.
- **Folder browser in the Files section.** It opens on the model root: its
  model files plus one row per subfolder, with a file count and size. Click a
  subfolder to open it and **Up** to go back, as in the folder picker.
  Preview is offered for root files only. **Download current folder** zips
  the files in view (`GET /api/models/{id}/download?folder=`). The value must
  be `.` (the root) or a clean subfolder path of that model, matched against
  its indexed files and never resolved on disk. Anything else gets 400 or
  404, and so does a folder with no model files: an empty zip is never sent.
  The button explains when a folder can't be zipped (no model files, or a
  path containing `\`). Folder rows, **Up** and the current folder are
  labelled for screen readers.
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

- The Files section leaves out images and videos, which are shown in the
  preview box. `Files (N)` counts the files in the current folder; the size
  line still covers every file. **Download all (.zip)** is now **Download
  all files**: it zips every model file, subfolders included, and never
  images or videos.
- Database migration `0002` widens the file-kind check to include `video`
  and re-classifies existing video files. A v0.1 database picks them up on
  upgrade, without a rescan.
- PostgreSQL 19 replaces 16 in compose, the Unraid instructions and CI.
  Postgres 18+ images keep data in a per-major subfolder, so the compose
  data volume is now `postgres`, mounted at `/var/lib/postgresql`. The v0.1
  `pgdata` volume is no longer used and is left as it was.
- Go 1.27 everywhere. `go.mod` pins the 1.27.5 toolchain, and CI reads it
  from there.
- Images: alpine 3.25 (api), Node 26 LTS for the web build, nginx 1.30
  (web).
- Every web dependency is on its current major: vite 8, vitest 5, eslint 10,
  TypeScript 6.0 (7 waits for typescript-eslint support), three 0.187,
  jsdom 31, React Testing Library and jest-dom 8. Code flagged by the React
  Compiler lint rules was reworked to avoid syncing state in effects.
- CI runs in order: gates, then image builds and smoke tests, then publish.
  A failing gate skips the image builds. `images.yml` is folded into
  `ci.yml`. Image builds share a build cache.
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

### Upgrading from 0.1

- **Download all (.zip)** is now **Download all files**. Zips no longer
  contain images or videos, only model files (everything else).
- Postgres data directories don't carry across major versions. Compose
  starts 0.2 on a new, empty `postgres` volume; your v0.1 data stays in
  `pgdata`. To carry it over, copy it before the api first starts.
  Otherwise the api creates an empty schema and the restore fails. From the
  repo root, with compose project `deploy` (volume `deploy_pgdata`):

  ```sh
  docker compose -f deploy/docker-compose.yml down
  docker compose -f deploy/docker-compose.yml up -d --wait postgres
  docker run -d --name pg16-old -v deploy_pgdata:/var/lib/postgresql/data postgres:16-alpine
  until docker exec pg16-old pg_isready -U modelshelf -q; do sleep 1; done
  docker exec pg16-old pg_dump -U modelshelf -Fc modelshelf > modelshelf.dump
  docker compose -f deploy/docker-compose.yml exec -T postgres \
    pg_restore -U modelshelf -d modelshelf --no-owner --exit-on-error < modelshelf.dump
  docker rm -f pg16-old
  docker compose -f deploy/docker-compose.yml up -d
  ```

  Remove `deploy_pgdata` once 0.2 shows your data. On Unraid, do the same
  with a new host folder for `/var/lib/postgresql`. Alternatively, keep
  running Postgres 16 on the old volume: nothing in the schema needs 19.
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

[0.3.0]: https://github.com/bakaat/ModelShelf/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/bakaat/ModelShelf/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/bakaat/ModelShelf/releases/tag/v0.1.0
