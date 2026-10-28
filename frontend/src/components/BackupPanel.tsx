import { useRef, useState, useCallback } from 'react';
import type { BackupImportResult } from '../hooks/useExpenseData';

interface Props {
    // Injected so the panel never touches apiFetch directly (DIP).
    exportBackup: () => Promise<boolean>;
    importBackup: (file: File) => Promise<BackupImportResult>;
    // Called after an import that changed data, so the parent can reload.
    onImported:   () => void;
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

const BTN_CLASS = 'flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-bold transition-all disabled:opacity-50';

function plural(n: number, one: string, many: string): string {
    return `${n} ${n === 1 ? one : many}`;
}

export default function BackupPanel({ exportBackup, importBackup, onImported }: Props) {
    const fileInputRef = useRef<HTMLInputElement>(null);
    const [exporting,   setExporting]   = useState(false);
    const [importing,   setImporting]   = useState(false);
    const [exportError, setExportError] = useState(false);
    const [result,      setResult]      = useState<BackupImportResult | null>(null);

    const handleExport = useCallback(async () => {
        setExportError(false);
        setExporting(true);
        try {
            setExportError(!(await exportBackup()));
        } finally {
            setExporting(false);
        }
    }, [exportBackup]);

    const handleFile = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        e.target.value = ''; // allow re-selecting the same file
        if (!file) return;
        setResult(null);
        setImporting(true);
        try {
            const res = await importBackup(file);
            setResult(res);
            if (res.ok) onImported();
        } finally {
            setImporting(false);
        }
    }, [importBackup, onImported]);

    const s = result?.ok ? result.summary : null;

    return (
        <div className="space-y-2">
            <div className="flex flex-wrap gap-2 items-center">
                <span className="text-xs font-semibold uppercase tracking-widest" style={STYLES.label}>
                    Full Backup (JSON)
                </span>
                <button onClick={handleExport} disabled={exporting} className={BTN_CLASS} style={STYLES.btn}>
                    {exporting ? '⏳ Exporting…' : '⬇ Export all data'}
                </button>
                <input
                    ref={fileInputRef}
                    type="file"
                    accept=".json,application/json"
                    onChange={handleFile}
                    className="hidden"
                    aria-label="Import full backup JSON file"
                />
                <button
                    onClick={() => fileInputRef.current?.click()}
                    disabled={importing}
                    className={BTN_CLASS}
                    style={STYLES.btn}
                >
                    {importing ? '⏳ Importing…' : '⬆ Import all data'}
                </button>
                <span className="text-xs" style={STYLES.label}>
                    Categories, expenses, recurring and spending groups. Import only adds — nothing is overwritten.
                </span>
            </div>
            {exportError && (
                <p className="text-xs font-semibold" style={STYLES.error}>Export failed — please try again.</p>
            )}
            {s && (
                <p className="text-xs font-semibold" style={STYLES.ok}>
                    ✅ Imported {plural(s.expensesImported, 'expense', 'expenses')},{' '}
                    {plural(s.recurringImported, 'recurring template', 'recurring templates')},{' '}
                    {plural(s.groupsImported, 'spending group', 'spending groups')}
                    {s.categoriesCreated > 0 && `, ${plural(s.categoriesCreated, 'new category', 'new categories')}`}.
                    {(s.expensesSkipped + s.recurringSkipped + s.groupsSkipped) > 0 &&
                        ` Skipped ${s.expensesSkipped + s.recurringSkipped + s.groupsSkipped} already present.`}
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
