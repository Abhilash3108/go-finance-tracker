// Look-and-feel shared by the CSV and JSON import panels.

export const PANEL_STYLES = {
    label: { color: 'var(--text-muted)' } as React.CSSProperties,
    btn: {
        background: 'linear-gradient(135deg, #6366f1, #8b5cf6)',
        boxShadow: '0 4px 14px rgba(99,102,241,0.35)',
        color: '#fff',
    } as React.CSSProperties,
    hint:  { color: 'var(--text-faint)' } as React.CSSProperties,
    ok:    { color: 'rgb(var(--green-rgb))' } as React.CSSProperties,
    error: { color: 'rgb(var(--red-rgb))' } as React.CSSProperties,
};

export const PANEL_BTN_CLASS =
    'flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-bold transition-all disabled:opacity-50';

export function PanelLabel({ children }: { children: React.ReactNode }) {
    return (
        <span className="text-xs font-semibold uppercase tracking-widest" style={PANEL_STYLES.label}>
            {children}
        </span>
    );
}

/**
 * One labelled row of the Import / Export card: a fixed-width label, the
 * controls, then an optional muted hint and status line aligned underneath.
 */
export function DataRow({ label, hint, status, children }: {
    label:     string;
    hint?:     string;
    status?:   React.ReactNode;
    children:  React.ReactNode;
}) {
    return (
        <div className="py-3 space-y-1.5">
            <div className="flex flex-wrap items-center gap-2">
                <div className="w-28 shrink-0"><PanelLabel>{label}</PanelLabel></div>
                {children}
            </div>
            {hint && <p className="text-[11px] sm:pl-[7.5rem]" style={PANEL_STYLES.hint}>{hint}</p>}
            {status && <div className="sm:pl-[7.5rem]">{status}</div>}
        </div>
    );
}

/** The server's error message plus its per-row problems, if any. */
export function ImportErrors({ message, problems }: { message: string; problems: string[] }) {
    return (
        <div className="text-xs font-semibold space-y-0.5" style={PANEL_STYLES.error}>
            <p>{message}</p>
            {problems.map((p, i) => <p key={i} className="font-normal">{p}</p>)}
        </div>
    );
}
