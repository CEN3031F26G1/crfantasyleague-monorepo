# Royale Fantasy

A thin React + TypeScript + Vite frontend for the CRL 2026 fantasy league. Radix primitives provide the profile menu, avatars, qualification select, and accessible player dialogs. Styling is plain CSS; fonts and player images are served locally. No component megaframework or client-side token storage.

## Run locally

Requirements: Node.js **22.12+** (or a current supported version), npm, Go as specified in `../backend/go.mod`, and Docker Compose for PostgreSQL.

1. Start PostgreSQL from the repository root. On first initialization, Compose applies the database schema scripts:

   ```sh
   docker compose up -d postgres
   ```

   Existing PostgreSQL data volumes are not reinitialized; apply schema changes to those databases through your normal migration process.

2. Start the backend in one terminal:

   ```sh
   cd backend  # from the repository root
   # Copy .env.example to .env if needed; set the Discord secret and DATABASE_URL.
   # Keep your existing .env and private.pem. Generate an RSA private key if absent:
   # openssl genrsa -out private.pem 2048
   go run .
   ```

3. Start the frontend in another terminal:

   ```sh
   cd frontend  # from the repository root
   npm ci
   npm run dev
   ```

3. Visit **http://localhost:5173**. Use `localhost` consistently, not `127.0.0.1`, because the OAuth state and session cookies must remain on the same host.

Vite proxies `/api/*` and `/auth/*` to `http://localhost:8080`. Port 5173 is strict so a busy port does not silently break the configured OAuth return URL. No frontend `.env` is needed, and no Discord secret belongs in the browser.

### Discord application settings

Register **http://localhost:8080/auth/callback** as a redirect in the Discord Developer Portal for the configured client ID. `backend/.env.example` documents all settings. Existing `.env` values are not overwritten. A valid Discord application secret and matching registered redirect are required for actual sign-in.

Flow:

1. `/login` is the React sign-in page.
2. `GET /auth/login` starts the backend's Discord OAuth flow with a random, short-lived, HttpOnly state cookie and only the `identify` scope.
3. `GET /auth/callback` validates state, exchanges the code, fetches the Discord profile, and sets a **12-hour HttpOnly SameSite=Lax** session cookie before redirecting to the frontend. No JWT is placed in a URL or local/session storage. The original backend `GET /login` entry point remains an alias.
4. `GET /api/me` returns ID, display name, username, avatar URL, and expiration. Existing bearer-token API clients still work.
5. Authenticated `GET /api/leagues` returns the signed-in user’s memberships. `POST /api/leagues` creates a league and inserts its creator as the first member in one database transaction.
6. `POST /auth/logout` clears the cookie and rejects cross-origin browser requests. The profile menu becomes a sign-in button; the catalog stays public.

The frontend checks the session on load, window focus, and once per minute, and clears the local profile at session expiry. Failed session checks do not prevent public browsing. Sessions are stateless: logout removes this browser's cookie, but does not revoke a previously copied bearer token before its expiry or disconnect the application from Discord. Discord users and leagues are stored in PostgreSQL.

## Routes and scope

- `/`: minimal responsive landing page, event facts, and public catalog CTAs.
- `/players`: all 16 sourced qualifiers, name/country search, qualification filters, and player profiles. Filters are shareable through `?q=Japan&route=season`.
- `/leagues`: create public or private leagues, join public leagues or enter a private invite code, and view your memberships.
- `/leagues/:leagueId/team`: draft up to four players and save your roster to your account.
- `/login`: Discord sign-in and friendly OAuth cancellation/failure handling.
- Other routes: a small 404 page.

The Team Builder uses authenticated `GET` and `PUT /api/leagues/:id/roster`. The API uses catalog player IDs (for example, `pedro`), verifies league membership, and stores one roster per account per league. Old browser-only rosters are left untouched and are not imported. The standings page displays a World Finals replay using the current rosters. Live team scoring from historical roster snapshots is not automated.

A private league is hidden from public discovery. Its owner can copy the case-sensitive invite code from My Leagues. An authenticated player can submit it to `POST /api/leagues/join-by-invite`; the server enforces the league’s member limit. No frontend environment flags are needed.

## Player data and images

The catalog is a curated **October 30, 2026** snapshot, not a live API feed. All 16 qualification routes and countries come from Liquipedia's 2026 World Finals participants list; biographies use individual player pages where available. See [`SOURCES.md`](SOURCES.md) for links, provenance, and remaining image gaps.

Nine players have locally served profile images from linked public player channels/accounts. Some players use artwork or logos as their profile image rather than a headshot. Seven players use explicit monogram fallbacks because a verified image could not be retrieved. No stock people or invented player portraits are used. Sources and image credits are also accessible inside each player dialog. Image rights remain with the original creators; verify usage permissions before a public/commercial launch.

Edit `backend/data/players.json` to update the canonical catalog. The Go server imports the bundled catalog and World Finals results at startup, before serving requests. The import adds and updates rows by stable ID; it does not delete rows missing from the files. Both the public catalog and Team Builder fetch `GET /api/players`, which reads the same PostgreSQL table the roster API uses.

For manual imports without restarting the server, run these from `backend/` with PostgreSQL running and `backend/.env` configured:

```sh
go run ./cmd/import_players data/players.json
go run ./cmd/import_results data/crl-2026-world-finals.json
```

The [World Finals results seed](../backend/data/crl-2026-world-finals.json) uses [DeckBeacon's published bracket and game-deck recap](https://www.deckbeacon.app/events/crl-2026-world-finals-decks). It covers November 6–8, 2026, and treats a **bracket series**, not an individual game, as a match. PostgreSQL stores the series result and games won for each player. Tower stats aren’t part of the app’s schema or scoring rules. On older databases, the non-destructive startup migration leaves any legacy tower columns and values intact and disables their zero defaults. Public player profiles show these series results and games won through `GET /api/players/:id/stats`. The server does not calculate fantasy points automatically; score the results once to display points in the profiles and standings.

### World Finals scoring demo

1. Start the Go server to import the results. In My Leagues, join the same league from two accounts and save two different rosters.
2. In a second terminal, run `go run ./cmd/score_world_finals` from `backend/` with the same `DATABASE_URL`. The **demo** defaults are 10 points per series win, 0 per loss, and 3 per draw; override with `-win`, `-loss`, and `-draw` if needed.
3. Open a player profile from **Players** to see their results and individual fantasy points. Then open **Standings** for the league to see their points summed across your current roster. Changing a roster changes the replay; it does not change any historical roster snapshot or team-score record.

Put approved images in `frontend/public/players/` and update the verification date in `frontend/src/components.tsx` and source documentation. Keep `image` and `imageSource` null when no verified image is available.

## Build and checks

```sh
npm run build        # TypeScript + production assets in dist/
npm test             # Vitest + Testing Library
npm audit

# From the repository root:
cd backend
go test -race ./...
go vet ./...
```

Frontend tests cover public access, the 16-player roster, search/reset, URL filters, accessible profile dialogs, OAuth entry/error handling, profile menu/logout, backend failure fallback, and league creation/list reload. Backend tests mock Discord and league storage to exercise the OAuth exchange, authenticated league creation/listing, input validation, session cookies, bearer compatibility, issuer/expiry/algorithm validation, and origin checks. A real Discord account authorization is still a manual integration check.

## Production

Build with `npm run build` and serve `dist/` with SPA fallback to `index.html`. Reverse-proxy `/api/*` and `/auth/*` to the Go service **before** the SPA fallback. Keep the browser-facing API on the same origin; permissive CORS is not required.

Set, for example:

```dotenv
FRONTEND_URL=https://fantasy.example.com
DISCORD_REDIRECT_URL=https://fantasy.example.com/auth/callback
```

Register the production callback with Discord. The backend automatically enables Secure cookies when the callback URL is HTTPS. Terminate TLS at your reverse proxy, keep the private key and client secret server-side, and preserve the request Origin header. Avoid cross-site frontend/API deployments without redesigning the cookie and CSRF policy. `npm run preview` is only a static build preview, not the configured authenticated development server.

Design references RoyaleTools' compact tool-oriented navigation and card layouts without copying its branding, source code, or art.

## Landing page design

Review the current homepage at [desktop width](docs/design/home-desktop.jpg) and [mobile width](docs/design/home-mobile.jpg).

Larry reaches for a gold crown on the homepage. The gold primary action opens the player catalog, where the Blue King chooses a card. On the sign-in page, a Royal Guard opens the gate. On narrow screens the artwork sits above the page title or sign-in form.

The home palette pairs navy (#091C35) with crown gold (#FFCA57). Local Archivo Black sets the main headings, Inter sets body copy, and Space Grotesk sets supporting headings. The three illustrations were generated with ImageGen and are served as WebP files from `public/`. Archivo Black and its SIL Open Font License are in `public/fonts/`.
