import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeftIcon } from '@heroicons/react/24/outline';

interface ArenaPageIntroProps {
  title: ReactNode;
  subtitle?: ReactNode;
  /** A link back to the list this record came from, e.g. "All clubs". */
  back?: { to: string; label: string };
  /** A primary action for this page, e.g. "Add club". */
  actions?: ReactNode;
}

/**
 * A page's own title row, for the pages the tier hero can't title by itself —
 * a specific club, match or player. Sits directly under the hero, in the
 * site's own voice (not a dashboard's flat `DashboardPageHeader`).
 */
export const ArenaPageIntro = ({ title, subtitle, back, actions }: ArenaPageIntroProps) => (
  <div className="mb-6 flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
    <div className="min-w-0">
      {back && (
        <Link to={back.to} className="mb-2 inline-flex min-h-11 items-center gap-1 text-sm font-bold text-sffl-red hover:underline">
          <ArrowLeftIcon className="h-4 w-4" aria-hidden="true" />
          {back.label}
        </Link>
      )}
      <h1 className="truncate text-2xl font-black uppercase italic text-sffl-navy dark:text-white sm:text-3xl">{title}</h1>
      {subtitle && <p className="mt-1 text-sm text-gray-600 dark:text-gray-400">{subtitle}</p>}
    </div>
    {actions && <div className="shrink-0">{actions}</div>}
  </div>
);
