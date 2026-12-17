import { matchPath, useLocation } from 'react-router-dom';
import { motion } from 'motion/react';
import { PageHeader, Select } from '../../components';
import { HeroPitchArt } from '../components';
import { useArenaScope } from '../scope';
import { ArenaNavCarousel } from './ArenaNavCarousel';
import type { ArenaNavItem } from './esportsNav';

interface ArenaSectionHeroProps {
  navItems: ArenaNavItem[];
  /** Public/Me pages get the full marketing treatment; Manage/Admin get a quieter, denser one. */
  variant: 'marketing' | 'operator';
  /** Shows the season's division switcher in the hero. Only the public tier's pages read it without their own control. */
  showDivisionPicker?: boolean;
}

/** The season's division switcher, shown in the hero instead of the slim navbar so it has room to breathe. Hidden when there's only one division. */
const DivisionPicker = () => {
  const { divisions, divisionId, setDivisionId } = useArenaScope();
  if (divisions.length < 2) return null;
  return (
    <Select shape="square" tone="dark" aria-label="Division" value={divisionId} onChange={(e) => setDivisionId(e.target.value)} className="w-full sm:w-52">
      {divisions.map((d) => (
        <option key={d.id} value={d.id}>
          {d.name}
        </option>
      ))}
    </Select>
  );
};

/**
 * The hero every Arena tier layout renders: title/subtitle swap to match the
 * active page (mirrors AboutLayout/FantasyLayout), plus this tier's nav strip.
 */
export const ArenaSectionHero = ({ navItems, variant, showDivisionPicker = false }: ArenaSectionHeroProps) => {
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
        eyebrow={active.eyebrow}
        title={
          <motion.span initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.5, ease: 'easeOut' }}>
            {active.title}
          </motion.span>
        }
        subtitle={active.subtitle}
        size={variant === 'operator' ? 'compact' : 'default'}
        accent={variant === 'marketing' ? 'gold' : 'red'}
        actions={showDivisionPicker && active.to !== '/esports' && <DivisionPicker />}
      >
        {variant === 'marketing' && (
          <HeroPitchArt className="pointer-events-none absolute -right-10 top-0 hidden h-full w-2/3 text-white/10 sm:block" />
        )}
        <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: 0.4, delay: 0.15 }}>
          <ArenaNavCarousel items={navItems} activeTo={active.to} />
        </motion.div>
      </PageHeader>
    </div>
  );
};
