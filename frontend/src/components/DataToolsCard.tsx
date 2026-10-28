import { useState } from 'react';
import { PANEL_STYLES } from './importUi';

type DataMode = 'expenses' | 'account';

const DATA_MODES: { id: DataMode; label: string; hint: string }[] = [
    { id: 'expenses', label: '🧾 Expenses only', hint: 'Spreadsheet-friendly CSV of your expenses.' },
    { id: 'account',  label: '🗂 Whole account',  hint: 'Everything in one JSON file: categories, expenses, recurring templates and spending groups.' },
];

const STYLES = {
    card: {
        background: 'rgba(255,255,255,0.03)',
        border: '1px solid rgba(255,255,255,0.07)',
    } as React.CSSProperties,
    toggleTrack: {
        background: 'rgba(255,255,255,0.04)',
        border: '1px solid rgba(255,255,255,0.07)',
    } as React.CSSProperties,
    toggleOn: {
        background: 'linear-gradient(135deg, #6366f1, #8b5cf6)',
        boxShadow: '0 4px 14px rgba(99,102,241,0.35)',
        color: '#fff',
    } as React.CSSProperties,
    toggleOff: { color: 'rgba(255,255,255,0.45)', background: 'transparent' } as React.CSSProperties,
};

interface Props {
    // The tools for each mode are supplied by the caller; the card only owns
    // the open/closed state and the mode toggle. Both stay mounted (just hidden)
    // so each tool keeps its own state while the card is collapsed or switched.
    expenseTools: React.ReactNode;
    accountTools: React.ReactNode;
}

export default function DataToolsCard({ expenseTools, accountTools }: Props) {
    const [open, setOpen] = useState(false);
    const [mode, setMode] = useState<DataMode>('expenses');

    return (
        <div className="rounded-2xl" style={STYLES.card}>
            <button
                type="button"
                onClick={() => setOpen(o => !o)}
                aria-expanded={open}
                className="w-full flex items-center justify-between px-5 py-3 text-left"
            >
                <span className="text-sm font-bold text-white">📁 Import / Export</span>
                <span className="flex items-center gap-3 text-xs" style={PANEL_STYLES.label}>
                    <span className="hidden sm:inline">CSV · Full backup</span>
                    <span aria-hidden="true">{open ? '▲' : '▼'}</span>
                </span>
            </button>

            <div className={open ? 'px-5 pb-3 space-y-2' : 'hidden'}>
                <div
                    className="flex gap-1 p-1 rounded-xl w-full sm:w-fit"
                    style={STYLES.toggleTrack}
                    role="group"
                    aria-label="Choose what to import or export"
                >
                    {DATA_MODES.map(m => (
                        <button
                            key={m.id}
                            type="button"
                            onClick={() => setMode(m.id)}
                            aria-pressed={mode === m.id}
                            className="flex-1 sm:flex-none px-4 py-2 rounded-lg text-xs font-bold transition-all"
                            style={mode === m.id ? STYLES.toggleOn : STYLES.toggleOff}
                        >
                            {m.label}
                        </button>
                    ))}
                </div>
                <p className="text-[11px]" style={PANEL_STYLES.label}>
                    {DATA_MODES.find(m => m.id === mode)?.hint}
                </p>

                <div className={mode === 'expenses' ? 'divide-y divide-white/10' : 'hidden'}>{expenseTools}</div>
                <div className={mode === 'account'  ? 'divide-y divide-white/10' : 'hidden'}>{accountTools}</div>
            </div>
        </div>
    );
}
