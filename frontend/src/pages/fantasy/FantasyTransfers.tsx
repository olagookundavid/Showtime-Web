import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import {
  isDeletedPlayer,
  Button,
  ButtonLink,
  IconButton,
  Field,
  Input,
  Select,
  Modal,
  Spinner,
  Loader,
  PlayerAvatar,
  FantasyPitch,
  FantasyPlayerModal,
  Tabs,
} from "../../components";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "react-hot-toast";
import {
  ArrowPathIcon,
  ArrowRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ExclamationCircleIcon,
  ListBulletIcon,
  LockClosedIcon,
  MagnifyingGlassIcon,
  MinusCircleIcon,
  MinusIcon,
  PlusIcon,
  RocketLaunchIcon,
  SparklesIcon,
  Squares2X2Icon,
} from "@heroicons/react/24/outline";
import {
  fantasyCoreApi,
  fantasySeasonApi,
  fantasySquadApi,
  formatFantasyPrice,
} from "../../services";
import type {
  FantasyLineupPick,
  FantasyPlayerListItem,
  FantasyPlayerModalData,
  FantasySlot,
  Squad,
  SquadPlayer,
} from "../../types";
import {
  getDefaultTeamName,
  formatStatNumber,
  groupPlayersByPosition,
  normalizeFantasyPosition,
  isFemale,
  unitOf,
  positionFitsSlot,
  SLOT_DEFINITIONS,
  type SlotDefinition,
} from "../../utils";
import { useAuth } from "../../contexts";

// Filter 2's nested sort options. "points" is the default; the other two
// are what a manager would actually want to sort a buy list by. Rating and
// asc-price sorts existed before but weren't asked for here, so they're
// gone rather than carried along unused.
type MarketSortKey = "points" | "price_desc" | "selected";

const MARKET_PAGE_SIZE = 15;

// Filter 3: a real price-range filter, not a sort — narrows the list to a
// budget band on top of whatever Filter 2 orders it by. Applied client-side
// (the market list is already fetched close to exhaustively; the backend
// has no price-range query param to add a round trip for). Brackets span
// the fantasy price curve's floor (3.0) to ceiling (12.5).
const PRICE_RANGE_OPTIONS: {
  value: string;
  label: string;
  min: number;
  max: number;
}[] = [
  { value: "", label: "All Prices", min: 0, max: Infinity },
  { value: "under5", label: "Under ₦5m", min: 0, max: 5 },
  { value: "5to8", label: "₦5m – ₦8m", min: 5, max: 8 },
  { value: "8to10", label: "₦8m – ₦10m", min: 8, max: 10 },
  { value: "10plus", label: "₦10m & above", min: 10, max: Infinity },
];

// A staged batch, kept only in this browser tab until Confirm Transfers
// sends it in one request. Nothing here has been bought, sold or paid for
// yet — that is the whole point: the manager can freely add, drop and
// revert before anything touches the bank.
interface PendingTransfers {
  /** Owned (baseline) player ids marked to be released. */
  sells: string[];
  /** Market players staged to be signed — never yet actually owned. */
  buys: FantasyPlayerListItem[];
}
const EMPTY_PENDING: PendingTransfers = { sells: [], buys: [] };

// A staged signing rendered next to real squad rows before it's real —
// same shape, so the squad list and its grouping don't need two code paths.
function toSquadPlayerShape(p: FantasyPlayerListItem): SquadPlayer {
  return {
    id: p.player_id,
    player_id: p.player_id,
    name: p.player_name,
    image: p.player_image,
    position: p.position,
    gender: p.gender,
    club_id: p.team_id,
    club_name: p.team_name,
    club_short_name: p.team_short_name,
    club_logo: p.team_logo,
    purchase_price: p.price,
    current_price: p.price,
    starting: false,
    team_active: true,
    player_status: "active",
    is_reserve: false,
    owned_by: p.owned_by,
    selected_by_pct: p.selected_by_pct,
    sell_price: p.price,
    can_sell: true,
    breaks_lineup: false,
    quota_critical: false,
  };
}

/** Which readiness-card line a starting slot counts toward — mirrors
 *  slotFamily in backend/internal/domain/fantasy_squad.go's Readiness(),
 *  so the client-computed cards below read the same way the server's do. */
function slotFamily(
  def: SlotDefinition,
): "qb_m" | "female_starter" | "rec" | "rush" | "def" {
  if (def.slot === "QB_M") return "qb_m";
  if (def.slot === "QB_F") return "female_starter";
  if (def.slot === "RUSHER") return "rush";
  return def.unit === "DEFENSE" ? "def" : "rec";
}

function slotGenderOk(def: SlotDefinition, gender?: string): boolean {
  if (!def.requiredGender) return true;
  return def.requiredGender === "F" ? isFemale(gender) : !isFemale(gender);
}

/**
 * The most starting slots this squad could fill at once — a small bipartite
 * matching (Kuhn's algorithm) over the fourteen slots, not fourteen
 * independent lookups, because some players are cover for more than one
 * slot (a female receiver is either a WR or the women's slot, never both),
 * and double-counting that overlap would tell a manager they're fine when
 * they're one player short. Mirrors the server's own maxAssignment, so the
 * readiness cards below agree with what Pick Team will say once confirmed.
 */
function maxFilledSlots(players: SquadPlayer[]): Map<string, string> {
  const slotPlayer = new Map<string, string>();
  const playerSlot = new Map<string, string>();

  const tryAssign = (def: SlotDefinition, visited: Set<string>): boolean => {
    for (const p of players) {
      if (
        visited.has(p.player_id) ||
        !positionFitsSlot(def, p.position) ||
        !slotGenderOk(def, p.gender)
      ) {
        continue;
      }
      visited.add(p.player_id);
      const heldSlot = playerSlot.get(p.player_id);
      const heldDef = heldSlot
        ? SLOT_DEFINITIONS.find((s) => s.slot === heldSlot)
        : undefined;
      // When p already holds a slot, the recursive call below finds some
      // OTHER free player to take over that old slot and writes it into
      // slotPlayer itself — it must be left alone here. Deleting it again
      // after a successful recursive reassignment would wipe out that
      // replacement and make the old slot look empty even though it's
      // filled, undercounting slots that depend on a multi-step swap.
      if (!heldSlot || (heldDef && tryAssign(heldDef, visited))) {
        slotPlayer.set(def.slot, p.player_id);
        playerSlot.set(p.player_id, def.slot);
        return true;
      }
    }
    return false;
  };

  for (const def of SLOT_DEFINITIONS) {
    tryAssign(def, new Set());
  }
  return slotPlayer;
}

export function FantasyTransfers() {
  // Shares the hub/dashboard query key, so this is a cache hit rather than
  // an extra request.
  const { data: dashboard, isLoading: enteredLoading } = useQuery({
    queryKey: ["fantasyDashboard"],
    queryFn: () => fantasySeasonApi.getDashboard(),
  });
  const hasJoined = dashboard ? dashboard.entered : undefined;

  const queryClient = useQueryClient();
  const { user, isLoading: authLoading } = useAuth();

  // Active Season & Gameweek
  const { data: season, isLoading: seasonLoading } = useQuery({
    queryKey: ["fantasySeason"],
    queryFn: fantasyCoreApi.getActiveSeason,
  });

  const { data: gameweeks = [], isLoading: gwLoading } = useQuery({
    queryKey: ["fantasyGameweeks", season?.id],
    queryFn: () =>
      season?.id ? fantasyCoreApi.getGameweeks(season.id) : Promise.resolve([]),
    enabled: !!season?.id,
  });

  // For context only — this page has no deadline to meet, only a market
  // that may be closed while a match day plays out.
  const scheduledGW =
    gameweeks.find((gw) => gw.status === "SCHEDULED") || gameweeks[0];

  // Team names lock once the season is underway — matches the gate on the
  // Pick Team page, computed from the same already-fetched gameweeks. Cheap
  // enough that it doesn't need memoizing.
  const seasonHasStarted = gameweeks.some((gw) => gw.status !== "SCHEDULED");

  // The manager's owned squad as the SERVER knows it — the baseline every
  // pending change is diffed against. Nothing below writes to this
  // directly; staging only ever adjusts PendingTransfers.
  const { data: mySquad } = useQuery({
    queryKey: ["fantasySquad", season?.id],
    queryFn: () => fantasySquadApi.getSquad(season!.id),
    enabled: !!season?.id,
  });

  // Current PUBLISHED starting lineup, purely to draw the read-only Pitch
  // view of Your Squad — same query key Pick Team uses, so this is a cache
  // hit whenever that page has been visited this session. This is what is
  // actually live and scoring right now; it never reflects pending
  // transfers, which is Pick Team's concern once they're confirmed.
  const { data: currentLineup, isLoading: lineupLoading } = useQuery({
    queryKey: ["myFantasyLineup", season?.id, scheduledGW?.id],
    queryFn: () =>
      season?.id && scheduledGW?.id
        ? fantasyCoreApi.getMyLineup(season.id, scheduledGW.id)
        : Promise.resolve(null),
    enabled: !!season?.id && !!scheduledGW?.id,
  });

  const refreshSquad = (next: Squad) => {
    queryClient.setQueryData(["fantasySquad", season?.id], next);
    queryClient.invalidateQueries({ queryKey: ["fantasyDashboard"] });
    queryClient.invalidateQueries({ queryKey: ["myFantasyLineup"] });
  };

  // Clubs and positions on this season's market, for the filter chips. Served
  // by its own endpoint so it never depends on paging the whole player list.
  const { data: marketFilters } = useQuery({
    queryKey: ["playerMarketFilters", season?.id],
    queryFn: () => fantasyCoreApi.getMarketFilters(season!.id),
    enabled: !!season?.id,
    staleTime: 5 * 60 * 1000,
  });
  const marketTeams = useMemo(
    () =>
      (marketFilters?.teams ?? []).map((t) => ({
        id: t.id,
        name: t.short_name || t.name || "—",
      })),
    [marketFilters],
  );
  const marketPositions = useMemo(
    () => marketFilters?.positions ?? [],
    [marketFilters],
  );

  // Player metadata cache, so photos/club art are never dropped between the
  // squad list and the market lists.
  const playerMetadataLookup = useMemo(() => {
    const map = new Map<string, { image: string }>();
    for (const p of mySquad?.players ?? []) {
      if (p.player_id) map.set(p.player_id, { image: p.image || "" });
    }
    return map;
  }, [mySquad]);

  const [showEditNameModal, setShowEditNameModal] = useState(false);
  const [editModalNameInput, setEditModalNameInput] = useState("");
  const [joinTeamNameInput, setJoinTeamNameInput] = useState("");
  // How Your Squad is shown — the pitch is the default, richer view; List is
  // the plain fallback for scanning everyone at once.
  const [squadView, setSquadView] = useState<"pitch" | "list">("pitch");
  // Once the manager dismisses the legacy-name auto-prompt (below) without
  // renaming, it stays dismissed for the rest of the session instead of
  // reopening on every render.
  const [renameDismissed, setRenameDismissed] = useState(false);

  // Player Selection pane's filter bar — one unified market list now, not
  // scoped to a specific role or to a separate bench section. Four nested
  // filters: Filter 1 (position or team, "All Players" by default), Filter
  // 2 (sort — points by default), Filter 3 (price range) and Filter 4
  // (gender), plus search.
  const [marketSearch, setMarketSearch] = useState("");
  // "" = All Players, "pos:<Position>" or "team:<id>" otherwise — one
  // control standing in for what used to be two separate selects.
  const [marketPrimaryFilter, setMarketPrimaryFilter] = useState("");
  const [marketSortFilter, setMarketSortFilter] =
    useState<MarketSortKey>("points");
  const [marketPriceRange, setMarketPriceRange] = useState("");
  const [marketGenderFilter, setMarketGenderFilter] = useState<"" | "F" | "M">(
    "",
  );
  const [marketPage, setMarketPage] = useState(1);
  // Any filter change can shrink the matching set below the page you were
  // on — back to page 1 rather than stranding you on an empty page. Done
  // during render (the React-docs "adjusting state when a prop changes"
  // pattern — compare against last render's key, setState if it moved) so
  // it resolves before paint, not as a cascading effect.
  const marketFilterKey = `${marketSearch}|${marketPrimaryFilter}|${marketSortFilter}|${marketPriceRange}|${marketGenderFilter}`;
  const [prevMarketFilterKey, setPrevMarketFilterKey] =
    useState(marketFilterKey);
  if (marketFilterKey !== prevMarketFilterKey) {
    setPrevMarketFilterKey(marketFilterKey);
    setMarketPage(1);
  }

  // ─── Staged transfers ───────────────────────────────────────────────────
  // Kept in this browser tab (and mirrored to localStorage so a reload
  // doesn't lose it) until Confirm Transfers sends the whole batch in one
  // request. Nothing here is bought, sold or paid for until then.
  const pendingStorageKey =
    season?.id && user?.id
      ? `showtime_fantasy_pending_transfers_${season.id}_${user.id}`
      : null;
  const [pendingTransfers, setPendingTransfers] =
    useState<PendingTransfers>(EMPTY_PENDING);
  // The key only becomes known once season/user have loaded, so the draft
  // is read the same way the market-filter-reset above adjusts state
  // during render when its own key changes, rather than from an effect.
  const [loadedStorageKey, setLoadedStorageKey] = useState<string | null>(
    null,
  );
  if (pendingStorageKey && pendingStorageKey !== loadedStorageKey) {
    setLoadedStorageKey(pendingStorageKey);
    let draft = EMPTY_PENDING;
    try {
      const raw = localStorage.getItem(pendingStorageKey);
      if (raw) draft = JSON.parse(raw) as PendingTransfers;
    } catch {
      // Corrupt or outdated draft — start fresh rather than crash the page.
    }
    setPendingTransfers(draft);
  }
  const pendingLoaded = !!loadedStorageKey;

  useEffect(() => {
    if (!pendingStorageKey || !pendingLoaded) return;
    if (pendingTransfers.sells.length === 0 && pendingTransfers.buys.length === 0) {
      localStorage.removeItem(pendingStorageKey);
    } else {
      localStorage.setItem(pendingStorageKey, JSON.stringify(pendingTransfers));
    }
  }, [pendingStorageKey, pendingLoaded, pendingTransfers]);

  const [showPostConfirmInfo, setShowPostConfirmInfo] = useState(false);

  // Which pitch slot a staged signing was picked for, via the empty-slot
  // "+" or a starter's Select Replacement — purely a rendering aid so the
  // pitch can show that signing in the slot instead of leaving it looking
  // empty. A signing staged any other way (Player Selection, Auto Pick)
  // has no entry here and shows on the bench row instead, same as any
  // other unplaced squad member. Not persisted across a reload; worst
  // case a staged signing falls back to the bench, same as the day it's
  // confirmed and not yet placed on Pick Team.
  const [buySlotAssignments, setBuySlotAssignments] = useState<
    Record<string, FantasySlot>
  >({});

  const sellSet = useMemo(
    () => new Set(pendingTransfers.sells),
    [pendingTransfers.sells],
  );

  // The squad as it would look right after confirming — baseline minus
  // staged sells, plus staged signings. Every other derived value below
  // (ownership, budget, club counts, the Confirm gate) reads from this, not
  // from mySquad directly, so the whole page reacts to staging instantly
  // with no network round trip.
  const pendingSquadPlayers = useMemo<SquadPlayer[]>(() => {
    const kept = (mySquad?.players ?? []).filter(
      (p) => !sellSet.has(p.player_id),
    );
    return [...kept, ...pendingTransfers.buys.map(toSquadPlayerShape)];
  }, [mySquad, sellSet, pendingTransfers.buys]);

  // Deliberately NOT derived from pendingSquadPlayers: a player staged for
  // sale is still actually owned until Confirm Transfers actually runs, so
  // they must stay blocked from being bought back in the same batch (Auto
  // Pick or the market list) — the server processes a batch's buys before
  // its sells and rejects re-buying a player it hasn't sold yet with a 409.
  const pendingOwnedIds = useMemo(
    () =>
      new Set([
        ...(mySquad?.players ?? []).map((p) => p.player_id),
        ...pendingTransfers.buys.map((p) => p.player_id),
      ]),
    [mySquad, pendingTransfers.buys],
  );

  const pendingBank = useMemo(() => {
    const soldBack = (mySquad?.players ?? [])
      .filter((p) => sellSet.has(p.player_id))
      .reduce((sum, p) => sum + p.sell_price, 0);
    const spent = pendingTransfers.buys.reduce((sum, p) => sum + p.price, 0);
    return (mySquad?.bank ?? 0) + soldBack - spent;
  }, [mySquad, sellSet, pendingTransfers.buys]);

  const hasPendingChanges =
    pendingTransfers.sells.length > 0 || pendingTransfers.buys.length > 0;

  // Why Confirm is disabled, in plain words — the full squad (not just the
  // starting fourteen) must be whole, the bank can't go negative, and no
  // club can end up over its cap. Positioning the fourteen is Pick Team's
  // job, not checked here.
  const confirmBlockedReason = useMemo(() => {
    if (!mySquad) return null;
    if (pendingSquadPlayers.length !== mySquad.squad_max) {
      return `Your squad needs exactly ${mySquad.squad_max} players to confirm — you have ${pendingSquadPlayers.length}.`;
    }
    if (pendingBank < 0) {
      return `This would overdraw your bank by ${formatFantasyPrice(-pendingBank)}.`;
    }
    if (mySquad.rules.max_per_club > 0) {
      const counts = new Map<string, number>();
      for (const p of pendingSquadPlayers) {
        if (!p.club_id) continue;
        counts.set(p.club_id, (counts.get(p.club_id) ?? 0) + 1);
      }
      for (const [clubId, count] of counts) {
        if (count > mySquad.rules.max_per_club) {
          const culprit = pendingSquadPlayers.find((p) => p.club_id === clubId);
          const clubLabel = culprit?.club_short_name || culprit?.club_name || "one club";
          return `This would leave you with more than ${mySquad.rules.max_per_club} players from ${clubLabel}.`;
        }
      }
    }
    return null;
  }, [mySquad, pendingSquadPlayers, pendingBank]);

  const canConfirm = hasPendingChanges && !confirmBlockedReason;

  // Stages a sold-back or newly-signed player. A player still only staged
  // (never actually owned yet) just drops out of the batch entirely rather
  // than round-tripping through a "sell" — there's nothing to sell.
  const stageSellById = (playerId: string) => {
    const stagedBuy = pendingTransfers.buys.find(
      (b) => b.player_id === playerId,
    );
    if (stagedBuy) {
      setPendingTransfers((prev) => ({
        ...prev,
        buys: prev.buys.filter((b) => b.player_id !== playerId),
      }));
      setBuySlotAssignments((prev) => {
        if (!(playerId in prev)) return prev;
        const next = { ...prev };
        delete next[playerId];
        return next;
      });
      return;
    }
    const squadPlayer = mySquad?.players.find((p) => p.player_id === playerId);
    setPendingTransfers((prev) =>
      prev.sells.includes(playerId)
        ? prev
        : { ...prev, sells: [...prev.sells, playerId] },
    );
    if (squadPlayer?.quota_critical) {
      toast(
        `${squadPlayer.name} was at the minimum women's quota on her unit — sign a replacement before confirming.`,
      );
    }
  };

  const stageBuy = (player: FantasyPlayerListItem) => {
    setPendingTransfers((prev) => ({ ...prev, buys: [...prev.buys, player] }));
  };

  // Discards the whole staged batch — nothing in it has touched the
  // database, so there's nothing to undo server-side, just the local draft.
  const resetPending = () => {
    setPendingTransfers(EMPTY_PENDING);
    setBuySlotAssignments({});
  };

  const confirmTransfersMutation = useMutation({
    mutationFn: () => {
      if (!season?.id) throw new Error("Season not loaded");
      // Only send slot assignments for buys actually still in this batch —
      // buySlotAssignments is kept pruned on every removal path already,
      // this is just a defensive filter against a stale entry.
      const buyIds = new Set(pendingTransfers.buys.map((b) => b.player_id));
      const buySlots = Object.fromEntries(
        Object.entries(buySlotAssignments).filter(([id]) => buyIds.has(id)),
      );
      return fantasySquadApi.confirmTransfers(season.id, {
        sells: pendingTransfers.sells,
        buys: pendingTransfers.buys.map((b) => b.player_id),
        buy_slots: buySlots,
      });
    },
    onSuccess: (next) => {
      refreshSquad(next);
      setPendingTransfers(EMPTY_PENDING);
      setBuySlotAssignments({});
      setShowPostConfirmInfo(true);
    },
  });

  // Auto Pick — for a manager who doesn't want to hunt the market
  // themselves. Fills empty starting slots first, so those signings
  // preview straight into the pitch (same eligibility rule and the same
  // buySlotAssignments bookkeeping as the manual Fill Slot / Select
  // Replacement flow — positionFitsSlot + slotGenderOk, preferring a woman
  // when the STARTING LINEUP's own quota for that slot's unit is short
  // (the rule Confirm Transfers actually enforces on the fourteen, not the
  // squad-wide count the readiness cards show), cheapest eligible
  // otherwise), then spends whatever's left of the squad's depth on
  // generic bench signings, preferring whichever women's-quota unit is
  // still short at the SQUAD level when there's a choice (depth for a
  // future lineup, not a hard rule the way the starting fourteen's is).
  // Both passes share one running budget/club-cap ledger, so the second
  // picks up exactly where the first left off. Searches the whole market,
  // not whatever Player Selection happens to be filtered to right now.
  const autoPickMutation = useMutation({
    mutationFn: async (): Promise<{
      picks: FantasyPlayerListItem[];
      slotAssignments: Record<string, FantasySlot>;
      shortfall: number;
    }> => {
      if (!season?.id || !mySquad) throw new Error("Squad not loaded");
      const needed = mySquad.squad_max - pendingSquadPlayers.length;
      if (needed <= 0) return { picks: [], slotAssignments: {}, shortfall: 0 };

      const { data: market } = await fantasyCoreApi.listPlayerMarket(
        season.id,
        { limit: 500 },
      );
      const pool = market
        .filter((p) => p.price > 0 && !pendingOwnedIds.has(p.player_id))
        .sort((a, b) => a.price - b.price);

      const maxPerClub = mySquad.rules.max_per_club;
      const clubCounts = new Map<string, number>();
      for (const p of pendingSquadPlayers) {
        if (p.club_id) {
          clubCounts.set(p.club_id, (clubCounts.get(p.club_id) ?? 0) + 1);
        }
      }
      let femaleOffense = pendingSquadPlayers.filter(
        (p) => isFemale(p.gender) && unitOf(p.position) === "offense",
      ).length;
      let femaleDefense = pendingSquadPlayers.filter(
        (p) => isFemale(p.gender) && unitOf(p.position) === "defense",
      ).length;
      // Separate from the squad-wide counts above: this is who's actually
      // seated in the 14 starting slots right now (real picks plus
      // whatever's already staged for one), which is the count Confirm
      // Transfers' own lineup validation checks — not the whole squad.
      let lineupFemaleOffense = pendingLineupPicks.filter(
        (p) => isFemale(p.gender) && unitOf(p.position ?? "") === "offense",
      ).length;
      let lineupFemaleDefense = pendingLineupPicks.filter(
        (p) => isFemale(p.gender) && unitOf(p.position ?? "") === "defense",
      ).length;
      let budget = pendingBank;

      const clubOk = (p: FantasyPlayerListItem) =>
        maxPerClub <= 0 ||
        !p.team_id ||
        (clubCounts.get(p.team_id) ?? 0) < maxPerClub;

      const take = (pred: (p: FantasyPlayerListItem) => boolean) => {
        const idx = pool.findIndex(
          (p) => pred(p) && p.price <= budget && clubOk(p),
        );
        if (idx === -1) return null;
        return pool.splice(idx, 1)[0];
      };

      const picks: FantasyPlayerListItem[] = [];
      const slotAssignments: Record<string, FantasySlot> = {};

      const commitPick = (player: FantasyPlayerListItem, slot?: FantasySlot) => {
        picks.push(player);
        if (slot) slotAssignments[player.player_id] = slot;
        budget -= player.price;
        if (player.team_id) {
          clubCounts.set(
            player.team_id,
            (clubCounts.get(player.team_id) ?? 0) + 1,
          );
        }
        if (isFemale(player.gender)) {
          if (unitOf(player.position) === "offense") femaleOffense++;
          else femaleDefense++;
        }
      };

      // Pass 1 — empty starting slots, in SLOT_DEFINITIONS' own order. A
      // gender-locked slot (QB_F) already forces the hard constraint via
      // slotGenderOk; for every other slot, when the LINEUP's own count for
      // that slot's unit is still short of its minimum, a woman eligible
      // for the slot is tried first — exactly the check Confirm Transfers
      // itself runs against the finished fourteen, so a slot-fill preview
      // doesn't stage a placement that would only get silently rejected
      // (and the slot left empty) once confirmed. Falls back to cheapest
      // eligible regardless of gender when the unit's already covered, or
      // no eligible woman is affordable.
      const filledSlots = new Set(pendingLineupPicks.map((p) => p.slot));
      for (const def of SLOT_DEFINITIONS) {
        if (picks.length >= needed) break;
        if (filledSlots.has(def.slot)) continue;
        const slotUnit: "offense" | "defense" =
          def.unit === "DEFENSE" ? "defense" : "offense";
        const lineupUnitShort =
          slotUnit === "offense"
            ? lineupFemaleOffense < mySquad.rules.min_female_offense
            : lineupFemaleDefense < mySquad.rules.min_female_defense;
        const player =
          (lineupUnitShort &&
            take(
              (p) =>
                positionFitsSlot(def, p.position) &&
                slotGenderOk(def, p.gender) &&
                isFemale(p.gender),
            )) ||
          take((p) => positionFitsSlot(def, p.position) && slotGenderOk(def, p.gender));
        if (!player) continue;
        commitPick(player, def.slot);
        if (isFemale(player.gender)) {
          if (slotUnit === "offense") lineupFemaleOffense++;
          else lineupFemaleDefense++;
        }
      }

      // Pass 2 — whatever's left of the squad's depth, same running
      // budget/club-cap/quota ledger pass 1 left off with. These land
      // unplaced on the bench, same as any other staged signing.
      while (picks.length < needed) {
        const player =
          (femaleOffense < mySquad.rules.min_female_offense &&
            take((p) => isFemale(p.gender) && unitOf(p.position) === "offense")) ||
          (femaleDefense < mySquad.rules.min_female_defense &&
            take((p) => isFemale(p.gender) && unitOf(p.position) === "defense")) ||
          take(() => true);
        if (!player) break;
        commitPick(player);
      }

      return { picks, slotAssignments, shortfall: needed - picks.length };
    },
    onSuccess: ({ picks, slotAssignments, shortfall }) => {
      if (picks.length > 0) {
        setPendingTransfers((prev) => ({
          ...prev,
          buys: [...prev.buys, ...picks],
        }));
      }
      if (Object.keys(slotAssignments).length > 0) {
        setBuySlotAssignments((prev) => ({ ...prev, ...slotAssignments }));
      }
      if (shortfall > 0) {
        toast.error(
          picks.length > 0
            ? `Auto Pick filled ${picks.length} spot${picks.length === 1 ? "" : "s"} but ${shortfall} more couldn't fit your remaining budget or club limit.`
            : "No eligible players fit your remaining budget or club limit.",
        );
      }
    },
  });

  const renameMutation = useMutation({
    mutationFn: async (newName: string) => {
      if (!season?.id) throw new Error("Season not loaded");
      const clean = newName.trim();
      if (clean.length < 3 || clean.length > 40) {
        throw new Error("Team name must be between 3 and 40 characters.");
      }
      return fantasySeasonApi.enterSeason(season.id, clean);
    },
    onSuccess: () => {
      closeEditNameModal();
      queryClient.invalidateQueries({ queryKey: ["fantasyDashboard"] });
      queryClient.invalidateQueries({ queryKey: ["myFantasyLineup"] });
    },
  });

  const joinMutation = useMutation({
    mutationFn: async (chosenName: string) => {
      if (!season?.id) throw new Error("Season not loaded");
      const clean = chosenName.trim();
      if (clean.length < 3 || clean.length > 40) {
        throw new Error("Team name must be between 3 and 40 characters.");
      }
      return fantasySeasonApi.enterSeason(season.id, clean);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["fantasyDashboard"] });
      queryClient.invalidateQueries({ queryKey: ["myFantasyLineup"] });
    },
  });

  // If an entered manager still has the legacy placeholder name, prompt them
  // to pick one — but never once the season has started, since naming is
  // locked by then. Derived during render rather than pushed via an effect,
  // so there's no extra render pass; `renameDismissed` is what stops it from
  // reopening the instant the manager cancels out of it.
  const needsLegacyRename =
    !seasonHasStarted &&
    !renameDismissed &&
    !!hasJoined &&
    dashboard?.team?.name === "My Showtime Stars";

  const closeEditNameModal = () => {
    setShowEditNameModal(false);
    setRenameDismissed(true);
  };

  // Filter 1 packs position-or-team into one value ("pos:<Position>" /
  // "team:<id>" / "" for All Players) — split back out for the API call,
  // which still takes the two separately.
  const [marketPrimaryKind, marketPrimaryValue] = marketPrimaryFilter.includes(
    ":",
  )
    ? (marketPrimaryFilter.split(":") as [string, string])
    : ["", ""];
  const derivedPositionFilter =
    marketPrimaryKind === "pos" ? marketPrimaryValue : "";
  const derivedTeamFilter =
    marketPrimaryKind === "team" ? marketPrimaryValue : "";

  // Player Selection's market query — covers every position at once now,
  // grouped client-side (see groupedMarket below) instead of being opened
  // per-role from the pitch.
  const { data: marketData, isLoading: marketLoading } = useQuery({
    queryKey: [
      "playerMarket",
      season?.id,
      derivedPositionFilter,
      marketGenderFilter,
      derivedTeamFilter,
      marketSearch,
      marketSortFilter,
    ],
    queryFn: () => {
      if (!season?.id)
        return Promise.resolve({ data: [], total: 0, total_pages: 0 });
      return fantasyCoreApi.listPlayerMarket(season.id, {
        position: derivedPositionFilter || undefined,
        gender: marketGenderFilter
          ? (marketGenderFilter as "M" | "F")
          : undefined,
        team_id: derivedTeamFilter || undefined,
        search: marketSearch,
        sort: marketSortFilter,
        // The whole market now, not one role at a time.
        limit: 300,
      });
    },
    enabled: !!season?.id,
  });

  const marketPlayers = useMemo(() => marketData?.data ?? [], [marketData]);

  // Filter 3 — applied client-side, see PRICE_RANGE_OPTIONS above.
  const activePriceRange =
    PRICE_RANGE_OPTIONS.find((opt) => opt.value === marketPriceRange) ??
    PRICE_RANGE_OPTIONS[0];

  // Player Selection shows everyone on the market, owned or not — an owned
  // player's row swaps the buy button for a remove one (see MarketPlayerRow)
  // rather than disappearing, so selling doesn't require switching to Your
  // Squad.
  const marketListPlayers = useMemo(
    () =>
      marketPlayers.filter(
        (p) =>
          p.price > 0 &&
          p.price >= activePriceRange.min &&
          p.price < activePriceRange.max,
      ),
    [marketPlayers, activePriceRange],
  );

  const groupedSquad = useMemo(
    () => groupPlayersByPosition(pendingSquadPlayers, (p) => p.position),
    [pendingSquadPlayers],
  );

  // Player Selection is a flat, paginated list now rather than grouped by
  // position — Filter 1 already narrows to one position directly, which
  // made grouping headers mostly redundant once pagination needed a plain
  // list to slice.
  const marketTotalPages = Math.max(
    1,
    Math.ceil(marketListPlayers.length / MARKET_PAGE_SIZE),
  );
  const pagedMarketPlayers = useMemo(
    () =>
      marketListPlayers.slice(
        (marketPage - 1) * MARKET_PAGE_SIZE,
        marketPage * MARKET_PAGE_SIZE,
      ),
    [marketListPlayers, marketPage],
  );

  // Each readiness card is solid green or red, never a neutral/default
  // state — met or not met is the entire point of the card. These reflect
  // the CONFIRMED squad, same as mySquad itself — they won't move until a
  // pending batch is actually confirmed.
  const readinessTone = (met: boolean) =>
    met
      ? {
          box: "bg-emerald-50 dark:bg-emerald-950/40 border-emerald-200 dark:border-emerald-800",
          value: "text-emerald-700 dark:text-emerald-300",
          label: "text-emerald-600 dark:text-emerald-400",
        }
      : {
          box: "bg-red-50 dark:bg-red-950/40 border-red-200 dark:border-red-800",
          value: "text-red-700 dark:text-red-300",
          label: "text-red-600 dark:text-red-400",
        };

  // Computed from the PENDING squad (staged sells/buys applied), not the
  // last confirmed one, so selling or signing someone moves these cards
  // right away instead of waiting for Confirm Transfers. "Players selected"
  // shows have/max (squad_size vs. squad_max) rather than the squad_min
  // pairing the met check itself uses, same asymmetry the backend's own
  // requirement carries.
  const readinessCards = useMemo(() => {
    if (!mySquad) return [];
    const assignment = maxFilledSlots(pendingSquadPlayers);
    const filled: Partial<Record<string, number>> = {};
    const needed: Partial<Record<string, number>> = {};
    for (const def of SLOT_DEFINITIONS) {
      const fam = slotFamily(def);
      needed[fam] = (needed[fam] ?? 0) + 1;
      if (assignment.has(def.slot)) filled[fam] = (filled[fam] ?? 0) + 1;
    }
    let femaleOffense = 0;
    let femaleDefense = 0;
    for (const p of pendingSquadPlayers) {
      if (!isFemale(p.gender)) continue;
      if (unitOf(p.position) === "offense") femaleOffense++;
      else femaleDefense++;
    }
    const familyCards: { key: string; label: string }[] = [
      { key: "qb_m", label: "Male QB" },
      { key: "female_starter", label: "Woman for the starting slot" },
      { key: "rec", label: "Receivers or centers" },
      { key: "rush", label: "Pass rusher" },
      { key: "def", label: "Defenders" },
    ];
    return [
      {
        key: "squad_size",
        met: pendingSquadPlayers.length >= mySquad.squad_min,
        value: `${pendingSquadPlayers.length}/${mySquad.squad_max}`,
        label: "Players selected",
      },
      ...familyCards.map(({ key, label }) => ({
        key,
        met: (filled[key] ?? 0) >= (needed[key] ?? 0),
        value: `${filled[key] ?? 0}/${needed[key] ?? 0}`,
        label,
      })),
      {
        key: "female_offense",
        met: femaleOffense >= mySquad.rules.min_female_offense,
        value: `${femaleOffense}/${mySquad.rules.min_female_offense}`,
        label: "Women on offense",
      },
      {
        key: "female_defense",
        met: femaleDefense >= mySquad.rules.min_female_defense,
        value: `${femaleDefense}/${mySquad.rules.min_female_defense}`,
        label: "Women on defense",
      },
      {
        key: "budget",
        met: pendingBank >= 0,
        value: formatFantasyPrice(pendingBank),
        label: pendingBank < 0 ? "Overspent" : "Budget",
      },
    ];
  }, [mySquad, pendingSquadPlayers, pendingBank]);

  // Pitch view draws the 14 starting slots of the LIVE, published lineup —
  // a pending transfer can't move anyone's starting slot for real (that's
  // Pick Team's job, after confirming), but the manager still needs to see
  // what they just staged: a sold starter's slot clears immediately, and a
  // signing staged for that exact slot (via the empty-slot "+" or Select
  // Replacement) renders there as a preview instead of leaving it looking
  // empty. Anyone else owned, plus any other staged signing, renders as
  // avatar tokens under the FANTASY end zone instead, same as Pick Team's
  // substitutes row.
  const stagedSlotPicks = useMemo<FantasyLineupPick[]>(
    () =>
      pendingTransfers.buys.flatMap((buy) => {
        const slot = buySlotAssignments[buy.player_id];
        if (!slot) return [];
        return [
          {
            slot,
            player_id: buy.player_id,
            player_name: buy.player_name,
            player_image: buy.player_image,
            position: buy.position,
            gender: buy.gender,
            team_id: buy.team_id,
            team_name: buy.team_name,
            team_short_name: buy.team_short_name,
            team_logo: buy.team_logo,
            purchase_price: buy.price,
            current_price: buy.price,
            points: 0,
          },
        ];
      }),
    [pendingTransfers.buys, buySlotAssignments],
  );
  const pendingLineupPicks = useMemo(() => {
    const stagedSlots = new Set(stagedSlotPicks.map((p) => p.slot));
    const base = (currentLineup?.picks ?? []).filter(
      (p) => !sellSet.has(p.player_id) && !stagedSlots.has(p.slot),
    );
    return [...base, ...stagedSlotPicks];
  }, [currentLineup, sellSet, stagedSlotPicks]);
  const startingIds = useMemo(
    () => new Set((currentLineup?.picks ?? []).map((p) => p.player_id)),
    [currentLineup],
  );
  const benchPlayers = useMemo(
    () =>
      (mySquad?.players ?? []).filter(
        (p) => !startingIds.has(p.player_id) && !sellSet.has(p.player_id),
      ),
    [mySquad, startingIds, sellSet],
  );
  // Staged signings that weren't picked for a specific slot (Player
  // Selection, Auto Pick) show up here instead — unplaced, same as a
  // freshly-confirmed signing would be until Pick Team gives them one.
  const pendingBenchSignings = useMemo(
    () => pendingTransfers.buys.filter((b) => !buySlotAssignments[b.player_id]),
    [pendingTransfers.buys, buySlotAssignments],
  );
  const pitchBench = useMemo(
    () => [
      ...benchPlayers.map((p) => ({
        playerId: p.player_id,
        name: p.name,
        image: p.image || playerMetadataLookup.get(p.player_id)?.image || undefined,
        position: p.position,
        gender: p.gender,
      })),
      ...pendingBenchSignings.map((b) => ({
        playerId: b.player_id,
        name: b.player_name,
        image: b.player_image,
        position: b.position,
        gender: b.gender,
      })),
    ],
    [benchPlayers, playerMetadataLookup, pendingBenchSignings],
  );

  // The pitch's own profile panel — starters and bench players alike open
  // here. Remove stages a sell for either; a starter (one with a `slot`)
  // also gets Select Replacement, which stages that same sell plus a buy
  // of whoever gets picked next, in one step. Neither touches the
  // published lineup itself — placing the new signing into a starting
  // slot is still done on Pick Team, after confirming.
  const [inspectingPlayer, setInspectingPlayer] =
    useState<FantasyPlayerModalData | null>(null);

  // Fill Slot / Select Replacement — the whole market, independent of
  // whatever Player Selection's own filters are set to, narrowed to
  // whoever's eligible for the slot (or, when replacing a starter, for
  // that exact slot's position + gender rule).
  interface SquadPickerTarget {
    title: string;
    /** The slot being filled, so the signing can be previewed there on the
     *  pitch the moment it's picked, instead of staying an empty "+". */
    slot: FantasySlot;
    /** Set when swapping someone out, so picking a replacement also stages
     *  their sale; omitted when the slot was simply empty to begin with. */
    replacingPlayerId?: string;
    eligible: (p: FantasyPlayerListItem) => boolean;
  }
  const [pickerTarget, setPickerTarget] = useState<SquadPickerTarget | null>(
    null,
  );
  const [pickerSearch, setPickerSearch] = useState("");

  const { data: fullMarketData } = useQuery({
    queryKey: ["fantasyFullPlayerMarket", season?.id],
    queryFn: () =>
      season?.id
        ? fantasyCoreApi.listPlayerMarket(season.id, { limit: 500 })
        : Promise.resolve({ data: [], total: 0, total_pages: 0 }),
    enabled: !!season?.id,
    staleTime: 5 * 60 * 1000,
  });
  const fullMarketPlayers = useMemo(
    () => fullMarketData?.data ?? [],
    [fullMarketData],
  );

  const closePicker = () => {
    setPickerTarget(null);
    setPickerSearch("");
  };

  // The replaced player hasn't been staged as sold (or, for a staged
  // signing being swapped out again, un-bought) yet at the moment this
  // picker is open, so that money isn't back in pendingBank yet either —
  // added back here just for what this picker can afford.
  const pickerBank = useMemo(() => {
    if (!pickerTarget?.replacingPlayerId) return pendingBank;
    const stagedBuy = pendingTransfers.buys.find(
      (b) => b.player_id === pickerTarget.replacingPlayerId,
    );
    if (stagedBuy) return pendingBank + stagedBuy.price;
    const replacing = mySquad?.players.find(
      (p) => p.player_id === pickerTarget.replacingPlayerId,
    );
    return pendingBank + (replacing?.sell_price ?? 0);
  }, [pickerTarget, pendingBank, mySquad, pendingTransfers.buys]);

  const pickerPlayers = useMemo(() => {
    if (!pickerTarget) return [];
    const q = pickerSearch.trim().toLowerCase();
    return fullMarketPlayers.filter(
      (p) =>
        p.price > 0 &&
        !pendingOwnedIds.has(p.player_id) &&
        pickerTarget.eligible(p) &&
        (!q || p.player_name.toLowerCase().includes(q)),
    );
  }, [pickerTarget, fullMarketPlayers, pendingOwnedIds, pickerSearch]);

  const pickFromPicker = (player: FantasyPlayerListItem) => {
    if (!pickerTarget) return;
    if (pickerTarget.replacingPlayerId) {
      stageSellById(pickerTarget.replacingPlayerId);
    }
    stageBuy(player);
    setBuySlotAssignments((prev) => ({
      ...prev,
      [player.player_id]: pickerTarget.slot,
    }));
    closePicker();
  };

  // Market closed detection — buying and selling both spend out of the bank,
  // so both pause while a match day is being played.
  const marketClosed =
    mySquad && !mySquad.market_open
      ? mySquad.market_closed_reason ||
        "The transfer market is closed while a match day is being played."
      : undefined;

  const squadFull = !!mySquad && pendingSquadPlayers.length >= mySquad.squad_max;

  const handleResetMarketFilters = () => {
    setMarketSearch("");
    setMarketPrimaryFilter("");
    setMarketSortFilter("points");
    setMarketPriceRange("");
    setMarketGenderFilter("");
  };

  if (authLoading || seasonLoading || gwLoading || enteredLoading) {
    return <Loader />;
  }

  // Signing players without having joined would only fail at purchase time.
  // Say so up front instead.
  if (hasJoined === false) {
    const initialDefault = joinTeamNameInput || getDefaultTeamName(user?.name);
    const trimmedJoin = initialDefault.trim();
    const joinValid = trimmedJoin.length >= 3 && trimmedJoin.length <= 40;

    return (
      <div className="min-h-[70vh] flex flex-col items-center justify-center px-4 py-8">
        <div className="bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 shadow-2xl p-6 md:p-10 max-w-lg w-full">
          <div className="w-14 h-14 bg-sffl-red/10 dark:bg-sffl-red/20 flex items-center justify-center text-sffl-red mb-5">
            <SparklesIcon className="w-8 h-8" />
          </div>
          <h1 className="text-2xl md:text-3xl font-black italic tracking-tight uppercase text-sffl-navy dark:text-white">
            Name Your Fantasy Team
          </h1>
          <p className="text-gray-600 dark:text-gray-300 mt-2 text-sm leading-relaxed">
            Welcome to Showtime Fantasy! Choose a unique name for your squad to
            enter the season and start signing players.
          </p>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (joinValid && !joinMutation.isPending) {
                joinMutation.mutate(trimmedJoin);
              }
            }}
            className="mt-6 space-y-4"
          >
            <Field
              label="Team Name (3–40 characters)"
              htmlFor="join-team-name-input"
              hint={
                trimmedJoin.length === 0
                  ? "Team names must be unique across the season."
                  : joinValid
                    ? `${trimmedJoin.length}/40 characters • Must be unique in this season`
                    : "Team name must be between 3 and 40 characters."
              }
            >
              <Input
                id="join-team-name-input"
                type="text"
                shape="square"
                value={joinTeamNameInput || initialDefault}
                onChange={(e) => setJoinTeamNameInput(e.target.value)}
                placeholder="e.g. Lagos Blitz"
                maxLength={40}
              />
            </Field>

            <Button
              type="submit"
              size="lg"
              shape="square"
              fullWidth
              variant="primary"
              disabled={!joinValid}
              loading={joinMutation.isPending}
              icon={RocketLaunchIcon}
              iconPosition="right"
            >
              {joinMutation.isPending
                ? "Entering Season…"
                : "Confirm Name & Start Signing"}
            </Button>
          </form>
        </div>
      </div>
    );
  }

  // Buying/selling needs an active season, but not a specific open
  // gameweek — that's Pick Team's concern, not this page's.
  if (!season) {
    return (
      <div className="min-h-[60vh] flex flex-col items-center justify-center text-center px-4 bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 shadow-sm p-8 md:p-12">
        <div className="w-16 h-16 bg-amber-500/10 dark:bg-amber-500/20 flex items-center justify-center text-amber-600 dark:text-amber-400 mb-4">
          <ExclamationCircleIcon className="w-10 h-10" />
        </div>
        <h1 className="text-2xl font-black uppercase text-sffl-navy dark:text-white mb-2">
          No Active Season
        </h1>
        <p className="text-gray-600 dark:text-gray-300 max-w-md mb-6 text-sm">
          There's no fantasy season running right now, so there's nothing to buy
          or sell yet. Check back once the next one kicks off.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-6 md:space-y-8">
      <div className="space-y-6 md:space-y-8 min-w-0">
        {!mySquad ? (
          <div className="bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 shadow-sm p-8">
            <Spinner label="Loading your squad…" className="py-10" />
          </div>
        ) : (
          // Player Selection + everything else — 1:2. Player Selection
          // stretches the full height of the stack beside it (grid's
          // default row stretch), so it runs top to bottom of the page
          // rather than stopping at the readiness card's height.
          <div className="grid grid-cols-1 lg:grid-cols-[1fr_2fr] gap-6 md:gap-8">
            {/* Player Selection — on a phone, only shown for a first,
                empty squad; once there's at least one player, this would
                otherwise be the first long, scrollable thing in the way of
                the squad itself. Always shown from lg (desktop/tablet) up,
                where there's room for it beside the squad. */}
            <div
              className={`bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 shadow-sm min-w-0 lg:flex lg:flex-col ${
                mySquad && mySquad.players.length > 0 ? "hidden" : ""
              }`}
            >
              <div className="p-5 md:p-6 border-b border-gray-200 dark:border-gray-700">
                <h2 className="text-base font-black uppercase tracking-tight text-sffl-navy dark:text-white">
                  Player Selection
                </h2>
              </div>

              <div className="p-4 md:p-5 border-b border-gray-100 dark:border-gray-700 bg-gray-50 dark:bg-gray-900/40 space-y-2.5">
                <Input
                  id="market-player-search"
                  type="text"
                  shape="square"
                  icon={MagnifyingGlassIcon}
                  value={marketSearch}
                  onChange={(e) => setMarketSearch(e.target.value)}
                  placeholder="Search by player name..."
                  aria-label="Search by player name"
                />
                {/* Four nested filters in one wrapping row — however many
                    fit at the current width sit on a line, the rest wrap
                    below, down to one per line on a phone. */}
                <div className="flex flex-wrap gap-2">
                  {/* Filter 1: All Players, or narrow to one position or
                      one team. */}
                  <Select
                    id="market-primary-filter"
                    shape="square"
                    value={marketPrimaryFilter}
                    onChange={(e) => setMarketPrimaryFilter(e.target.value)}
                    aria-label="Filter by position or team"
                    className="flex-1 min-w-[150px]"
                  >
                    <option value="">All Players</option>
                    <optgroup label="Position">
                      {marketPositions.map((pos) => (
                        <option key={`pos:${pos}`} value={`pos:${pos}`}>
                          {normalizeFantasyPosition(pos)}
                        </option>
                      ))}
                    </optgroup>
                    <optgroup label="Team">
                      {marketTeams.map((t) => (
                        <option key={`team:${t.id}`} value={`team:${t.id}`}>
                          {t.name}
                        </option>
                      ))}
                    </optgroup>
                  </Select>

                  {/* Filter 2: sort — Total Points by default. */}
                  <Select
                    id="market-sort-filter"
                    shape="square"
                    value={marketSortFilter}
                    onChange={(e) =>
                      setMarketSortFilter(e.target.value as MarketSortKey)
                    }
                    aria-label="Sort by"
                    className="flex-1 min-w-[150px]"
                  >
                    <option value="points">Total Points</option>
                    <option value="price_desc">Price</option>
                    <option value="selected">% Selected</option>
                  </Select>

                  {/* Filter 3: price range. */}
                  <Select
                    id="market-price-range-filter"
                    shape="square"
                    value={marketPriceRange}
                    onChange={(e) => setMarketPriceRange(e.target.value)}
                    aria-label="Filter by price range"
                    className="flex-1 min-w-[150px]"
                  >
                    {PRICE_RANGE_OPTIONS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </Select>

                  {/* Filter 4: gender. */}
                  <Select
                    id="market-gender-filter"
                    shape="square"
                    value={marketGenderFilter}
                    onChange={(e) =>
                      setMarketGenderFilter(e.target.value as "" | "F" | "M")
                    }
                    aria-label="Filter by gender"
                    className="flex-1 min-w-[150px]"
                  >
                    <option value="">All Genders</option>
                    <option value="F">Women</option>
                    <option value="M">Men</option>
                  </Select>

                  <Button
                    variant="secondary"
                    size="sm"
                    shape="square"
                    icon={ArrowPathIcon}
                    onClick={handleResetMarketFilters}
                    className="shrink-0"
                  >
                    Reset filters
                  </Button>
                </div>
              </div>

              <div className="p-4 md:p-5 space-y-3 lg:flex-1 lg:overflow-y-auto">
                {marketLoading ? (
                  <Spinner label="Loading players…" className="py-12" />
                ) : marketListPlayers.length === 0 ? (
                  <div className="py-12 text-center text-sm text-gray-500 dark:text-gray-400 space-y-3">
                    <p>No players match your filters.</p>
                    <Button
                      variant="secondary"
                      size="sm"
                      shape="square"
                      onClick={handleResetMarketFilters}
                    >
                      Reset filters
                    </Button>
                  </div>
                ) : (
                  <>
                    {/* Total matching the current filters, declared up
                        front rather than buried after the list. */}
                    <p className="text-xs font-bold text-gray-500 dark:text-gray-400">
                      {marketListPlayers.length} player
                      {marketListPlayers.length === 1 ? "" : "s"} shown
                    </p>

                    <div className="space-y-2">
                      {pagedMarketPlayers.map((p) => (
                        <MarketPlayerRow
                          key={p.player_id}
                          player={p}
                          marketSort={marketSortFilter}
                          bank={pendingBank}
                          squadFull={squadFull}
                          marketClosed={marketClosed}
                          pending={confirmTransfersMutation.isPending}
                          owned={pendingOwnedIds.has(p.player_id)}
                          onBuy={() => stageBuy(p)}
                          onSell={() => stageSellById(p.player_id)}
                        />
                      ))}
                    </div>

                    {marketTotalPages > 1 && (
                      <div className="flex items-center justify-center gap-3 pt-2">
                        <IconButton
                          icon={ChevronLeftIcon}
                          label="Previous page"
                          variant="secondary"
                          shape="circle"
                          disabled={marketPage <= 1}
                          onClick={() =>
                            setMarketPage((page) => Math.max(1, page - 1))
                          }
                        />
                        <span className="text-xs font-bold text-gray-500 dark:text-gray-400 tabular-nums">
                          Page {marketPage} of {marketTotalPages}
                        </span>
                        <IconButton
                          icon={ChevronRightIcon}
                          label="Next page"
                          variant="secondary"
                          shape="circle"
                          disabled={marketPage >= marketTotalPages}
                          onClick={() =>
                            setMarketPage((page) =>
                              Math.min(marketTotalPages, page + 1),
                            )
                          }
                        />
                      </div>
                    )}
                  </>
                )}
              </div>
            </div>

            {/* Everything else, stacked: the gameweek banner, pending
                transfers, then Your Squad (which carries its own readiness
                tiles). */}
            <div className="space-y-6 md:space-y-8 min-w-0">
              {/* Slim strip — the page's own title/subtitle are already
                  shown by FantasyLayout's shared hero, so this only adds
                  what that doesn't: gameweek context and the market-closed
                  alert, pinned to its right. Squad readiness now lives
                  inside Your Squad, under its Pitch/List toggle. */}
              <div className="bg-sffl-navy text-white shadow-xl p-4 sm:p-6 md:p-8 flex items-center justify-between gap-3 flex-wrap">
                {scheduledGW ? (
                  <span className="text-xs font-black px-2.5 py-0.5 bg-sffl-red text-white uppercase tracking-wider inline-block">
                    Gameweek {scheduledGW.number}
                  </span>
                ) : (
                  <p className="text-xs text-gray-300">
                    No upcoming gameweek scheduled.
                  </p>
                )}

                <div className="flex items-center gap-3 shrink-0">
                  {marketClosed && (
                    <span className="inline-flex items-center gap-1.5 text-xs font-black uppercase tracking-wider text-amber-300">
                      <LockClosedIcon className="w-4 h-4" aria-hidden="true" />
                      Market closed
                    </span>
                  )}
                  {scheduledGW && (
                    <span className="text-[11px] text-gray-300">
                      Deadline:{" "}
                      {new Date(scheduledGW.deadline).toLocaleString()}
                    </span>
                  )}
                </div>
              </div>

              {/* Your Squad */}
              <div className="bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 shadow-sm min-w-0">
                <div className="p-5 md:p-6 border-b border-gray-200 dark:border-gray-700 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
                  <h2 className="text-lg font-black uppercase tracking-tight text-sffl-navy dark:text-white">
                    Your Squad
                  </h2>
                  <div className="flex items-center gap-3 shrink-0">
                    <Tabs
                      items={[
                        {
                          value: "pitch",
                          label: "Pitch",
                          icon: Squares2X2Icon,
                        },
                        { value: "list", label: "List", icon: ListBulletIcon },
                      ]}
                      value={squadView}
                      onChange={setSquadView}
                      aria-label="Squad view"
                    />
                    <Link
                      to="/fantasy/build"
                      className="inline-flex items-center gap-1 text-xs font-bold text-sffl-red hover:underline shrink-0"
                    >
                      Pick Team
                      <ArrowRightIcon
                        className="w-3.5 h-3.5"
                        aria-hidden="true"
                      />
                    </Link>
                  </div>
                </div>

                {/* Readiness rules — one small card per rule, wrapping onto
                    further lines rather than scrolling. Solid green or red
                    fill, not just the text, so met/not-met reads at a
                    glance. Computed from the PENDING squad, so staging a
                    sell or a signing moves these immediately rather than
                    waiting for Confirm Transfers. */}
                <div className="flex flex-wrap gap-2 p-4 md:p-5 border-b border-gray-200 dark:border-gray-700">
                  {readinessCards.map((card) => {
                    const tone = readinessTone(card.met);
                    return (
                      <div
                        key={card.key}
                        className={`min-w-[92px] px-3.5 py-2.5 text-center border ${tone.box}`}
                      >
                        <span
                          className={`block text-sm font-black tabular-nums ${tone.value}`}
                        >
                          {card.value}
                        </span>
                        <span
                          className={`block text-[10px] mt-0.5 leading-tight ${tone.label}`}
                        >
                          {card.label}
                        </span>
                      </div>
                    );
                  })}
                </div>

                {mySquad.players.length === 0 && pendingSquadPlayers.length === 0 ? (
                  <div className="p-6 text-center text-xs text-gray-500 dark:text-gray-400">
                    You haven't signed anyone yet — use Player Selection to get
                    started.
                  </div>
                ) : squadView === "pitch" ? (
                  <div className="p-4 md:p-5 space-y-5">
                    {lineupLoading ? (
                      <Spinner label="Loading your lineup…" className="py-12" />
                    ) : (
                      <FantasyPitch
                        picks={pendingLineupPicks}
                        mode="display"
                        showPoints={false}
                        title="Your Squad"
                        substitutes={pitchBench}
                        hideDetailStrip
                        onRemovePlayer={
                          mySquad.market_open
                            ? (playerId) => stageSellById(playerId)
                            : undefined
                        }
                        onEmptySlotClick={
                          mySquad.market_open
                            ? (slot) => {
                                const def = SLOT_DEFINITIONS.find(
                                  (s) => s.slot === slot,
                                );
                                if (!def) return;
                                setPickerTarget({
                                  title: `Sign a ${def.label}`,
                                  slot,
                                  eligible: (p) =>
                                    positionFitsSlot(def, p.position) &&
                                    slotGenderOk(def, p.gender),
                                });
                              }
                            : undefined
                        }
                        onPlayerClick={(pick) =>
                          setInspectingPlayer({
                            playerId: pick.player_id,
                            playerName: pick.player_name || "Player",
                            playerImage: pick.player_image,
                            position: pick.position,
                            gender: pick.gender,
                            teamName: pick.team_name,
                            teamShortName: pick.team_short_name,
                            teamLogo: pick.team_logo,
                            price: pick.current_price ?? pick.purchase_price,
                            currentPrice: pick.current_price,
                            purchasePrice: pick.purchase_price,
                            points: pick.points,
                            slot: pick.slot,
                          })
                        }
                        onSubstituteClick={(sub) => {
                          const sp = mySquad.players.find(
                            (p) => p.player_id === sub.playerId,
                          );
                          if (sp) {
                            setInspectingPlayer({
                              playerId: sp.player_id,
                              playerName: sp.name,
                              playerImage:
                                sp.image ||
                                playerMetadataLookup.get(sp.player_id)?.image,
                              position: sp.position,
                              gender: sp.gender,
                              teamName: sp.club_name,
                              teamShortName: sp.club_short_name,
                              teamLogo: sp.club_logo,
                              price: sp.current_price,
                              currentPrice: sp.current_price,
                              purchasePrice: sp.purchase_price,
                              ownedByPct: sp.selected_by_pct,
                            });
                            return;
                          }
                          // Not owned yet — a staged signing shown on the
                          // bench because it wasn't picked for a specific
                          // slot (Player Selection, Auto Pick).
                          const staged = pendingTransfers.buys.find(
                            (b) => b.player_id === sub.playerId,
                          );
                          if (!staged) return;
                          setInspectingPlayer({
                            playerId: staged.player_id,
                            playerName: staged.player_name,
                            playerImage: staged.player_image,
                            position: staged.position,
                            gender: staged.gender,
                            teamName: staged.team_name,
                            teamShortName: staged.team_short_name,
                            teamLogo: staged.team_logo,
                            price: staged.price,
                            currentPrice: staged.price,
                            purchasePrice: staged.price,
                            ownedByPct: staged.selected_by_pct,
                          });
                        }}
                      />
                    )}
                  </div>
                ) : (
                  <div className="p-4 md:p-5 space-y-5">
                    {groupedSquad.map((group) => (
                      <div key={group.label}>
                        <h3 className="text-[11px] font-black uppercase tracking-wider text-gray-400 dark:text-gray-500">
                          {group.label}{" "}
                          <span className="text-gray-300 dark:text-gray-600 font-bold">
                            ({group.players.length})
                          </span>
                        </h3>
                        {group.players.length === 0 ? (
                          <p className="text-xs text-amber-600 dark:text-amber-400 font-bold mt-1">
                            No {group.label.toLowerCase()} signed yet.
                          </p>
                        ) : (
                          <div className="divide-y divide-gray-100 dark:divide-gray-700 mt-2">
                            {group.players.map((p) => (
                              <SquadPlayerRow
                                key={p.player_id}
                                player={p}
                                image={
                                  p.image ||
                                  playerMetadataLookup.get(p.player_id)
                                    ?.image ||
                                  undefined
                                }
                                marketOpen={mySquad.market_open}
                                pendingIn={pendingTransfers.buys.some(
                                  (b) => b.player_id === p.player_id,
                                )}
                                onSell={() => stageSellById(p.player_id)}
                              />
                            ))}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}

                {/* Transfer actions — plain buttons under the squad view,
                    not a card sitting on top of it, and each acts the
                    instant it's clicked: Auto Pick and Reset only ever
                    touch the local staged draft, and Confirm Transfers is
                    disabled until there's an actual change staged, so none
                    of the three needs an extra "are you sure" step. Auto
                    Pick is for a manager who doesn't know who to sign: it
                    fills empty starting slots first (previewing on the
                    pitch exactly like the manual Fill Slot flow), favoring
                    a woman when the starting lineup's own quota for that
                    slot's unit still needs one, then spends whatever's
                    left of the squad's depth on the cheapest eligible
                    bench signings that fit the budget and club cap,
                    favoring the squad's own quota depth the same way.
                    Reset discards the whole staged batch. */}
                <div className="p-4 md:p-5 border-t border-gray-200 dark:border-gray-700 flex flex-wrap items-center gap-3">
                  <Button
                    variant="secondary"
                    shape="square"
                    loading={autoPickMutation.isPending}
                    disabled={
                      !!marketClosed ||
                      squadFull ||
                      autoPickMutation.isPending ||
                      confirmTransfersMutation.isPending
                    }
                    title={
                      marketClosed ||
                      (squadFull ? "Your squad is already full." : undefined)
                    }
                    onClick={() => autoPickMutation.mutate()}
                  >
                    Auto Pick
                  </Button>
                  <Button
                    variant="secondary"
                    shape="square"
                    disabled={
                      !hasPendingChanges ||
                      confirmTransfersMutation.isPending ||
                      autoPickMutation.isPending
                    }
                    onClick={resetPending}
                  >
                    Reset
                  </Button>
                  <Button
                    variant="primary"
                    shape="square"
                    className="ml-auto"
                    loading={confirmTransfersMutation.isPending}
                    disabled={!canConfirm || confirmTransfersMutation.isPending}
                    title={confirmBlockedReason ?? undefined}
                    onClick={() => confirmTransfersMutation.mutate()}
                  >
                    Confirm Transfers
                  </Button>
                </div>
                {hasPendingChanges && confirmBlockedReason && (
                  <p className="px-4 md:px-5 pb-4 md:pb-5 text-xs font-bold text-amber-600 dark:text-amber-400">
                    {confirmBlockedReason}
                  </p>
                )}
              </div>
            </div>
          </div>
        )}
      </div>

      {/* ──────────────────────────────────────────────────────────────────
                PLAYER PROFILE PANEL (pitch starters and bench alike) —
                Remove stages a sell; a starter also gets Select
                Replacement, which opens the same Fill Slot picker below
                pre-loaded to swap them out.
            ────────────────────────────────────────────────────────────────── */}
      <FantasyPlayerModal
        isOpen={!!inspectingPlayer}
        onClose={() => setInspectingPlayer(null)}
        player={inspectingPlayer}
        position="right"
        onRemove={
          inspectingPlayer && mySquad?.market_open
            ? () => {
                const playerId = inspectingPlayer.playerId;
                setInspectingPlayer(null);
                stageSellById(playerId);
              }
            : undefined
        }
        onSelectReplacement={
          inspectingPlayer?.slot && mySquad?.market_open
            ? () => {
                const { playerId, playerName, slot } = inspectingPlayer;
                const def = SLOT_DEFINITIONS.find((s) => s.slot === slot);
                setInspectingPlayer(null);
                if (!def) return;
                setPickerTarget({
                  title: `Replace ${playerName}`,
                  slot: def.slot,
                  replacingPlayerId: playerId,
                  eligible: (p) =>
                    positionFitsSlot(def, p.position) &&
                    slotGenderOk(def, p.gender),
                });
              }
            : undefined
        }
      />

      {/* ──────────────────────────────────────────────────────────────────
                FILL SLOT / SELECT REPLACEMENT — a market search narrowed
                to whoever's eligible, opened from an empty pitch slot's +
                or a starter's Select Replacement. Picking someone only
                stages it (a sell when replacing, plus the buy); nothing
                here touches the database until Confirm Transfers.
            ────────────────────────────────────────────────────────────────── */}
      <Modal
        open={!!pickerTarget}
        onClose={closePicker}
        position="right"
        shape="square"
        maxWidth="md"
        title={pickerTarget?.title}
      >
        <div className="space-y-3">
          <Input
            type="text"
            shape="square"
            icon={MagnifyingGlassIcon}
            value={pickerSearch}
            onChange={(e) => setPickerSearch(e.target.value)}
            placeholder="Search by player name..."
            aria-label="Search by player name"
            autoFocus
          />
          <div className="space-y-2">
            {pickerPlayers.length === 0 ? (
              <p className="py-8 text-center text-sm text-gray-500 dark:text-gray-400">
                No eligible players match your search.
              </p>
            ) : (
              pickerPlayers.map((p) => (
                <MarketPlayerRow
                  key={p.player_id}
                  player={p}
                  marketSort="points"
                  bank={pickerBank}
                  squadFull={!pickerTarget?.replacingPlayerId && squadFull}
                  marketClosed={marketClosed}
                  pending={confirmTransfersMutation.isPending}
                  owned={false}
                  onBuy={() => pickFromPicker(p)}
                  onSell={() => {}}
                />
              ))
            )}
          </div>
        </div>
      </Modal>

      {/* ──────────────────────────────────────────────────────────────────
                POST-CONFIRM INFO — positioning the fourteen is Pick Team's
                job now, so point the manager there.
            ────────────────────────────────────────────────────────────────── */}
      <Modal
        open={showPostConfirmInfo}
        shape="square"
        onClose={() => setShowPostConfirmInfo(false)}
        title="Transfers confirmed"
        maxWidth="md"
      >
        <div className="space-y-5">
          <p className="text-sm text-gray-600 dark:text-gray-300 leading-relaxed">
            Your squad is updated. Head to Pick Team to set your starting
            lineup with your new signings before the deadline.
          </p>
          <div className="flex flex-col-reverse sm:flex-row gap-3">
            <Button
              variant="secondary"
              shape="square"
              className="flex-1"
              onClick={() => setShowPostConfirmInfo(false)}
            >
              Stay Here
            </Button>
            <ButtonLink
              to="/fantasy/build"
              shape="square"
              className="flex-1"
              onClick={() => setShowPostConfirmInfo(false)}
            >
              Go to Pick Team
            </ButtonLink>
          </div>
        </div>
      </Modal>

      {/* ──────────────────────────────────────────────────────────────────
                EDIT TEAM NAME MODAL
            ────────────────────────────────────────────────────────────────── */}
      {(() => {
        // Falls back to a suggested default when nothing's been typed yet —
        // the same pattern the join-gate form above uses — so the
        // legacy-name auto-prompt (which never pre-fills the field) still
        // shows a sensible starting value instead of an empty box.
        const editNameValue =
          editModalNameInput || getDefaultTeamName(user?.name);
        const trimmedEditName = editNameValue.trim();
        const editNameValid =
          trimmedEditName.length >= 3 && trimmedEditName.length <= 40;

        return (
          <Modal
            open={(showEditNameModal && !seasonHasStarted) || needsLegacyRename}
            shape="square"
            onClose={closeEditNameModal}
            title="Edit Team Name"
            maxWidth="md"
          >
            <div>
              <p className="text-xs text-gray-600 dark:text-gray-300 mb-4 leading-relaxed">
                Personalize your fantasy squad name. Team names must be unique
                within the season and appear across all leaderboards and match
                day summaries.
              </p>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (editNameValid && !renameMutation.isPending) {
                    renameMutation.mutate(trimmedEditName);
                  }
                }}
                className="space-y-4"
              >
                <Field
                  label="Team Name (3–40 characters)"
                  htmlFor="edit-team-name-modal-input"
                  hint={
                    editNameValid
                      ? `${trimmedEditName.length}/40 characters • Must be unique in this season`
                      : "Must be between 3 and 40 characters."
                  }
                >
                  <Input
                    id="edit-team-name-modal-input"
                    type="text"
                    shape="square"
                    value={editNameValue}
                    onChange={(e) => setEditModalNameInput(e.target.value)}
                    placeholder="Enter unique team name..."
                    maxLength={40}
                    autoFocus
                  />
                </Field>

                <div className="flex flex-col-reverse sm:flex-row gap-3 pt-2">
                  <Button
                    variant="secondary"
                    shape="square"
                    className="flex-1"
                    onClick={closeEditNameModal}
                  >
                    Cancel
                  </Button>
                  <Button
                    type="submit"
                    shape="square"
                    className="flex-1"
                    loading={renameMutation.isPending}
                    disabled={!editNameValid}
                  >
                    {renameMutation.isPending ? "Saving…" : "Save Name"}
                  </Button>
                </div>
              </form>
            </div>
          </Modal>
        );
      })()}
    </div>
  );
}

// ─── Market player row (role market + bench market) ─────────────────────────

// The right-hand stat mirrors whichever of Filter 2's options is active —
// the card shows exactly one extra fact about a player, not every fact.
function statForSort(
  sort: MarketSortKey,
  player: FantasyPlayerListItem,
): { label: string; value: string } {
  switch (sort) {
    case "price_desc":
      return { label: "Price", value: formatFantasyPrice(player.price) };
    case "selected":
      return {
        label: "Selected",
        value: `${(player.selected_by_pct ?? 0).toFixed(0)}%`,
      };
    case "points":
    default:
      return {
        label: "Points",
        value: formatStatNumber(Math.round(player.total_points ?? 0)),
      };
  }
}

function MarketPlayerRow({
  player,
  marketSort,
  bank,
  squadFull,
  marketClosed,
  pending,
  owned,
  onBuy,
  onSell,
}: {
  player: FantasyPlayerListItem;
  marketSort: MarketSortKey;
  bank: number;
  squadFull: boolean;
  marketClosed?: string;
  pending: boolean;
  /** Already staged into the pending squad — the row shows a remove button
   * instead of a sign one, rather than disappearing from the list. */
  owned: boolean;
  onBuy: () => void;
  onSell: () => void;
}) {
  const affordable = player.price <= bank;
  const stat = statForSort(marketSort, player);
  // Price is always shown; Filter 2's own stat joins it unless that stat
  // already is price, which would just show the same figure twice.
  const showSortStat = marketSort !== "price_desc";

  return (
    <div className="px-3 py-2.5 border flex items-center gap-3 bg-white dark:bg-gray-800 border-gray-200 dark:border-gray-700 shadow-sm">
      <PlayerAvatar
        name={player.player_name}
        image={player.player_image}
        gender={player.gender}
      />

      <div className="min-w-0 flex-1">
        <h4 className="text-sm font-bold text-gray-900 dark:text-white truncate">
          {player.player_name}
        </h4>
        <div className="flex items-center gap-1.5 mt-0.5">
          {player.team_logo && (
            <img
              src={player.team_logo}
              alt=""
              className="w-3.5 h-3.5 object-contain shrink-0"
            />
          )}
          <span className="text-[11px] text-gray-500 dark:text-gray-400 truncate">
            {player.team_short_name || player.team_name || "—"}
          </span>
          <span className="text-gray-300 dark:text-gray-600 shrink-0">·</span>
          <span className="text-[11px] font-bold text-gray-600 dark:text-gray-300 truncate">
            {normalizeFantasyPosition(player.position)}
          </span>
        </div>
      </div>

      <div className="flex items-center gap-2.5 shrink-0">
        <div className="text-right">
          <span className="block text-sm font-black tabular-nums text-gray-900 dark:text-white">
            {formatFantasyPrice(player.price)}
          </span>
          <span className="block text-[9px] uppercase tracking-wider text-gray-400 dark:text-gray-500">
            Price
          </span>
        </div>
        {showSortStat && (
          <div className="text-right">
            <span className="block text-sm font-black tabular-nums text-gray-900 dark:text-white">
              {stat.value}
            </span>
            <span className="block text-[9px] uppercase tracking-wider text-gray-400 dark:text-gray-500">
              {stat.label}
            </span>
          </div>
        )}
        {owned ? (
          <IconButton
            icon={MinusIcon}
            shape="circle"
            variant="ghost"
            onClick={onSell}
            disabled={!!marketClosed || pending}
            label={
              marketClosed
                ? `Cannot remove ${player.player_name}: ${marketClosed}`
                : `Remove ${player.player_name} from your pending squad`
            }
            className="bg-gray-500 hover:bg-red-600 text-white"
          />
        ) : (
          <IconButton
            icon={PlusIcon}
            shape="circle"
            variant="ghost"
            onClick={onBuy}
            disabled={
              !affordable ||
              squadFull ||
              !!marketClosed ||
              pending ||
              player.price <= 0
            }
            label={
              marketClosed
                ? `Cannot sign ${player.player_name}: ${marketClosed}`
                : player.price <= 0
                  ? `${player.player_name} is not on the market this season`
                  : squadFull
                    ? `Cannot sign ${player.player_name}: your squad is full`
                    : !affordable
                      ? `Cannot sign ${player.player_name}: not enough in the bank`
                      : `Sign ${player.player_name} for ${formatFantasyPrice(player.price)}`
            }
            className="bg-sffl-navy hover:bg-sffl-navy/90 text-white"
          />
        )}
      </div>
    </div>
  );
}

// ─── Owned squad row (Your Squad pane) ───────────────────────────────────────

function SquadPlayerRow({
  player,
  image,
  marketOpen,
  pendingIn,
  onSell,
}: {
  player: SquadPlayer;
  image?: string;
  marketOpen: boolean;
  /** Staged this session, not yet actually owned — "Sell" instead reads
   * "Undo Sign" and just drops the staged buy. */
  pendingIn: boolean;
  onSell: () => void;
}) {
  const inactive =
    player.team_active === false ||
    isDeletedPlayer({ status: player.player_status });
  const clubReserve = !inactive && !!player.is_reserve;

  return (
    <div
      className={`p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 ${
        inactive ? "bg-red-50/40 dark:bg-red-950/20" : ""
      }`}
    >
      <div className="flex items-center gap-3 min-w-0 flex-1">
        <div className={inactive ? "filter grayscale opacity-60" : ""}>
          <PlayerAvatar
            name={player.name}
            image={image}
            gender={player.gender}
          />
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <h3
              className={`text-sm font-bold wrap-break-word ${
                inactive
                  ? "text-gray-500 dark:text-gray-400 line-through"
                  : "text-gray-900 dark:text-white"
              }`}
            >
              {player.name}
            </h3>
            {pendingIn && (
              <span className="text-[9px] font-black uppercase px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-700 border border-emerald-300 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800">
                Pending signing
              </span>
            )}
            {player.starting && (
              <span className="text-[9px] font-black uppercase px-2 py-0.5 rounded-full bg-sffl-navy/10 text-sffl-navy dark:bg-white/10 dark:text-white border border-sffl-navy/20 dark:border-white/20">
                Starting
              </span>
            )}
            {inactive && (
              <span className="text-[9px] font-black uppercase px-2 py-0.5 rounded-full bg-red-100 text-red-700 border border-red-300 dark:bg-red-950/60 dark:text-red-300 dark:border-red-800">
                Inactive {player.team_active === false ? "Club" : "Player"}
              </span>
            )}
            {clubReserve && (
              <span className="text-[9px] font-black uppercase px-2 py-0.5 rounded-full bg-amber-100 text-amber-800 border border-amber-300 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800">
                Club reserve
              </span>
            )}
          </div>
          <p className="text-[11px] text-gray-500 dark:text-gray-400 mt-0.5">
            {player.club_short_name || player.club_name || "—"} ·{" "}
            {formatFantasyPrice(player.current_price)}
          </p>
        </div>
      </div>
      <Button
        variant="secondary"
        size="sm"
        shape="square"
        icon={MinusCircleIcon}
        disabled={!marketOpen}
        title={
          !marketOpen
            ? "Selling is paused while the market is closed."
            : undefined
        }
        onClick={onSell}
        className="shrink-0"
      >
        {pendingIn ? "Undo Sign" : `Sell ${formatFantasyPrice(player.sell_price)}`}
      </Button>
    </div>
  );
}

