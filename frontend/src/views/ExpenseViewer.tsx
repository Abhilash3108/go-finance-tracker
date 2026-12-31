import { useState, useCallback, useMemo, useEffect, useRef } from 'react';
import type { Expense, ExpensePage, Category, ExpenseViewerActions } from '../types';
import { EXPENSE_PAGE_SIZE } from '../types';
import CategoryDropdown    from '../components/CategoryDropdown';
import CategoryFilter      from '../components/CategoryFilter';
import SelectAllCheckbox   from '../components/SelectAllCheckbox';
import { MIN_DATE, MAX_DATE } from '../utils/date';

interface Props {
    availableMonths: string[];   // 'YYYY-MM' months that have expenses, newest first
    categories: Category[];
    actions:    ExpenseViewerActions;
    onChanged:  () => void;
}

interface EditState {
    amount:      string;
    description: string;
    categoryId:  number;
    date:        string;   // 'YYYY-MM-DD'
}

// ---------------------------------------------------------------------------
// Static style constants
// ---------------------------------------------------------------------------

const STYLES = {
    iconMark:   { background: 'linear-gradient(135deg, #6366f1, #8b5cf6)' } as React.CSSProperties,
    deleteBtn:  { background: 'rgba(239,68,68,0.15)', color: 'rgb(var(--red-rgb))', border: '1px solid rgba(239,68,68,0.25)' } as React.CSSProperties,
    summaryBar: { background: 'rgba(99,102,241,0.08)', border: '1px solid rgba(99,102,241,0.2)' } as React.CSSProperties,
    summaryAmt: { color: 'rgb(var(--accent-rgb))' } as React.CSSProperties,
    summaryLbl: { color: 'rgb(var(--accent-rgb) / 0.7)' } as React.CSSProperties,
    tableWrap:  { border: '1px solid rgb(var(--fg) / 0.07)' } as React.CSSProperties,
    thead:      { background: 'rgb(var(--fg) / 0.04)', borderBottom: '1px solid rgb(var(--fg) / 0.07)' } as React.CSSProperties,
    th:         { color: 'var(--text-faint)' } as React.CSSProperties,
    tdDate:     { color: 'var(--text-muted)' } as React.CSSProperties,
    categoryTag: { background: 'rgba(99,102,241,0.18)', color: 'rgb(var(--accent-rgb))', border: '1px solid rgba(99,102,241,0.25)' } as React.CSSProperties,
    editInput:  { background: 'rgb(var(--fg) / 0.08)', border: '1px solid rgba(99,102,241,0.5)' } as React.CSSProperties,
    // colorScheme keeps the browser's calendar popup readable on either theme.
    editDate:   { background: 'rgb(var(--fg) / 0.08)', border: '1px solid rgba(99,102,241,0.5)', colorScheme: 'var(--color-scheme)' } as React.CSSProperties,
    saveBtn:    { background: 'rgba(99,102,241,0.25)', color: 'rgb(var(--accent-rgb))', border: '1px solid rgba(99,102,241,0.4)' } as React.CSSProperties,
    cancelBtn:  { background: 'rgb(var(--fg) / 0.05)', color: 'var(--text-muted)', border: '1px solid rgb(var(--fg) / 0.1)' } as React.CSSProperties,
    editBtn:    { background: 'rgb(var(--fg) / 0.05)', color: 'var(--text-faint)', border: '1px solid rgb(var(--fg) / 0.08)' } as React.CSSProperties,
    emptyBox:   { background: 'rgb(var(--fg) / 0.02)', border: '1px dashed rgb(var(--fg) / 0.1)' } as React.CSSProperties,
    pageBtn:    { background: 'rgb(var(--fg) / 0.06)', color: 'var(--text-soft)', border: '1px solid rgb(var(--fg) / 0.1)' } as React.CSSProperties,
    monthSelect: { background: 'rgb(var(--fg) / 0.06)', border: '1px solid rgb(var(--fg) / 0.1)', color: 'var(--text-soft)' } as React.CSSProperties,
} as const;

// ---------------------------------------------------------------------------
// Row background helper — defined outside component so it is never recreated
// ---------------------------------------------------------------------------

function getRowStyle(selected: Set<number>, id: number, idx: number): React.CSSProperties {
    return {
        borderBottom: '1px solid rgb(var(--fg) / 0.05)',
        background: selected.has(id)
            ? 'rgba(99,102,241,0.1)'
            : idx % 2 === 0 ? 'transparent' : 'rgb(var(--fg) / 0.015)',
    };
}

// ---------------------------------------------------------------------------
// ExpenseEditRow — isolated sub-component; receives only what it needs
// ---------------------------------------------------------------------------

interface EditRowProps {
    editState:  EditState;
    editError:  string;
    editLoading: boolean;
    categories: Category[];
    onChange:   (field: keyof EditState, value: string | number) => void;
    onSave:     () => void;
    onCancel:   () => void;
}

function ExpenseEditRow({
    editState, editError, editLoading, categories, onChange, onSave, onCancel,
}: EditRowProps) {
    const handleCategoryChange = useCallback(
        (id: number) => onChange('categoryId', id),
        [onChange],
    );

    // Enter saves and Escape cancels, in the date and amount fields.
    const handleKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'Enter')  onSave();
        if (e.key === 'Escape') onCancel();
    };

    return (
        <>
            {/* Date edit */}
            <td className="px-4 py-3">
                <input
                    type="date"
                    aria-label="Date"
                    min={MIN_DATE}
                    max={MAX_DATE}
                    value={editState.date}
                    onChange={e => onChange('date', e.target.value)}
                    onKeyDown={handleKeyDown}
                    className="rounded-lg px-2 py-1.5 text-sm text-fg outline-none"
                    style={STYLES.editDate}
                />
            </td>

            {/* Description edit */}
            <td className="px-4 py-3">
                <input
                    autoFocus
                    value={editState.description}
                    onChange={e => onChange('description', e.target.value)}
                    onKeyDown={e => { if (e.key === 'Escape') onCancel(); }}
                    placeholder="Description"
                    className="rounded-lg px-3 py-1.5 text-sm text-fg outline-none w-full"
                    style={STYLES.editInput}
                />
            </td>

            {/* Category edit */}
            <td className="px-4 py-3" style={{ minWidth: '160px', maxWidth: '200px' }}>
                <CategoryDropdown
                    categories={categories}
                    value={editState.categoryId || null}
                    onChange={handleCategoryChange}
                    dark
                />
            </td>

            {/* Amount edit */}
            <td className="px-4 py-3 text-right">
                <div className="flex flex-col items-end gap-1">
                    <div className="flex items-center gap-1">
                        <span className="text-xs" style={{ color: 'var(--text-faint)' }}>₹</span>
                        <input
                            type="number" step="0.01" min="0.01"
                            value={editState.amount}
                            onChange={e => onChange('amount', e.target.value)}
                            onKeyDown={handleKeyDown}
                            className="rounded-lg px-2 py-1.5 text-sm text-fg text-right outline-none w-24"
                            style={STYLES.editInput}
                        />
                    </div>
                    {editError && (
                        <span className="text-xs" style={{ color: 'rgb(var(--red-rgb))' }}>{editError}</span>
                    )}
                </div>
            </td>

            {/* Save / Cancel */}
            <td className="px-4 py-3">
                <div className="flex gap-1.5">
                    <button
                        onClick={onSave}
                        disabled={editLoading}
                        className="text-xs font-bold px-2.5 py-1.5 rounded-lg disabled:opacity-50"
                        style={STYLES.saveBtn}
                    >
                        {editLoading ? '…' : 'Save'}
                    </button>
                    <button
                        onClick={onCancel}
                        disabled={editLoading}
                        className="text-xs font-bold px-2.5 py-1.5 rounded-lg disabled:opacity-50"
                        style={STYLES.cancelBtn}
                    >
                        ✕
                    </button>
                </div>
            </td>
        </>
    );
}

// ---------------------------------------------------------------------------
// ExpenseViewer — owns filtering, selection, and edit orchestration
// ---------------------------------------------------------------------------

const EMPTY_PAGE: ExpensePage = { rows: [], total: 0, totalAmount: 0 };

export default function ExpenseViewer({ availableMonths, categories, actions, onChanged }: Props) {
    const [monthFilter,    setMonthFilter]    = useState(() => {
        const d = new Date();
        return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
    });
    const [categoryFilter, setCategoryFilter] = useState('all');
    const [page,           setPage]           = useState(0);
    const [data,           setData]           = useState<ExpensePage>(EMPTY_PAGE);
    const [loading,        setLoading]        = useState(true);
    const [loadFailed,     setLoadFailed]     = useState(false);
    const [selected,       setSelected]       = useState<Set<number>>(new Set());
    const [editingId,      setEditingId]      = useState<number | null>(null);
    const [editState,      setEditState]      = useState<EditState>({ amount: '', description: '', categoryId: 0, date: '' });
    const [editError,      setEditError]      = useState('');
    const [editLoading,    setEditLoading]    = useState(false);
    const [deleting,       setDeleting]       = useState(false);

    const rows       = data.rows;
    const pageCount  = Math.max(1, Math.ceil(data.total / EXPENSE_PAGE_SIZE));
    const firstShown = data.total === 0 ? 0 : page * EXPENSE_PAGE_SIZE + 1;
    const lastShown  = page * EXPENSE_PAGE_SIZE + rows.length;

    // The category dropdown works by name; the API filters by id.
    const categoryId = useMemo(
        () => categoryFilter === 'all' ? null : categories.find(c => c.name === categoryFilter)?.id ?? null,
        [categories, categoryFilter],
    );

    // Only the latest request may update the screen — a slow earlier response
    // (previous filter or page) must never overwrite a newer one.
    const latestRequest = useRef(0);

    const load = useCallback(async () => {
        const request = ++latestRequest.current;
        setLoading(true);
        const result = await actions.fetchExpensePage({ month: monthFilter, categoryId, page });
        if (request !== latestRequest.current) return;
        setLoading(false);
        if (!result) { setLoadFailed(true); return; }
        setLoadFailed(false);

        // Deleting the last row of the last page leaves this page past the end:
        // step back, which triggers a fresh load.
        const lastPage = Math.max(0, Math.ceil(result.total / EXPENSE_PAGE_SIZE) - 1);
        if (page > lastPage) { setPage(lastPage); return; }
        setData(result);
    }, [actions, monthFilter, categoryId, page]);

    useEffect(() => { load(); }, [load]);

    // Changing what is on screen drops the selection, so rows can never be
    // deleted while they are out of sight.
    const changeMonth = useCallback((value: string) => {
        setMonthFilter(value); setPage(0); setSelected(new Set());
    }, []);
    const changeCategory = useCallback((value: string) => {
        setCategoryFilter(value); setPage(0); setSelected(new Set());
    }, []);
    const goToPage = useCallback((next: number) => {
        setPage(next); setSelected(new Set());
    }, []);

    const toggle = useCallback((id: number) => {
        setSelected(prev => {
            const s = new Set(prev);
            s.has(id) ? s.delete(id) : s.add(id);
            return s;
        });
    }, []);

    // Select every row on the current page; deselect clears everything
    const selectAll   = useCallback(() => {
        setSelected(prev => {
            const s = new Set(prev);
            rows.forEach(e => s.add(e.id));
            return s;
        });
    }, [rows]);

    const deselectAll = useCallback(() => setSelected(new Set()), []);

    // Count how many rows on this page are currently selected (for tri-state header)
    const filteredSelectedCount = useMemo(
        () => rows.filter(e => selected.has(e.id)).length,
        [rows, selected],
    );

    const handleDelete = async () => {
        setDeleting(true);
        const visibleIds = rows.filter(e => selected.has(e.id)).map(e => e.id);
        if (visibleIds.length === 0) { setDeleting(false); return; }
        try {
            await actions.deleteExpenses(visibleIds);
        } finally {
            setDeleting(false);
        }
        setSelected(new Set());
        onChanged();
        load();
    };

    const startEdit = useCallback((exp: Expense) => {
        setEditingId(exp.id);
        setEditState({ amount: exp.amount.toString(), description: exp.description ?? '', categoryId: exp.categoryId, date: exp.createdAt?.split('T')[0] ?? '' });
        setEditError('');
    }, []);

    const cancelEdit = useCallback(() => { setEditingId(null); setEditError(''); }, []);

    // Stable callback for the edit row's field changes
    const handleEditChange = useCallback((field: keyof EditState, value: string | number) => {
        setEditState(s => ({ ...s, [field]: value }));
    }, []);

    const saveEdit = async (id: number) => {
        const amount = parseFloat(editState.amount);
        if (!editState.amount || isNaN(amount) || amount <= 0) { setEditError('Amount must be > 0'); return; }
        if (!editState.categoryId) { setEditError('Select a category'); return; }
        if (editState.date < MIN_DATE || editState.date > MAX_DATE) { setEditError('Enter a valid date'); return; }
        setEditLoading(true); setEditError('');
        const ok = await actions.updateExpense(id, {
            amount,
            description: editState.description.trim(),
            categoryId:  editState.categoryId,
            date:        editState.date,
        });
        setEditLoading(false);
        if (ok) { setEditingId(null); onChanged(); load(); }
        else    { setEditError('Update failed — please try again'); }
    };

    return (
        <div>
            <div className="flex items-center gap-3 mb-8">
                <div className="w-9 h-9 rounded-xl flex items-center justify-center text-lg text-on-accent" style={STYLES.iconMark}>
                    ≡
                </div>
                <h2 className="text-xl font-black text-fg">Expenses</h2>
            </div>

            {/* Toolbar */}
            <div className="flex flex-wrap gap-3 items-center justify-between mb-6">
                <div className="flex gap-3 flex-wrap">
                    {/* Month filter */}
                    <select
                        value={monthFilter}
                        onChange={e => changeMonth(e.target.value)}
                        className="rounded-xl px-4 py-2 text-sm font-semibold outline-none appearance-none cursor-pointer"
                        style={STYLES.monthSelect}
                    >
                        <option value="all">All Months</option>
                        {availableMonths.map(m => <option key={m} value={m}>{m}</option>)}
                    </select>

                    {/* Category filter */}
                    <CategoryFilter
                        categories={categories}
                        value={categoryFilter}
                        onChange={changeCategory}
                        allLabel="All Categories"
                        dark
                    />
                </div>

                {filteredSelectedCount > 0 && (
                    <button
                        onClick={handleDelete}
                        disabled={deleting}
                        className="flex items-center gap-2 text-xs font-bold px-4 py-2 rounded-xl transition-all disabled:opacity-50"
                        style={STYLES.deleteBtn}
                    >
                        <svg className="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
                            <path strokeLinecap="round" strokeLinejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                        </svg>
                        {deleting ? 'Deleting…' : `Delete (${filteredSelectedCount})`}
                    </button>
                )}
            </div>

            {/* Summary strip */}
            {data.total > 0 && (
                <div className="flex items-center justify-between rounded-xl px-5 py-3 mb-4" style={STYLES.summaryBar}>
                    <span className="text-xs font-semibold" style={STYLES.summaryLbl}>
                        {data.total} {data.total === 1 ? 'expense' : 'expenses'}
                    </span>
                    <span className="text-sm font-black" style={STYLES.summaryAmt}>
                        ₹{data.totalAmount.toLocaleString('en-IN', { minimumFractionDigits: 2 })}
                    </span>
                </div>
            )}

            {/* Table / empty state */}
            {loadFailed ? (
                <div className="rounded-2xl p-12 text-center" style={STYLES.emptyBox}>
                    <p className="font-bold text-fg">Couldn't load expenses</p>
                    <button onClick={load} className="text-xs font-bold px-4 py-2 rounded-xl mt-3" style={STYLES.pageBtn}>
                        Try again
                    </button>
                </div>
            ) : rows.length === 0 ? (
                <div className="rounded-2xl p-12 text-center" style={STYLES.emptyBox}>
                    {loading ? (
                        <p className="text-sm" style={{ color: 'var(--text-muted)' }}>Loading…</p>
                    ) : (<>
                        <p className="text-3xl mb-2">💸</p>
                        <p className="font-bold text-fg">No expenses found</p>
                        <p className="text-sm mt-1" style={{ color: 'var(--text-faint)' }}>Try adjusting the filters.</p>
                    </>)}
                </div>
            ) : (<>
                <div className="overflow-x-auto rounded-xl" style={loading ? { ...STYLES.tableWrap, opacity: 0.6 } : STYLES.tableWrap}>
                    <table className="w-full text-sm">
                        <thead>
                            <tr style={STYLES.thead}>
                                <th className="px-4 py-3 text-left w-8">
                                    <SelectAllCheckbox
                                        totalCount={rows.length}
                                        selectedCount={filteredSelectedCount}
                                        onSelectAll={selectAll}
                                        onDeselectAll={deselectAll}
                                        disabled={editingId !== null || deleting}
                                    />
                                </th>
                                <th className="px-4 py-3 text-left font-semibold text-xs uppercase tracking-wider" style={STYLES.th}>Date</th>
                                <th className="px-4 py-3 text-left font-semibold text-xs uppercase tracking-wider" style={STYLES.th}>Description</th>
                                <th className="px-4 py-3 text-left font-semibold text-xs uppercase tracking-wider" style={STYLES.th}>
                                    <CategoryFilter
                                        categories={categories}
                                        value={categoryFilter}
                                        onChange={changeCategory}
                                        allLabel="Category"
                                        dark compact
                                    />
                                </th>
                                <th className="px-4 py-3 text-right font-semibold text-xs uppercase tracking-wider" style={STYLES.th}>Amount</th>
                                <th className="px-4 py-3 w-24" />
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map((exp, idx) => (
                                <tr key={exp.id} style={getRowStyle(selected, exp.id, idx)}>

                                    {/* Checkbox */}
                                    <td className="px-4 py-3">
                                        <input
                                            type="checkbox"
                                            checked={selected.has(exp.id)}
                                            onChange={() => toggle(exp.id)}
                                            disabled={editingId === exp.id}
                                            className="w-4 h-4 accent-indigo-500 cursor-pointer"
                                        />
                                    </td>

                                    {editingId === exp.id ? (
                                        <ExpenseEditRow
                                            editState={editState}
                                            editError={editError}
                                            editLoading={editLoading}
                                            categories={categories}
                                            onChange={handleEditChange}
                                            onSave={() => saveEdit(exp.id)}
                                            onCancel={cancelEdit}
                                        />
                                    ) : (
                                        <>
                                            <td className="px-4 py-3 whitespace-nowrap text-xs font-medium" style={STYLES.tdDate}>
                                                {exp.createdAt?.split('T')[0]}
                                            </td>
                                            <td className="px-4 py-3 text-fg font-medium">
                                                {exp.description || <span style={{ color: 'rgb(var(--fg) / 0.2)' }}>—</span>}
                                            </td>
                                            <td className="px-4 py-3">
                                                <span className="text-xs font-semibold px-2.5 py-1 rounded-full" style={STYLES.categoryTag}>
                                                    {exp.categoryName}
                                                </span>
                                            </td>
                                            <td className="px-4 py-3 text-right font-black text-fg">
                                                ₹{exp.amount.toFixed(2)}
                                            </td>
                                            <td className="px-4 py-3">
                                                <button
                                                    onClick={() => startEdit(exp)}
                                                    className="text-xs font-bold px-2.5 py-1.5 rounded-lg transition-all"
                                                    style={STYLES.editBtn}
                                                    onMouseEnter={e => { (e.currentTarget as HTMLButtonElement).style.color = 'rgb(var(--accent-rgb))'; }}
                                                    onMouseLeave={e => { (e.currentTarget as HTMLButtonElement).style.color = 'rgb(var(--fg) / 0.3)'; }}
                                                >
                                                    Edit
                                                </button>
                                            </td>
                                        </>
                                    )}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>

                {/* Pager */}
                {pageCount > 1 && (
                    <div className="flex items-center justify-between mt-4">
                        <span className="text-xs font-semibold" style={STYLES.summaryLbl}>
                            {firstShown}–{lastShown} of {data.total}
                        </span>
                        <div className="flex items-center gap-2">
                            <button
                                onClick={() => goToPage(page - 1)}
                                disabled={page === 0 || loading || editingId !== null || deleting}
                                className="text-xs font-bold px-3 py-1.5 rounded-lg disabled:opacity-40"
                                style={STYLES.pageBtn}
                            >
                                ← Prev
                            </button>
                            <span className="text-xs font-semibold" style={STYLES.summaryLbl}>
                                Page {page + 1} of {pageCount}
                            </span>
                            <button
                                onClick={() => goToPage(page + 1)}
                                disabled={page >= pageCount - 1 || loading || editingId !== null || deleting}
                                className="text-xs font-bold px-3 py-1.5 rounded-lg disabled:opacity-40"
                                style={STYLES.pageBtn}
                            >
                                Next →
                            </button>
                        </div>
                    </div>
                )}
            </>)}
        </div>
    );
}
