import { useFileImport } from '../hooks/useFileImport';
import type { ImportResult } from '../hooks/useImportExport';
import { PANEL_STYLES, PANEL_BTN_CLASS, DataRow, ImportErrors } from './importUi';

interface Props {
    // Injected so the panel never touches apiFetch directly (DIP).
    importExpenses: (file: File) => Promise<ImportResult>;
    // Called after a successful import that added rows, so the parent can reload.
    onImported:     () => void;
}

export default function ImportPanel({ importExpenses, onImported }: Props) {
    const { inputRef, busy, result, open, onChange } = useFileImport(
        importExpenses,
        res => { if (res.ok && res.imported > 0) onImported(); },
    );

    const status = result?.ok ? (
        <p className="text-xs font-semibold" style={PANEL_STYLES.ok}>
            ✅ {result.imported} imported
            {result.skipped > 0 && `, ${result.skipped} duplicate${result.skipped > 1 ? 's' : ''} skipped`}
            {result.categoriesCreated > 0 && `, ${result.categoriesCreated} new categor${result.categoriesCreated > 1 ? 'ies' : 'y'} created`}.
        </p>
    ) : result ? (
        <ImportErrors message={result.message} problems={result.problems} />
    ) : null;

    return (
        <DataRow
            label="Import CSV"
            hint="Columns: Amount, Description, Category, Date (YYYY-MM-DD). Up to 1,000 rows; duplicates are skipped."
            status={status}
        >
            <input
                ref={inputRef}
                type="file"
                accept=".csv,text/csv"
                onChange={onChange}
                className="hidden"
                aria-label="Import expenses CSV file"
            />
            <button onClick={open} disabled={busy} className={PANEL_BTN_CLASS} style={PANEL_STYLES.btn}>
                {busy ? '⏳ Importing…' : '⬆ Upload'}
            </button>
        </DataRow>
    );
}
