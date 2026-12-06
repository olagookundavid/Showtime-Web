import { useEffect } from 'react';
import { useLocation } from 'react-router-dom';

// GA4 measurement ID (G-XXXXXXXXXX), from GA4 Admin → Data streams. Empty = off:
// no script is loaded and nothing is sent. Production-only, like our own
// tracker, so local dev never pollutes the property.
const GA_ID: string = import.meta.env.VITE_GA_MEASUREMENT_ID || '';
const ENABLED = import.meta.env.PROD && /^G-[A-Z0-9]+$/.test(GA_ID);

// Staff and non-audience surfaces. Same intent as siteTracker's /admin skip,
// plus the gate scanner and broadcast overlays, which aren't visitors either.
const EXCLUDED_PREFIXES = ['/admin', '/gate', '/broadcast'];

type GtagWindow = Window & {
    dataLayer?: unknown[];
    gtag?: (...args: unknown[]) => void;
};

function isExcluded(pathname: string): boolean {
    return EXCLUDED_PREFIXES.some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

function loadGtag() {
    const w = window as GtagWindow;
    if (w.gtag) return; // already loaded (StrictMode / fast-refresh)

    w.dataLayer = w.dataLayer || [];
    // gtag.js expects the real `arguments` object, not a rest array.
    w.gtag = function () {
        // eslint-disable-next-line prefer-rest-params
        w.dataLayer!.push(arguments);
    };
    w.gtag('js', new Date());
    // send_page_view off: this is a SPA, so each route change is reported
    // explicitly below instead of only the first document load.
    w.gtag('config', GA_ID, { send_page_view: false });

    const script = document.createElement('script');
    script.async = true;
    script.src = `https://www.googletagmanager.com/gtag/js?id=${GA_ID}`;
    document.head.appendChild(script);
}

/**
 * Google Analytics 4. Renders nothing. Mount once inside <BrowserRouter>.
 * Loads gtag.js on the first non-excluded page and sends a page_view on every
 * client-side navigation. Honours Do Not Track, matching our own tracker.
 */
export const GoogleAnalytics = () => {
    const { pathname, search } = useLocation();

    useEffect(() => {
        if (!ENABLED || isExcluded(pathname)) return;
        if (typeof navigator !== 'undefined' && navigator.doNotTrack === '1') return;

        loadGtag();
        (window as GtagWindow).gtag?.('event', 'page_view', {
            page_path: pathname + search,
            page_location: window.location.href,
            page_title: document.title,
        });
    }, [pathname, search]);

    return null;
};
