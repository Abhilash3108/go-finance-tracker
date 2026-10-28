import { useState, useCallback } from 'react';
import type { RecurringExpense, RecurringSummary } from '../types';
import { apiFetch } from '../api';

export interface RecurringData {
    recurringItems:        RecurringExpense[];
    recurringSummary:      RecurringSummary;
    fetchRecurring:        () => Promise<void>;
    fetchRecurringSummary: () => Promise<void>;
}

/** Owns the recurring-expense templates and their summary bar. */
export function useRecurringData(): RecurringData {
    const [recurringItems,   setRecurringItems]   = useState<RecurringExpense[]>([]);
    const [recurringSummary, setRecurringSummary] = useState<RecurringSummary>({ count: 0, total: 0 });

    // Fetch (or refresh) recurring expense templates only — lightweight, called
    // when the Recurring tab is first opened or after a CRUD action there.
    const fetchRecurring = useCallback(async () => {
        try {
            const res = await apiFetch('/api/recurring');
            if (res.ok) setRecurringItems(await res.json());
        } catch (err) {
            console.error('fetchRecurring error:', err);
        }
    }, []);

    // Fetch the server-computed count + total for the recurring tab summary bar.
    // Called in parallel with fetchRecurring so both resolve in one round-trip.
    const fetchRecurringSummary = useCallback(async () => {
        try {
            const res = await apiFetch('/api/recurring/summary');
            if (res.ok) setRecurringSummary(await res.json());
        } catch (err) {
            console.error('fetchRecurringSummary error:', err);
        }
    }, []);

    return { recurringItems, recurringSummary, fetchRecurring, fetchRecurringSummary };
}
