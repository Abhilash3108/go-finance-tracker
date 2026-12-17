# Finance Tracker

A personal expense tracker. You record what you spend, put each expense in a category, and the app shows you where your money goes.

**Built with:** Go 1.21 (backend) · PostgreSQL 15 (database) · React 18 + TypeScript 5 + Vite 5 (frontend) · Caddy (web server / HTTPS) · Docker

---

## What you can do

| Tab | What it does |
|-----|--------------|
| 📊 **Overview** | Charts of spending by category and by month. Also holds **Import / Export**. |
| ➕ **New Expense** | Add a single expense. |
| 🏷️ **Categories** | Create, rename and delete categories (Food, Rent, Travel…). |
| 📋 **My Expenses** | Filter, edit and bulk-delete your expenses. |
| 🔁 **Recurring** | Save monthly bills (rent, Wi-Fi) as templates, then add them as real expenses in one click. |
| 🔍 **Spending** | Compare several categories side by side, and save the comparison as a named group. |

Other things worth knowing:
- **Light and dark mode.** Click the sun/moon button at the top right. The app remembers your choice, and the first time it follows your computer's setting.
- **Import and export.** Move expenses in and out as CSV, or back up your whole account as one JSON file.
- **Your data is private.** Every account only sees its own data.

---

## Run it on your computer (5 minutes)

### 1. Install the tools

| Tool | Why you need it |
|------|-----------------|
| [Docker Desktop](https://www.docker.com/products/docker-desktop/) | Runs the database, backend, frontend and web server for you. |
| `openssl` | Generates random secrets. Already installed on macOS and Linux. |

You do **not** need to install Go, Node or PostgreSQL. Docker does it for you.

### 2. Start the app

Open a terminal in this folder and run:

```bash
cp .env.example .env     # copy the settings template
./start.sh               # create secrets, build everything, start it
```

The first run takes a few minutes because Docker has to build the images.

### 3. Open it

Go to **https://localhost**.

Your browser will warn that the certificate is not trusted. This is expected: locally, Caddy makes its own certificate. Choose **Advanced → Proceed to localhost**.

Click **Register**, enter an email and password, and you're in. To try it with sample data, see [Try it with demo data](#try-it-with-demo-data).

### Stopping and resetting

| I want to… | Command |
|------------|---------|
| Stop the app | Press `Ctrl + C` in the terminal |
| Run it in the background | `./start.sh -d` |
| Start again later | `./start.sh` (your data is kept) |
| **Delete everything** and start fresh | `./start.sh --reset` ⚠️ wipes all data, never use in production |

---

## Try it with demo data

The `demodata/` folder has ready-made sample expenses:

1. Sign in and open **Overview**.
2. In the **Import / Export** card choose **🧾 Expenses only**.
3. Upload `demodata/demodata.csv`.

Categories in the file are created automatically.

---

## Settings (`.env` file)

You only ever edit `POSTGRES_USER`, `POSTGRES_DB` and `DOMAIN`. The two secrets are generated for you the first time you run `./start.sh`.

| Variable | Default | What it is |
|----------|---------|------------|
| `POSTGRES_USER` | `postgres` | Database username |
| `POSTGRES_PASSWORD` | *(auto)* | Database password, generated on first run |
| `POSTGRES_DB` | `financedb` | Database name |
| `JWT_SECRET` | *(auto)* | Secret used to sign login tokens, generated on first run |
| `DOMAIN` | `localhost` | Your website address. Set it to your real domain in production. |

Two more values, `DB_URL` and `ALLOWED_ORIGIN`, are worked out from the above every time `start.sh` runs. They are never saved to `.env`.

> Never commit `.env` to Git. It contains your secrets.

---

## Security in plain words

- **Two tokens keep you signed in.** A short-lived *access token* (15 minutes) proves who you are on each request. A long-lived *refresh token* (7 days) gets you a new access token without typing your password. The refresh token is stored in an `HttpOnly` cookie, so JavaScript on the page can never read it.
- **Passwords are hashed** with bcrypt. The real password is never stored.
- **Brute-force protection.** More than 10 login or register attempts from one IP in 5 minutes returns `429 Too Many Requests`.
- **Sign out really signs out.** The server forgets your refresh token, so it can't be reused.

Full details are in [ARCHITECTURE.md](docs/ARCHITECTURE.md#how-login-works).

---

## Documentation

| Read this | If you want to… |
|-----------|-----------------|
| [docs/USER_GUIDE.md](docs/USER_GUIDE.md) | Learn how to use every screen, step by step. |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | Work on the code: setup, commands, how to add a feature, fixing problems. |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Understand how the pieces fit together: login flow, API list, database tables. |

**New to the project?** Read this README, then the User Guide, then the first section of Architecture.
