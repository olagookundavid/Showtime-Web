import { matchPath, useLocation } from 'react-router-dom';
import { motion } from 'motion/react';
import { PageHeader } from '../../components';
import { HeroPitchArt } from '../components';
import { ArenaNavCarousel } from './ArenaNavCarousel';
import type { ArenaNavItem } from './arenaNav';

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
    >
      {variant === 'marketing' && (
        <HeroPitchArt className="pointer-events-none absolute -right-10 top-0 hidden h-full w-2/3 text-white/10 sm:block" />
      )}
      <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: 0.4, delay: 0.15 }}>
        <ArenaNavCarousel items={navItems} activeTo={active.to} />
      </motion.div>
    </PageHeader>
  );
};
