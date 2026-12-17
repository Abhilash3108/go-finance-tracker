# Development Guide

For people who want to **run, change or extend the code**. If you only want to *use* the app, read the [User Guide](USER_GUIDE.md). To understand *why* things are built this way, read [ARCHITECTURE.md](ARCHITECTURE.md).

---

## 1. The big picture (read this first)

When you run the app, four programs start, each in its own Docker container:

```
 Your browser
      │  https://localhost
      ▼
 ┌─────────┐  /api/*   ┌──────────┐      ┌────────────┐
 │  Caddy  │ ────────► │ backend  │ ───► │ PostgreSQL │
 │ (HTTPS) │           │ (Go)     │      │ (database) │
 │         │  all else └──────────┘      └────────────┘
 │         │ ────────► ┌──────────┐
 └─────────┘           │ frontend │  (React app served by nginx)
                       └──────────┘
```

- **Caddy** is the front door. It handles HTTPS and sends `/api/...` requests to the backend and everything else to the frontend.
- **backend** is a Go program. It checks logins, validates input and talks to the database.
- **frontend** is the React app you see in the browser.
- **PostgreSQL** stores users, categories and expenses.

---

## 2. Prerequisites

| Tool | Needed for |
|------|-----------|
| Docker Desktop (with Compose v2) | Running everything. **This is all most people need.** |
| `openssl` | Making secrets (already on macOS/Linux) |
| Node.js 18 or newer | Only if you want to type-check or run the frontend outside Docker |

---

## 3. Run it

```bash
cp .env.example .env     # first time only
./start.sh               # builds images, makes secrets, starts everything
```

Then open **https://localhost** and accept the certificate warning.

`start.sh` rebuilds the backend and frontend from scratch each time (`--no-cache`), so your code changes are always picked up. Just stop it with `Ctrl + C` and run it again after editing code.

> **Always start with `./start.sh`.** If you run `docker compose up` yourself you'll get `DB_URL not set`, because `start.sh` is what works out `DB_URL` and `ALLOWED_ORIGIN` from your `.env`.

| Option | Meaning |
|--------|---------|
| `./start.sh -d` | Run in the background |
| `./start.sh --reset` | ⚠️ Delete the database and secrets, start fresh |

### Frontend without Docker (optional, advanced)

```bash
cd frontend
npm install
npm run dev      # http://localhost:5173
```

This starts Vite, which forwards every `/api` request to `http://localhost:8080`, so a backend must be reachable on that port. The Compose file keeps the backend private (it only `expose`s the port), so you would need to publish it yourself. The login cookie and CORS settings are designed for HTTPS, so if sign-in misbehaves in this mode, use the Docker route above.

---

## 4. Project map

```
backend/                       Go server
  main.go                      reads settings, starts the server, shuts down cleanly
  server.go                    Server struct + the list of routes (Server.routes)
  auth.go                      register / login / refresh / logout
  middleware.go                CORS, JWT check, rate limiter
  db.go                        database connection, migration runner
  validation.go                shared input checks and filters
  models.go                    data types and token lifetimes
  handlers_categories.go       categories
  handlers_expenses.go         expenses
  handlers_reports.go          chart data
  handlers_recurring.go        recurring templates
  handlers_spending_groups.go  saved groups
  handlers_csv.go              CSV import / export
  backup.go, backup_sections.go  whole-account JSON backup / restore
  importutil.go                helpers shared by CSV import and backup
  migrations/                  numbered .sql files that build the database

frontend/
  index.html                   page shell + theme colours (CSS variables) + Tailwind
  src/
    main.tsx                   starts React
    App.tsx                    restores your session, shows login or the app
    AuthScreen.tsx             login / register screen
    Dashboard.tsx              header, tab bar, and wires data into each tab
    api.ts                     apiFetch + token storage + automatic refresh
    types.ts                   TypeScript types, TABS list
    views/                     one file per tab
      DashboardView.tsx          Overview charts
      AddExpense.tsx · Categories.tsx · ExpenseViewer.tsx
      RecurringView.tsx · SpendingView.tsx
    components/                reusable pieces
      ThemeToggle.tsx            sun/moon button
      CategoryDropdown.tsx       single-select category picker
      CategoryFilter.tsx         multi-select category filter
      DataToolsCard.tsx          the Import / Export card with its mode switch
      ExportPanel.tsx · ImportPanel.tsx · BackupPanel.tsx · importUi.tsx
      SelectAllCheckbox.tsx
    hooks/                     data-loading and behaviour, no visuals
      useExpenseData.ts          categories, available months/years, expense pages
      useRecurringData.ts        recurring templates and summary
      useReports.ts              chart data, category breakdown, saved groups
      useImportExport.ts         CSV export/import, JSON backup/restore
      useFileImport.ts           shared file-upload state for the import panels
      useTheme.ts                light/dark state
      useClickOutside.ts
    utils/date.ts
```

---

## 5. Useful commands

```bash
# Logs and status
docker compose ps
docker compose logs backend -f
docker compose logs --tail 50 -f

# Rebuild only one service
docker compose up --build backend -d
docker compose up --build frontend -d

# Look inside the database
docker compose exec db psql -U postgres -d financedb

# Type-check the frontend (fast; catches most mistakes)
cd frontend && npx tsc --noEmit
```

---

## 6. How the frontend is organised

### Views don't call the server directly
A view (a tab) never imports `apiFetch`. Instead, `Dashboard.tsx` creates small "action" objects (for example `expenseActions.addExpense`) and passes them down as props. Benefits: each view is easy to test with fake actions, and all server calls live in one place.

### Which hook owns what

| Hook | Provides |
|------|----------|
| `useExpenseData` | `categories`, `availableMonths`, `availableYears`, `fetchData` (reload categories and months), `fetchExpensePage` |
| `useRecurringData` | `recurringItems`, `recurringSummary`, `fetchRecurring`, `fetchRecurringSummary` |
| `useReports` | `fetchCategoryPercent`, `fetchMonthlyTrend`, `fetchCategoryBreakdown`, `fetchGroups`, `saveGroup`, `deleteGroup` |
| `useImportExport` | `fetchExport`, `importExpenses`, `exportBackup`, `importBackup` |

### Login tokens
- **Access token** (15 min) lives in `localStorage`. On page load it's decoded to know who you are, with no server call.
- **Refresh token** (7 days) lives in an `HttpOnly` cookie called `__Host-refresh`. JavaScript can't read it. The browser attaches it automatically to `POST /api/auth/refresh`.
- Every `fetch` that touches auth must include `credentials: 'same-origin'`, otherwise the cookie isn't sent.

### Expense list paging
The list of expenses is never loaded all at once. `ExpenseViewer` keeps its own filters and page number and asks for 50 rows at a time (`EXPENSE_PAGE_SIZE` in `types.ts`). The totals for the *whole* filter come from the `X-Total-Count` and `X-Total-Amount` response headers.

### SpendingView tricks
- `actionsRef` keeps the latest actions in a ref so the fetch function can have an empty dependency list without using stale data.
- Custom date input is **debounced** (waits 600 ms after you stop typing) before fetching.
- With nothing selected it doesn't fetch at all.

### Rate limiting (backend)
`/api/auth/login` and `/api/auth/register` allow 10 requests per IP per 5 minutes, then answer `429`. The counter is in memory, so restarting the backend resets it.

---

## 7. Theming (light / dark mode)

All colours come from **CSS variables** declared once in `frontend/index.html`, under `[data-theme="dark"]` and `[data-theme="light"]`. Switching theme just changes the `data-theme` attribute on `<html>`; no component re-renders for colour.

Rules for writing styles:

| Want | Write this | Don't write |
|------|-----------|-------------|
| Main text | `className="text-fg"` | `text-white` |
| Text on a coloured gradient button | `className="text-on-accent"` | |
| Faded text | `var(--text-muted)` or `var(--text-faint)` | `rgba(255,255,255,0.4)` |
| Subtle fill or border that works in both themes | `rgb(var(--fg) / 0.06)` | `rgba(255,255,255,0.06)` |
| Accent / green / red / amber text | `rgb(var(--accent-rgb))`, `--green-rgb`, `--red-rgb`, `--amber-rgb` | fixed hex like `#a5b4fc` |
| Card or popup background | `var(--panel-bg)`, `var(--popover)` | fixed hex |
| Input placeholder | `className="ph-themed"` | `placeholder-gray-500` |

How it works in the code:
- `index.html` has a tiny script that sets `data-theme` **before the page paints**, so there's no flash of the wrong theme. It uses the saved choice (`localStorage` key `ft-theme`), otherwise your computer's setting.
- `hooks/useTheme.ts` exposes `{ theme, setTheme, toggle }`. `components/ThemeToggle.tsx` is the button.
- To add a new colour, add the variable to **both** theme blocks in `index.html`.

Brand gradients (`#6366f1 → #8b5cf6`) are the same in both themes on purpose.

---

## 8. Adding a backend endpoint

Example: `GET /api/things`.

1. **Handler.** In the matching `handlers_*.go`, add a method on `Server`. Get the user with `userIDFromContext(r)`, query with `s.db` using the request's context, and reply with `jsonResponse` (use `serverError` for 500s).
2. **Route.** In `Server.routes()` in `server.go`, add `mux.Handle("/api/things", only(http.MethodGet, s.getThings))`. Use `multi(...)` if one path handles several methods.
3. **Type.** Add the response type to `frontend/src/types.ts`.
4. **Fetch function.** Add a `useCallback` in the matching hook (`useExpenseData`, `useRecurringData` or `useReports`) and include it in the hook's return value.
5. **Wire it up.** Pass it to the view from `Dashboard.tsx`.

Every route below the public auth routes is already protected by the JWT middleware, so you don't need to check login yourself.

## 9. Adding a tab

1. Create `views/MyView.tsx` with a typed `Props` interface. Don't import `apiFetch`.
2. Add an actions interface to `types.ts`.
3. Add `'mytab'` to `TabName` and `TABS` in `types.ts`.
4. Add an icon and label to `TAB_ICONS` and `TAB_LABELS` in `Dashboard.tsx`.
5. In `Dashboard.tsx`, add a `useMemo` actions object and a render line.

Use the theme rules in section 7 for colours.

---

## 10. Database migrations

A migration is a numbered `.sql` file that changes the database. They run **automatically** when the backend starts, in order, and each runs only once. The current files are `001` to `005`; the next one is **`006`**.

```bash
# 1. Create the file (name it with the next number)
touch backend/migrations/006_my_change.up.sql
# 2. Write your SQL inside it
# 3. Rebuild the backend; it applies the migration on start
docker compose up --build backend -d

# Check which version is applied
docker compose exec db psql -U postgres -d financedb \
  -c "SELECT version, dirty FROM schema_migrations;"
```

Never edit a migration that has already run. Add a new one instead.

If a migration fails halfway the database is marked **dirty** and the backend won't start. Fix the SQL problem, then run in `psql`:
```sql
UPDATE schema_migrations SET dirty = false WHERE version = N;   -- N = the failed number
```
and undo any half-finished changes by hand.

---

## 11. Settings the backend reads

| Variable | Set by | Meaning |
|----------|--------|---------|
| `DB_URL` | `start.sh` | Database address |
| `JWT_SECRET` | `.env` | Signs login tokens |
| `ALLOWED_ORIGIN` | `start.sh` | The one website address allowed to call the API (CORS) |
| `PORT` | hosting platform | Port to listen on. Defaults to `8080`. |
| `TRUSTED_PROXY_HOPS` | you, optional | How many reverse proxies sit in front of the backend (`0` = ignore `X-Forwarded-For`). If unset, the backend logs a warning and trusts the left-most entry, which a client can fake. The Compose setup has Caddy in front, so `1` is the right value there. |

---

## 12. Troubleshooting

| What you see | What to do |
|--------------|-----------|
| `DB_URL not set` | You ran `docker compose` directly. Use `./start.sh`. |
| `dirty database version` | See section 10. |
| Browser can't reach `https://localhost` | Wait for the build to finish. Check `docker compose ps`. |
| Certificate warning | Normal locally. Choose Advanced → Proceed. |
| Signed out after every deploy or refresh | The `__Host-refresh` cookie needs HTTPS. Make sure the URL starts with `https://`. |
| Refresh returns 401 | A `fetch` is missing `credentials: 'same-origin'`. |
| `429 Too Many Requests` on sign-in | Rate limit hit. Wait 5 minutes or restart the backend. |
| TypeScript errors | `cd frontend && npx tsc --noEmit` |
| Colours look wrong in one theme | A fixed colour is hiding in the style. Replace it with a variable (section 7). |
| `npm run dev` / `vite build` fails with `Cannot find module @rollup/rollup-...` | Reinstall dependencies for your computer: delete `frontend/node_modules` and `frontend/package-lock.json`, then run `npm install`. |
