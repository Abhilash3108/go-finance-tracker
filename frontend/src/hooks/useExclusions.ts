import { useCallback, useEffect, useState } from 'react';
import type { Exclusions, SpendingGroup } from '../types';

const NONE: Exclusions = { groupIds: [], categoryIds: [] };

function read(key: string): Exclusions {
    try {
        const saved = JSON.parse(localStorage.getItem(key) ?? 'null');
        if (Array.isArray(saved?.groupIds) && Array.isArray(saved?.categoryIds)) return saved;
    } catch { /* unreadable or unavailable storage */ }
    return NONE;
}

/**
 * The saved groups and categories left out of the Overview, remembered per user
 * in this browser. The stored ids are usable immediately, so the reports don't
 * wait for the group list; the server ignores ids that no longer exist.
 */
export function useExclusions(
    userId:      number,
    fetchGroups: () => Promise<SpendingGroup[]>,
    refreshKey:  number,
) {
    const storageKey = `ft-overview-exclusions:${userId}`;
    const [groups,   setGroups]   = useState<SpendingGroup[]>([]);
    const [excluded, setExcluded] = useState(() => read(storageKey));

    useEffect(() => { fetchGroups().then(setGroups); }, [fetchGroups, refreshKey]);

    const update = useCallback((next: Exclusions) => {
        setExcluded(next);
        try { localStorage.setItem(storageKey, JSON.stringify(next)); } catch { /* storage may be unavailable */ }
    }, [storageKey]);

    const toggle = useCallback((kind: keyof Exclusions, id: number) => {
        const ids = excluded[kind];
        update({ ...excluded, [kind]: ids.includes(id) ? ids.filter(x => x !== id) : [...ids, id] });
    }, [excluded, update]);

    const clear = useCallback(() => update(NONE), [update]);

    return { groups, excluded, toggle, clear };
}
