import { Link } from 'react-router-dom';
import { ARENA_PUBLIC_NAV } from './arenaNav';

/** True when the E-Sports League is being served from inside the Showtime site, where "/" is the Showtime home page. */
const INSIDE_SHOWTIME = /(^|\.)showtimeflag\.football$|^showtime-web-omega\.vercel\.app$/.test(window.location.hostname);

/** The site's footer voice, tailored to the E-Sports League's own pages instead of the main site's About/Rules columns. */
export const ArenaFooter = () => (
  <footer className="mt-auto border-t border-gray-800 bg-sffl-navy pb-[calc(5rem+env(safe-area-inset-bottom,0px))] pt-8 text-white lg:pb-8">
    <div className="mx-auto grid max-w-shell grid-cols-1 gap-8 px-4 text-center sm:grid-cols-3 sm:text-left sm:px-6 lg:px-8">
      <div className="flex flex-col items-center sm:items-start">
        <span className="text-xl font-black italic tracking-tighter">
          E-SPORTS<span className="text-sffl-red">LEAGUE</span>
        </span>
        <p className="mt-3 max-w-xs text-sm leading-relaxed text-gray-400">
          Pro Clubs, connected. Fixtures, results, standings and player stats for Showtime's e-sports league.
        </p>
      </div>

      <div className="flex flex-col items-center sm:items-start">
        <h4 className="mb-2 text-xs font-bold uppercase tracking-widest text-sffl-gold">Competition</h4>
        {ARENA_PUBLIC_NAV.map((item) => (
          <Link key={item.to} to={item.to} className="flex min-h-11 items-center justify-center text-sm text-gray-300 hover:text-white sm:justify-start">
            {item.title}
          </Link>
        ))}
      </div>

      <div className="flex flex-col items-center sm:items-start">
        <h4 className="mb-2 text-xs font-bold uppercase tracking-widest text-sffl-gold">Showtime</h4>
        {INSIDE_SHOWTIME && (
          <a href="/" className="flex min-h-11 items-center justify-center text-sm text-gray-300 hover:text-white sm:justify-start">
            Back to Showtime
          </a>
        )}
        <a href="mailto:showtime@sffl.football" className="flex min-h-11 items-center justify-center text-sm text-gray-300 hover:text-white sm:justify-start">
          showtime@sffl.football
        </a>
      </div>
    </div>
    <div className="mt-6 border-t border-gray-800 pt-3 text-center text-[11px] text-gray-500">&copy; 2026 Showtime Flag Football League.</div>
  </footer>
);
