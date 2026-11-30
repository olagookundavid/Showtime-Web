import { useQuery } from '@tanstack/react-query';
import { arenaApi } from '../../services';

export const reportQueueKey = ['arena', 'admin', 'report-queue'] as const;

/** The scores clubs have reported that wait for an organiser. Only for people with the results feature. */
export const useReportQueue = (enabled = true) =>
  useQuery({ queryKey: reportQueueKey, queryFn: arenaApi.reportQueue, enabled, staleTime: 15_000 });
