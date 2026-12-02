import { useCallback, useEffect, useState } from 'react';

/**
 * A short wait after an action, counted down in whole seconds.
 *
 * Used on "send a new code" links: the email can take a minute to arrive, and
 * asking again in that minute only sends more emails. `start()` begins the
 * wait; `remaining` is 0 once it is over.
 */
export function useCooldown(seconds: number) {
    const [remaining, setRemaining] = useState(0);
    useEffect(() => {
        if (remaining <= 0) return;
        const t = setTimeout(() => setRemaining((r) => r - 1), 1000);
        return () => clearTimeout(t);
    }, [remaining]);
    const start = useCallback(() => setRemaining(seconds), [seconds]);
    return { remaining, start };
}
