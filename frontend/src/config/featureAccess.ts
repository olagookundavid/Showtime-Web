import type { User } from "../contexts";

export type AccessLevel = "full" | "view" | "none";

/**
 * Every admin-panel feature a role can be given access to. Which roles hold
 * which feature is NOT decided here: it is data, edited on the Roles &
 * Permissions page and delivered with the signed-in user (user.permissions).
 * The keys live in code because a page has to name the feature it belongs to;
 * keep them in step with backend/internal/domain/role.go's FeatureCatalog.
 */
export type FeatureKey =
  | "dashboard"
  | "user_management"
  | "roles"
  | "competitions"
  | "teams_standings"
  | "matches"
  | "play_by_play"
  | "play_by_play_commit"
  | "play_by_play_lock"
  | "broadcast_studio"
  | "stats_edit"
  | "players"
  | "totw"
  | "badges"
  | "fantasy"
  | "predictions"
  | "claims"
  | "contracts"
  | "transfers"
  | "transfer_windows"
  | "team_budgets"
  | "team_portal"
  | "tickets"
  | "referrals"
  | "leads"
  | "wallets"
  | "event_days"
  | "store"
  | "inventory"
  | "news"
  | "hero_slides"
  | "fantasy_carousel"
  | "faqs"
  | "media"
  | "audit_log"
  | "live_stream"
  | "comment_moderation"
  | "season_mvps"
  | "app_settings"
  | "seller_tools"
  | "vouchers"
  | "voucher_redeem"
  | "administrator_tools"
  // E-Sports League (the EA FC product); see backend/internal/arena.
  | "arena_seasons"
  | "arena_clubs"
  | "arena_results"
  | "arena_transfers"
  | "arena_rules";

/** Every feature that gates the E-Sports League's organiser ("Admin") tier. */
export const ARENA_FEATURES: FeatureKey[] = ["arena_seasons", "arena_clubs", "arena_results", "arena_transfers", "arena_rules"];

/** Holds at least one Arena organiser feature, i.e. may open the Esports Admin dashboard. */
export const canOpenArenaAdmin = (canView: (feature: FeatureKey) => boolean) => ARENA_FEATURES.some(canView);

type AccessUser = Pick<User, "role" | "permissions"> | null | undefined;

/** A user's access to one feature. app_admin is the superuser: full on everything. */
export function accessFor(user: AccessUser, feature: FeatureKey): AccessLevel {
  if (!user) return "none";
  if (user.role === "app_admin") return "full";
  return user.permissions?.[feature] ?? "none";
}
