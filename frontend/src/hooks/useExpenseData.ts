import { useState, useCallback, useMemo } from 'react';
import type { Expense, Category } from '../types';
import { apiFetch } from '../api';

export interface ExpenseData {
    expenses:       Expense[];
    categories:     Category[];
    availableYears: string[];
    fetchData:      () => Promise<void>;
}

/**
 * Owns the core lists — expenses and categories — and what is derived from them.
 * Recurring data, reports and import/export live in their own hooks
 * (useRecurringData, useReports, useImportExport).
 */
export function useExpenseData(): ExpenseData {
    const [expenses,   setExpenses]   = useState<Expense[]>([]);
    const [categories, setCategories] = useState<Category[]>([]);

    const fetchData = useCallback(async () => {
        try {
            const [expRes, catRes] = await Promise.all([
                apiFetch('/api/expenses'),
                apiFetch('/api/categories'),
            ]);
            if (expRes.ok) setExpenses(await expRes.json());
            if (catRes.ok) setCategories(await catRes.json());
        } catch (err) {
            console.error('Fetch error:', err);
        }
    }, []);

    // Derived from expenses already in memory — no extra API call
    const availableYears = useMemo(() =>
        Array.from(new Set(
            expenses
                .map(e => e.createdAt?.substring(0, 4))
                .filter((y): y is string => Boolean(y)),
        )).sort().reverse(),
    [expenses]);

    return { expenses, categories, availableYears, fetchData };
}
