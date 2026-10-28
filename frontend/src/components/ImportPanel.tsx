import { useRef, useState, useCallback } from 'react';
import type { ImportResult } from '../hooks/useExpenseData';

interface Props {
    // Injected so the panel never touches apiFetch directly (DIP).
    importExpenses: (file: File) => Promise<ImportResult>;
    // Called after a successful import that added rows, so the parent can reload.
    onImported:     () => void;
}

const STYLES = {
    label: { color: 'rgba(255,255,255,0.4)' } as React.CSSProperties,
    btn: {
        background: 'linear-gradient(135deg, #6366f1, #8b5cf6)',
        boxShadow: '0 4px 14px rgba(99,102,241,0.35)',
        color: '#fff',
    } as React.CSSProperties,
    ok:    { color: '#34d399' } as React.CSSProperties,
    error: { color: '#f87171' } as React.CSSProperties,
};

export default function ImportPanel({ importExpenses, onImported }: Props) {
    const fileInputRef = useRef<HTMLInputElement>(null);
    const [importing, setImporting] = useState(false);
    const [result,    setResult]    = useState<ImportResult | null>(null);

    const handleFile = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        e.target.value = ''; // allow re-selecting the same file
        if (!file) return;
        setResult(null);
        setImporting(true);
        try {
            const res = await importExpenses(file);
            setResult(res);
            if (res.ok && res.imported > 0) onImported();
        } finally {
            setImporting(false);
        }
    }, [importExpenses, onImported]);

    return (
        <div className="space-y-2">
            <div className="flex flex-wrap gap-2 items-center">
                <span className="text-xs font-semibold uppercase tracking-widest" style={STYLES.label}>
                    Import CSV
                </span>
                <input
                    ref={fileInputRef}
                    type="file"
                    accept=".csv,text/csv"
                    onChange={handleFile}
                    className="hidden"
                    aria-label="Import expenses CSV file"
                />
                <button
                    onClick={() => fileInputRef.current?.click()}
                    disabled={importing}
                    className="flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-bold transition-all disabled:opacity-50"
                    style={STYLES.btn}
                >
                    {importing ? '⏳ Importing…' : '⬆ Upload'}
                </button>
                <span className="text-xs" style={STYLES.label}>
                    Columns: Amount, Description, Category, Date (YYYY-MM-DD)
                </span>
            </div>
            {result?.ok && (
                <p className="text-xs font-semibold" style={STYLES.ok}>
                    ✅ {result.imported} imported
                    {result.skipped > 0 && `, ${result.skipped} duplicate${result.skipped > 1 ? 's' : ''} skipped`}
                    {result.categoriesCreated > 0 && `, ${result.categoriesCreated} new categor${result.categoriesCreated > 1 ? 'ies' : 'y'} created`}.
                </p>
            )}
            {result && !result.ok && (
                <div className="text-xs font-semibold space-y-0.5" style={STYLES.error}>
                    <p>{result.message}</p>
                    {result.problems.map((p, i) => <p key={i} className="font-normal">{p}</p>)}
                </div>
            )}
        </div>
    );
}
