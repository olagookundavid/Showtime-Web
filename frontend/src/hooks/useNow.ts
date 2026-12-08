import { useEffect, useState } from 'react';

/** The current time in ms, refreshed every `intervalMs`, for countdowns that tick without a refetch. */
export const useNow = (intervalMs = 30_000): number => {
    const [now, setNow] = useState(() => Date.now());
    useEffect(() => {
        const id = window.setInterval(() => setNow(Date.now()), intervalMs);
        return () => window.clearInterval(id);
    }, [intervalMs]);
    return now;
};
