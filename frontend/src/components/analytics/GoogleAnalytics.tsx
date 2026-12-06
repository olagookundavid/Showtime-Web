import { useEffect } from 'react';
import { useLocation } from 'react-router-dom';

// Google Tag Manager container ID (GTM-XXXXXXX). Empty = off: no script is
// loaded and nothing is sent. GA4 itself is configured inside the GTM container
// (a "Google tag" with the G- measurement ID), so this file never needs it.
// Production-only, like our own tracker, so local dev never pollutes the data.
const GTM_ID: string = import.meta.env.VITE_GTM_ID || '';
const ENABLED = import.meta.env.PROD && /^GTM-[A-Z0-9]+$/.test(GTM_ID);

// Staff and non-audience surfaces. Same intent as siteTracker's /admin skip,
// plus the gate scanner and broadcast overlays, which aren't visitors either.
const EXCLUDED_PREFIXES = ['/admin', '/gate', '/broadcast'];

type DataLayerWindow = Window & { dataLayer?: Record<string, unknown>[] };

function isExcluded(pathname: string): boolean {
    return EXCLUDED_PREFIXES.some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

function loadGtm() {
    const w = window as DataLayerWindow;
    w.dataLayer = w.dataLayer || [];
    // Guard against double-injection (StrictMode, Vite fast-refresh).
    if (document.querySelector('script[src*="googletagmanager.com/gtm.js"]')) return;

    // Standard GTM bootstrap: this push is what starts the container's load event.
    w.dataLayer.push({ 'gtm.start': new Date().getTime(), event: 'gtm.js' });

    const script = document.createElement('script');
    script.async = true;
    script.src = `https://www.googletagmanager.com/gtm.js?id=${GTM_ID}`;
    document.head.appendChild(script);
}

/**
 * Google Tag Manager (feeds GA4). Renders nothing. Mount once inside <BrowserRouter>.
 * Loads GTM on the first non-excluded page and pushes a `virtual_page_view`
 * event on every client-side navigation, since a React Router change never
 * reloads the document. Honours Do Not Track, matching our own tracker.
 */
export const GoogleAnalytics = () => {
    const { pathname, search } = useLocation();

    useEffect(() => {
        if (!ENABLED || isExcluded(pathname)) return;
        if (typeof navigator !== 'undefined' && navigator.doNotTrack === '1') return;

        loadGtm();
        (window as DataLayerWindow).dataLayer!.push({
            event: 'virtual_page_view',
            page_path: pathname + search,
            page_location: window.location.href,
            page_title: document.title,
        });
    }, [pathname, search]);

    return null;
};
