/** Today's date in the user's local timezone, formatted 'YYYY-MM-DD'. */
export function todayLocal(): string {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** Bounds for date inputs; the backend enforces the same years. */
export const MIN_DATE = '1900-01-01';
export const MAX_DATE = '2100-12-31';
