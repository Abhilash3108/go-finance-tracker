import { useMemo, useEffect, useCallback } from 'react';
import type {
    User, TabName,
    ExpenseActions, CategoryActions, ExpenseViewerActions, RecurringActions, SpendingActions,
    NewExpense, UpdateExpensePayload, NewRecurringExpense,
} from './types';
import { TABS } from './types';
import { apiFetch } from './api';
import { useExpenseData } from './hooks/useExpenseData';
import { useRecurringData } from './hooks/useRecurringData';
import { useReports } from './hooks/useReports';
import { useImportExport } from './hooks/useImportExport';
import AddExpense    from './views/AddExpense';
import Categories    from './views/Categories';
import ExpenseViewer from './views/ExpenseViewer';
import DashboardView from './views/DashboardView';
import RecurringView from './views/RecurringView';
import SpendingView  from './views/SpendingView';
import ImportPanel   from './components/ImportPanel';
import BackupPanel   from './components/BackupPanel';
import ExportPanel   from './components/ExportPanel';
import DataToolsCard from './components/DataToolsCard';
import ThemeToggle  from './components/ThemeToggle';
import { useState } from 'react';

// Runs an API call and returns `fallback` on a network failure, so UI state
// (saving/deleting flags) never gets stuck on a rejected promise.
async function safe<T>(fn: () => Promise<T>, fallback: T): Promise<T> {
    try {
        return await fn();
    } catch (err) {
        console.error('API error:', err);
        return fallback;
    }
}

const idParams = (ids: number[]) => ids.map(id => `id=${id}`).join('&');

interface Props {
    user:     User;
    onLogout: () => void;
}

const TAB_ICONS: Record<TabName, string> = {
    dashboard:  '📊',
    add:        '➕',
    categories: '🏷️',
    viewer:     '📋',
    recurring:  '🔁',
    spending:   '🔍',
};

const TAB_LABELS: Record<TabName, string> = {
    dashboard:  'Overview',
    add:        'New Expense',
    categories: 'Categories',
    viewer:     'My Expenses',
    recurring:  'Recurring',
    spending:   'Spending',
};

// ---------------------------------------------------------------------------
// Static style constants
// ---------------------------------------------------------------------------

const STYLES = {
    root:      { background: 'transparent' } as React.CSSProperties,
    nav:       { background: 'var(--nav-bg)', borderBottom: '1px solid var(--nav-border)', backdropFilter: 'blur(16px) saturate(160%)', WebkitBackdropFilter: 'blur(16px) saturate(160%)' } as React.CSSProperties,
    brandAccent: { background: 'linear-gradient(135deg, #6366f1, #a855f7)', WebkitBackgroundClip: 'text', backgroundClip: 'text', color: 'transparent' } as React.CSSProperties,
    logoMark:  { background: 'linear-gradient(135deg, #6366f1, #8b5cf6)' } as React.CSSProperties,
    userBadge: { background: 'rgba(99,102,241,0.15)', color: 'rgb(var(--accent-rgb))', border: '1px solid rgba(99,102,241,0.25)' } as React.CSSProperties,
    signOut:   { background: 'rgba(239,68,68,0.12)', color: 'rgb(var(--red-rgb))', border: '1px solid rgba(239,68,68,0.2)' } as React.CSSProperties,
    signOutHover: { background: 'rgba(239,68,68,0.22)' } as React.CSSProperties,
    signOutLeave: { background: 'rgba(239,68,68,0.12)' } as React.CSSProperties,
    tabBar:    { background: 'rgb(var(--fg) / 0.05)', border: '1px solid var(--panel-border)' } as React.CSSProperties,
    tabActive: { background: 'linear-gradient(135deg, #6366f1, #8b5cf6)', color: '#fff', boxShadow: '0 4px 16px rgba(99,102,241,0.35)' } as React.CSSProperties,
    tabInactive: { color: 'var(--text-muted)', background: 'transparent' } as React.CSSProperties,
    panel:     { background: 'var(--panel-bg)', border: '1px solid var(--panel-border)', boxShadow: 'var(--panel-shadow)', backdropFilter: 'blur(14px)', WebkitBackdropFilter: 'blur(14px)' } as React.CSSProperties,
} as const;

export default function Dashboard({ user, onLogout }: Props) {
    const [activeTab, setActiveTab] = useState<TabName>('dashboard');
    const { categories, availableMonths, availableYears, fetchData, fetchExpensePage } = useExpenseData();
    const { recurringItems, recurringSummary, fetchRecurring, fetchRecurringSummary } = useRecurringData();
    const {
        fetchCategoryPercent, fetchMonthlyTrend, fetchCategoryBreakdown,
        fetchGroups, saveGroup, deleteGroup,
    } = useReports();

    const refreshRecurring = useCallback(
        async () => { await Promise.all([fetchRecurring(), fetchRecurringSummary()]); },
        [fetchRecurring, fetchRecurringSummary],
    );
    const { fetchExport, importExpenses, exportBackup, importBackup } = useImportExport({
        refreshExpenses: fetchData,
        refreshRecurring,
    });

    // Bumped after an import so the Overview tab reloads its charts.
    const [overviewVersion, setOverviewVersion] = useState(0);
    const handleImported = useCallback(() => setOverviewVersion(v => v + 1), []);

    useEffect(() => { fetchData(); }, [fetchData]);

    // ---------------------------------------------------------------------------
    // Action objects — memoised so child components never see stale references
    // and React.memo'd children don't re-render on every Dashboard render.
    // ---------------------------------------------------------------------------

    const expenseActions = useMemo<ExpenseActions>(() => ({
        addExpense: (payload: NewExpense) =>
            safe(async () => (await apiFetch('/api/expenses', { method: 'POST', body: JSON.stringify(payload) })).ok, false),
    }), []);

    const categoryActions = useMemo<CategoryActions>(() => ({
        addCategory: (name: string) =>
            safe(async () => (await apiFetch('/api/categories', { method: 'POST', body: JSON.stringify({ name }) })).ok, false),
        updateCategory: (id: number, name: string) =>
            safe(async () => (await apiFetch(`/api/categories?id=${id}`, { method: 'PUT', body: JSON.stringify({ name }) })).ok, false),
        deleteCategories: async (ids: number[]) => {
            await safe(() => apiFetch(`/api/categories/delete?${idParams(ids)}`, { method: 'DELETE' }), null);
        },
    }), []);

    const expenseViewerActions = useMemo<ExpenseViewerActions>(() => ({
        fetchExpensePage,
        updateExpense: (id: number, payload: UpdateExpensePayload) =>
            safe(async () => (await apiFetch(`/api/expenses?id=${id}`, { method: 'PUT', body: JSON.stringify(payload) })).ok, false),
        deleteExpenses: async (ids: number[]) => {
            await safe(() => apiFetch(`/api/expenses/delete?${idParams(ids)}`, { method: 'DELETE' }), null);
        },
    }), [fetchExpensePage]);

    const recurringActions = useMemo<RecurringActions>(() => ({
        addRecurring: (payload: NewRecurringExpense) =>
            safe(async () => (await apiFetch('/api/recurring', { method: 'POST', body: JSON.stringify(payload) })).ok, false),
        updateRecurring: (id: number, payload: NewRecurringExpense) =>
            safe(async () => (await apiFetch(`/api/recurring?id=${id}`, { method: 'PUT', body: JSON.stringify(payload) })).ok, false),
        deleteRecurring: async (ids: number[]) => {
            await safe(() => apiFetch(`/api/recurring/delete?${idParams(ids)}`, { method: 'DELETE' }), null);
        },
        dumpRecurring: (ids: number[], date: string) =>
            safe(async () => {
                const res = await apiFetch('/api/recurring/dump', {
                    method: 'POST',
                    body: JSON.stringify({ ids, date }),
                });
                return res.ok ? await res.json() : null;
            }, null),
        fetchRecurringSummary,
    }), [fetchRecurringSummary]);

    const spendingActions = useMemo<SpendingActions>(() => ({
        fetchCategoryBreakdown,
        fetchGroups,
        saveGroup,
        deleteGroup,
    }), [fetchCategoryBreakdown, fetchGroups, saveGroup, deleteGroup]);

    // Load recurring templates + summary when the user first visits that tab.
    // Both fetches are stable callbacks — they fire in parallel, one round-trip.
    useEffect(() => {
        if (activeTab === 'recurring') {
            Promise.all([fetchRecurring(), fetchRecurringSummary()]);
        }
    }, [activeTab, fetchRecurring, fetchRecurringSummary]);

    return (
        <div className="min-h-screen" style={STYLES.root}>

            {/* Top nav */}
            <header className="sticky top-0 z-20 px-4 sm:px-6 py-4 flex justify-between items-center" style={STYLES.nav}>
                <div className="flex items-center gap-3">
                    <div
                        className="w-8 h-8 rounded-xl flex items-center justify-center text-sm font-black text-on-accent"
                        style={STYLES.logoMark}
                    >
                        ₹
                    </div>
                    <span className="font-extrabold text-fg text-lg tracking-tight">Finance <span style={STYLES.brandAccent}>Tracker</span></span>
                </div>
                <div className="flex items-center gap-2 sm:gap-3">
                    <ThemeToggle />
                    <span className="hidden sm:inline text-xs px-3 py-1.5 rounded-full font-medium" style={STYLES.userBadge}>
                        {user.email}
                    </span>
                    <button
                        onClick={onLogout}
                        className="text-xs font-bold px-4 py-2 rounded-xl transition-all"
                        style={STYLES.signOut}
                        onMouseEnter={e => Object.assign((e.currentTarget as HTMLButtonElement).style, STYLES.signOutHover)}
                        onMouseLeave={e => Object.assign((e.currentTarget as HTMLButtonElement).style, STYLES.signOutLeave)}
                    >
                        Sign Out
                    </button>
                </div>
            </header>

            <div className="max-w-6xl mx-auto px-4 sm:px-6 py-6 sm:py-8">

                {/* Tab bar — overflow-x-auto prevents clipping on narrow screens */}
                <nav
                    className="flex gap-1 mb-6 sm:mb-8 p-1.5 rounded-2xl w-fit max-w-full overflow-x-auto"
                    style={STYLES.tabBar}
                >
                    {TABS.map(tab => {
                        const active = activeTab === tab;
                        return (
                            <button
                                key={tab}
                                onClick={() => setActiveTab(tab)}
                                className="flex items-center gap-1.5 px-3 py-2 sm:px-5 sm:py-2.5 rounded-xl text-xs sm:text-sm font-bold transition-all whitespace-nowrap"
                                style={active ? STYLES.tabActive : STYLES.tabInactive}
                            >
                                <span>{TAB_ICONS[tab]}</span>
                                {TAB_LABELS[tab]}
                            </button>
                        );
                    })}
                </nav>

                {/* Main panel */}
                <div key={activeTab} className="ft-rise rounded-3xl p-4 sm:p-8" style={STYLES.panel}>
                    {activeTab === 'add'        && <AddExpense    categories={categories} actions={expenseActions}           onSaved={fetchData} />}
                    {activeTab === 'categories' && <Categories    categories={categories} actions={categoryActions}           onChanged={fetchData} />}
                    {activeTab === 'viewer'     && <ExpenseViewer availableMonths={availableMonths} categories={categories} actions={expenseViewerActions} onChanged={fetchData} />}
                    {activeTab === 'dashboard'  && <DashboardView categories={categories} availableYears={availableYears} fetchCategoryPercent={fetchCategoryPercent} fetchMonthlyTrend={fetchMonthlyTrend}
                        fetchGroups={fetchGroups} userId={user.id}
                        refreshKey={overviewVersion}
                        renderTools={scope => (
                            <DataToolsCard
                                expenseTools={<>
                                    <ExportPanel fetchExport={fetchExport} scope={scope} />
                                    <ImportPanel importExpenses={importExpenses} onImported={handleImported} />
                                </>}
                                accountTools={<BackupPanel exportBackup={exportBackup} importBackup={importBackup} onImported={handleImported} />}
                            />
                        )}
                    />}
                    {activeTab === 'recurring'  && <RecurringView items={recurringItems} categories={categories} actions={recurringActions} summary={recurringSummary} onChanged={() => { fetchRecurring(); fetchRecurringSummary(); }} onDumped={fetchData} />}
                    {activeTab === 'spending'   && <SpendingView  categories={categories} actions={spendingActions} />}
                </div>

            </div>
        </div>
    );
}

