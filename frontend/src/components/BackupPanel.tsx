import { useState, useCallback } from 'react';
import { useFileImport } from '../hooks/useFileImport';
import type { BackupImportResult } from '../hooks/useImportExport';
import { PANEL_STYLES, PANEL_BTN_CLASS, DataRow, ImportErrors } from './importUi';

interface Props {
    // Injected so the panel never touches apiFetch directly (DIP).
    exportBackup: () => Promise<boolean>;
    importBackup: (file: File) => Promise<BackupImportResult>;
    // Called after an import that succeeded, so the parent can reload.
    onImported:   () => void;
}

function plural(n: number, one: string, many: string): string {
    return `${n} ${n === 1 ? one : many}`;
}

export default function BackupPanel({ exportBackup, importBackup, onImported }: Props) {
    const [exporting,   setExporting]   = useState(false);
    const [exportError, setExportError] = useState(false);
    const { inputRef, busy, result, open, onChange } = useFileImport(
        importBackup,
        res => { if (res.ok) onImported(); },
    );

    const handleExport = useCallback(async () => {
        setExportError(false);
        setExporting(true);
        try {
            setExportError(!(await exportBackup()));
        } finally {
            setExporting(false);
        }
    }, [exportBackup]);

    const s = result?.ok ? result.summary : null;
    const skipped = s ? s.expensesSkipped + s.recurringSkipped + s.groupsSkipped : 0;

    const status = (exportError || s || result) ? (
        <div className="space-y-1">
            {exportError && (
                <p className="text-xs font-semibold" style={PANEL_STYLES.error}>Export failed — please try again.</p>
            )}
            {s && (
                <p className="text-xs font-semibold" style={PANEL_STYLES.ok}>
                    ✅ Imported {plural(s.expensesImported, 'expense', 'expenses')},{' '}
                    {plural(s.recurringImported, 'recurring template', 'recurring templates')},{' '}
                    {plural(s.groupsImported, 'spending group', 'spending groups')}
                    {s.categoriesCreated > 0 && `, ${plural(s.categoriesCreated, 'new category', 'new categories')}`}.
                    {skipped > 0 && ` Skipped ${skipped} already present.`}
                </p>
            )}
            {result && !result.ok && <ImportErrors message={result.message} problems={result.problems} />}
        </div>
    ) : null;

    return (
        <DataRow
            label="Full backup"
            hint="JSON with categories, expenses, recurring and spending groups. Import only adds — nothing is overwritten."
            status={status}
        >
            <button onClick={handleExport} disabled={exporting} className={PANEL_BTN_CLASS} style={PANEL_STYLES.btn}>
                {exporting ? '⏳ Exporting…' : '⬇ Export all'}
            </button>
            <input
                ref={inputRef}
                type="file"
                accept=".json,application/json"
                onChange={onChange}
                className="hidden"
                aria-label="Import full backup JSON file"
            />
            <button onClick={open} disabled={busy} className={PANEL_BTN_CLASS} style={PANEL_STYLES.btn}>
                {busy ? '⏳ Importing…' : '⬆ Import all'}
            </button>
        </DataRow>
    );
}
