import { useCallback } from 'react';
import { apiFetch } from '../api';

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

export interface ImportExport {
    fetchExport:    (from: string, to: string) => Promise<void>;
    importExpenses: (file: File) => Promise<ImportResult>;
    exportBackup:   () => Promise<boolean>;
    importBackup:   (file: File) => Promise<BackupImportResult>;
}

interface Deps {
    // Called after an import so the app's lists reload. Injected, so this hook
    // does not need to know which hooks own that data.
    refreshExpenses:  () => Promise<void>;
    refreshRecurring: () => Promise<void>;
}

const UNREACHABLE = 'Could not reach the server — please try again.';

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

/** Everything that moves data in or out as a file: expense CSV and the full JSON backup. */
export function useImportExport({ refreshExpenses, refreshRecurring }: Deps): ImportExport {
    // Triggers a CSV download for the given date range.
    // 'from' / 'to' are "YYYY-MM-DD" strings, or '' to omit the bound.
    const fetchExport = useCallback(async (from: string, to: string): Promise<void> => {
        const params = new URLSearchParams();
        if (from) params.set('from', from);
        if (to)   params.set('to',   to);
        const qs = params.toString();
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
            await refreshExpenses();
            return {
                ok: true,
                imported:          Number(data.imported)          || 0,
                skipped:           Number(data.skipped)           || 0,
                categoriesCreated: Number(data.categoriesCreated) || 0,
            };
        } catch {
            return { ok: false, message: UNREACHABLE, problems: [] };
        }
    }, [refreshExpenses]);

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
            await Promise.all([refreshExpenses(), refreshRecurring()]);
            return { ok: true, summary };
        } catch {
            return { ok: false, message: UNREACHABLE, problems: [] };
        }
    }, [refreshExpenses, refreshRecurring]);

    return { fetchExport, importExpenses, exportBackup, importBackup };
}
