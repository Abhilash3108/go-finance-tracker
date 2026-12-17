import { useTheme } from '../hooks/useTheme';

const BTN_STYLE: React.CSSProperties = {
    background: 'rgb(var(--fg) / 0.06)',
    border: '1px solid rgb(var(--fg) / 0.12)',
    color: 'var(--text-soft)',
};

export default function ThemeToggle({ className = '' }: { className?: string }) {
    const { theme, toggle } = useTheme();
    const isDark = theme === 'dark';
    const label = isDark ? 'Switch to light mode' : 'Switch to dark mode';

    return (
        <button
            type="button"
            onClick={toggle}
            aria-label={label}
            title={label}
            className={`w-9 h-9 rounded-xl flex items-center justify-center ${className}`}
            style={BTN_STYLE}
        >
            {isDark ? (
                // Sun — shown in dark mode, click to go light
                <svg className="h-[18px] w-[18px]" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
                    <circle cx="12" cy="12" r="4" />
                    <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41" />
                </svg>
            ) : (
                // Moon — shown in light mode, click to go dark
                <svg className="h-[18px] w-[18px]" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
                    <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
                </svg>
            )}
        </button>
    );
}
