import { Outlet, Link, useLocation } from "react-router-dom";
import { Navbar } from "./Navbar";
import { Footer } from "./Footer";
import { BottomNav } from "./BottomNav";
import { useState, useEffect, useRef } from "react";
import { useAuth, useCart } from "../../contexts";
import {
  LatestMatchesCarousel,
  LatestMatchesInfoStrip,
} from "./LatestMatchesCarousel";
import { useHideOnScrollDown, usePermissions, useScrollLock } from "../../hooks";
import { canOpenArenaAdmin } from "../../config/featureAccess";
import { CompleteProfileModal } from "../auth";
import { PrivacyPolicyUpdateModal } from "../legal";
import { portalLinkFor, type PortalKind } from "./portalLink";
import { Button, IconButton } from "../ui";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import {
  XMarkIcon,
  InformationCircleIcon,
  ShoppingBagIcon,
  NewspaperIcon,
  StarIcon,
  // LightBulbIcon, // only used by Predict, taken out for now
  QuestionMarkCircleIcon,
  ChevronRightIcon,
  ChevronLeftIcon,
  ShieldCheckIcon,
  HandRaisedIcon,
  WrenchIcon,
  // AcademicCapIcon, // only used by the Education link, taken out for now
  BookOpenIcon,
  ScaleIcon,
  MapPinIcon,
  VideoCameraIcon,
  CalendarIcon,
  UserGroupIcon,
  ChartPieIcon,
  TrophyIcon,
  CpuChipIcon,
  Cog6ToothIcon,
  DocumentTextIcon,
  UserCircleIcon,
  ClipboardDocumentListIcon,
  WalletIcon,
  GiftIcon,
  ArrowRightOnRectangleIcon,
  SparklesIcon,
  QrCodeIcon,
} from "@heroicons/react/24/outline";

/** How each kind of portal link looks in the mobile "More" menu. */
const PORTAL_STYLE: Record<PortalKind, { card: string; icon: string; chevron: string }> = {
  app_admin: { card: "bg-linear-to-r from-amber-500 to-yellow-600", icon: "text-white", chevron: "text-amber-100" },
  staff: { card: "bg-sffl-navy", icon: "text-sffl-red", chevron: "text-gray-300" },
  team_head: { card: "bg-emerald-700", icon: "text-emerald-200", chevron: "text-emerald-200" },
  player: { card: "bg-sffl-red", icon: "text-white", chevron: "text-red-100" },
  seller: { card: "bg-emerald-700", icon: "text-emerald-200", chevron: "text-emerald-200" },
  bar: { card: "bg-emerald-700", icon: "text-emerald-200", chevron: "text-emerald-200" },
  account: { card: "bg-sffl-navy", icon: "text-white", chevron: "text-gray-300" },
};

const PortalIcon = ({ kind, className }: { kind: PortalKind; className: string }) => {
  if (kind === "team_head") return <ShieldCheckIcon className={className} />;
  if (kind === "player") return <UserCircleIcon className={className} />;
  if (kind === "seller") return <ShoppingBagIcon className={className} />;
  if (kind === "bar") return <QrCodeIcon className={className} />;
  return <WrenchIcon className={className} />;
};

export const Layout = () => {
  const [isMoreMenuOpen, setIsMoreMenuOpen] = useState(false);
  const [activeSubMenu, setActiveSubMenu] = useState<"main" | "about">("main");
  const [confirmLogout, setConfirmLogout] = useState(false);
  const { isAuthenticated, user, logout } = useAuth();
  const portal = portalLinkFor(user);
  const { canView } = usePermissions();
  const canArenaAdmin = canOpenArenaAdmin(canView);
  const { count: cartCount } = useCart();
  const location = useLocation();
  // Folds away while reading down the page. It also folds while a dialog is
  // open, but that half is done in CSS — see .chrome-carousel in index.css.
  const hideMatchStrip = useHideOnScrollDown();
  // The store has no use for match scores, so its pages leave the strip out.
  const isStorePage =
    location.pathname === "/store" || location.pathname.startsWith("/store/");
  // About's hero sits flush under the navbar's red line, so it also skips the strip.
  const isAboutPage = location.pathname.startsWith("/about/");
  // E-Sports League has its own section hero and scores, so the SFFL strip is noise there.
  const isEsportsPage =
    location.pathname === "/esports" ||
    location.pathname.startsWith("/esports/");

  // The sticky chrome's height, published as a CSS variable so dialogs can
  // open below it instead of being cut off by it. It is measured rather than
  // hard-coded because the strip collapses on scroll and the navbar changes
  // height across breakpoints.
  const chromeRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = chromeRef.current;
    if (!el) return;
    const publish = () =>
      document.documentElement.style.setProperty(
        "--chrome-h",
        `${el.offsetHeight}px`,
      );
    publish();
    const observer = new ResizeObserver(publish);
    observer.observe(el);
    return () => {
      observer.disconnect();
      document.documentElement.style.removeProperty("--chrome-h");
    };
  }, []);

  // The document's true, scrollbar-excluded width — `clientWidth`, unlike
  // `vw`, never includes a desktop scrollbar's width — so full-bleed sections
  // (e.g. the About hero) can break out to the real viewport edge without
  // overflowing past it by a scrollbar's worth of pixels.
  useEffect(() => {
    const publish = () =>
      document.documentElement.style.setProperty(
        "--viewport-w",
        `${document.documentElement.clientWidth}px`,
      );
    publish();
    window.addEventListener("resize", publish);
    return () => window.removeEventListener("resize", publish);
  }, []);

  // Close menu on route change
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      setIsMoreMenuOpen(false);
      setActiveSubMenu("main");
    });

    return () => cancelAnimationFrame(frame);
  }, [location.pathname]);

  useScrollLock(isMoreMenuOpen);

  return (
    <div
      className={`flex flex-col min-h-screen w-full max-w-[100vw] transition-colors duration-500 bg-transparent overscroll-y-none`}
    >
      {/* Global Background - High-contrast atmospheric version */}
      <div className="fixed inset-0 -z-50 bg-slate-200 dark:bg-black">
        <div
          className="absolute inset-0 bg-[url('/images/branding/home-bg.webp')] bg-cover bg-center opacity-40 dark:opacity-20 transition-opacity duration-700"
          style={{ backgroundAttachment: "fixed" }}
        />

        {/* Dynamic Tints - Way different for light/dark */}
        <div className="absolute inset-0 bg-linear-to-br from-sffl-red/10 via-white/50 dark:via-transparent to-sffl-navy/20 dark:from-sffl-red/5 dark:to-sffl-navy/60" />

        {/* Vignette for depth */}
        <div className="absolute inset-0 [background:radial-gradient(circle_at_center,transparent_0%,rgba(0,0,0,0.05)_100%)] dark:[background:radial-gradient(circle_at_center,transparent_0%,rgba(0,0,0,0.4)_100%)]" />
      </div>

      {/* Sticky chrome: navbar + scores carousel travel together at the
                top of every page. The Navbar already declares its own `sticky
                top-0` (kept for any layouts that mount it standalone); inside
                this wrapper the outer sticky is what actually pins. */}
      <div ref={chromeRef} className="sticky top-0 z-50">
        <Navbar onMoreClick={() => setIsMoreMenuOpen(true)} />
        {/* Store, About and E-Sports pages skip the strip entirely, so it is not mounted there. */}
        {!isStorePage && !isAboutPage && !isEsportsPage && (
          /* Reading down the page, the scores roll up out of the way and
                    give the content back its room; the first flick upward brings
                    them straight back. The 0fr/1fr grid animates to the row's
                    own height, so nothing here has to know how tall it is. */
          <div
            className={`chrome-carousel grid overflow-hidden transition-[grid-template-rows,opacity] duration-300 ease-out motion-reduce:transition-none ${
              hideMatchStrip
                ? "grid-rows-[0fr] opacity-0"
                : "grid-rows-[1fr] opacity-100"
            }`}
            // Collapsed, the tiles are still in the DOM: `inert` keeps
            // them out of the tab order and off screen readers, so
            // nobody tabs into a row they cannot see.
            inert={hideMatchStrip ? true : undefined}
          >
            {/* min-w-0 lets this grid item shrink to the viewport. Without it the
                column grows to the tiles' combined width, the carousel is sized
                to its own content, and there is nothing left to scroll. */}
            <div className="min-h-0 min-w-0">
              <LatestMatchesCarousel />
            </div>
          </div>
        )}
      </div>
      {/* Home-only info strip sits below the sticky chrome and scrolls
                away with the rest of the page. */}
      {location.pathname === "/" && <LatestMatchesInfoStrip />}
      <main className="grow w-full max-w-shell mx-auto px-4 sm:px-6 lg:px-16 py-3 md:py-8 pb-[calc(9rem+2*env(safe-area-inset-bottom,0px))] lg:pb-8 relative z-10 overscroll-y-none">
        <Outlet />
      </main>

      <Footer />

      <BottomNav
        onMoreClick={() => setIsMoreMenuOpen((prev) => !prev)}
        isMoreOpen={isMoreMenuOpen}
      />

      {isAuthenticated && user && (!user.firstName || !user.lastName) ? (
        <CompleteProfileModal />
      ) : (
        <PrivacyPolicyUpdateModal />
      )}

      {/* "More" Mobile Drawer */}
      <div
        className={`fixed inset-0 z-60 lg:hidden transition-all duration-300 ${
          isMoreMenuOpen
            ? "opacity-100 visible"
            : "opacity-0 invisible pointer-events-none"
        }`}
      >
        {/* Backdrop */}
        <div
          className="absolute inset-0 bg-black/60 backdrop-blur-sm"
          onClick={() => setIsMoreMenuOpen(false)}
        />

        {/* Drawer Content */}
        <div
          className={`absolute bottom-0 left-0 right-0 max-h-[88dvh] bg-white dark:bg-gray-900 rounded-t-3xl transition-transform duration-300 transform ${
            isMoreMenuOpen ? "translate-y-0" : "translate-y-full"
          } overflow-hidden shadow-2xl border-t border-gray-200 dark:border-gray-800 flex flex-col`}
        >
          {/* Grab Handle */}
          <div className="w-12 h-1 bg-gray-300 dark:bg-gray-700 rounded-full mx-auto my-2.5 shrink-0" />

          <div
            className={`transition-transform duration-300 flex w-[200%] flex-1 min-h-0 ${
              activeSubMenu === "about" ? "-translate-x-1/2" : "translate-x-0"
            }`}
          >
            {/* Main Menu Slide */}
            <div className="w-1/2 p-5 sm:p-6 overflow-y-auto overscroll-contain pb-[calc(9rem+2*env(safe-area-inset-bottom,0px))]">
              {/* Header */}
              <div className="flex justify-between items-center mb-4 shrink-0">
                <div className="flex items-center gap-2">
                  <div className="w-2.5 h-6 bg-sffl-red rounded-full" />
                  <h2 className="text-xl font-black italic text-sffl-navy dark:text-white uppercase tracking-tighter">
                    {isEsportsPage ? (
                      <>
                        <span className="normal-case">e</span>-League
                      </>
                    ) : (
                      "Explore Showtime"
                    )}
                  </h2>
                </div>
                <IconButton
                  variant="ghost"
                  icon={XMarkIcon}
                  label="Close menu"
                  className="-mr-2"
                  onClick={() => setIsMoreMenuOpen(false)}
                />
              </div>

              {/* User / Auth Bar */}
              <div className="bg-gray-50 dark:bg-gray-800 border border-gray-200 dark:border-gray-700 rounded-2xl p-3.5 mb-5 shadow-sm">
                {isAuthenticated ? (
                  <>
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-10 h-10 rounded-full bg-sffl-navy dark:bg-gray-700 text-white flex items-center justify-center font-black text-sm uppercase shrink-0 border border-gray-200 dark:border-gray-600">
                          {user?.name ? user.name.charAt(0) : "U"}
                        </div>
                        <div className="min-w-0">
                          <p className="text-[10px] text-gray-500 dark:text-gray-400 font-bold uppercase tracking-wider">
                            Signed in as
                          </p>
                          <p className="text-sm font-extrabold text-sffl-navy dark:text-white truncate">
                            {user?.name || user?.email}
                          </p>
                        </div>
                      </div>

                      <Link
                        to="/store/cart"
                        onClick={() => setIsMoreMenuOpen(false)}
                        className="relative p-2.5 bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-xl text-sffl-navy dark:text-white hover:text-sffl-red transition-colors shrink-0"
                        aria-label={`Cart, ${cartCount} items`}
                      >
                        <ShoppingBagIcon className="w-5 h-5" />
                        {cartCount > 0 && (
                          <span className="absolute -top-1.5 -right-1.5 bg-sffl-red text-white text-[10px] font-black rounded-full min-w-4.5 h-4.5 flex items-center justify-center px-1">
                            {cartCount > 99 ? "99+" : cartCount}
                          </span>
                        )}
                      </Link>
                    </div>

                    {/* Role Specific Portals */}
                    {isEsportsPage ? (
                      <div className="mt-3 flex flex-col gap-2">
                        <Link
                          to="/esports/me"
                          onClick={() => setIsMoreMenuOpen(false)}
                          className="flex items-center justify-between p-3 text-white rounded-xl shadow-sm font-bold text-xs uppercase tracking-wider active:scale-[0.98] transition-all bg-sffl-navy"
                        >
                          <div className="flex items-center gap-2">
                            <UserCircleIcon className="w-4 h-4 text-sffl-red" />
                            <span>My Profile</span>
                          </div>
                          <ChevronRightIcon className="w-4 h-4 text-gray-300" />
                        </Link>
                        <Link
                          to="/esports/me/contracts"
                          onClick={() => setIsMoreMenuOpen(false)}
                          className="flex items-center justify-between p-3 text-white rounded-xl shadow-sm font-bold text-xs uppercase tracking-wider active:scale-[0.98] transition-all bg-sffl-navy"
                        >
                          <div className="flex items-center gap-2">
                            <DocumentTextIcon className="w-4 h-4 text-sffl-red" />
                            <span>My Contracts</span>
                          </div>
                          <ChevronRightIcon className="w-4 h-4 text-gray-300" />
                        </Link>
                        {canArenaAdmin && (
                          <Link
                            to="/esports/admin"
                            onClick={() => setIsMoreMenuOpen(false)}
                            className="flex items-center justify-between p-3 text-white rounded-xl shadow-sm font-bold text-xs uppercase tracking-wider active:scale-[0.98] transition-all bg-sffl-navy"
                          >
                            <div className="flex items-center gap-2">
                              <Cog6ToothIcon className="w-4 h-4 text-sffl-red" />
                              <span>Esports Admin</span>
                            </div>
                            <ChevronRightIcon className="w-4 h-4 text-gray-300" />
                          </Link>
                        )}
                      </div>
                    ) : portal && portal.kind !== "account" && (
                      <Link
                        to={portal.to}
                        onClick={() => setIsMoreMenuOpen(false)}
                        className={`mt-3 flex items-center justify-between p-3 text-white rounded-xl shadow-sm font-bold text-xs uppercase tracking-wider active:scale-[0.98] transition-all ${PORTAL_STYLE[portal.kind].card}`}
                      >
                        <div className="flex items-center gap-2">
                          <PortalIcon
                            kind={portal.kind}
                            className={`w-4 h-4 ${PORTAL_STYLE[portal.kind].icon}`}
                          />
                          <span>{portal.label}</span>
                        </div>
                        <ChevronRightIcon
                          className={`w-4 h-4 ${PORTAL_STYLE[portal.kind].chevron}`}
                        />
                      </Link>
                    )}
                  </>
                ) : (
                  <div className="flex items-center gap-2.5">
                    <Link
                      to="/login?role=fan"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="flex-1 bg-sffl-red hover:bg-[#A52323] text-white text-center font-black py-2.5 rounded-xl shadow-sm text-xs uppercase tracking-wider transition-all"
                    >
                      Sign In
                    </Link>
                    <Link
                      to="/signup"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="flex-1 bg-white dark:bg-gray-700 text-sffl-navy dark:text-white border border-gray-300 dark:border-gray-600 text-center font-bold py-2.5 rounded-xl shadow-sm text-xs uppercase tracking-wider hover:bg-gray-50 dark:hover:bg-gray-600 transition-all"
                    >
                      Register
                    </Link>
                    <Link
                      to="/store/cart"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="relative p-2.5 bg-white dark:bg-gray-700 border border-gray-300 dark:border-gray-600 rounded-xl text-sffl-navy dark:text-white hover:text-sffl-red transition-colors shrink-0"
                      aria-label={`Cart, ${cartCount} items`}
                    >
                      <ShoppingBagIcon className="w-5 h-5" />
                      {cartCount > 0 && (
                        <span className="absolute -top-1.5 -right-1.5 bg-sffl-red text-white text-[10px] font-black rounded-full min-w-4.5 h-4.5 flex items-center justify-center px-1">
                          {cartCount > 99 ? "99+" : cartCount}
                        </span>
                      )}
                    </Link>
                  </div>
                )}
              </div>

              {/* Sections 1-5 and the E-Sports League card are Showtime-specific wayfinding;
                  on an esports page the Esports Admin card above (or nothing, for a fan) already
                  covers it, so none of it is shown here. */}
              {!isEsportsPage && (
              <>
              {/* Section 1: League & Franchises (Brings back Teams!) */}
              <div className="mb-5">
                <div className="flex items-center justify-between mb-2 px-1">
                  <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                    League & Franchises
                  </span>
                  <span className="text-[10px] font-bold text-sffl-red uppercase">
                    SFFL 2026
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  {/* Teams - Primary Emphasis for Missing Desktop Item */}
                  <Link
                    to="/teams"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center justify-between p-3.5 bg-white dark:bg-gray-800 rounded-2xl border-2 border-sffl-red/30 dark:border-sffl-red/40 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red"
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="w-10 h-10 rounded-xl bg-sffl-red/10 dark:bg-sffl-red/20 text-sffl-red flex items-center justify-center shrink-0">
                        <UserGroupIcon className="w-5 h-5" />
                      </div>
                      <div className="min-w-0">
                        <span className="font-black text-sm text-sffl-navy dark:text-white uppercase tracking-tight">
                          Teams
                        </span>
                        <p className="text-[11px] text-gray-500 dark:text-gray-400 truncate">
                          Rosters, Staff & Franchise Central
                        </p>
                      </div>
                    </div>
                    <ChevronRightIcon className="w-4 h-4 text-sffl-red shrink-0 ml-2" />
                  </Link>

                  {/* Matches */}
                  <Link
                    to="/matches"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-sffl-navy/10 dark:bg-sffl-navy/40 text-sffl-navy dark:text-white flex items-center justify-center shrink-0">
                      <CalendarIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Matches
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Fixtures & Scores
                      </p>
                    </div>
                  </Link>

                  {/* Team of the Week */}
                  <Link
                    to="/totw"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-sffl-navy/10 dark:bg-sffl-navy/40 text-sffl-navy dark:text-white flex items-center justify-center shrink-0">
                      <StarIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Team of the Week
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Best Performers
                      </p>
                    </div>
                  </Link>

                  {/* Predict temporarily disabled — uncomment to restore.
                  <Link
                    to="/predict"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-sffl-navy/10 dark:bg-sffl-navy/40 text-sffl-navy dark:text-white flex items-center justify-center shrink-0">
                      <LightBulbIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Predict
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Free to Play
                      </p>
                    </div>
                  </Link>
                  */}

                  {/* Player of the Week */}
                  <Link
                    to="/potw"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-sffl-navy/10 dark:bg-sffl-navy/40 text-sffl-navy dark:text-white flex items-center justify-center shrink-0">
                      <TrophyIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Player of the Week
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Fan Vote
                      </p>
                    </div>
                  </Link>
                </div>
              </div>

              {/* Section 2: Stats Hub & Categories */}
              <div className="mb-5">
                <div className="flex items-center justify-between mb-2 px-1">
                  <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                    Stats & Analytics
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  <Link
                    to="/stats"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-blue-500/10 dark:bg-blue-500/20 text-blue-600 dark:text-blue-400 flex items-center justify-center shrink-0">
                      <UserCircleIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Player Stats
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Passing, Rush, Tackles
                      </p>
                    </div>
                  </Link>

                  <Link
                    to="/stats/teams"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-indigo-500/10 dark:bg-indigo-500/20 text-indigo-600 dark:text-indigo-400 flex items-center justify-center shrink-0">
                      <ChartPieIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Team Stats
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Efficiency & Drives
                      </p>
                    </div>
                  </Link>
                </div>
              </div>

              {/* Section 3: News */}
              <div className="mb-5">
                <div className="flex items-center justify-between mb-2 px-1">
                  <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                    News
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  <Link
                    to="/news"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-sffl-navy/10 dark:bg-sffl-navy/40 text-sffl-navy dark:text-white flex items-center justify-center shrink-0">
                      <NewspaperIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Latest News
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Articles & Bulletins
                      </p>
                    </div>
                  </Link>
                </div>
              </div>

              {/* Section 4: Official Store & Orders */}
              <div className="mb-5">
                <div className="flex items-center justify-between mb-2 px-1">
                  <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                    Official Store
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  <Link
                    to="/store"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-emerald-500/10 dark:bg-emerald-500/20 text-emerald-600 dark:text-emerald-400 flex items-center justify-center shrink-0">
                      <ShoppingBagIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        Showtime Store
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Kits & Official Merch
                      </p>
                    </div>
                  </Link>

                  {isAuthenticated && (
                    <Link
                      to="/store/orders"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="col-span-2 flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-200 flex items-center justify-center shrink-0">
                          <ClipboardDocumentListIcon className="w-5 h-5" />
                        </div>
                        <div className="min-w-0">
                          <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                            My Orders
                          </span>
                          <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                            View Tracking & Receipts
                          </p>
                        </div>
                      </div>
                      <ChevronRightIcon className="w-4 h-4 text-gray-400 shrink-0" />
                    </Link>
                  )}
                </div>
              </div>

              {/* Section: E-Sports League. */}
              <div className="mb-5">
                <div className="flex items-center justify-between mb-2 px-1">
                  <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                    <span className="normal-case">e</span>-League
                  </span>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  <Link
                    to="/esports"
                    onClick={() => setIsMoreMenuOpen(false)}
                    className="col-span-2 flex items-center gap-3 p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                  >
                    <div className="w-9 h-9 rounded-xl bg-indigo-500/10 dark:bg-indigo-500/20 text-indigo-600 dark:text-indigo-400 flex items-center justify-center shrink-0">
                      <CpuChipIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                        <span className="normal-case">e</span>-League
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Matches, Standings & Clubs
                      </p>
                    </div>
                  </Link>
                </div>
              </div>

              {/* Section My Account: Wallet, Vouchers, Profile */}
              {isAuthenticated && (
                <div className="mb-5">
                  <div className="flex items-center justify-between mb-2 px-1">
                    <span className="text-[11px] font-black text-gray-400 dark:text-gray-500 uppercase tracking-wider">
                      My Account
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-2.5">
                    <Link
                      to="/account/wallet"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="col-span-2 flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-200 flex items-center justify-center shrink-0">
                          <WalletIcon className="w-5 h-5" />
                        </div>
                        <div className="min-w-0">
                          <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                            My Wallet
                          </span>
                          <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                            Balance & Transactions
                          </p>
                        </div>
                      </div>
                      <ChevronRightIcon className="w-4 h-4 text-gray-400 shrink-0" />
                    </Link>

                    <Link
                      to="/vouchers"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="col-span-2 flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-200 flex items-center justify-center shrink-0">
                          <GiftIcon className="w-5 h-5" />
                        </div>
                        <div className="min-w-0">
                          <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                            My Vouchers
                          </span>
                          <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                            Buy & Redeem Vouchers
                          </p>
                        </div>
                      </div>
                      <ChevronRightIcon className="w-4 h-4 text-gray-400 shrink-0" />
                    </Link>

                    <Link
                      to="/account"
                      onClick={() => setIsMoreMenuOpen(false)}
                      className="col-span-2 flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs hover:border-sffl-red/40"
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-200 flex items-center justify-center shrink-0">
                          <UserCircleIcon className="w-5 h-5" />
                        </div>
                        <div className="min-w-0">
                          <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight truncate block">
                            Edit Profile
                          </span>
                          <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                            Account Settings
                          </p>
                        </div>
                      </div>
                      <ChevronRightIcon className="w-4 h-4 text-gray-400 shrink-0" />
                    </Link>
                  </div>
                </div>
              )}

              {/* Section 5: About Showtime Trigger */}
              <div className="mb-5">
                <button
                  onClick={() => setActiveSubMenu("about")}
                  className="w-full flex items-center justify-between p-3.5 bg-white dark:bg-gray-800 rounded-2xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all text-left shadow-xs hover:border-sffl-red/40"
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-9 h-9 rounded-xl bg-sffl-red/10 dark:bg-sffl-red/20 text-sffl-red flex items-center justify-center shrink-0">
                      <InformationCircleIcon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0">
                      <span className="font-black text-xs text-sffl-navy dark:text-white uppercase tracking-tight block">
                        About Showtime
                      </span>
                      <p className="text-[10px] text-gray-500 dark:text-gray-400 truncate">
                        Rules, Arena, Governance & Policies
                      </p>
                    </div>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400 shrink-0 ml-2" />
                </button>
              </div>
              </>
              )}

              {/* Section 6: Auth Sign Out & Footer Info */}
              {isAuthenticated && (
                <div className="mb-4">
                  <Button
                    variant="danger"
                    fullWidth
                    size="lg"
                    icon={ArrowRightOnRectangleIcon}
                    onClick={() => setConfirmLogout(true)}
                  >
                    Sign Out
                  </Button>
                </div>
              )}

              <p className="text-center text-[10px] text-gray-400 font-medium uppercase tracking-widest pt-2">
                {isEsportsPage ? (
                  <>
                    <span className="normal-case">e</span>-League • Season 2026
                  </>
                ) : (
                  "Showtime Flag Football League • Season 2026"
                )}
              </p>
            </div>

            {/* About Sub-Menu Slide */}
            <div className="w-1/2 p-5 sm:p-6 overflow-y-auto overscroll-contain pb-[calc(9rem+2*env(safe-area-inset-bottom,0px))]">
              {/* Back Header */}
              <div className="flex items-center gap-3 mb-5 shrink-0">
                <Button
                  variant="link"
                  size="sm"
                  className="-ml-2"
                  icon={ChevronLeftIcon}
                  onClick={() => setActiveSubMenu("main")}
                >
                  Back
                </Button>
                <div className="h-4 w-px bg-gray-200 dark:bg-gray-700" />
                <h2 className="text-base font-black italic text-sffl-navy dark:text-white uppercase tracking-tight">
                  About Showtime
                </h2>
              </div>

              {/* Navigation Links in About */}
              <div className="space-y-2">
                <Link
                  to="/about/showtime-flag"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <InformationCircleIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      The League
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/rules"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <ScaleIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Gameplay Rules
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/player-conduct"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <HandRaisedIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Player Conduct
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/arena"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <MapPinIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Showtime Arena
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/byelaws"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <BookOpenIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Byelaws
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                {/* Education page taken out for now — see pages/about/Education.tsx
                <Link
                  to="/about/education"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <AcademicCapIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Education
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>
                */}

                <Link
                  to="/about/media-guidelines"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <VideoCameraIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Media Guidelines
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/our-team"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <UserGroupIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Our Team
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/sponsorships"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <SparklesIcon className="w-5 h-5 text-amber-500" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      Sponsorships
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/faq"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <QuestionMarkCircleIcon className="w-5 h-5 text-gray-400" />
                    <span className="font-bold text-xs text-gray-900 dark:text-white">
                      FAQs
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>

                <Link
                  to="/about/whistleblower"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-red-50 dark:bg-red-950/30 text-red-600 dark:text-red-400 rounded-xl active:scale-[0.98] transition-all border border-red-200 dark:border-red-900/50 shadow-xs"
                >
                  <div className="flex items-center gap-3">
                    <ShieldCheckIcon className="w-5 h-5" />
                    <span className="font-black text-xs uppercase italic">
                      Whistleblower Hotline
                    </span>
                  </div>
                  <ChevronRightIcon className="w-4 h-4" />
                </Link>

                <Link
                  to="/about/privacy"
                  onClick={() => setIsMoreMenuOpen(false)}
                  className="flex items-center justify-between p-3 bg-white dark:bg-gray-800 rounded-xl border border-gray-200 dark:border-gray-700 active:scale-[0.98] transition-all shadow-xs"
                >
                  <span className="font-bold text-xs text-gray-500 uppercase tracking-widest pl-1">
                    Privacy Policy
                  </span>
                  <ChevronRightIcon className="w-4 h-4 text-gray-400" />
                </Link>
              </div>

              <p className="mt-8 text-center text-[10px] text-gray-400 font-medium uppercase tracking-widest">
                Season 2026 • v1.4.2
              </p>
            </div>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={confirmLogout}
        title="Log out?"
        description="You'll need to sign in again to buy tickets, manage your fantasy team or see your orders."
        confirmLabel="Log out"
        tone="info"
        icon={ArrowRightOnRectangleIcon}
        dontAskAgainKey="logout"
        onConfirm={() => {
          setConfirmLogout(false);
          setIsMoreMenuOpen(false);
          logout();
        }}
        onCancel={() => setConfirmLogout(false)}
      />
    </div>
  );
};
