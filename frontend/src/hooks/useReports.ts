import { useCallback } from 'react';
import type { CategoryPercentage, MonthlySummary, CategoryBreakdown, SpendingGroup, Exclusions } from '../types';
import { apiFetch } from '../api';

export interface Reports {
    fetchCategoryPercent:   (year: string, month: string, excluded: Exclusions) => Promise<CategoryPercentage[]>;
    fetchMonthlyTrend:      (year: string, month: string, excluded: Exclusions) => Promise<MonthlySummary[]>;
    fetchCategoryBreakdown: (categoryIds: number[], from: string, to: string) => Promise<CategoryBreakdown[]>;
    fetchGroups:            () => Promise<SpendingGroup[]>;
    saveGroup:              (name: string, categoryIds: number[]) => Promise<SpendingGroup | null>;
    deleteGroup:            (id: number) => Promise<void>;
}

/** Overview filters → query string ('all' / empty omits the filter). */
function reportQuery(year: string, month: string, excluded: Exclusions): string {
    const params = new URLSearchParams();
    if (year  !== 'all') params.set('year',  year);
    if (month !== 'all') params.set('month', month);
    excluded.groupIds.forEach(id => params.append('excludeGroup', String(id)));
    excluded.categoryIds.forEach(id => params.append('excludeCategory', String(id)));
    const qs = params.toString();
    return qs ? `?${qs}` : '';
}

/**
 * Report fetchers and spending-group calls. Stateless: each function returns
 * its data (or an empty value on error) so views render an empty state
 * gracefully. Injected into the views so they never touch apiFetch (DIP).
 */
export function useReports(): Reports {
    const fetchCategoryPercent = useCallback(async (year: string, month: string, excluded: Exclusions): Promise<CategoryPercentage[]> => {
        try {
            const res = await apiFetch(`/api/expenses/category-percentage${reportQuery(year, month, excluded)}`);
            if (!res.ok) return [];
            return await res.json();
        } catch {
            return [];
        }
    }, []);

    const fetchMonthlyTrend = useCallback(async (year: string, month: string, excluded: Exclusions): Promise<MonthlySummary[]> => {
        try {
            const res = await apiFetch(`/api/reports/monthly${reportQuery(year, month, excluded)}`);
            if (!res.ok) return [];
            return await res.json();
        } catch {
            return [];
        }
    }, []);

    // Per-category monthly breakdown for selected category IDs.
    // 'from' / 'to' are "YYYY-MM-DD" strings, or '' to omit the bound.
    const fetchCategoryBreakdown = useCallback(async (
        categoryIds: number[],
        from: string,
        to:   string,
    ): Promise<CategoryBreakdown[]> => {
        if (categoryIds.length === 0) return [];
        const params = new URLSearchParams();
        categoryIds.forEach(id => params.append('categories', String(id)));
        if (from) params.set('from', from);
        if (to)   params.set('to',   to);
        try {
            const res = await apiFetch(`/api/reports/category-breakdown?${params.toString()}`);
            if (!res.ok) return [];
            return res.json();
        } catch {
            return [];
        }
    }, []);

    const fetchGroups = useCallback(async (): Promise<SpendingGroup[]> => {
        try {
            const res = await apiFetch('/api/spending-groups');
            if (!res.ok) return [];
            return res.json();
        } catch { return []; }
    }, []);

    const saveGroup = useCallback(async (
        name: string, categoryIds: number[],
    ): Promise<SpendingGroup | null> => {
        try {
            const res = await apiFetch('/api/spending-groups', {
                method: 'POST',
                body: JSON.stringify({ name, categoryIds }),
            });
            if (!res.ok) return null;
            return res.json();
        } catch { return null; }
    }, []);

    const deleteGroup = useCallback(async (id: number): Promise<void> => {
        try {
            await apiFetch(`/api/spending-groups/delete?id=${id}`, { method: 'DELETE' });
        } catch { /* ignore */ }
    }, []);

    return { fetchCategoryPercent, fetchMonthlyTrend, fetchCategoryBreakdown, fetchGroups, saveGroup, deleteGroup };
}
