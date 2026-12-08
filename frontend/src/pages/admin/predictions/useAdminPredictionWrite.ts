import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { adminPredictionKeys, predictionKeys } from '../../../services';
import { getApiErrorMessage } from '../../../utils';

/**
 * Runs one admin write: toast the outcome (the server's own message on failure),
 * then refresh every admin list and the fan-facing cards, since a market, a
 * round status or a confirmation changes what fans see.
 */
export const useAdminPredictionWrite = () => {
    const queryClient = useQueryClient();
    const [busy, setBusy] = useState(false);

    const run = async <T,>(work: () => Promise<T>, success: string, failure: string): Promise<T | null> => {
        setBusy(true);
        try {
            const result = await work();
            toast.success(success);
            await Promise.all([
                queryClient.invalidateQueries({ queryKey: adminPredictionKeys.all }),
                queryClient.invalidateQueries({ queryKey: predictionKeys.all }),
            ]);
            return result;
        } catch (err) {
            toast.error(getApiErrorMessage(err, failure));
            return null;
        } finally {
            setBusy(false);
        }
    };

    return { run, busy };
};
