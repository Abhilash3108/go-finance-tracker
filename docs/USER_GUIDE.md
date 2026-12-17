# User Guide

This guide shows how to use every part of Finance Tracker. No technical knowledge needed.

**The 30-second version:**
1. Create an account.
2. Make a few **categories** (Food, Rent, Travel…).
3. Add **expenses** and put each one in a category.
4. Look at **Overview** and **Spending** to see where your money goes.

---

## Contents

1. [Sign up and sign in](#sign-up-and-sign-in)
2. [Light and dark mode](#light-and-dark-mode)
3. [Categories](#categories)
4. [Adding an expense](#adding-an-expense)
5. [My Expenses](#my-expenses)
6. [Overview](#overview)
7. [Import and export](#import-and-export)
8. [Recurring expenses](#recurring-expenses)
9. [Spending tab](#spending-tab)
10. [Sign out](#sign-out)
11. [FAQ](#faq)

---

## Sign up and sign in

1. Open the app address (locally: **https://localhost**).
2. On the sign-in screen click **Register** (under the form).
3. Type your email and a password of **6 to 72 characters**, then click **Create Account**.
4. Next time, type the same email and password and click **Sign In**. If you're on the register form, click **Sign In** at the bottom to switch back.

You stay signed in for **7 days** without typing your password again. After 7 days you'll be asked to sign in again.

If sign-in suddenly stops working after many wrong tries, wait 5 minutes and try again. The app limits attempts to protect accounts from password guessing.

---

## Light and dark mode

Click the **sun / moon button** at the top right (on every screen, including sign-in).

- In dark mode the button shows a **sun**. Click it to switch to light.
- In light mode it shows a **moon**. Click it to switch to dark.

The app remembers your choice on that device. Until you choose, it follows your computer's setting.

---

## Categories

A category is a label for a kind of spending, such as *Food* or *Rent*. Every expense belongs to exactly one category.

> Create at least one category **before** adding an expense.

| To… | Do this |
|-----|---------|
| **Add** | Open **🏷️ Categories**, type a name, click **Add**. |
| **Rename** | Click the pencil icon on the category, change the name, click **Save**. |
| **Delete** | Tick the box next to one or more categories, then click **Delete (N)**. |

A category that still has expenses can't be deleted. Delete or move those expenses first (see the FAQ).

---

## Adding an expense

1. Open **➕ New Expense**.
2. Fill in:
   - **Amount**: how much you spent (must be more than 0).
   - **Category**: pick one.
   - **Date**: defaults to today. Change it for older purchases.
   - **Description** *(optional)*: a short note such as "Lunch with Sam".
3. Click **Save Entry**.

A green message confirms it was saved.

---

## My Expenses

Open **📋 My Expenses** to see everything you've recorded, newest first. **50 expenses** are shown per page. Use **← Prev** and **Next →** at the bottom to move between pages.

- **Filter** by month and by category using the dropdowns at the top. The total at the top always covers *all* matching expenses, not only the page you're looking at.
- **Edit:** click the pencil on a row, change the values, then save.
- **Delete several at once:** tick the rows you want (the box in the header selects every row on the page), then click **Delete Selected (N)**.

---

## Overview

Open **📊 Overview** for the big picture.

- **Year and Month dropdowns** change both charts. Month is greyed out until you choose a specific year.
- **Category Breakdown:** horizontal bars showing each category's share of your spending.
- **Monthly Trend:** one bar per month. Your most expensive month is highlighted.
- **Import / Export** card at the bottom (see below).

---

## Import and export

On the **Overview** tab, the **📁 Import / Export** card has two modes. Switch between them with the buttons at the top of the card.

### 🧾 Expenses only (CSV, works with Excel and Google Sheets)

**Export**
1. Choose a **From** and **To** date. They're pre-filled from the Year/Month you're viewing.
2. Click **⬇ Download**.

**Import**
1. Click **Upload** and choose a `.csv` file.
2. The file must have a header row with the columns **Amount**, **Category** and **Date**. **Description** is optional, and an **ID** column is ignored.

   ```csv
   ID,Amount,Description,Category,Date
   1,22000.00,Monthly house rent,Rent,2023-01-01
   2,1626.50,Lunch at cafe,Dining Out,2023-01-02
   ```
3. Dates use the format `YYYY-MM-DD`.

What to expect:
- **Missing categories are created for you.**
- **Duplicates are skipped.** An expense identical to one you already have (same category, amount, description and date) is not added twice. You can safely re-import a file you exported earlier.
- **All or nothing.** If any row has a problem, nothing is imported and you get a list of the problems to fix.
- **Limits:** up to 1,000 rows and 2 MB per file.

### 🗂 Whole account (JSON backup)

Use this to back up or move **everything**: categories, expenses, recurring templates and spending groups.

- **Export all** downloads one `.json` file.
- **Import all** restores from one. It only **adds** things; it never deletes or overwrites what you have, and it skips what already exists. Like the CSV import, it's all or nothing.
- Backups link records by category **name**, so a file from one account can be restored into a different account.
- Limit: 5 MB per file.

---

## Recurring expenses

For bills that repeat every month. You set them up once, then add them as real expenses whenever you like.

1. Open **🔁 Recurring**.
2. **Create a template:** enter Amount, Category and Description, then click **Add**.
3. **Use templates:** tick one or more, choose a date, and click **Add to Expenses**. They now appear in **My Expenses** on that date.
   - If a template has already been added this calendar month you'll see a **warning**, but the expenses are still created. Check you didn't add it twice by mistake.
4. The **summary bar** at the bottom shows your total monthly commitment across all templates.

Templates are not expenses by themselves. Nothing is spent until you click **Add to Expenses**.

---

## Spending tab

Compare categories with each other.

1. Click one or more **category chips** to select them. **Select all** and **Clear** are shortcuts.
2. Pick a **date range**: All time · This month · This year · Last 3 months · Last month · Custom.
3. Each selected category gets a card showing:
   - **All-time total:** everything you've ever spent in it, whatever date range is chosen.
   - **Monthly bars:** one bar per month. All bars use the same scale, so you can compare categories fairly.
4. When two or more categories have data, a **Combined total** appears.

### Saved groups

Tired of re-selecting the same categories? Save them.

- Select your categories, type a name, and press **Enter** (or click **Save group**).
- A green chip appears. Click it any time to reselect those categories.
- Click the **×** on a chip to delete the group.

Groups are stored in your account, so they appear on all your devices.

---

## Sign out

Click **Sign Out** (top right). The server immediately ends your session.

---

## FAQ

**Can I use it on my phone and laptop at the same time?**
Yes. Each device has its own session. Signing out on one doesn't sign out the others.

**I forgot my password.**
There's no reset button yet. Ask whoever runs the app to reset it in the database.

**Why can't I delete a category?**
It still has expenses. Open **My Expenses**, filter by that category, delete (or edit) those expenses, then try again. This protects you from accidentally losing records.

**On the Spending tab, the all-time total doesn't match my date range. Is that a bug?**
No. The all-time total always covers your whole history. Only the monthly bars follow the date range you chose.

**My import said "nothing imported".**
Look at the list of problems under the Upload button. Typical causes: a missing `Amount`, `Category` or `Date` column, a date not written as `YYYY-MM-DD`, an amount of zero or less, or more than 1,000 rows. Fix the file and try again. Nothing was changed, so retrying is safe.

**It said some rows were skipped as duplicates.**
Those expenses already existed, so they weren't added again. This is normal.

**The page looks too bright or too dark.**
Use the sun/moon button at the top right. See [Light and dark mode](#light-and-dark-mode).
