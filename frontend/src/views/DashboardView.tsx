import { useState, useMemo, useEffect, useCallback, useRef } from 'react';
import type { Category, CategoryPercentage, MonthlySummary, SpendingGroup, Exclusions } from '../types';
import CategoryFilter from '../components/CategoryFilter';
import ExcludeDropdown from '../components/ExcludeDropdown';
import { useExclusions } from '../hooks/useExclusions';
import type { ExportScope } from '../components/ExportPanel';

interface Props {
    categories:           Category[];
    availableYears:       string[];
    // All injected from useExpenseData — view never touches apiFetch directly (DIP).
    fetchCategoryPercent: (year: string, month: string, excluded: Exclusions) => Promise<CategoryPercentage[]>;
    fetchMonthlyTrend:    (year: string, month: string, excluded: Exclusions) => Promise<MonthlySummary[]>;
    fetchGroups:          () => Promise<SpendingGroup[]>;
    userId:               number;
    // Bump to make the view reload its data (e.g. after an import elsewhere).
    refreshKey:           number;
    // Renders the import/export tools for the period currently shown, so this
    // view does not need to know what those tools are.
    renderTools?:         (scope: ExportScope) => React.ReactNode;
}

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

const BAR_GRADIENTS = [
    'linear-gradient(90deg, #6366f1, #8b5cf6)',
    'linear-gradient(90deg, #06b6d4, #3b82f6)',
    'linear-gradient(90deg, #10b981, #059669)',
    'linear-gradient(90deg, #f59e0b, #ef4444)',
    'linear-gradient(90deg, #ec4899, #8b5cf6)',
    'linear-gradient(90deg, #14b8a6, #06b6d4)',
];
const BAR_DOT_COLORS = ['#818cf8', '#38bdf8', '#34d399', '#fbbf24', '#f472b6', '#2dd4bf'];

const MONTH_NAMES = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'];

const MONTHS = [
    { value: '1',  label: 'January'   },
    { value: '2',  label: 'February'  },
    { value: '3',  label: 'March'     },
    { value: '4',  label: 'April'     },
    { value: '5',  label: 'May'       },
    { value: '6',  label: 'June'      },
    { value: '7',  label: 'July'      },
    { value: '8',  label: 'August'    },
    { value: '9',  label: 'September' },
    { value: '10', label: 'October'   },
    { value: '11', label: 'November'  },
    { value: '12', label: 'December'  },
];

// ---------------------------------------------------------------------------
// Static style constants
// ---------------------------------------------------------------------------

const STYLES = {
    totalCard: {
        background: 'linear-gradient(135deg, rgba(99,102,241,0.2), rgba(139,92,246,0.2))',
        border: '1px solid rgba(99,102,241,0.3)',
    } as React.CSSProperties,
    totalLabel:   { color: 'rgb(var(--accent-rgb) / 0.7)' } as React.CSSProperties,

    statCard: {
        background: 'rgb(var(--fg) / 0.04)',
        border: '1px solid rgb(var(--fg) / 0.08)',
    } as React.CSSProperties,
    statLabel:    { color: 'var(--text-faint)' } as React.CSSProperties,
    statSub:      { color: 'rgb(var(--violet-rgb))' } as React.CSSProperties,
    statSubMuted: { color: 'var(--text-faint)' } as React.CSSProperties,

    sectionCard: {
        background: 'rgb(var(--fg) / 0.03)',
        border: '1px solid rgb(var(--fg) / 0.07)',
    } as React.CSSProperties,
    sectionLabel: { color: 'var(--text-muted)' } as React.CSSProperties,

    barTrack:  { background: 'rgb(var(--fg) / 0.07)' } as React.CSSProperties,
    barGlow:   { boxShadow: '0 0 8px rgba(99,102,241,0.4)' } as React.CSSProperties,
    pctColor:  { color: 'var(--text-faint)' } as React.CSSProperties,

    // Monthly trend bar column
    trendBarTrack: {
        background: 'rgb(var(--fg) / 0.06)',
        borderRadius: '6px 6px 0 0',
    } as React.CSSProperties,
    trendLabel: { color: 'var(--text-faint)' } as React.CSSProperties,
    trendAmt:   { color: 'var(--text-soft)' } as React.CSSProperties,
    trendPeak:  { color: 'rgb(var(--accent-rgb))' } as React.CSSProperties,

    emptyBox: {
        background: 'rgb(var(--fg) / 0.03)',
        border: '1px solid rgb(var(--fg) / 0.07)',
    } as React.CSSProperties,
    emptySubtext: { color: 'var(--text-faint)' } as React.CSSProperties,

    select: {
        background: 'rgb(var(--fg) / 0.06)',
        border: '1px solid rgb(var(--fg) / 0.1)',
        color: 'var(--text-soft)',
    } as React.CSSProperties,
    selectActive: {
        background: 'rgba(99,102,241,0.15)',
        border: '1px solid rgba(99,102,241,0.5)',
        color: 'rgb(var(--accent-rgb))',
    } as React.CSSProperties,

    scopeBadge: {
        background: 'rgba(99,102,241,0.12)',
        border: '1px solid rgba(99,102,241,0.25)',
        color: 'rgb(var(--accent-rgb))',
    } as React.CSSProperties,

    skeletonBlock: { background: 'rgb(var(--fg) / 0.08)' } as React.CSSProperties,

} as const;

// ---------------------------------------------------------------------------
// Helpers defined outside component — never recreated on render
// ---------------------------------------------------------------------------

/** Parse "YYYY-MM-DD" → short label e.g. "Jun 2024" */
function monthLabel(isoDate: string): string {
    const parts = isoDate.split('-');
    const m = parseInt(parts[1], 10) - 1;
    return `${MONTH_NAMES[m] ?? parts[1]} ${parts[0]}`;
}

/** Short label for narrow bars e.g. "Jun" */
function monthShort(isoDate: string): string {
    const parts = isoDate.split('-');
    const m = parseInt(parts[1], 10) - 1;
    return MONTH_NAMES[m] ?? parts[1];
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------

export default function DashboardView({
    categories,
    availableYears,
    fetchCategoryPercent,
    fetchMonthlyTrend,
    fetchGroups,
    userId,
    refreshKey,
    renderTools,
}: Props) {
    const [categoryFilter, setCategoryFilter] = useState('all');
    const [year,    setYear]    = useState(() => String(new Date().getFullYear()));
    const [month,   setMonth]   = useState(() => String(new Date().getMonth() + 1));

    const [pctData,   setPctData]   = useState<CategoryPercentage[]>([]);
    const [trendData, setTrendData] = useState<MonthlySummary[]>([]);
    const [loading,   setLoading]   = useState(true);
    const [loaded,    setLoaded]    = useState(false);
    const { groups, excluded, toggle, clear } = useExclusions(userId, fetchGroups, refreshKey);

    // Names of what is ticked; ids of deleted groups/categories drop out.
    const excludedNames = useMemo(() => [
        ...groups.filter(g => excluded.groupIds.includes(g.id)),
        ...categories.filter(c => excluded.categoryIds.includes(c.id)),
    ].map(x => x.name), [groups, categories, excluded]);
    const excludedLabel = excludedNames.join(', ');

    // Only the latest request may update the screen: several boxes can be ticked
    // before an earlier response arrives.
    const latestRequest = useRef(0);


    // Single effect — both API calls share the same scope
    // Both callbacks are stable (useCallback in hook), so this fires only
    // when the user actually changes a filter.
    const load = useCallback(async () => {
        const request = ++latestRequest.current;
        setLoading(true);
        const [pct, trend] = await Promise.all([
            fetchCategoryPercent(year, month, excluded),
            fetchMonthlyTrend(year, month, excluded),
        ]);
        if (request !== latestRequest.current) return;
        setPctData(pct);
        setTrendData(trend);
        setLoading(false);
        setLoaded(true);
    }, [fetchCategoryPercent, fetchMonthlyTrend, year, month, excluded, refreshKey]);

    useEffect(() => { load(); }, [load]);

    const handleYearChange = useCallback((e: React.ChangeEvent<HTMLSelectElement>) => {
        const val = e.target.value;
        setYear(val);
        if (val === 'all') setMonth('all');
    }, []);

    const handleMonthChange = useCallback((e: React.ChangeEvent<HTMLSelectElement>) => {
        const val = e.target.value;
        setMonth(val);
    }, []);

    // ---------------------------------------------------------------------------
    // Derived: category stats — recomputes only when categoryFilter or pctData changes
    // ---------------------------------------------------------------------------
    const { total, topSpend, count, sorted } = useMemo(() => {
        const disp = categoryFilter === 'all'
            ? pctData
            : pctData.filter(d => d.categoryName === categoryFilter);

        // Backend returns one row per (year, category) when year=all — aggregate
        // by categoryName first so totals and percentages are correct across all years.
        const map = new Map<string, number>();
        for (const d of disp) {
            map.set(d.categoryName, (map.get(d.categoryName) ?? 0) + d.totalAmount);
        }

        const tot = [...map.values()].reduce((sum, v) => sum + v, 0);
        const merged = [...map.entries()].map(([categoryName, totalAmount]) => ({
            categoryName,
            totalAmount,
            percentage: tot > 0 ? (totalAmount / tot) * 100 : 0,
        }));

        const top = merged.length > 0
            ? merged.reduce((a, b) => a.totalAmount > b.totalAmount ? a : b)
            : null;
        return {
            total:    tot,
            topSpend: top,
            count:    merged.length,
            sorted:   [...merged].sort((a, b) => b.totalAmount - a.totalAmount),
        };
    }, [categoryFilter, pctData]);

    // trendData is already ordered ASC from the backend — use directly.
    // Only the max value needs computing.
    const trendMax = useMemo(
        () => trendData.reduce((m, d) => Math.max(m, d.totalAmount), 0),
        [trendData],
    );

    // ---------------------------------------------------------------------------
    // Scope badge label
    // ---------------------------------------------------------------------------
    const scopeLabel = useMemo(() => {
        if (year === 'all') return 'All time';
        const monthName = month !== 'all'
            ? MONTHS.find(m => m.value === month)?.label
            : null;
        return monthName ? `${monthName} ${year}` : year;
    }, [year, month]);

    // ---------------------------------------------------------------------------
    // Render
    // ---------------------------------------------------------------------------
    return (
        <div className="space-y-6">

            {/* ── Header + filters ───────────────────────────────────────── */}
            <div className="flex flex-wrap gap-3 items-center justify-between">
                <div className="flex items-center gap-3 flex-wrap">
                    <h2 className="text-xl font-black text-fg">Overview</h2>
                    <span className="text-xs font-semibold px-2.5 py-1 rounded-full" style={STYLES.scopeBadge}>
                        {scopeLabel}
                    </span>
                </div>

                <div className="flex flex-wrap gap-2 items-center">
                    {/* Year */}
                    <select
                        value={year}
                        onChange={handleYearChange}
                        className="rounded-xl px-3 py-2 text-xs font-semibold outline-none appearance-none cursor-pointer"
                        style={year !== 'all' ? STYLES.selectActive : STYLES.select}
                    >
                        <option value="all">All Years</option>
                        {availableYears.map(y => (
                            <option key={y} value={y}>{y}</option>
                        ))}
                    </select>

                    {/* Month — disabled until a year is chosen */}
                    <select
                        value={month}
                        onChange={handleMonthChange}
                        disabled={year === 'all'}
                        className="rounded-xl px-3 py-2 text-xs font-semibold outline-none appearance-none cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
                        style={month !== 'all' ? STYLES.selectActive : STYLES.select}
                    >
                        <option value="all">All Months</option>
                        {MONTHS.map(m => (
                            <option key={m.value} value={m.value}>{m.label}</option>
                        ))}
                    </select>

                    {/* Saved groups and categories to leave out — applied by the server */}
                    <ExcludeDropdown
                        groups={groups}
                        categories={categories}
                        excluded={excluded}
                        count={excludedNames.length}
                        onToggle={toggle}
                        onClear={clear}
                    />

                    {/* Category filter — client-side only, no extra fetch */}
                    <div className="w-40">
                        <CategoryFilter
                            categories={categories}
                            value={categoryFilter}
                            onChange={setCategoryFilter}
                            dark
                        />
                    </div>
                </div>
            </div>

            {renderTools?.({ year, month })}

            {/* ── Loading skeleton ───────────────────────────────────────── */}
            {!loaded ? (
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                    {[0, 1, 2].map(i => (
                        <div key={i} className="rounded-2xl p-6 animate-pulse" style={STYLES.statCard}>
                            <div className="h-3 w-20 rounded mb-4" style={STYLES.skeletonBlock} />
                            <div className="h-8 w-32 rounded"       style={STYLES.skeletonBlock} />
                        </div>
                    ))}
                </div>
            ) : (
                <div className={loading ? 'space-y-6 opacity-60' : 'space-y-6'}>
                    {/* ── Stat cards ─────────────────────────────────────── */}
                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">

                        <div className="rounded-2xl p-6" style={STYLES.totalCard}>
                            <p className="text-xs font-semibold uppercase tracking-widest mb-2" style={STYLES.totalLabel}>
                                Total Spent
                            </p>
                            <p className="text-3xl sm:text-4xl font-black text-fg break-all">
                                ₹{total.toLocaleString('en-IN', { minimumFractionDigits: 2 })}
                            </p>
                            {excludedLabel && (
                                <p className="text-sm mt-1 truncate" style={STYLES.statSubMuted} title={excludedLabel}>
                                    excluding {excludedLabel}
                                </p>
                            )}
                        </div>

                        <div className="rounded-2xl p-6" style={STYLES.statCard}>
                            <p className="text-xs font-semibold uppercase tracking-widest mb-2" style={STYLES.statLabel}>
                                Top Category
                            </p>
                            {topSpend ? (
                                <>
                                    <p className="text-xl font-black text-fg truncate">{topSpend.categoryName}</p>
                                    <p className="text-sm mt-1 font-semibold" style={STYLES.statSub}>
                                        ₹{topSpend.totalAmount.toFixed(2)} · {topSpend.percentage.toFixed(1)}%
                                    </p>
                                </>
                            ) : (
                                <p className="text-fg font-bold">—</p>
                            )}
                        </div>

                        <div className="rounded-2xl p-6" style={STYLES.statCard}>
                            <p className="text-xs font-semibold uppercase tracking-widest mb-2" style={STYLES.statLabel}>
                                Categories
                            </p>
                            <p className="text-4xl font-black text-fg">{count}</p>
                            <p className="text-sm mt-1" style={STYLES.statSubMuted}>with expenses</p>
                        </div>
                    </div>

                    {pctData.length === 0 && trendData.length === 0 ? (
                        /* ── Empty state ────────────────────────────────── */
                        <div className="rounded-2xl p-12 text-center" style={STYLES.emptyBox}>
                            <p className="text-4xl mb-3">📊</p>
                            <p className="font-bold text-fg">No data for this period</p>
                            <p className="text-sm mt-1" style={STYLES.emptySubtext}>
                                {excludedLabel
                                    ? `Nothing left after excluding ${excludedLabel}.`
                                    : year === 'all'
                                        ? 'Add some expenses to see your breakdown.'
                                        : 'Try a different year or month.'}
                            </p>
                        </div>
                    ) : (
                        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 items-start">

                            {/* ── Category Breakdown ───────────────────── */}
                            <div className="rounded-2xl p-6 space-y-5" style={STYLES.sectionCard}>
                                <h3 className="text-sm font-bold uppercase tracking-widest" style={STYLES.sectionLabel}>
                                    Category Breakdown
                                </h3>

                                {sorted.length === 0 ? (
                                    <p className="text-sm py-4 text-center" style={STYLES.emptySubtext}>
                                        No categories match the current filter.
                                    </p>
                                ) : sorted.map((c, i) => {
                                    const colorIdx = i % BAR_GRADIENTS.length;
                                    return (
                                        <div key={c.categoryName} className="space-y-1.5">
                                            <div className="flex justify-between items-baseline gap-2">
                                                <div className="flex items-center gap-2 min-w-0">
                                                    <span
                                                        className="w-2 h-2 rounded-full shrink-0 inline-block"
                                                        style={{ background: BAR_DOT_COLORS[colorIdx] }}
                                                    />
                                                    <span className="text-sm font-semibold text-fg truncate">
                                                        {c.categoryName}
                                                    </span>
                                                </div>
                                                <div className="text-right shrink-0">
                                                    <span className="text-sm font-bold text-fg">
                                                        ₹{c.totalAmount.toFixed(2)}
                                                    </span>
                                                    <span className="text-xs ml-2 font-semibold" style={STYLES.pctColor}>
                                                        {c.percentage.toFixed(1)}%
                                                    </span>
                                                </div>
                                            </div>
                                            <div className="h-2 rounded-full overflow-hidden" style={STYLES.barTrack}>
                                                <div
                                                    className="h-full rounded-full"
                                                    style={{
                                                        width: `${Math.min(c.percentage, 100)}%`,
                                                        background: BAR_GRADIENTS[colorIdx],
                                                        transition: 'width 0.8s cubic-bezier(0.4,0,0.2,1)',
                                                        ...STYLES.barGlow,
                                                    }}
                                                />
                                            </div>
                                        </div>
                                    );
                                })}
                            </div>

                            {/* ── Monthly Trend ────────────────────────── */}
                            <div className="rounded-2xl p-6" style={STYLES.sectionCard}>
                                <h3 className="text-sm font-bold uppercase tracking-widest mb-6" style={STYLES.sectionLabel}>
                                    Monthly Trend
                                    {month !== 'all' && (
                                        <span className="ml-2 normal-case font-normal text-xs" style={STYLES.pctColor}>
                                            (single month selected)
                                        </span>
                                    )}
                                </h3>

                                {trendData.length === 0 ? (
                                    <p className="text-sm py-4 text-center" style={STYLES.emptySubtext}>
                                        No monthly data for this period.
                                    </p>
                                ) : (
                                    /* Vertical bar chart */
                                    <div className="flex items-stretch gap-1.5 h-40 overflow-x-auto pb-1">
                                        {trendData.map(row => {
                                            const heightPct = trendMax > 0
                                                ? (row.totalAmount / trendMax) * 100
                                                : 0;
                                            const isPeak = row.totalAmount === trendMax;
                                            return (
                                                <div
                                                    key={row.month}
                                                    className="flex flex-col items-center gap-1 flex-1 min-w-[36px] group"
                                                    title={`${monthLabel(row.month)}: ₹${row.totalAmount.toFixed(2)}`}
                                                >
                                                    {/* Amount label — visible on hover or for peak */}
                                                    <span
                                                        className="text-[10px] font-bold opacity-0 group-hover:opacity-100 transition-opacity whitespace-nowrap"
                                                        style={isPeak ? STYLES.trendPeak : STYLES.trendAmt}
                                                    >
                                                        ₹{row.totalAmount >= 1000
                                                            ? `${(row.totalAmount / 1000).toFixed(1)}k`
                                                            : row.totalAmount.toFixed(0)}
                                                    </span>

                                                    {/* Bar */}
                                                    <div className="w-full relative flex-1 min-h-0" style={STYLES.trendBarTrack}>
                                                        <div
                                                            className="absolute bottom-0 left-0 w-full rounded-t-md"
                                                            style={{
                                                                height: `${Math.max(heightPct, 4)}%`,
                                                                background: isPeak
                                                                    ? 'linear-gradient(180deg, rgb(var(--accent-rgb)), #6366f1)'
                                                                    : 'linear-gradient(180deg, rgba(99,102,241,0.5), rgba(99,102,241,0.2))',
                                                                transition: 'height 0.7s cubic-bezier(0.4,0,0.2,1)',
                                                            }}
                                                        />
                                                    </div>

                                                    {/* Month label */}
                                                    <span
                                                        className="flex flex-col items-center leading-tight"
                                                        style={isPeak ? STYLES.trendPeak : STYLES.trendLabel}
                                                    >
                                                        <span className="text-[10px] font-semibold">{monthShort(row.month)}</span>
                                                        {/* With "All years" selected the month alone is ambiguous — show the year too. */}
                                                        {year === 'all' && (
                                                            <span className="text-[9px] font-medium opacity-70">{row.month.slice(0, 4)}</span>
                                                        )}
                                                    </span>
                                                </div>
                                            );
                                        })}
                                    </div>
                                )}

                                {/* Peak month callout */}
                                {trendData.length > 1 && trendMax > 0 && (() => {
                                    const peak = trendData.find(r => r.totalAmount === trendMax)!;
                                    return (
                                        <p className="text-xs mt-4" style={STYLES.trendLabel}>
                                            Peak:{' '}
                                            <span className="font-bold" style={STYLES.trendPeak}>
                                                {monthLabel(peak.month)}
                                            </span>
                                            {' — '}
                                            ₹{peak.totalAmount.toLocaleString('en-IN', { minimumFractionDigits: 2 })}
                                        </p>
                                    );
                                })()}
                            </div>

                        </div>
                    )}
                </div>
            )}
        </div>
    );
}
