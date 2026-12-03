import type { ComponentType, ReactNode } from 'react';
import { useCountUp } from './motion';

interface StatTileProps {
  label: string;
  value: ReactNode;
  note?: ReactNode;
  icon?: ComponentType<{ className?: string }>;
  accent?: 'red' | 'gold';
}

/** One headline number with a label and a line of context. Counts up the first time it's visible. */
export const StatTile = ({ label, value, note, icon: Icon, accent = 'red' }: StatTileProps) => {
  const numeric = typeof value === 'number';
  const { ref, display } = useCountUp(numeric ? value : NaN);

  return (
    <div className="group relative min-w-0 overflow-hidden border border-gray-200 bg-white pl-4 transition-all duration-300 hover:-translate-y-0.5 hover:shadow-md dark:border-white/10 dark:bg-white/5 sm:pl-5">
      <span
        aria-hidden="true"
        className={`absolute inset-y-0 left-0 w-1 ${accent === 'gold' ? 'bg-sffl-gold' : 'bg-sffl-red'}`}
      />
      <div className="py-4 pr-4 sm:pr-5">
        <div className="flex items-start justify-between gap-2">
          <p className="text-xs font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400">{label}</p>
          {Icon && (
            <Icon
              className="h-5 w-5 shrink-0 text-sffl-red transition-transform duration-300 group-hover:scale-110"
              aria-hidden="true"
            />
          )}
        </div>
        <p ref={ref} className="tabular mt-2 truncate text-3xl font-black text-sffl-navy dark:text-white">
          {numeric ? display : value}
        </p>
        {note && <p className="mt-1 text-xs text-gray-500 dark:text-gray-400">{note}</p>}
      </div>
    </div>
  );
};
