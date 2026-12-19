import { lazy, Suspense } from "react";
import { BrowserRouter, Routes, Route, Navigate, useLocation } from "react-router-dom";
import { AuthProvider, ThemeProvider, FontProvider, CartProvider } from "./contexts";
import { ProtectedRoute, FeatureGuard, Layout, AboutLayout, FantasyLayout, StoreLayout, TicketsLayout, ScrollToTop, CanonicalLink, Loader, ErrorBoundary, AdSenseScript, PageViewTracker, GoogleAnalytics } from "./components";
import { RequireFeature, RequireManager, RequireSignIn } from "./arena/guards";
import { ARENA_FEATURES } from "./config/featureAccess";
import {
  Landing,
  AboutShowtimeFlag,
  MediaGuidelines,
  GameplayRules,
  PlayerConductRulebook,
  ShowtimeByelaws,
  ShowtimeArena,
  // Education, // page taken out for now — see pages/about/Education.tsx
  FAQ,
  Whistleblower,
  OurTeam,
  Sponsorships,
  PrivacyPolicy,
  Sitemap,
  NewsList,
  NewsDetail,
  MatchHub,
  MatchDetail,
  Standings,
  PlayerStats,
  TeamStats,
  GamePass,
  SeasonPass,
  TicketConfirmation,
  ReferralGenerator,
  Login,
  Signup,
  ForgotPassword,
  Players,
  PlayerDetail,
  PlayerComparison,
  Teams,
  TeamDetail,
} from "./pages";

// Lazy load Store Pages
const Store = lazy(() =>
  import("./pages/store/Store").then((m) => ({ default: m.Store })),
);
const ProductDetail = lazy(() =>
  import("./pages/store/ProductDetail").then((m) => ({
    default: m.ProductDetail,
  })),
);
const Checkout = lazy(() =>
  import("./pages/store/Checkout").then((m) => ({ default: m.Checkout })),
);
const OrderConfirmation = lazy(() =>
  import("./pages/store/OrderConfirmation").then((m) => ({
    default: m.OrderConfirmation,
  })),
);
const MyOrders = lazy(() =>
  import("./pages/store/MyOrders").then((m) => ({ default: m.MyOrders })),
);
const MyProfile = lazy(() =>
  import("./pages/account/MyProfile").then((m) => ({ default: m.MyProfile })),
);
const MyWallet = lazy(() =>
  import("./pages/account/MyWallet").then((m) => ({ default: m.MyWallet })),
);
const Vouchers = lazy(() =>
  import("./pages/vouchers/Vouchers").then((m) => ({ default: m.Vouchers })),
);
const VoucherPage = lazy(() =>
  import("./pages/vouchers/VoucherPage").then((m) => ({
    default: m.VoucherPage,
  })),
);
const BarRedeem = lazy(() =>
  import("./pages/bar/BarRedeem").then((m) => ({ default: m.BarRedeem })),
);
const WalletConfirm = lazy(() =>
  import("./pages/wallet/WalletConfirm").then((m) => ({
    default: m.WalletConfirm,
  })),
);
const ProductReviews = lazy(() =>
  import("./pages/store/ProductReviews").then((m) => ({
    default: m.ProductReviews,
  })),
);
const Cart = lazy(() =>
  import("./pages/store/Cart").then((m) => ({ default: m.Cart })),
);

// Predict pages temporarily disabled — uncomment to restore.
// // Lazy load Fan Predictions
// const Predict = lazy(() =>
//   import("./pages/predictions/Predict").then((m) => ({ default: m.Predict })),
// );
// const AdminPredictions = lazy(() =>
//   import("./pages/admin/AdminPredictions").then((m) => ({
//     default: m.AdminPredictions,
//   })),
// );

// Lazy load Fantasy Pages
const FantasyDashboard = lazy(() =>
  import("./pages/fantasy/FantasyDashboard").then((m) => ({
    default: m.FantasyDashboard,
  })),
);
const FantasyPickTeam = lazy(() =>
  import("./pages/fantasy/FantasyPickTeam").then((m) => ({
    default: m.FantasyPickTeam,
  })),
);
const FantasyTransfers = lazy(() =>
  import("./pages/fantasy/FantasyTransfers").then((m) => ({
    default: m.FantasyTransfers,
  })),
);
const FantasyPoints = lazy(() =>
  import("./pages/fantasy/FantasyPoints").then((m) => ({
    default: m.FantasyPoints,
  })),
);
const FantasyLeagues = lazy(() =>
  import("./pages/fantasy/FantasyLeagues").then((m) => ({
    default: m.FantasyLeagues,
  })),
);
const FantasyLeagueConfirm = lazy(() =>
  import("./pages/fantasy/FantasyLeagueConfirm").then((m) => ({
    default: m.FantasyLeagueConfirm,
  })),
);
const FantasyLeaderboard = lazy(() =>
  import("./pages/fantasy/FantasyLeaderboard").then((m) => ({
    default: m.FantasyLeaderboard,
  })),
);
const FantasyWallet = lazy(() =>
  import("./pages/fantasy/FantasyWallet").then((m) => ({
    default: m.FantasyWallet,
  })),
);
const FantasyAnalytics = lazy(() =>
  import("./pages/fantasy/FantasyAnalytics").then((m) => ({
    default: m.FantasyAnalytics,
  })),
);
const FantasyPlayerDetail = lazy(() =>
  import("./pages/fantasy/FantasyPlayerDetail").then((m) => ({
    default: m.FantasyPlayerDetail,
  })),
);
const FantasyPlayerLeaderboard = lazy(() =>
  import("./pages/fantasy/FantasyPlayerLeaderboard").then((m) => ({
    default: m.FantasyPlayerLeaderboard,
  })),
);
const TeamOfTheWeek = lazy(() =>
  import("./pages/totw/TeamOfTheWeek").then((m) => ({
    default: m.TeamOfTheWeek,
  })),
);
const PlayerOfTheWeek = lazy(() =>
  import("./pages/potw/PlayerOfTheWeek").then((m) => ({
    default: m.PlayerOfTheWeek,
  })),
);

// Lazy load Admin Pages
const AdminLayout = lazy(() =>
  import("./pages/admin/AdminLayout").then((m) => ({ default: m.AdminLayout })),
);
const Dashboard = lazy(() =>
  import("./pages/admin/Dashboard").then((m) => ({ default: m.Dashboard })),
);
const AdminMatches = lazy(() =>
  import("./pages/admin/AdminMatches").then((m) => ({
    default: m.AdminMatches,
  })),
);
const AdminPlayByPlay = lazy(() =>
  import("./pages/admin/AdminPlayByPlay").then((m) => ({
    default: m.AdminPlayByPlay,
  })),
);
const AdminBroadcastPicker = lazy(() =>
  import("./pages/admin/AdminBroadcastPicker").then((m) => ({
    default: m.AdminBroadcastPicker,
  })),
);
const AdminBroadcastStudio = lazy(() =>
  import("./pages/admin/AdminBroadcastStudio").then((m) => ({
    default: m.AdminBroadcastStudio,
  })),
);
const AdminBroadcastDay = lazy(() =>
  import("./pages/admin/AdminBroadcastDay").then((m) => ({
    default: m.AdminBroadcastDay,
  })),
);
const BroadcastOverlay = lazy(() =>
  import("./pages/BroadcastOverlay").then((m) => ({
    default: m.BroadcastOverlay,
  })),
);
const AdminNews = lazy(() =>
  import("./pages/admin/AdminNews").then((m) => ({ default: m.AdminNews })),
);
const AdminFantasyCarousel = lazy(() =>
  import("./pages/admin/AdminFantasyCarousel").then((m) => ({
    default: m.AdminFantasyCarousel,
  })),
);
const AdminHeroSlides = lazy(() =>
  import("./pages/admin/AdminHeroSlides").then((m) => ({
    default: m.AdminHeroSlides,
  })),
);
const AdminFaqs = lazy(() =>
  import("./pages/admin/AdminFaqs").then((m) => ({ default: m.AdminFaqs })),
);
const AdminMedia = lazy(() =>
  import("./pages/admin/AdminMedia").then((m) => ({ default: m.AdminMedia })),
);
const AdminAuditLog = lazy(() =>
  import("./pages/admin/AdminAuditLog").then((m) => ({
    default: m.AdminAuditLog,
  })),
);
const AdminLiveStream = lazy(() =>
  import("./pages/admin/AdminLiveStream").then((m) => ({
    default: m.AdminLiveStream,
  })),
);
const AdminPlayers = lazy(() =>
  import("./pages/admin/AdminPlayers").then((m) => ({
    default: m.AdminPlayers,
  })),
);
const AdminStats = lazy(() =>
  import("./pages/admin/AdminStats").then((m) => ({ default: m.AdminStats })),
);
const AdminStandings = lazy(() =>
  import("./pages/admin/AdminStandings").then((m) => ({
    default: m.AdminStandings,
  })),
);
// Game Pass is still the default landing mode, so the old /tickets address
// (and the links to it on match cards, the home page and referral links) goes
// there; the mode tabs let a visitor switch to Season Pass from there, keeping
// the query string so ?date= and ?ref= still work.
const TicketsRedirect = () => {
  const { search } = useLocation();
  return <Navigate to={{ pathname: "/tickets/game-pass", search }} replace />;
};

const AdminLeads = lazy(() => import("./pages/admin/AdminLeads"));
const AdminWallets = lazy(() => import("./pages/admin/AdminWallets"));
const AdminVouchers = lazy(() => import("./pages/admin/AdminVouchers"));
const AdminTickets = lazy(() =>
  import("./pages/admin/AdminTickets").then((m) => ({
    default: m.AdminTickets,
  })),
);
const AdminPlayerTickets = lazy(() =>
  import("./pages/admin/AdminPlayerTickets").then((m) => ({
    default: m.AdminPlayerTickets,
  })),
);
const AdminTicketProducts = lazy(() =>
  import("./pages/admin/AdminTicketProducts").then((m) => ({
    default: m.AdminTicketProducts,
  })),
);
const AdminEventDays = lazy(() =>
  import("./pages/admin/AdminEventDays").then((m) => ({
    default: m.AdminEventDays,
  })),
);
const AdminUsers = lazy(() => import("./pages/admin/AdminUsers"));
const AdminRoles = lazy(() => import("./pages/admin/AdminRoles"));
const AdminTeams = lazy(() => import("./pages/admin/AdminTeams"));
const AdminTeamDetail = lazy(() =>
  import("./pages/admin/AdminTeamDetail").then((m) => ({
    default: m.AdminTeamDetail,
  })),
);
const AdminCompetitions = lazy(() => import("./pages/admin/AdminCompetitions"));
const AdminCompetitionTeams = lazy(() =>
  import("./pages/admin/AdminCompetitionTeams").then((m) => ({
    default: m.AdminCompetitionTeams,
  })),
);
const AdminTraffic = lazy(() =>
  import("./pages/admin/AdminTraffic").then((m) => ({
    default: m.AdminTraffic,
  })),
);
const AdminInventory = lazy(() =>
  import("./pages/admin/AdminInventory").then((m) => ({
    default: m.AdminInventory,
  })),
);
const AdminStore = lazy(() =>
  import("./pages/admin/AdminStore").then((m) => ({ default: m.AdminStore })),
);
const AdminReferrals = lazy(() =>
  import("./pages/admin/AdminReferrals").then((m) => ({
    default: m.AdminReferrals,
  })),
);
const AdminGiftTicket = lazy(() =>
  import("./pages/admin/AdminGiftTicket").then((m) => ({
    default: m.AdminGiftTicket,
  })),
);
const AdminOrderDetail = lazy(() =>
  import("./pages/admin/AdminOrderDetail").then((m) => ({
    default: m.AdminOrderDetail,
  })),
);
const AdminPlayerClaims = lazy(() => import("./pages/admin/AdminPlayerClaims"));
const AdminContracts = lazy(() => import("./pages/admin/AdminContracts"));
const AdminTransfers = lazy(() => import("./pages/admin/AdminTransfers"));
const AdminTransferWindows = lazy(
  () => import("./pages/admin/AdminTransferWindows"),
);
const AdminSettings = lazy(() =>
  import("./pages/admin/AdminSettings").then((m) => ({
    default: m.AdminSettings,
  })),
);
const AdminFantasy = lazy(() =>
  import("./pages/admin/AdminFantasy").then((m) => ({
    default: m.AdminFantasy,
  })),
);
const AdminTOTW = lazy(() =>
  import("./pages/admin/AdminTOTW").then((m) => ({ default: m.AdminTOTW })),
);
const AdminBadges = lazy(() =>
  import("./pages/admin/AdminBadges").then((m) => ({ default: m.AdminBadges })),
);

// Lazy load Team Head Pages
const TeamHeadLayout = lazy(() => import("./pages/team-head/TeamHeadLayout"));
const TeamHeadOverview = lazy(
  () => import("./pages/team-head/TeamHeadOverview"),
);
const TeamHeadPlayers = lazy(() => import("./pages/team-head/TeamHeadPlayers"));
const TeamHeadContracts = lazy(() =>
  import("./pages/team-head/TeamHeadContracts").then((m) => ({
    default: m.TeamHeadContracts,
  })),
);
const TeamHeadTransfers = lazy(() =>
  import("./pages/team-head/TeamHeadTransfers").then((m) => ({
    default: m.TeamHeadTransfers,
  })),
);
const TeamHeadBudget = lazy(() =>
  import("./pages/team-head/TeamHeadBudget").then((m) => ({
    default: m.TeamHeadBudget,
  })),
);
const TeamHeadPlayerTickets = lazy(
  () => import("./pages/team-head/TeamHeadPlayerTickets"),
);
const TeamHeadClaims = lazy(() => import("./pages/team-head/TeamHeadClaims"));
const TeamHeadTeamSheets = lazy(
  () => import("./pages/team-head/TeamHeadTeamSheets"),
);

// Lazy load Player Portal Pages
const PlayerPortalLayout = lazy(
  () => import("./pages/player-portal/PlayerPortalLayout"),
);
const PlayerPortalOverview = lazy(
  () => import("./pages/player-portal/PlayerPortalOverview"),
);
const PlayerPortalContracts = lazy(
  () => import("./pages/player-portal/PlayerPortalContracts"),
);
const PlayerPortalTickets = lazy(
  () => import("./pages/player-portal/PlayerPortalTickets"),
);
const PlayerPortalTransfers = lazy(() =>
  import("./pages/player-portal/PlayerPortalTransfers").then((m) => ({
    default: m.PlayerPortalTransfers,
  })),
);

// Lead capture: the page the social media and community teams share.
const Join = lazy(() => import("./pages/join/Join"));

// Player account claim flow. Unlisted by design: reachable by URL for players
// onboarding off the historical import, but never linked from navigation.
const ClaimAccount = lazy(() => import("./pages/claim/ClaimAccount"));
const ClaimStatus = lazy(() => import("./pages/claim/ClaimStatus"));
const ClaimVerifyEmail = lazy(() => import("./pages/claim/ClaimVerifyEmail"));

// Lazy load Seller Pages
const SellerLayout = lazy(() =>
  import("./pages/seller/SellerLayout").then((m) => ({
    default: m.SellerLayout,
  })),
);
const SellerLogSale = lazy(() =>
  import("./pages/seller/SellerLogSale").then((m) => ({
    default: m.SellerLogSale,
  })),
);
const SellerSales = lazy(() =>
  import("./pages/seller/SellerSales").then((m) => ({
    default: m.SellerSales,
  })),
);

// E-Sports League ("Arena") pages load on demand so a visitor only
// downloads the area they open. Each imports its own file (not the
// folder's barrel) so every page keeps its own chunk.
const arenaPage = <K extends string>(
  loader: () => Promise<Record<K, React.ComponentType>>,
  name: K,
) => lazy(() => loader().then((m) => ({ default: m[name] })));

const ArenaRouteScope = arenaPage(() => import("./arena/layout/ArenaRouteScope"), "ArenaRouteScope");
const ArenaPublicLayout = arenaPage(() => import("./arena/layout/ArenaPublicLayout"), "ArenaPublicLayout");
const ArenaMeLayout = arenaPage(() => import("./arena/layout/ArenaMeLayout"), "ArenaMeLayout");
const ArenaManageLayout = arenaPage(() => import("./arena/layout/ArenaManageLayout"), "ArenaManageLayout");
const EsportsAdminLayout = arenaPage(() => import("./arena/layout/EsportsAdminLayout"), "EsportsAdminLayout");

const ArenaLanding = arenaPage(() => import("./arena/pages/public/ArenaLanding"), "ArenaLanding");
const ArenaOverview = arenaPage(() => import("./arena/pages/public/Overview"), "ArenaOverview");
const ArenaMatches = arenaPage(() => import("./arena/pages/public/Matches"), "ArenaMatches");
const ArenaMatchDetail = arenaPage(() => import("./arena/pages/public/MatchDetail"), "ArenaMatchDetail");
const ArenaStandings = arenaPage(() => import("./arena/pages/public/Standings"), "ArenaStandings");
const ArenaPlayers = arenaPage(() => import("./arena/pages/public/Players"), "ArenaPlayers");
const ArenaPlayerProfile = arenaPage(() => import("./arena/pages/public/PlayerProfile"), "ArenaPlayerProfile");
const ArenaClubs = arenaPage(() => import("./arena/pages/public/Clubs"), "ArenaClubs");
const ArenaClubProfile = arenaPage(() => import("./arena/pages/public/ClubProfile"), "ArenaClubProfile");
const ArenaTournament = arenaPage(() => import("./arena/pages/public/Tournament"), "ArenaTournament");
const ArenaRules = arenaPage(() => import("./arena/pages/public/Rules"), "ArenaRules");

const ArenaMyProfile = arenaPage(() => import("./arena/pages/me/MyProfile"), "ArenaMyProfile");
const ArenaMyContracts = arenaPage(() => import("./arena/pages/me/MyContracts"), "ArenaMyContracts");
const ArenaMyResults = arenaPage(() => import("./arena/pages/me/MyResults"), "ArenaMyResults");
const ArenaMyResultReport = arenaPage(() => import("./arena/pages/me/MyResultReport"), "ArenaMyResultReport");

const ArenaManageClub = arenaPage(() => import("./arena/pages/manage/ManageClub"), "ArenaManageClub");
const ArenaManageTransfers = arenaPage(() => import("./arena/pages/manage/ManageTransfers"), "ArenaManageTransfers");
const ArenaManageTeamSheets = arenaPage(() => import("./arena/pages/manage/ManageTeamSheets"), "ArenaManageTeamSheets");

const ArenaAdminHome = arenaPage(() => import("./arena/pages/admin/AdminHome"), "ArenaAdminHome");
const ArenaAdminSeasons = arenaPage(() => import("./arena/pages/admin/AdminSeasons"), "ArenaAdminSeasons");
const ArenaAdminSeasonDetail = arenaPage(() => import("./arena/pages/admin/AdminSeasonDetail"), "ArenaAdminSeasonDetail");
const ArenaAdminClubs = arenaPage(() => import("./arena/pages/admin/AdminClubs"), "ArenaAdminClubs");
const ArenaAdminClubDetail = arenaPage(() => import("./arena/pages/admin/AdminClubDetail"), "ArenaAdminClubDetail");
const ArenaAdminPlayers = arenaPage(() => import("./arena/pages/admin/AdminPlayers"), "ArenaAdminPlayers");
const ArenaAdminResults = arenaPage(() => import("./arena/pages/admin/AdminResults"), "ArenaAdminResults");
const ArenaAdminResultEntry = arenaPage(() => import("./arena/pages/admin/AdminResultEntry"), "ArenaAdminResultEntry");
const ArenaAdminTransfers = arenaPage(() => import("./arena/pages/admin/AdminTransfers"), "ArenaAdminTransfers");
const ArenaAdminRules = arenaPage(() => import("./arena/pages/admin/AdminRules"), "ArenaAdminRules");

import { Toaster } from "react-hot-toast";
import { Analytics } from "@vercel/analytics/react";
import "./index.css";

function App() {
  return (
    <FontProvider>
      <ThemeProvider>
        <AuthProvider>
          <CartProvider>
            <Toaster
              position="top-right"
              toastOptions={{
                duration: 4000,
                // Colours and the red bottom border live in index.css
                // (.showtime-toast) alongside the rest of the component CSS.
                className: "showtime-toast",
                style: {
                  borderRadius: 0,
                  fontWeight: 600,
                  padding: "12px 16px",
                  boxShadow: "0 4px 12px rgba(0, 0, 0, 0.25)",
                },
                success: {
                  iconTheme: { primary: "#10b981", secondary: "#ffffff" },
                },
                error: {
                  iconTheme: { primary: "#c62828", secondary: "#ffffff" }, // sffl-red
                },
              }}
            />
            <BrowserRouter>
              <ScrollToTop />
              <CanonicalLink />
              <AdSenseScript />
              {/* Visitor analytics. Both render null. Vercel is third-party;
                  PageViewTracker feeds our own database and the admin Traffic
                  page (see docs/analytics/README.md). */}
              <Analytics />
              <PageViewTracker />
              {/* Google Analytics 4. Dormant until VITE_GA_MEASUREMENT_ID is set. */}
              <GoogleAnalytics />
              <ErrorBoundary>
                <Suspense fallback={<Loader />}>
                  <Routes>
                    {/* Player account claim flow — standalone, no site chrome, not in nav */}
                    <Route path="/claim" element={<ClaimAccount />} />
                    <Route
                      path="/claim/verify"
                      element={<ClaimVerifyEmail />}
                    />
                    <Route
                      path="/claim/status"
                      element={
                        <ProtectedRoute>
                          <ClaimStatus />
                        </ProtectedRoute>
                      }
                    />

                    {/* Public Routes with Layout */}
                    <Route element={<Layout />}>
                      <Route path="/" element={<Landing />} />

                      {/* Auth Routes */}
                      <Route path="/join" element={<Join />} />
                      <Route path="/login" element={<Login />} />
                      <Route path="/signup" element={<Signup />} />
                      <Route
                        path="/forgot-password"
                        element={<ForgotPassword />}
                      />

                      {/* Main Features */}
                      <Route path="/matches" element={<MatchHub />} />
                      <Route path="/matches/:id" element={<MatchDetail />} />
                      <Route path="/standings" element={<Standings />} />
                      <Route path="/stats" element={<PlayerStats />} />
                      <Route path="/stats/teams" element={<TeamStats />} />
                      <Route path="/totw" element={<TeamOfTheWeek />} />
                      <Route path="/totw/:id" element={<TeamOfTheWeek />} />
                      <Route path="/potw" element={<PlayerOfTheWeek />} />
                      <Route path="/potw/:id" element={<PlayerOfTheWeek />} />
                      <Route
                        path="/team-of-the-week"
                        element={<Navigate to="/totw" replace />}
                      />
                      <Route path="/news" element={<NewsList />} />
                      <Route path="/news/:slug" element={<NewsDetail />} />
                      <Route
                        path="/tickets/confirm"
                        element={<TicketConfirmation />}
                      />
                      <Route
                        path="/tickets/referrals"
                        element={<ReferralGenerator />}
                      />

                      {/* Player Profiles */}
                      <Route path="/players" element={<Players />} />
                      <Route
                        path="/players/compare"
                        element={<PlayerComparison />}
                      />
                      <Route path="/players/:id" element={<PlayerDetail />} />

                      {/* Teams */}
                      <Route path="/teams" element={<Teams />} />
                      <Route path="/teams/:id" element={<TeamDetail />} />

                      {/* Store */}
                      <Route element={<StoreLayout />}>
                        <Route element={<TicketsLayout />}>
                          <Route path="/tickets" element={<TicketsRedirect />} />
                          <Route
                            path="/tickets/game-pass"
                            element={<GamePass />}
                          />
                          <Route
                            path="/tickets/season-pass"
                            element={<SeasonPass />}
                          />
                        </Route>
                        <Route path="/store" element={<Store />} />
                        <Route
                          path="/store/products/:id"
                          element={<ProductDetail />}
                        />
                        <Route
                          path="/store/products/:id/reviews"
                          element={<ProductReviews />}
                        />
                        <Route path="/store/cart" element={<Cart />} />
                        <Route path="/store/checkout" element={<Checkout />} />
                        <Route
                          path="/store/confirm"
                          element={<OrderConfirmation />}
                        />
                      </Route>
                      <Route path="/store/orders" element={<MyOrders />} />
                      <Route path="/account" element={<MyProfile />} />
                      <Route
                        path="/account/wallet"
                        element={
                          <ProtectedRoute actionText="view your wallet">
                            <MyWallet />
                          </ProtectedRoute>
                        }
                      />
                      <Route
                        path="/wallet/confirm"
                        element={
                          <ProtectedRoute actionText="confirm your wallet top-up">
                            <WalletConfirm />
                          </ProtectedRoute>
                        }
                      />
                      <Route
                        path="/vouchers"
                        element={
                          <ProtectedRoute actionText="buy a voucher">
                            <Vouchers />
                          </ProtectedRoute>
                        }
                      />
                      {/* Opens for anyone holding the code (the emailed link), signed in or not. */}
                      <Route path="/vouchers/:code" element={<VoucherPage />} />
                      {/* The bar screen: its own permission, no admin panel needed. */}
                      <Route
                        path="/bar"
                        element={
                          <ProtectedRoute
                            requireRole={[]}
                            orFeature="voucher_redeem"
                            actionText="redeem vouchers"
                          >
                            <BarRedeem />
                          </ProtectedRoute>
                        }
                      />

                      {/* Fan Predictions temporarily disabled — uncomment to restore.
                      <Route path="/predict" element={<Predict />} />
                      <Route path="/predict/:roundId" element={<Predict />} />
                      */}

                      {/* Fantasy Flag Football */}
                      <Route element={<FantasyLayout />}>
                        {/* The Hub landing page was retired — Dashboard is
                            the section's home now. Old links/bookmarks to
                            /fantasy (it was a sitemap entry) still land
                            somewhere useful instead of 404ing. */}
                        <Route
                          path="/fantasy"
                          element={<Navigate to="/fantasy/dashboard" replace />}
                        />
                        <Route
                          path="/fantasy/dashboard"
                          element={
                            <ProtectedRoute actionText="see your fantasy dashboard">
                              <FantasyDashboard />
                            </ProtectedRoute>
                          }
                        />
                        <Route
                          path="/fantasy/build"
                          element={
                            <ProtectedRoute actionText="arrange your lineup">
                              <FantasyPickTeam />
                            </ProtectedRoute>
                          }
                        />
                        <Route
                          path="/fantasy/transfers"
                          element={
                            <ProtectedRoute actionText="buy and sell players">
                              <FantasyTransfers />
                            </ProtectedRoute>
                          }
                        />
                        {/* My Team was retired — its one unique feature (a
                            past gameweek's pitch with points and a
                            breakdown) already lives on the Points page via
                            FantasyGameweekBreakdown. Old bookmarks land
                            somewhere useful instead of 404ing. */}
                        <Route
                          path="/fantasy/my-team"
                          element={<Navigate to="/fantasy/points" replace />}
                        />
                        <Route
                          path="/fantasy/points"
                          element={
                            <ProtectedRoute actionText="see your points history">
                              <FantasyPoints />
                            </ProtectedRoute>
                          }
                        />
                        <Route
                          path="/fantasy/leagues"
                          element={
                            <ProtectedRoute actionText="join and manage fantasy leagues">
                              <FantasyLeagues />
                            </ProtectedRoute>
                          }
                        />
                        <Route
                          path="/fantasy/wallet"
                          element={
                            <ProtectedRoute actionText="open your prize wallet">
                              <FantasyWallet />
                            </ProtectedRoute>
                          }
                        />
                        <Route
                          path="/fantasy/trading"
                          element={<Navigate to="/fantasy/transfers" replace />}
                        />
                        {/* Bare path is the Standings nav pill's landing page —
                            FantasyLeaderboard already defaults to the Overall
                            scope and the active season with no :id. */}
                        <Route
                          path="/fantasy/leaderboard"
                          element={<FantasyLeaderboard />}
                        />
                        <Route
                          path="/fantasy/leaderboard/:id"
                          element={<FantasyLeaderboard />}
                        />
                        <Route
                          path="/fantasy/analytics"
                          element={<FantasyAnalytics />}
                        />
                        <Route
                          path="/fantasy/players"
                          element={<FantasyPlayerLeaderboard />}
                        />
                        <Route
                          path="/fantasy/players/:id"
                          element={<FantasyPlayerDetail />}
                        />
                        <Route
                          path="/fantasy/reports"
                          element={<Navigate to="/fantasy/analytics" replace />}
                        />
                        <Route
                          path="/fantasy/leagues/confirm"
                          element={
                            <ProtectedRoute actionText="confirm your league payment">
                              <FantasyLeagueConfirm />
                            </ProtectedRoute>
                          }
                        />
                      </Route>

                      {/* About Us Pages */}
                      <Route element={<AboutLayout />}>
                        <Route
                          path="/about/showtime-flag"
                          element={<AboutShowtimeFlag />}
                        />
                        <Route
                          path="/about/media-guidelines"
                          element={<MediaGuidelines />}
                        />
                        <Route path="/about/rules" element={<GameplayRules />} />
                        <Route
                          path="/about/player-conduct"
                          element={<PlayerConductRulebook />}
                        />
                        <Route
                          path="/about/byelaws"
                          element={<ShowtimeByelaws />}
                        />
                        <Route path="/about/arena" element={<ShowtimeArena />} />
                        {/* <Route path="/about/education" element={<Education />} /> */}
                        <Route path="/about/faq" element={<FAQ />} />
                        <Route
                          path="/about/whistleblower"
                          element={<Whistleblower />}
                        />
                        <Route path="/about/our-team" element={<OurTeam />} />
                        <Route
                          path="/about/sponsorships"
                          element={<Sponsorships />}
                        />
                        <Route
                          path="/about/privacy"
                          element={<PrivacyPolicy />}
                        />
                      </Route>

                      {/* E-Sports League ("Arena") */}
                      <Route element={<ArenaRouteScope />}>
                        <Route element={<ArenaPublicLayout />}>
                          <Route path="/esports" element={<ArenaLanding />} />
                          <Route path="/esports/overview" element={<ArenaOverview />} />
                          <Route path="/esports/matches" element={<ArenaMatches />} />
                          <Route path="/esports/matches/:id" element={<ArenaMatchDetail />} />
                          <Route path="/esports/standings" element={<ArenaStandings />} />
                          <Route path="/esports/players" element={<ArenaPlayers />} />
                          <Route path="/esports/players/:id" element={<ArenaPlayerProfile />} />
                          <Route path="/esports/clubs" element={<ArenaClubs />} />
                          <Route path="/esports/clubs/:slug" element={<ArenaClubProfile />} />
                          <Route path="/esports/tournament" element={<ArenaTournament />} />
                          <Route path="/esports/rules" element={<ArenaRules />} />
                        </Route>

                        <Route element={<ArenaMeLayout />}>
                          <Route path="/esports/me" element={<RequireSignIn actionText="see your profile"><ArenaMyProfile /></RequireSignIn>} />
                          <Route path="/esports/me/contracts" element={<RequireSignIn actionText="see your contract offers"><ArenaMyContracts /></RequireSignIn>} />
                          <Route path="/esports/me/results" element={<RequireSignIn actionText="report your results"><ArenaMyResults /></RequireSignIn>} />
                          <Route path="/esports/me/results/:matchId" element={<RequireSignIn actionText="report a result"><ArenaMyResultReport /></RequireSignIn>} />
                        </Route>

                        <Route element={<ArenaManageLayout />}>
                          <Route path="/esports/manage" element={<RequireManager><ArenaManageClub /></RequireManager>} />
                          <Route path="/esports/manage/transfers" element={<RequireManager><ArenaManageTransfers /></RequireManager>} />
                          <Route path="/esports/manage/teamsheets" element={<RequireManager><ArenaManageTeamSheets /></RequireManager>} />
                        </Route>

                        <Route path="/esports/*" element={<Navigate to="/esports" replace />} />
                      </Route>

                      <Route path="/sitemap" element={<Sitemap />} />
                    </Route>

                    {/* Esports Admin Routes (No public Layout — same pattern as /admin). Still under
                        ArenaRouteScope: the admin pages need its body.arena-theme class, Arena fonts
                        and ArenaScopeProvider, none of which depend on the public Layout. */}
                    <Route element={<ArenaRouteScope />}>
                      <Route element={<EsportsAdminLayout />}>
                        <Route path="/esports/admin" element={<RequireFeature features={[...ARENA_FEATURES]}><ArenaAdminHome /></RequireFeature>} />
                        <Route path="/esports/admin/seasons" element={<RequireFeature features={["arena_seasons"]}><ArenaAdminSeasons /></RequireFeature>} />
                        <Route path="/esports/admin/seasons/:id" element={<RequireFeature features={["arena_seasons"]}><ArenaAdminSeasonDetail /></RequireFeature>} />
                        <Route path="/esports/admin/clubs" element={<RequireFeature features={["arena_clubs"]}><ArenaAdminClubs /></RequireFeature>} />
                        <Route path="/esports/admin/clubs/:id" element={<RequireFeature features={["arena_clubs"]}><ArenaAdminClubDetail /></RequireFeature>} />
                        <Route path="/esports/admin/players" element={<RequireFeature features={["arena_clubs"]}><ArenaAdminPlayers /></RequireFeature>} />
                        <Route path="/esports/admin/results" element={<RequireFeature features={["arena_results"]}><ArenaAdminResults /></RequireFeature>} />
                        <Route path="/esports/admin/results/:matchId" element={<RequireFeature features={["arena_results"]}><ArenaAdminResultEntry /></RequireFeature>} />
                        <Route path="/esports/admin/transfers" element={<RequireFeature features={["arena_transfers"]}><ArenaAdminTransfers /></RequireFeature>} />
                        <Route path="/esports/admin/rules" element={<RequireFeature features={["arena_rules"]}><ArenaAdminRules /></RequireFeature>} />
                      </Route>
                    </Route>

                    {/* Admin Routes (No Layout) */}
                    <Route
                      path="/admin"
                      element={
                        <ProtectedRoute requireStaff>
                          <AdminLayout />
                        </ProtectedRoute>
                      }
                    >
                      <Route
                        index
                        element={
                          <FeatureGuard feature="dashboard">
                            <Dashboard />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="analytics"
                        element={<Navigate to="/admin" replace />}
                      />
                      <Route
                        path="traffic"
                        element={
                          <FeatureGuard feature="dashboard">
                            <AdminTraffic />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="matches"
                        element={
                          <FeatureGuard feature="matches">
                            <AdminMatches />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="play-by-play"
                        element={
                          <FeatureGuard feature="play_by_play">
                            <AdminPlayByPlay />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="broadcast"
                        element={
                          <FeatureGuard feature="broadcast_studio">
                            <AdminBroadcastPicker />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="broadcast/:matchId"
                        element={
                          <FeatureGuard feature="broadcast_studio">
                            <AdminBroadcastStudio />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="broadcast/day/:date"
                        element={
                          <FeatureGuard feature="broadcast_studio">
                            <AdminBroadcastDay />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="news"
                        element={
                          <FeatureGuard feature="news">
                            <AdminNews />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="hero-slides"
                        element={
                          <FeatureGuard feature="hero_slides">
                            <AdminHeroSlides />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="fantasy-carousel"
                        element={
                          <FeatureGuard feature="fantasy_carousel">
                            <AdminFantasyCarousel />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="faqs"
                        element={
                          <FeatureGuard feature="faqs">
                            <AdminFaqs />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="media"
                        element={
                          <FeatureGuard feature="media">
                            <AdminMedia />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="audit-log"
                        element={
                          <FeatureGuard feature="audit_log">
                            <AdminAuditLog />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="live-stream"
                        element={
                          <FeatureGuard feature="live_stream">
                            <AdminLiveStream />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="players"
                        element={
                          <FeatureGuard feature="players">
                            <AdminPlayers />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="stats"
                        element={
                          <FeatureGuard feature="stats_edit">
                            <AdminStats />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="standings"
                        element={
                          <FeatureGuard feature="teams_standings">
                            <AdminStandings />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="totw"
                        element={
                          <FeatureGuard feature="totw">
                            <AdminTOTW />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="badges"
                        element={
                          <FeatureGuard feature="badges">
                            <AdminBadges />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="tickets"
                        element={
                          <FeatureGuard feature="tickets">
                            <AdminTickets />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="player-tickets"
                        element={
                          <FeatureGuard feature="tickets">
                            <AdminPlayerTickets />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="leads"
                        element={
                          <FeatureGuard feature="leads">
                            <AdminLeads />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="wallets"
                        element={
                          <FeatureGuard feature="wallets">
                            <AdminWallets />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="vouchers"
                        element={
                          <FeatureGuard feature="vouchers">
                            <AdminVouchers />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="ticket-products"
                        element={
                          <FeatureGuard feature="tickets">
                            <AdminTicketProducts />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="referrals"
                        element={
                          <FeatureGuard feature="referrals">
                            <AdminReferrals />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="administrator"
                        element={
                          <FeatureGuard feature="administrator_tools">
                            <AdminGiftTicket />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="event-days"
                        element={
                          <FeatureGuard feature="event_days">
                            <AdminEventDays />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="users"
                        element={
                          <FeatureGuard feature="user_management">
                            <AdminUsers />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="roles"
                        element={
                          <FeatureGuard feature="roles">
                            <AdminRoles />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="teams"
                        element={
                          <FeatureGuard feature="teams_standings">
                            <AdminTeams />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="teams/:id"
                        element={
                          <FeatureGuard feature="teams_standings">
                            <AdminTeamDetail />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="competitions"
                        element={
                          <FeatureGuard feature="competitions">
                            <AdminCompetitions />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="competitions/:id/teams"
                        element={
                          <FeatureGuard feature="competitions">
                            <AdminCompetitionTeams />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="inventory"
                        element={
                          <FeatureGuard feature="inventory">
                            <AdminInventory />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="store"
                        element={
                          <FeatureGuard feature="store">
                            <AdminStore />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="store/orders/:id"
                        element={
                          <FeatureGuard feature="store">
                            <AdminOrderDetail />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="contracts"
                        element={
                          <FeatureGuard feature="contracts">
                            <AdminContracts />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="player-claims"
                        element={
                          <FeatureGuard feature="claims">
                            <AdminPlayerClaims />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="transfers"
                        element={
                          <FeatureGuard feature="transfers">
                            <AdminTransfers />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="transfer-windows"
                        element={
                          <FeatureGuard feature="transfer_windows">
                            <AdminTransferWindows />
                          </FeatureGuard>
                        }
                      />
                      <Route
                        path="fantasy"
                        element={
                          <FeatureGuard feature="fantasy">
                            <AdminFantasy />
                          </FeatureGuard>
                        }
                      />
                      {/* Admin Predictions temporarily disabled — uncomment to restore.
                      <Route
                        path="predictions"
                        element={
                          <FeatureGuard feature="predictions">
                            <AdminPredictions />
                          </FeatureGuard>
                        }
                      />
                      */}
                      <Route
                        path="settings"
                        element={
                          <FeatureGuard feature="app_settings">
                            <AdminSettings />
                          </FeatureGuard>
                        }
                      />
                    </Route>

                    {/* Team Head Routes */}
                    <Route
                      path="/team-head"
                      element={
                        <ProtectedRoute requireRole="team_head" orFeature="team_portal">
                          <TeamHeadLayout />
                        </ProtectedRoute>
                      }
                    >
                      <Route index element={<TeamHeadOverview />} />
                      <Route path="players" element={<TeamHeadPlayers />} />
                      <Route
                        path="team-sheets"
                        element={<TeamHeadTeamSheets />}
                      />
                      <Route path="contracts" element={<TeamHeadContracts />} />
                      <Route path="transfers" element={<TeamHeadTransfers />} />
                      <Route path="budget" element={<TeamHeadBudget />} />
                      <Route
                        path="player-tickets"
                        element={<TeamHeadPlayerTickets />}
                      />
                      <Route path="claims" element={<TeamHeadClaims />} />
                    </Route>

                    {/* Player Portal Routes */}
                    <Route
                      path="/player-portal"
                      element={
                        <ProtectedRoute requireRole="player">
                          <PlayerPortalLayout />
                        </ProtectedRoute>
                      }
                    >
                      <Route index element={<PlayerPortalOverview />} />
                      <Route
                        path="contracts"
                        element={<PlayerPortalContracts />}
                      />
                      <Route
                        path="transfers"
                        element={<PlayerPortalTransfers />}
                      />
                      <Route
                        path="tickets"
                        element={<PlayerPortalTickets />}
                      />
                    </Route>

                    {/* Seller Portal Routes */}
                    <Route
                      path="/seller"
                      element={
                        <ProtectedRoute requireRole="seller" orFeature="seller_tools">
                          <SellerLayout />
                        </ProtectedRoute>
                      }
                    >
                      <Route index element={<SellerLogSale />} />
                      <Route path="sales" element={<SellerSales />} />
                    </Route>

                    {/* Public vMix Broadcast Overlay (Transparent, standalone) */}
                    <Route
                      path="/broadcast/:matchId/overlay"
                      element={<BroadcastOverlay />}
                    />
                    <Route
                      path="/broadcast/day/:date/overlay"
                      element={<BroadcastOverlay />}
                    />

                    {/* Catch-all route to redirect back to home automatically */}
                    <Route path="*" element={<Navigate to="/" replace />} />
                  </Routes>
                </Suspense>
              </ErrorBoundary>
            </BrowserRouter>
          </CartProvider>
        </AuthProvider>
      </ThemeProvider>
    </FontProvider>
  );
}

export default App;
