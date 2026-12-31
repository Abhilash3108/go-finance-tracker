# Architecture

How the pieces of Finance Tracker fit together, and **why** they were chosen. For *how to run and change* the code, see [DEVELOPMENT.md](DEVELOPMENT.md).

---

## 1. Request journey: what happens when you add an expense

Follow one click from start to finish. Once you understand this, the rest of the document is detail.

1. You fill in the form on **New Expense** and click **Save Entry**.
2. The React view calls an action (`addExpense`) that was passed in from `Dashboard.tsx`.
3. The action calls `apiFetch('/api/expenses', { method: 'POST', … })` in `api.ts`. `apiFetch` adds your **access token** to the request. If the token is about to expire it refreshes it first (section 3).
4. The request goes to **Caddy**, which sees `/api/…` and forwards it to the **Go backend**.
5. The backend's **middleware** checks the token and the allowed origin. The route handler validates the amount, category and date.
6. The handler runs a SQL `INSERT` in **PostgreSQL**, always including *your* user id, so you can only ever touch your own rows.
7. The backend replies; the view shows the success message.

---

## 2. Technology choices

| Layer | Technology | Why |
|-------|-----------|-----|
| Backend | Go 1.21, standard `net/http` | One small program, little memory, starts instantly. No framework to learn. |
| Database | PostgreSQL 15 | `NUMERIC` stores money exactly (no rounding errors like floating point), foreign keys, transactions. |
| Migrations | `golang-migrate` | Numbered SQL files; applied versions are tracked in a `schema_migrations` table. |
| Frontend | React 18 + TypeScript 5 + Vite 5 | TypeScript catches mistakes before you run the code; Vite is a fast dev tool. |
| Styling | Tailwind CSS (loaded from a CDN) + CSS variables | No CSS build step. Variables make light/dark mode possible (section 7). |
| Web server | Caddy | Automatic HTTPS: self-signed locally, Let's Encrypt in production. |
| Packaging | Docker Compose | One command starts all four services. |
| Hosted option | Vercel (frontend) + Render (backend) | `frontend/vercel.json` forwards `/api` to the Render backend. |

---

## 3. How login works

### Two tokens
| Token | Lives for | Stored in | Purpose |
|-------|-----------|-----------|---------|
| **Access token** (a JWT) | 15 minutes | `localStorage` | Sent with every API request to prove who you are. |
| **Refresh token** | 7 days | `__Host-refresh` cookie, `HttpOnly` | Used only to get a new access token. JavaScript **cannot** read it. |

**Why two?** If an attacker steals the access token (for example through a script injected into the page), it stops working within 15 minutes. The long-lived token is kept where scripts can't reach it.

### Step by step
- **Register or login** → the server replies `{ accessToken, user }` and sets the refresh cookie.
- **Every request** → `apiFetch` checks the access token. If it expires within 60 seconds, it silently calls `POST /api/auth/refresh` first (no body; the browser attaches the cookie).
- **Refresh** → the server hashes the cookie value with SHA-256 and compares it with the hash saved in the database. If it matches, it issues a **new** refresh token (so each one works once) and a new access token.
- **Logout** → the server erases the saved hash and clears the cookie, so the old token is useless even if someone copied it.
- **Opening the app** (`App.tsx`) → if the stored access token is still valid, you're signed in instantly. Otherwise the app tries a silent refresh using the cookie, and only then shows the login screen.

Only the **hash** of the refresh token is stored, so even a leaked database doesn't leak usable tokens. Passwords are stored as **bcrypt** hashes.

### Cookie settings
`HttpOnly; Secure; SameSite=Lax; Path=/`, with the `__Host-` name prefix. That prefix makes browsers insist on HTTPS, no `Domain`, and `Path=/`. `Lax` (not `Strict`) lets the cookie be sent when you open the app from a bookmark or another site's link, so you stay signed in.

### Rate limiting
`POST /api/auth/login` and `/register` allow **10 attempts per IP per 5 minutes**, then return `429`.
- Counters are in memory (restarting the backend clears them), cleaned every 10 minutes, and capped at 100,000 tracked IPs.
- Behind a reverse proxy the real client IP is in the `X-Forwarded-For` header. Set `TRUSTED_PROXY_HOPS` to the number of proxies in front of the backend so the right entry is used (`0` = ignore the header). If unset, the left-most entry is trusted, which a client can fake if it can reach the backend directly. The Docker setup (Caddy in front) should use `1`.

---

## 4. Design principles (SOLID, in plain words)

### Backend

| Principle | What it means here |
|-----------|--------------------|
| One job per file | `main.go` starts things · `server.go` holds the `Server` and routes · `handlers_*.go` one file per kind of data · `auth.go` login only · `middleware.go` CORS, JWT, rate limiter · `validation.go` shared checks · `models.go` data types. |
| Add, don't edit | A new endpoint is a new handler plus one route line; nothing existing changes. A new kind of record in backups is one more `backupSection`. |
| Hide what's not needed | `authMiddleware` hands handlers only the `userID`. Handlers never see the raw token or cookie. |
| Pass dependencies in | Handlers are methods on `Server`, which receives the database, JWT secret and allowed origin from `main.go`. No global variables. |

### Frontend

| Principle | What it means here |
|-----------|--------------------|
| One job per file | `api.ts` only does HTTP · `types.ts` only types · each view is one screen. |
| Add, don't edit | A new tab is a new file in `views/` plus one entry in `TABS`. |
| Small contracts | Each view receives only the actions it needs (`ExpenseActions`, `RecurringActions`, `SpendingActions`, …). |
| Pass dependencies in | Views never import `apiFetch`. `Dashboard.tsx` gives them functions as props, so views can be tested with fakes. |

Performance habits: `useMemo` for computed data, `useCallback` for stable functions, `Promise.all` for parallel requests, and style objects declared once outside components.

---

## 5. File map

```
backend/
  main.go                       settings, wiring, graceful shutdown
  server.go                     Server (injected deps), routes, HTTP helpers
  auth.go                       register / login / refresh / logout, cookie helpers
  db.go                         connection pool, migration runner, Postgres error helpers
  middleware.go                 CORS · JWT check · rate limiter
  validation.go                 shared validation, id parsing, year/month + date filters
  handlers_categories.go · handlers_expenses.go · handlers_reports.go
  handlers_recurring.go · handlers_spending_groups.go
  handlers_csv.go               CSV import / export
  backup.go · backup_sections.go · importutil.go   JSON backup + helpers shared with CSV import
  models.go                     structs + token lifetimes
  migrations/                   001_init … 005_index_tuning

frontend/
  index.html                    page shell, theme variables, early theme script
  src/
    App.tsx                     restore session, choose login vs app
    AuthScreen.tsx              login / register
    Dashboard.tsx               header, tabs, owns data hooks, builds action objects
    api.ts                      apiFetch, token storage, proactive refresh
    types.ts                    interfaces, action contracts, TABS
    views/                      DashboardView · AddExpense · Categories ·
                                ExpenseViewer · RecurringView · SpendingView
    components/                 ThemeToggle · CategoryDropdown · CategoryFilter ·
                                DataToolsCard · ExportPanel · ImportPanel ·
                                BackupPanel · importUi · SelectAllCheckbox
    hooks/                      useExpenseData · useRecurringData · useReports ·
                                useImportExport · useFileImport · useTheme ·
                                useClickOutside
    utils/date.ts
```

---

## 6. API reference

All paths start with `/api`. Everything except the **Auth** group needs the header `Authorization: Bearer <accessToken>`. A wrong or expired token gets `401`. Errors come back as a short plain-text message.

### Auth (public)

| Method | Path | Body | Response |
|--------|------|------|----------|
| POST | `/auth/register` | `{ email, password }` (password 6–72 chars) | `201 { accessToken, user }` + cookie. `409` if the email exists. |
| POST | `/auth/login` | `{ email, password }` | `200 { accessToken, user }` + cookie |
| POST | `/auth/refresh` | none (cookie) | `200 { accessToken }` + new cookie |
| POST | `/auth/logout` | none (cookie) | `204` |

### Categories

| Method | Path | Notes |
|--------|------|-------|
| GET | `/categories` | List yours |
| POST | `/categories` | `{ name }`. `409` if the name already exists. |
| PUT | `/categories?id=N` | `{ name }` |
| DELETE | `/categories/delete?id=1&id=2` | `409` if any of them still has expenses |

### Expenses

| Method | Path | Notes |
|--------|------|-------|
| GET | `/expenses` | One page, newest first. `?limit=1..500` (default 50), `&offset=N`, optional filters `?year=&month=&categoryId=` (bad values → `400`). The body is the page's array; headers `X-Total-Count` and `X-Total-Amount` give the count and sum of the **whole** filtered set. |
| GET | `/expenses/periods` | Months that have expenses, newest first, e.g. `["2024-03","2024-02"]` (feeds the pickers) |
| POST | `/expenses` | `{ amount, description, categoryId, date? }`. `date` is `YYYY-MM-DD` (years 1900–2100); left out = now. |
| PUT | `/expenses?id=N` | Same body; `date` left out = keep the current date |
| DELETE | `/expenses/delete?id=1&id=2` | |
| GET | `/expenses/category-percentage` | Optional `?year=&month=&excludeGroup=&excludeCategory=` (both repeatable ids to leave out) |
| GET | `/expenses/export` | `?from=YYYY-MM-DD&to=YYYY-MM-DD` → CSV download |
| POST | `/expenses/import` | Request body **is the CSV text** (`Content-Type: text/csv`, max 2 MB, 1,000 rows). Response `{ imported, skipped, categoriesCreated }`. All-or-nothing; on a bad file the response lists the problems. |

CSV columns: `Amount`, `Category`, `Date` required; `Description` optional; `ID` ignored. Missing categories are created. Rows identical to existing ones (category + amount + description + date) are skipped. Exported cells that start with `= + - @` get a leading `'` so spreadsheets don't run them as formulas; the import removes it again, so exports re-import unchanged.

### Backup (whole account)

| Method | Path | Notes |
|--------|------|-------|
| GET | `/backup/export` | One JSON file: categories, expenses, recurring templates, spending groups |
| POST | `/backup/import` | Request body **is the JSON** (max 5 MB). Add-only, skips what exists, all-or-nothing. Response counts: `categoriesCreated`, `expensesImported/Skipped`, `recurringImported/Skipped`, `groupsImported/Skipped`. |

Records link to categories by **name**, not id, so a backup can be restored into any account. Limits: 500 categories, 10,000 expenses, 500 recurring, 200 groups.

### Reports

| Method | Path | Notes |
|--------|------|-------|
| GET | `/reports/monthly` | `?year=&month=&excludeGroup=&excludeCategory=` → `[{ month, totalAmount }]` |
| GET | `/reports/category-breakdown` | `?categories=1&categories=3&from=&to=` → one entry per category |

`category-breakdown` returns each month's total **and** the all-time total in a single query using a window function:
```sql
SUM(SUM(e.amount)) OVER (PARTITION BY c.id) AS all_time_total
```

### Recurring

| Method | Path | Notes |
|--------|------|-------|
| GET | `/recurring` | List templates |
| GET | `/recurring/summary` | `{ count, total }`, computed by the server |
| POST | `/recurring` | `{ amount, description, categoryId }` |
| PUT | `/recurring?id=N` | |
| DELETE | `/recurring/delete?id=1&id=2` | |
| POST | `/recurring/dump` | `{ ids, date }` → `{ added, warnings }`. Creates real expenses; warns about templates already used this month. |

### Spending groups

| Method | Path | Notes |
|--------|------|-------|
| GET | `/spending-groups` | `[{ id, name, categoryIds }]` for the signed-in user |
| POST | `/spending-groups` | `{ name, categoryIds }` → `201 { id, name, categoryIds }` |
| DELETE | `/spending-groups/delete?id=N` | `204` |

Groups live in the database per user, so they follow you to every device. `categoryIds` is a PostgreSQL `integer[]` column, read and written with `pq.Int64Array` (`toInt64Array` / `fromInt64Array` in `validation.go`).

---

## 7. Light and dark mode

- Every colour in the UI is a **CSS variable** defined in `frontend/index.html`, once for `[data-theme="dark"]` and once for `[data-theme="light"]`.
- Colours are stored as **RGB triplets** (for example `--fg: 255 255 255`) so any opacity can be written as `rgb(var(--fg) / 0.1)`. This is what lets one line of style work in both themes.
- A small inline script in `<head>` picks the theme before the first paint: your saved choice (`localStorage` key `ft-theme`), otherwise your computer's setting. This avoids a flash of the wrong theme.
- `useTheme` flips the `data-theme` attribute on `<html>` and saves the choice. `ThemeToggle` is the button.
- The brand gradient (indigo → violet) is deliberately the same in both themes.

See the style rules table in [DEVELOPMENT.md](DEVELOPMENT.md#7-theming-light--dark-mode).

---

## 8. Database schema

Each numbered migration builds on the previous one. Run in order, they produce the tables below.

```sql
-- 001: the core tables
CREATE TABLE users (
    id            SERIAL PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,                 -- bcrypt, never the real password
    created_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE categories (
    id      SERIAL PRIMARY KEY,
    name    TEXT NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    UNIQUE (name, user_id)                       -- names are unique per user
);

CREATE TABLE expenses (
    id          SERIAL PRIMARY KEY,
    amount      NUMERIC(12,2) NOT NULL CHECK (amount > 0),   -- exact money, 2 decimals
    description TEXT,
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,  -- can't delete a used category
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,        -- deleting a user deletes their data
    created_at  TIMESTAMPTZ DEFAULT NOW()        -- the expense's date
);

-- 002: refresh-token support
ALTER TABLE users
    ADD COLUMN refresh_token_hash TEXT,          -- SHA-256 of the cookie value
    ADD COLUMN refresh_token_exp  TIMESTAMPTZ;

-- 003: recurring templates
CREATE TABLE recurring_expenses (
    id          SERIAL PRIMARY KEY,
    amount      NUMERIC(12,2) NOT NULL CHECK (amount > 0),
    description TEXT,
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE
);

-- 004: saved spending groups
CREATE TABLE spending_groups (
    id           SERIAL    PRIMARY KEY,
    user_id      INTEGER   NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT      NOT NULL,
    category_ids INTEGER[] NOT NULL DEFAULT '{}'
);

-- 005: speed-ups (indexes only, no new tables)
CREATE INDEX idx_expenses_user_created ON expenses (user_id, created_at DESC, id DESC);
-- ...and drops three indexes that were redundant or never used.
```

**Why `ON DELETE RESTRICT` on categories?** It's the reason you can't delete a category that still has expenses: the database itself refuses (the API returns `409`), so no expense is ever left without a category.

**Why `ON DELETE CASCADE` on users?** Removing a user automatically removes everything they own.
