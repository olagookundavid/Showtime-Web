import { matchPath, useLocation } from 'react-router-dom';
import { PageHeader } from '../../components';
import { HeroPitchArt } from '../components';
import { ArenaNavCarousel } from './ArenaNavCarousel';
import type { ArenaNavItem } from './esportsNav';

interface ArenaSectionHeroProps {
  navItems: ArenaNavItem[];
  /** Public/Me pages get the full marketing treatment; Manage/Admin get a quieter, denser one. */
  variant: 'marketing' | 'operator';
}

/**
 * The hero every Arena tier layout renders: title/subtitle swap to match the
 * active page (mirrors AboutLayout/FantasyLayout), plus this tier's nav strip.
 */
export const ArenaSectionHero = ({ navItems, variant }: ArenaSectionHeroProps) => {
  const { pathname } = useLocation();
  const active =
    navItems.find((item) => item.to === pathname) ??
    navItems.find((item) => item.matchPaths?.some((pattern) => matchPath({ path: pattern, end: true }, pathname))) ??
    navItems[0];

  return (
    // Full-bleed to the real viewport edges — same technique as
    // AboutLayout.tsx/FantasyLayout.tsx. -mt cancels Layout's <main> top
    // padding so this sits flush under whatever chrome precedes it
    // (navbar / scores strip).
    <div className="relative -mt-3 w-[var(--viewport-w)] ml-[calc(50%_-_var(--viewport-w)/2)] md:-mt-8">
      <PageHeader
        eyebrow={
          active.eyebrow === 'e-League' ? (
            <span>
              <span className="normal-case">e</span>-League
            </span>
          ) : (
            active.eyebrow
          )
        }
        title={active.title}
        subtitle={active.subtitle}
        size={variant === 'operator' ? 'compact' : 'default'}
        accent={variant === 'marketing' ? 'gold' : 'red'}
      >
        {variant === 'marketing' && (
          <HeroPitchArt className="pointer-events-none absolute -right-10 top-0 hidden h-full w-2/3 text-white/10 sm:block" />
        )}
        <ArenaNavCarousel items={navItems} activeTo={active.to} />
      </PageHeader>
    </div>
  );
};
