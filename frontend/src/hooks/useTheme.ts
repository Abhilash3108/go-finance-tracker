import { useCallback, useEffect, useState } from 'react';

export type Theme = 'light' | 'dark';

const STORAGE_KEY = 'ft-theme';

// index.html applies the saved/system theme before first paint; read it back
// from the DOM so React state starts in sync with what the user already sees.
function currentTheme(): Theme {
    return document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
}

export function useTheme() {
    const [theme, setThemeState] = useState<Theme>(currentTheme);

    const setTheme = useCallback((next: Theme) => {
        const root = document.documentElement;
        root.classList.add('theme-anim');
        root.setAttribute('data-theme', next);
        window.setTimeout(() => root.classList.remove('theme-anim'), 350);
        try { localStorage.setItem(STORAGE_KEY, next); } catch { /* storage may be unavailable */ }
        setThemeState(next);
    }, []);

    const toggle = useCallback(() => setTheme(currentTheme() === 'dark' ? 'light' : 'dark'), [setTheme]);

    // Follow the OS setting until the user makes an explicit choice.
    useEffect(() => {
        const mq = window.matchMedia('(prefers-color-scheme: light)');
        const onChange = (e: MediaQueryListEvent) => {
            let saved: string | null = null;
            try { saved = localStorage.getItem(STORAGE_KEY); } catch { /* ignore */ }
            if (saved !== 'light' && saved !== 'dark') {
                document.documentElement.setAttribute('data-theme', e.matches ? 'light' : 'dark');
                setThemeState(e.matches ? 'light' : 'dark');
            }
        };
        mq.addEventListener('change', onChange);
        return () => mq.removeEventListener('change', onChange);
    }, []);

    return { theme, setTheme, toggle };
}
