import { useCallback, useEffect, useState } from 'react';
import type { SpendingGroup } from '../types';

function readId(key: string): number | null {
    try { return Number(localStorage.getItem(key)) || null; } catch { return null; }
}

/**
 * The saved spending group left out of the Overview, remembered per user in
 * this browser. The stored id is usable immediately, so the reports don't wait
 * for the group list; the server ignores an id that no longer exists.
 */
export function useExcludedGroup(
    userId:      number,
    fetchGroups: () => Promise<SpendingGroup[]>,
    refreshKey:  number,
) {
    const storageKey = `ft-overview-excluded-group:${userId}`;
    const [groups,     setGroups]     = useState<SpendingGroup[]>([]);
    const [excludedId, setExcludedId] = useState(() => readId(storageKey));

    useEffect(() => { fetchGroups().then(setGroups); }, [fetchGroups, refreshKey]);

    const exclude = useCallback((id: number | null) => {
        setExcludedId(id);
        try {
            if (id === null) localStorage.removeItem(storageKey);
            else localStorage.setItem(storageKey, String(id));
        } catch { /* storage may be unavailable */ }
    }, [storageKey]);

    const excludedGroup = groups.find(g => g.id === excludedId) ?? null;

    return { groups, excludedId, excludedGroup, exclude };
}
