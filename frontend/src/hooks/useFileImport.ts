import { useRef, useState, useCallback } from 'react';

/**
 * Drives a "pick a file → run an import → show the result" control, shared by
 * the CSV and JSON import panels. `run` does the upload; `onDone` is told the
 * result (e.g. to ask the parent to reload).
 */
export function useFileImport<R extends { ok: boolean }>(
    run:    (file: File) => Promise<R>,
    onDone: (result: R) => void,
) {
    const inputRef = useRef<HTMLInputElement>(null);
    const [busy,   setBusy]   = useState(false);
    const [result, setResult] = useState<R | null>(null);

    const open = useCallback(() => inputRef.current?.click(), []);

    const onChange = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        e.target.value = ''; // allow re-selecting the same file
        if (!file) return;
        setResult(null);
        setBusy(true);
        try {
            const res = await run(file);
            setResult(res);
            onDone(res);
        } finally {
            setBusy(false);
        }
    }, [run, onDone]);

    return { inputRef, busy, result, open, onChange };
}
