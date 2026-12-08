import type { PredictionTeam } from '../../types';

interface Props {
    team: PredictionTeam;
    size?: 'sm' | 'md' | 'lg';
    /** Stack the logo over the name (a fixture header) instead of side by side. */
    stacked?: boolean;
    className?: string;
}

const LOGO = { sm: 'w-6 h-6', md: 'w-9 h-9', lg: 'w-12 h-12 sm:w-14 sm:h-14' } as const;

/** A team's logo and short name, the way a prediction card shows both sides of a fixture. */
export const PredictionTeamBadge = ({ team, size = 'md', stacked = false, className = '' }: Props) => (
    <div
        className={`flex min-w-0 items-center gap-2 ${stacked ? 'flex-col text-center' : ''} ${className}`}
    >
        <img
            src={team.logo || '/images/default_football.webp'}
            alt=""
            loading="lazy"
            className={`${LOGO[size]} shrink-0 rounded-full object-contain bg-white dark:bg-gray-700`}
        />
        <span className="min-w-0 truncate text-sm font-black text-sffl-navy dark:text-white" title={team.name}>
            {team.short_name || team.name}
        </span>
    </div>
);
