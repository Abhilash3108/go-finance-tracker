import { useState, useCallback, useMemo } from 'react';
import type { Expense, Category, CategoryPercentage, MonthlySummary, RecurringExpense, RecurringSummary, CategoryBreakdown, SpendingGroup } from '../types';
import { apiFetch } from '../api';

export interface ExpenseData {
    expenses:                 Expense[];
    categories:               Category[];
    availableYears:           string[];
    recurringItems:           RecurringExpense[];
    recurringSummary:         RecurringSummary;
    fetchData:                () => Promise<void>;
    fetchRecurring:           () => Promise<void>;
    fetchRecurringSummary:    () => Promise<void>;
    fetchCategoryPercent:     (year: string, month: string) => Promise<CategoryPercentage[]>;
    fetchMonthlyTrend:        (year: string, month: string) => Promise<MonthlySummary[]>;
    fetchCategoryBreakdown:   (categoryIds: number[], from: string, to: string) => Promise<CategoryBreakdown[]>;
    fetchGroups:              ()                                                 => Promise<SpendingGroup[]>;
    saveGroup:                (name: string, categoryIds: number[])              => Promise<SpendingGroup | null>;
    deleteGroup:              (id: number)                                       => Promise<void>;
    fetchExport:              (from: string, to: string) => Promise<void>;
    importExpenses:           (file: File) => Promise<ImportResult>;
    exportBackup:             () => Promise<boolean>;
    importBackup:             (file: File) => Promise<BackupImportResult>;
}

export type ImportResult =
    | { ok: true;  imported: number; skipped: number; categoriesCreated: number }
    | { ok: false; message: string; problems: string[] };

export interface BackupSummary {
    categoriesCreated: number;
    expensesImported:  number;
    expensesSkipped:   number;
    recurringImported: number;
    recurringSkipped:  number;
    groupsImported:    number;
    groupsSkipped:     number;
}

export type BackupImportResult =
    | { ok: true;  summary: BackupSummary }
    | { ok: false; message: string; problems: string[] };

// Saves a fetched file response through the browser's download mechanism.
async function saveDownload(res: Response, fallbackName: string): Promise<void> {
    const blob = await res.blob();
    const url  = URL.createObjectURL(blob);
    const a    = document.createElement('a');
    // Prefer the filename the server suggested via Content-Disposition.
    const cd    = res.headers.get('Content-Disposition') ?? '';
    const match = cd.match(/filename="([^"]+)"/);
    a.download = match ? match[1] : fallbackName;
    a.href     = url;
    a.style.display = 'none';
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
}

// Reads the server's error body from a failed import ({error, problems} JSON or plain text).
async function readImportError(res: Response): Promise<{ message: string; problems: string[] }> {
    let message = 'Import failed.';
    let problems: string[] = [];
    const text = await res.text();
    try {
        const body = JSON.parse(text);
        message  = body.error ?? message;
        problems = Array.isArray(body.problems) ? body.problems : [];
    } catch {
        message = text.trim() || message;
    }
    return { message, problems };
}

/**
 * Owns all remote data for the authenticated dashboard.
 * Centralises fetching so Dashboard only handles rendering and action wiring.
 *
 * fetchCategoryPercent is injected into DashboardView so that view never
 * imports apiFetch directly — satisfying the Dependency Inversion principle.
 */
export function useExpenseData(): ExpenseData {
    const [expenses,          setExpenses]          = useState<Expense[]>([]);
    const [categories,        setCategories]        = useState<Category[]>([]);
    const [recurringItems,    setRecurringItems]    = useState<RecurringExpense[]>([]);
    const [recurringSummary,  setRecurringSummary]  = useState<RecurringSummary>({ count: 0, total: 0 });

    const fetchData = useCallback(async () => {
        try {
            const [expRes, catRes] = await Promise.all([
                apiFetch('/api/expenses'),
                apiFetch('/api/categories'),
            ]);
            if (expRes.ok) setExpenses(await expRes.json());
            if (catRes.ok) setCategories(await catRes.json());
        } catch (err) {
            console.error('Fetch error:', err);
        }
    }, []);

    // Derived from expenses already in memory — no extra API call
    const availableYears = useMemo(() =>
        Array.from(new Set(
            expenses
                .map(e => e.createdAt?.substring(0, 4))
                .filter((y): y is string => Boolean(y)),
        )).sort().reverse(),
    [expenses]);

    // Injected into DashboardView so the view never touches apiFetch directly
    const fetchCategoryPercent = useCallback(async (
        year:  string,
        month: string,
    ): Promise<CategoryPercentage[]> => {
        const params = new URLSearchParams();
        if (year  !== 'all') params.set('year',  year);
        if (month !== 'all') params.set('month', month);
        const qs  = params.toString();
        try {
            const res = await apiFetch(
                `/api/expenses/category-percentage${qs ? `?${qs}` : ''}`,
            );
            if (!res.ok) return [];
            return await res.json();
        } catch {
            return [];
        }
    }, []);

    const fetchMonthlyTrend = useCallback(async (
        year:  string,
        month: string,
    ): Promise<MonthlySummary[]> => {
        const params = new URLSearchParams();
        if (year  !== 'all') params.set('year',  year);
        if (month !== 'all') params.set('month', month);
        const qs  = params.toString();
        try {
            const res = await apiFetch(
                `/api/reports/monthly${qs ? `?${qs}` : ''}`,
            );
            if (!res.ok) return [];
            return await res.json();
        } catch {
            return [];
        }
    }, []);

    // Fetch (or refresh) recurring expense templates only — lightweight, called
    // when the Recurring tab is first opened or after a CRUD action there.
    const fetchRecurring = useCallback(async () => {
        try {
            const res = await apiFetch('/api/recurring');
            if (res.ok) setRecurringItems(await res.json());
        } catch (err) {
            console.error('fetchRecurring error:', err);
        }
    }, []);

    // Fetch the server-computed count + total for the recurring tab summary bar.
    // Called in parallel with fetchRecurring so both resolve in one round-trip.
    const fetchRecurringSummary = useCallback(async () => {
        try {
            const res = await apiFetch('/api/recurring/summary');
            if (res.ok) setRecurringSummary(await res.json());
        } catch (err) {
            console.error('fetchRecurringSummary error:', err);
        }
    }, []);

    // Fetches per-category monthly breakdown for selected category IDs.
    // 'from' / 'to' are "YYYY-MM-DD" strings, or '' to omit the bound.
    // Returns [] on error so SpendingView renders an empty state gracefully.
    const fetchCategoryBreakdown = useCallback(async (
        categoryIds: number[],
        from: string,
        to:   string,
    ): Promise<CategoryBreakdown[]> => {
        if (categoryIds.length === 0) return [];
        const params = new URLSearchParams();
        categoryIds.forEach(id => params.append('categories', String(id)));
        if (from) params.set('from', from);
        if (to)   params.set('to',   to);
        try {
            const res = await apiFetch(`/api/reports/category-breakdown?${params.toString()}`);
            if (!res.ok) return [];
            return res.json();
        } catch {
            return [];
        }
    }, []);

    const fetchGroups = useCallback(async (): Promise<SpendingGroup[]> => {
        try {
            const res = await apiFetch('/api/spending-groups');
            if (!res.ok) return [];
            return res.json();
        } catch { return []; }
    }, []);

    const saveGroup = useCallback(async (
        name: string, categoryIds: number[],
    ): Promise<SpendingGroup | null> => {
        try {
            const res = await apiFetch('/api/spending-groups', {
                method: 'POST',
                body: JSON.stringify({ name, categoryIds }),
            });
            if (!res.ok) return null;
            return res.json();
        } catch { return null; }
    }, []);

    const deleteGroup = useCallback(async (id: number): Promise<void> => {
        try {
            await apiFetch(`/api/spending-groups/delete?id=${id}`, { method: 'DELETE' });
        } catch { /* ignore */ }
    }, []);

    // Triggers a CSV download for the given date range.
    // 'from' / 'to' are "YYYY-MM-DD" strings, or '' to omit the bound.
    const fetchExport = useCallback(async (from: string, to: string): Promise<void> => {
        const params = new URLSearchParams();
        if (from) params.set('from', from);
        if (to)   params.set('to',   to);
        const qs  = params.toString();
        try {
            const res = await apiFetch(`/api/expenses/export${qs ? `?${qs}` : ''}`);
            if (!res.ok) return;
            await saveDownload(res, 'expenses.csv');
        } catch (err) {
            console.error('fetchExport error:', err);
        }
    }, []);

    // Uploads a CSV (same layout as the export). All-or-nothing on the server.
    const importExpenses = useCallback(async (file: File): Promise<ImportResult> => {
        try {
            const res = await apiFetch('/api/expenses/import', {
                method:  'POST',
                headers: { 'Content-Type': 'text/csv' },
                body:    await file.text(),
            });
            if (!res.ok) {
                return { ok: false, ...(await readImportError(res)) };
            }
            const data = await res.json();
            await fetchData();
            return {
                ok: true,
                imported:          Number(data.imported)          || 0,
                skipped:           Number(data.skipped)           || 0,
                categoriesCreated: Number(data.categoriesCreated) || 0,
            };
        } catch {
            return { ok: false, message: 'Could not reach the server — please try again.', problems: [] };
        }
    }, [fetchData]);

    // Downloads everything (categories, expenses, recurring, spending groups) as JSON.
    const exportBackup = useCallback(async (): Promise<boolean> => {
        try {
            const res = await apiFetch('/api/backup/export');
            if (!res.ok) return false;
            await saveDownload(res, 'finance-backup.json');
            return true;
        } catch {
            return false;
        }
    }, []);

    // Restores a JSON backup (add-only, all-or-nothing on the server).
    const importBackup = useCallback(async (file: File): Promise<BackupImportResult> => {
        try {
            const res = await apiFetch('/api/backup/import', {
                method: 'POST',
                body:   await file.text(),
            });
            if (!res.ok) {
                return { ok: false, ...(await readImportError(res)) };
            }
            const summary = await res.json();
            await Promise.all([fetchData(), fetchRecurring(), fetchRecurringSummary()]);
            return { ok: true, summary };
        } catch {
            return { ok: false, message: 'Could not reach the server — please try again.', problems: [] };
        }
    }, [fetchData, fetchRecurring, fetchRecurringSummary]);

    return {
        expenses, categories, availableYears, recurringItems, recurringSummary,
        fetchData, fetchRecurring, fetchRecurringSummary,
        fetchCategoryPercent, fetchMonthlyTrend, fetchCategoryBreakdown,
        fetchGroups, saveGroup, deleteGroup, fetchExport, importExpenses,
        exportBackup, importBackup,
    };
}
