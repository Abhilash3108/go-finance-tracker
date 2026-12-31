import { useState, useRef, useCallback } from 'react';
import type { Category, Exclusions, SpendingGroup } from '../types';
import { useClickOutside } from '../hooks/useClickOutside';

interface Props {
    groups:     SpendingGroup[];
    categories: Category[];
    excluded:   Exclusions;
    count:      number;   // how many of the listed items are ticked
    onToggle:   (kind: keyof Exclusions, id: number) => void;
    onClear:    () => void;
}

const TRIGGER: React.CSSProperties = {
    background: 'rgb(var(--fg) / 0.06)',
    border: '1px solid rgb(var(--fg) / 0.1)',
    color: 'var(--text-soft)',
};
const TRIGGER_ACTIVE: React.CSSProperties = {
    background: 'rgba(99,102,241,0.15)',
    border: '1px solid rgba(99,102,241,0.5)',
    color: 'rgb(var(--accent-rgb))',
};
const PANEL: React.CSSProperties = {
    background: 'var(--popover)',
    border: '1px solid rgb(var(--fg) / 0.1)',
    boxShadow: '0 16px 40px var(--shadow-ink)',
};
const HEADING: React.CSSProperties = { color: 'var(--text-faint)' };

/** One dropdown to tick any number of saved groups and categories to leave out. */
export default function ExcludeDropdown({ groups, categories, excluded, count, onToggle, onClear }: Props) {
    const [open, setOpen] = useState(false);
    const containerRef    = useRef<HTMLDivElement>(null);
    useClickOutside(containerRef, useCallback(() => setOpen(false), []));

    const section = (title: string, kind: keyof Exclusions, items: { id: number; name: string }[]) =>
        items.length > 0 && (
            <div>
                <p className="px-4 pt-3 pb-1 text-[10px] font-bold uppercase tracking-widest" style={HEADING}>{title}</p>
                {items.map(item => (
                    <label key={item.id} className="flex items-center gap-2 px-4 py-2 text-sm cursor-pointer text-fg">
                        <input
                            type="checkbox"
                            checked={excluded[kind].includes(item.id)}
                            onChange={() => onToggle(kind, item.id)}
                            className="w-4 h-4 accent-indigo-500 shrink-0"
                        />
                        <span className="truncate">{item.name}</span>
                    </label>
                ))}
            </div>
        );

    return (
        <div ref={containerRef} className="relative" onKeyDown={e => { if (e.key === 'Escape') setOpen(false); }}>
            <button
                type="button"
                aria-expanded={open}
                onClick={() => setOpen(o => !o)}
                className="rounded-xl px-3 py-2 text-xs font-semibold outline-none cursor-pointer"
                style={count > 0 ? TRIGGER_ACTIVE : TRIGGER}
            >
                {count > 0 ? `Exclude (${count})` : 'Exclude'} ▾
            </button>

            {open && (
                <div className="absolute right-0 z-30 mt-1 w-56 rounded-xl overflow-hidden" style={PANEL}>
                    <div className="max-h-64 overflow-y-auto">
                        {section('Saved groups', 'groupIds', groups)}
                        {section('Categories', 'categoryIds', categories)}
                    </div>
                    {count > 0 && (
                        <button type="button" onClick={onClear} className="w-full px-4 py-2 text-xs font-bold text-fg" style={{ borderTop: PANEL.border }}>
                            Clear all
                        </button>
                    )}
                </div>
            )}
        </div>
    );
}
