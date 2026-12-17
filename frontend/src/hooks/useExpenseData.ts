import { useState, useCallback, useMemo } from 'react';
import type { Category, ExpenseQuery, ExpensePage, Expense } from '../types';
import { EXPENSE_PAGE_SIZE } from '../types';
import { apiFetch } from '../api';

export interface ExpenseData {
    categories:       Category[];
    availableMonths:  string[];   // 'YYYY-MM', newest first
    availableYears:   string[];   // 'YYYY', newest first
    fetchData:        () => Promise<void>;
    fetchExpensePage: (query: ExpenseQuery) => Promise<ExpensePage | null>;
}

/**
 * Owns the categories, the list of months that have expenses, and the paged
 * expense fetch. Expenses themselves are NOT held here: the viewer loads one
 * page at a time, so memory and payload stay flat however many rows exist.
 * Recurring data, reports and import/export live in their own hooks
 * (useRecurringData, useReports, useImportExport).
 */
export function useExpenseData(): ExpenseData {
    const [categories,      setCategories]      = useState<Category[]>([]);
    const [availableMonths, setAvailableMonths] = useState<string[]>([]);

    const fetchData = useCallback(async () => {
        try {
            const [catRes, periodRes] = await Promise.all([
                apiFetch('/api/categories'),
                apiFetch('/api/expenses/periods'),
            ]);
            if (catRes.ok)    setCategories(await catRes.json());
            if (periodRes.ok) setAvailableMonths(await periodRes.json());
        } catch (err) {
            console.error('Fetch error:', err);
        }
    }, []);

    const fetchExpensePage = useCallback(async (query: ExpenseQuery): Promise<ExpensePage | null> => {
        const params = new URLSearchParams({
            limit:  String(EXPENSE_PAGE_SIZE),
            offset: String(query.page * EXPENSE_PAGE_SIZE),
        });
        if (query.month !== 'all') {
            const [year, month] = query.month.split('-');
            params.set('year',  year);
            params.set('month', String(parseInt(month, 10)));
        }
        if (query.categoryId !== null) params.set('categoryId', String(query.categoryId));

        try {
            const res = await apiFetch(`/api/expenses?${params}`);
            if (!res.ok) return null;
            const rows: Expense[] = await res.json();
            // The server reports the size of the whole filtered set in headers.
            const total       = Number(res.headers.get('X-Total-Count'));
            const totalAmount = Number(res.headers.get('X-Total-Amount'));
            return {
                rows,
                total:       Number.isFinite(total) && res.headers.has('X-Total-Count') ? total : rows.length,
                totalAmount: Number.isFinite(totalAmount) && res.headers.has('X-Total-Amount')
                    ? totalAmount
                    : rows.reduce((sum, e) => sum + e.amount, 0),
            };
        } catch (err) {
            console.error('Fetch error:', err);
            return null;
        }
    }, []);

    const availableYears = useMemo(
        () => Array.from(new Set(availableMonths.map(m => m.substring(0, 4)))),
        [availableMonths],
    );

    return { categories, availableMonths, availableYears, fetchData, fetchExpensePage };
}
