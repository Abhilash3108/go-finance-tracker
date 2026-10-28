// API client: token storage, JWT helpers, and authenticated fetch with
// automatic proactive + reactive token refresh.
//
// Security model:
//   - Access token: stored in localStorage (short-lived, 15 min).
//   - Refresh token: stored in an HttpOnly Secure SameSite=Strict cookie set
//     by the server. JavaScript never reads or writes it — the browser sends
//     it automatically on requests to the same origin. This prevents XSS from
//     stealing the refresh token even if the access token is compromised.

const ACCESS_KEY = 'finance_access_token';

// ---------------------------------------------------------------------------
// Token Storage — access token only
// ---------------------------------------------------------------------------

export function getAccessToken():  string | null { try { return localStorage.getItem(ACCESS_KEY); } catch { return null; } }

export function saveAccessToken(access: string) {
    try { localStorage.setItem(ACCESS_KEY, access); } catch { /* storage blocked */ }
}

export function clearTokens() {
    try { localStorage.removeItem(ACCESS_KEY); } catch { /* ignore */ }
}

// ---------------------------------------------------------------------------
// JWT Helpers
// ---------------------------------------------------------------------------

/** Decode JWT payload without verifying — client-side claims reading only. */
export function decodeJWTPayload(token: string): Record<string, unknown> | null {
    try {
        const payload = token.split('.')[1];
        return JSON.parse(atob(payload.replace(/-/g, '+').replace(/_/g, '/')));
    } catch {
        return null;
    }
}

/** Returns true if the token is missing, invalid, or within 60s of expiry. */
export function isTokenExpired(token: string): boolean {
    const payload = decodeJWTPayload(token);
    if (!payload || typeof payload.exp !== 'number') return true;
    return payload.exp * 1000 < Date.now() + 60_000;
}

// ---------------------------------------------------------------------------
// Session Expiry Callback
// ---------------------------------------------------------------------------

// Registered by App so apiFetch can trigger logout from anywhere without
// prop-drilling.
export let onSessionExpired: (() => void) | null = null;
export function setSessionExpiredHandler(fn: (() => void) | null) {
    onSessionExpired = fn;
}

// ---------------------------------------------------------------------------
// Token Refresh
// ---------------------------------------------------------------------------

interface RefreshResult {
    token: string | null;
    // true  = server rejected the refresh token (session really is over)
    // false = transient failure (network error, cold start, 5xx) — keep the session
    fatal: boolean;
}

// Single-flight: parallel callers share one in-flight refresh so a rotating
// refresh token is never used twice at once.
let refreshInFlight: Promise<RefreshResult> | null = null;

function refreshSession(): Promise<RefreshResult> {
    if (!refreshInFlight) {
        refreshInFlight = (async (): Promise<RefreshResult> => {
            try {
                // The HttpOnly refresh cookie is sent automatically by the browser —
                // no need to read it from JS or include it in the body.
                const res = await fetch('/api/auth/refresh', {
                    method:      'POST',
                    credentials: 'same-origin', // ensures cookie is sent
                    headers:     { 'Content-Type': 'application/json' },
                });
                if (res.status === 400 || res.status === 401 || res.status === 403) {
                    clearTokens();
                    onSessionExpired?.();
                    return { token: null, fatal: true };
                }
                if (!res.ok) return { token: null, fatal: false };
                const data = await res.json();
                if (typeof data.accessToken !== 'string') return { token: null, fatal: false };
                saveAccessToken(data.accessToken);
                return { token: data.accessToken, fatal: false };
            } catch {
                return { token: null, fatal: false };
            }
        })().finally(() => { refreshInFlight = null; });
    }
    return refreshInFlight;
}

export async function attemptRefresh(): Promise<string | null> {
    return (await refreshSession()).token;
}

// ---------------------------------------------------------------------------
// Authenticated Fetch
// ---------------------------------------------------------------------------

function fetchWithToken(path: string, options: RequestInit, token: string | null): Promise<Response> {
    return fetch(path, {
        ...options,
        credentials: 'same-origin', // always send cookies (refresh cookie on auth routes)
        headers: {
            'Content-Type': 'application/json',
            ...(token ? { Authorization: `Bearer ${token}` } : {}),
            ...(options.headers ?? {}),
        },
    });
}

/**
 * apiFetch — drop-in replacement for fetch on protected routes.
 * - Proactively refreshes the access token when near expiry.
 * - Retries once with a fresh token on a 401 response.
 * - Calls onSessionExpired and returns the 401 if the server rejects the refresh.
 * - Throws (without logging out) if the refresh failed transiently.
 */
export async function apiFetch(path: string, options: RequestInit = {}): Promise<Response> {
    let accessToken = getAccessToken();

    if (accessToken && isTokenExpired(accessToken)) {
        const r = await refreshSession();
        if (!r.token && !r.fatal) throw new Error('Server unreachable, please try again');
        accessToken = r.token;
    }

    const response = await fetchWithToken(path, options, accessToken);

    if (response.status === 401) {
        const r = await refreshSession();
        if (!r.token) {
            if (!r.fatal) throw new Error('Server unreachable, please try again');
            return response; // session expiry already signalled
        }
        return fetchWithToken(path, options, r.token);
    }

    return response;
}
