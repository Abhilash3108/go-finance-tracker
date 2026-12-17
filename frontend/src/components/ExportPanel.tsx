import { useState, useEffect, useRef, useCallback } from 'react';
import { PANEL_STYLES, PANEL_BTN_CLASS, DataRow } from './importUi';

/** The period the Overview is currently showing ('all' = no bound). */
export interface ExportScope {
    year:  string;
    month: string;
}

interface Props {
    // Injected so the panel never touches apiFetch directly (DIP).
    fetchExport: (from: string, to: string) => Promise<void>;
    scope:       ExportScope;
}

const INPUT_STYLE = {
    background: 'rgb(var(--fg) / 0.06)',
    border: '1px solid rgb(var(--fg) / 0.1)',
    color: 'var(--text-soft)',
    colorScheme: 'var(--color-scheme)' as string,
} as React.CSSProperties;

/** First/last day of the scope as YYYY-MM-DD; '' when the year is 'all'. */
function toIsoDate(year: string, month: string, side: 'from' | 'to'): string {
    if (year === 'all') return '';
    if (month !== 'all') {
        const m = month.padStart(2, '0');
        if (side === 'from') return `${year}-${m}-01`;
        const lastDay = new Date(parseInt(year, 10), parseInt(month, 10), 0).getDate();
        return `${year}-${m}-${String(lastDay).padStart(2, '0')}`;
    }
    return side === 'from' ? `${year}-01-01` : `${year}-12-31`;
}

export default function ExportPanel({ fetchExport, scope }: Props) {
    const [from,      setFrom]      = useState('');
    const [to,        setTo]        = useState('');
    const [exporting, setExporting] = useState(false);
    const [error,     setError]     = useState('');

    // When the user changes the Overview's year/month, pre-fill the range to
    // match. Compares against the previous scope, so nothing is pre-filled on mount.
    const lastScope = useRef(scope);
    useEffect(() => {
        const prev = lastScope.current;
        if (prev.year === scope.year && prev.month === scope.month) return;
        lastScope.current = scope;
        setFrom(toIsoDate(scope.year, scope.month, 'from'));
        setTo(toIsoDate(scope.year, scope.month, 'to'));
    }, [scope.year, scope.month]);

    const handleFrom = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setFrom(e.target.value);
        setError('');
    }, []);

    const handleTo = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setTo(e.target.value);
        setError('');
    }, []);

    const handleExport = useCallback(async () => {
        if (from && to && from > to) {
            setError('"From" date must be before "To" date.');
            return;
        }
        setError('');
        setExporting(true);
        try {
            await fetchExport(from, to);
        } finally {
            setExporting(false);
        }
    }, [fetchExport, from, to]);

    return (
        <DataRow
            label="Export CSV"
            hint="Pick a date range, or leave both empty to export everything."
            status={error && <p className="text-xs font-semibold" style={PANEL_STYLES.error}>{error}</p>}
        >
            <input
                type="date"
                value={from}
                onChange={handleFrom}
                className="rounded-xl px-3 py-2 text-xs font-semibold outline-none"
                style={INPUT_STYLE}
                aria-label="Export from date"
            />
            <span className="text-xs" style={PANEL_STYLES.label}>→</span>
            <input
                type="date"
                value={to}
                onChange={handleTo}
                className="rounded-xl px-3 py-2 text-xs font-semibold outline-none"
                style={INPUT_STYLE}
                aria-label="Export to date"
            />
            <button onClick={handleExport} disabled={exporting} className={PANEL_BTN_CLASS} style={PANEL_STYLES.btn}>
                {exporting ? '⏳ Exporting…' : '⬇ Download'}
            </button>
        </DataRow>
    );
}
