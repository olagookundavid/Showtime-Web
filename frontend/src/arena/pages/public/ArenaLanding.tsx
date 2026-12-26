// import type { ReactNode } from 'react'; // only needed by the commented-out RoleCard below
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  CalendarDaysIcon,
  ChartBarIcon,
  ScaleIcon,
  TableCellsIcon,
  TrophyIcon,
  UserGroupIcon,
  // PlayCircleIcon, ShieldCheckIcon and UserPlusIcon are only used by the
  // commented-out ROLES/RoleCard/"However you want in" section below —
  // bring them back if that section comes back.
} from '@heroicons/react/24/outline';
import { ButtonLink, buttonClass, type HeroIcon } from '../../../components';
import { HeroPitchArt } from '../../components';

const HOW_IT_WORKS: { icon: HeroIcon; title: string; body: string; to: string }[] = [
  { icon: UserGroupIcon, title: 'Clubs & Squads', body: 'Follow a club or sign for one, and watch its squad take shape over the season.', to: '/esports/clubs' },
  { icon: CalendarDaysIcon, title: 'Fixtures & Match Centre', body: "Every match is scheduled and tracked, with results landing in the match centre as soon as they're confirmed.", to: '/esports/matches' },
  { icon: TableCellsIcon, title: 'Live Standings', body: 'A real-time league table, updated after every matchweek, with promotion, relegation and playoff spots on the line.', to: '/esports/standings' },
  { icon: ChartBarIcon, title: 'Stats & Top Scorers', body: 'Goals, assists and ratings tracked for every player, all season long.', to: '/esports/players' },
  { icon: ScaleIcon, title: 'Rules', body: 'Eligibility, gameplay, restarts and disputes — every rule explained.', to: '/esports/rules' },
  { icon: TrophyIcon, title: 'Cup & Tournament', body: 'A knockout bracket runs alongside the league, for one more shot at a trophy.', to: '/esports/tournament' },
];

// "However you want in" is hidden for now — ROLES, RoleCard and the section
// below are kept so it's a quick uncomment to bring back (re-add
// PlayCircleIcon, ShieldCheckIcon and UserPlusIcon to the heroicons import too).
// const ROLES: { icon: HeroIcon; eyebrow: string; title: string; body: string; to: string; ctaLabel: string }[] = [
//   { icon: PlayCircleIcon, eyebrow: 'Just watching', title: 'Here for the football?', body: 'Check live standings, fixtures and stats any time, no sign-up required.', to: '/esports/standings', ctaLabel: 'See the table' },
//   { icon: UserPlusIcon, eyebrow: 'Playing', title: 'Want to play?', body: 'Follow a club, or get signed by a manager to represent them on the pitch.', to: '/esports/clubs', ctaLabel: 'Browse clubs' },
//   { icon: ShieldCheckIcon, eyebrow: 'Managing', title: 'Run a club?', body: 'Pick team sheets, manage your squad and handle transfers from your own club dashboard.', to: '/esports/manage', ctaLabel: 'Manage your club' },
// ];

/** A tight card — the "What is the e-League?" column fits all six of these
    next to the stadium photo. Each one links straight to the page it describes. */
const CompactFeatureCard = ({ icon: Icon, title, body, accent, to }: { icon: HeroIcon; title: string; body: string; accent: 'red' | 'gold'; to: string }) => (
  <Link
    to={to}
    className="relative block h-full min-w-0 overflow-hidden border border-gray-200 bg-white py-5 pl-3 pr-3 shadow-sm transition-shadow duration-300 hover:shadow-md dark:border-white/10 dark:bg-white/5"
  >
    <span aria-hidden="true" className={`absolute inset-y-0 left-0 w-1 ${accent === 'gold' ? 'bg-sffl-gold' : 'bg-sffl-red'}`} />
    <Icon className="h-5 w-5 text-sffl-red" aria-hidden="true" />
    <p className="mt-2.5 text-xs font-extrabold leading-tight text-sffl-navy dark:text-white">{title}</p>
    <p className="mt-1 text-[11px] leading-snug text-gray-600 dark:text-gray-400">{body}</p>
  </Link>
);

// const RoleCard = ({ icon: Icon, eyebrow, title, body, cta }: { icon: HeroIcon; eyebrow: string; title: string; body: string; cta: ReactNode }) => (
//   <div className="relative flex h-full min-w-0 flex-col overflow-hidden border border-gray-200 bg-white py-5 pl-4 pr-4 shadow-sm dark:border-white/10 dark:bg-white/5 sm:pl-5 sm:pr-5">
//     <span aria-hidden="true" className="absolute inset-y-0 left-0 w-1 bg-sffl-navy" />
//     <Icon className="h-6 w-6 text-sffl-red" aria-hidden="true" />
//     <p className="mt-3 text-xs font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400">{eyebrow}</p>
//     <h3 className="mt-1 text-lg font-extrabold text-sffl-navy dark:text-white">{title}</h3>
//     <p className="mt-1 flex-1 text-sm text-gray-600 dark:text-gray-400">{body}</p>
//     <div className="mt-4">{cta}</div>
//   </div>
// );

/** First impression for anyone new to the E-Sports League: what it is, how it works, and a way in. */
export const ArenaLanding = () => (
  <div className="space-y-6 md:space-y-10">
    <section className="relative overflow-hidden bg-sffl-navy text-white sm:min-h-[440px] lg:min-h-[500px]">
        {/* Photo: a capped-height strip above the copy on phones; a full-bleed
            panel behind it from sm: up, faded into navy so the headline stays readable. */}
        <div className="relative h-48 w-full sm:absolute sm:inset-0 sm:h-full">
          <img
            src="/images/branding/arena-hero-player.webp"
            alt="A player wearing a headset competing in the Showtime Arena Pro Clubs league"
            width={1900}
            height={1267}
            loading="eager"
            decoding="async"
            fetchPriority="high"
            className="h-full w-full object-cover object-[70%_22%]"
          />
          <div aria-hidden="true" className="absolute inset-0 bg-linear-to-b from-transparent to-sffl-navy sm:hidden" />
          <div aria-hidden="true" className="absolute inset-0 hidden bg-linear-to-r from-sffl-navy via-sffl-navy/90 to-transparent sm:block" />
        </div>

        <div className="relative z-10 max-w-xl p-6 pt-5 sm:flex sm:h-full sm:flex-col sm:justify-center sm:p-10 sm:py-16 lg:py-20">
          <p className="inline-flex items-center gap-2 text-xs font-bold uppercase tracking-widest text-white/80">
            <span className="h-px w-8 bg-sffl-gold" aria-hidden="true" />
            New here?
          </p>
          <h2 className="mt-4 text-4xl font-extrabold uppercase leading-none sm:text-6xl">
            Your club. Your game. <span className="text-sffl-gold">Your glory.</span>
          </h2>
          <p className="mt-3 text-white/80">
            Showtime's competitive EA FC Pro Clubs league. Real clubs, real managers, a full season of fixtures, and one name on the trophy at the end of it.
          </p>
          <div className="mt-5 flex flex-wrap gap-3">
            <ButtonLink to="/esports/tournament" variant="gold" shape="square" tone="dark" size="lg" icon={ArrowRightIcon} iconPosition="right">
              Enter the league
            </ButtonLink>
            <a href="#how-it-works" className={buttonClass('outline', 'lg', false, '', 'dark', 'square')}>
              See how it works
            </a>
          </div>
        </div>
      </section>

    <section id="how-it-works" className="scroll-mt-24">
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 lg:items-start lg:gap-10">
          <div className="min-w-0">
            <h2 className="text-lg font-extrabold uppercase text-sffl-navy dark:text-white">
              What is the <span className="normal-case">e</span>-League?
            </h2>
            <p className="mt-4 text-base leading-relaxed text-gray-700 dark:text-gray-300">
              It's Showtime's competitive EA FC Pro Clubs competition — clubs built from real managers and players, playing out a full season of scheduled fixtures. Every match counts toward a live league table, with promotion, relegation and playoff places on the line all the way to the final matchweek. A knockout cup runs alongside it, for one more shot at silverware.
            </p>

            <h3 className="mt-6 text-lg font-extrabold uppercase text-sffl-navy dark:text-white">
              How the league works
            </h3>
            <div className="mt-5 grid grid-cols-2 gap-2.5 sm:grid-cols-3">
              {HOW_IT_WORKS.map((f, i) => (
                <CompactFeatureCard key={f.title} icon={f.icon} title={f.title} body={f.body} to={f.to} accent={i % 2 === 0 ? 'red' : 'gold'} />
              ))}
            </div>
          </div>

          <div className="relative min-w-0 overflow-hidden border border-gray-200 dark:border-white/10">
            <span aria-hidden="true" className="absolute inset-x-0 top-0 z-10 h-1 bg-sffl-gold" />
            <img
              src="/images/branding/arena-stadium-crowd.webp"
              alt="A packed stadium crowd on a Showtime Arena matchday"
              width={1600}
              height={807}
              loading="lazy"
              decoding="async"
              className="aspect-16/10 w-full object-cover sm:aspect-video lg:aspect-4/3"
            />
            <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 bottom-0 bg-linear-to-t from-sffl-navy/80 to-transparent p-4 pt-10">
              <p className="text-xs font-bold uppercase tracking-widest text-white/90">Every matchweek. Every club.</p>
            </div>
          </div>
        </div>
      </section>

    {/* "However you want in" is hidden for now — uncomment this along with
        ROLES and RoleCard above (and their heroicons imports) to bring it back.
    <section>
      <h2 className="text-2xl font-extrabold uppercase text-sffl-navy dark:text-white">
        However you want in
      </h2>
      <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-3">
        {ROLES.map((r) => (
          <RoleCard
            key={r.title}
            icon={r.icon}
            eyebrow={r.eyebrow}
            title={r.title}
            body={r.body}
            cta={
              <ButtonLink to={r.to} variant="outline" shape="square" size="sm" fullWidth>
                {r.ctaLabel}
              </ButtonLink>
            }
          />
        ))}
      </div>
    </section>
    */}

    <section className="relative overflow-hidden bg-sffl-navy p-6 text-white sm:p-10">
        <HeroPitchArt className="pointer-events-none absolute -right-10 top-0 hidden h-full w-2/3 text-white/10 sm:block" />
        <div aria-hidden="true" className="absolute right-0 top-0 h-40 w-40 -translate-y-1/2 translate-x-1/4 rounded-full bg-sffl-gold/10 blur-2xl" />
        <div className="relative max-w-xl">
          <h2 className="text-3xl font-extrabold uppercase leading-none sm:text-4xl">Ready to kick off?</h2>
          <p className="mt-3 text-white/80">Jump into the live season — standings, fixtures and every club, right now.</p>
          <div className="mt-5 flex flex-wrap gap-3">
            <ButtonLink to="/esports/tournament" variant="gold" shape="square" tone="dark" size="lg" icon={ArrowRightIcon} iconPosition="right">
              Enter the league
            </ButtonLink>
            <ButtonLink to="/esports/rules" variant="outline" shape="square" tone="dark" size="lg">
              Read the rules
            </ButtonLink>
          </div>
        </div>
    </section>
  </div>
);
