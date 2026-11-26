import { useState, useMemo, useCallback } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import toast from "react-hot-toast";
import { AdminPOTWPanel, potwPollQueryKey, Loader, DataTable, type Column, RowActions, ConfirmDialog, ConfirmSummary, FemaleIcon, MaleIcon, ImageUploadField, Button, Checkbox, Field, IconButton, Input, Modal, Select, Textarea, RichTextEditor, DashboardPageHeader, PlayerLink } from "../../components";
import {
  getAdminTOTWs,
  getAdminTOTWById,
  getAdminPOTWPoll,
  createAdminTOTW,
  updateAdminTOTW,
  deleteAdminTOTW,
  publishAdminTOTW,
  getCompetitions,
  getAllEventDays,
  getPlayers,
  getAdminPlayerDayStats,
} from "../../services";
import type {
  TOTWListItem,
  TOTWPlayerSlot,
  CreateNewsPayload,
  Player,
  EventDayResponse,
  Competition,
} from "../../types";
import { getApiErrorMessage, isRichTextEmpty, gameFormatOf, GAME_FORMATS, getStatsForPosition, parseYouTubeId } from "../../utils";
import { ALL_STAT_DEFINITIONS } from "../../constants";
import type { GameFormatSpec } from "../../utils";
import {
  PlusIcon,
  TrashIcon,
  PencilSquareIcon,
  CheckCircleIcon,
  MagnifyingGlassIcon,
  XMarkIcon,
  SparklesIcon,
  UserPlusIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  ArrowsRightLeftIcon,
  ArrowLeftIcon,
  ArrowRightIcon,
  CheckIcon,
  EyeSlashIcon,
  EyeIcon,
  NewspaperIcon,
  PhotoIcon,
  PlayCircleIcon,
} from "@heroicons/react/24/outline";
import { StarIcon } from "@heroicons/react/24/solid";
import { usePermissions } from "../../hooks";

interface TOTWSlotDef {
  slot_code: string;
  position: string;
  unit: "Offence" | "Defence";
  label: string;
  coord_x: string;
  coord_y: string;
  // Coordinates when focused on specific unit
  unit_x: string;
  unit_y: string;
  default_stat1_label: string;
  default_stat2_label: string;
  default_stat3_label: string;
}

const isFemale = (gender?: string): boolean => {
  return (gender || "").trim().toUpperCase().startsWith("F");
};

const DEFAULT_TOTW_SLOTS: TOTWSlotDef[] = [
  // Offence (7) - Line of scrimmage at 50%, players behind it
  {
    slot_code: "FQB",
    position: "FQB/RB",
    unit: "Offence",
    label: "Female QB / Running Back",
    coord_x: "32%",
    coord_y: "86%",
    unit_x: "32%",
    unit_y: "78%",
    default_stat1_label: "Rush Yds",
    default_stat2_label: "Rushing TDs",
    default_stat3_label: "Receptions",
  },
  {
    slot_code: "QB",
    position: "QB",
    unit: "Offence",
    label: "Primary Quarterback",
    coord_x: "68%",
    coord_y: "86%",
    unit_x: "68%",
    unit_y: "78%",
    default_stat1_label: "Passing TDs",
    default_stat2_label: "Pass Yds",
    default_stat3_label: "Comp. Passes",
  },
  {
    slot_code: "C",
    position: "C",
    unit: "Offence",
    label: "Center (Snapper)",
    coord_x: "50%",
    coord_y: "68%",
    unit_x: "50%",
    unit_y: "50%",
    default_stat1_label: "Receptions",
    default_stat2_label: "Rec Yds",
    default_stat3_label: "Receiving TDs",
  },
  {
    slot_code: "WR1",
    position: "WR",
    unit: "Offence",
    label: "Wide Receiver 1 (Split End)",
    coord_x: "14%",
    coord_y: "68%",
    unit_x: "15%",
    unit_y: "50%",
    default_stat1_label: "Receptions",
    default_stat2_label: "Rec Yds",
    default_stat3_label: "Receiving TDs",
  },
  {
    slot_code: "WR2",
    position: "WR",
    unit: "Offence",
    label: "Wide Receiver 2 (Flanker)",
    coord_x: "86%",
    coord_y: "68%",
    unit_x: "85%",
    unit_y: "50%",
    default_stat1_label: "Receptions",
    default_stat2_label: "Rec Yds",
    default_stat3_label: "Receiving TDs",
  },
  {
    slot_code: "WR3",
    position: "WR",
    unit: "Offence",
    label: "Wide Receiver 3 (Slot Left)",
    coord_x: "28%",
    coord_y: "56%",
    unit_x: "30%",
    unit_y: "26%",
    default_stat1_label: "Receptions",
    default_stat2_label: "Rec Yds",
    default_stat3_label: "Receiving TDs",
  },
  {
    slot_code: "WR4",
    position: "WR",
    unit: "Offence",
    label: "Wide Receiver 4 (Slot Right)",
    coord_x: "72%",
    coord_y: "56%",
    unit_x: "70%",
    unit_y: "26%",
    default_stat1_label: "Receptions",
    default_stat2_label: "Rec Yds",
    default_stat3_label: "Receiving TDs",
  },

  // Defence (7) - Line of scrimmage at 50%, players in front of it
  {
    slot_code: "R",
    position: "R",
    unit: "Defence",
    label: "Pass Rusher",
    coord_x: "50%",
    coord_y: "44%",
    unit_x: "50%",
    unit_y: "74%",
    default_stat1_label: "DEF Sacks",
    default_stat2_label: "Flag Pulls",
    default_stat3_label: "Pass Deflect",
  },
  {
    slot_code: "DEF1",
    position: "DEF",
    unit: "Defence",
    label: "Cornerback / Defender 1",
    coord_x: "18%",
    coord_y: "40%",
    unit_x: "18%",
    unit_y: "50%",
    default_stat1_label: "Flag Pulls",
    default_stat2_label: "Pass Deflect",
    default_stat3_label: "INT Caught",
  },
  {
    slot_code: "DEF2",
    position: "DEF",
    unit: "Defence",
    label: "Inside Defender 2",
    coord_x: "34%",
    coord_y: "38%",
    unit_x: "36%",
    unit_y: "46%",
    default_stat1_label: "Flag Pulls",
    default_stat2_label: "Pass Deflect",
    default_stat3_label: "INT Caught",
  },
  {
    slot_code: "DEF3",
    position: "DEF",
    unit: "Defence",
    label: "Inside Defender 3",
    coord_x: "66%",
    coord_y: "38%",
    unit_x: "64%",
    unit_y: "46%",
    default_stat1_label: "Flag Pulls",
    default_stat2_label: "Pass Deflect",
    default_stat3_label: "INT Caught",
  },
  {
    slot_code: "DEF4",
    position: "DEF",
    unit: "Defence",
    label: "Cornerback / Defender 4",
    coord_x: "82%",
    coord_y: "40%",
    unit_x: "82%",
    unit_y: "50%",
    default_stat1_label: "Flag Pulls",
    default_stat2_label: "Pass Deflect",
    default_stat3_label: "INT Caught",
  },
  {
    slot_code: "S1",
    position: "S",
    unit: "Defence",
    label: "Free Safety 1",
    coord_x: "32%",
    coord_y: "20%",
    unit_x: "32%",
    unit_y: "22%",
    default_stat1_label: "INT Caught",
    default_stat2_label: "Flag Pulls",
    default_stat3_label: "Pass Deflect",
  },
  {
    slot_code: "S2",
    position: "S",
    unit: "Defence",
    label: "Strong Safety 2",
    coord_x: "68%",
    coord_y: "20%",
    unit_x: "68%",
    unit_y: "22%",
    default_stat1_label: "INT Caught",
    default_stat2_label: "Flag Pulls",
    default_stat3_label: "Pass Deflect",
  },
];

// A 5v5 (cup) edition uses a subset of the slot codes above, with its own pitch
// spots and labels where the 7v7 layout doesn't fit. The codes it uses come from
// the format table (utils/gameFormat.ts).
const SLOT_OVERRIDES_5V5: Record<string, Partial<TOTWSlotDef>> = {
  QB: {
    label: "Quarterback",
    unit_x: "50%",
    unit_y: "78%",
  },
  // The center and the three receivers line up evenly in one row just behind the
  // line of scrimmage (WR1, center, WR3, WR2), the quarterback centred behind them.
  C: { unit_x: "38%" },
  WR1: { unit_x: "14%" },
  WR2: { unit_x: "86%" },
  WR3: {
    label: "Wide Receiver 3 (Slot)",
    unit_x: "62%",
    unit_y: "50%",
  },
  DEF1: {
    label: "Cornerback 1",
    unit_x: "22%",
    unit_y: "50%",
  },
  DEF2: {
    label: "Cornerback 2",
    unit_x: "78%",
    unit_y: "50%",
  },
  DEF3: {
    label: "Free Safety",
    unit_x: "34%",
    unit_y: "22%",
    default_stat1_label: "INT Caught",
    default_stat2_label: "Flag Pulls",
    default_stat3_label: "Pass Deflect",
  },
  DEF4: {
    label: "Strong Safety",
    unit_x: "66%",
    unit_y: "22%",
    default_stat1_label: "INT Caught",
    default_stat2_label: "Flag Pulls",
    default_stat3_label: "Pass Deflect",
  },
};

const SLOT_DEFS_5V5: TOTWSlotDef[] = GAME_FORMATS["5V5"].totw.slotCodes.flatMap(
  (code) => {
    const base = DEFAULT_TOTW_SLOTS.find((s) => s.slot_code === code);
    const spot = GAME_FORMATS["5V5"].totw.pitch?.[code];
    return base
      ? [{ ...base, ...SLOT_OVERRIDES_5V5[code], ...(spot && { coord_x: spot.x, coord_y: spot.y }) }]
      : [];
  },
);

/** The slots of a Team of the Week for a game format: 14 for 7v7, 10 for 5v5. */
const slotDefsFor = (spec: GameFormatSpec): TOTWSlotDef[] =>
  spec.id === "5V5" ? SLOT_DEFS_5V5 : DEFAULT_TOTW_SLOTS;

/**
 * Normalizes any slot code alias to canonical DEFAULT_TOTW_SLOTS code
 */
const normalizeSlotCode = (code: string | undefined): string => {
  if (!code) return "";
  const clean = code.trim().toUpperCase().replace(/[- ]/g, "_");
  const map: Record<string, string> = {
    // Offence
    QB: "QB",
    OFF_QB: "QB",
    MALE_QB: "QB",
    OFF2: "QB",
    OFF_2: "QB",

    FQB: "FQB",
    OFF_FQB: "FQB",
    FEMALE_QB: "FQB",
    OFF_FQB_RB: "FQB",
    RB: "FQB",
    OFF1: "FQB",
    OFF_1: "FQB",

    C: "C",
    OFF_C: "C",
    CENTER: "C",
    OFF3: "C",
    OFF_3: "C",

    WR1: "WR1",
    WR_1: "WR1",
    OFF_WR1: "WR1",
    OFF_WR_1: "WR1",
    OFF4: "WR1",
    OFF_4: "WR1",

    WR2: "WR2",
    WR_2: "WR2",
    OFF_WR2: "WR2",
    OFF_WR_2: "WR2",
    OFF5: "WR2",
    OFF_5: "WR2",

    WR3: "WR3",
    WR_3: "WR3",
    OFF_WR3: "WR3",
    OFF_WR_3: "WR3",
    OFF6: "WR3",
    OFF_6: "WR3",

    WR4: "WR4",
    WR_4: "WR4",
    OFF_WR4: "WR4",
    OFF_WR_4: "WR4",
    OFF7: "WR4",
    OFF_7: "WR4",

    // Defence
    R: "R",
    RUSH: "R",
    RUSHER: "R",
    DEF_R: "R",
    DEF_RUSH: "R",

    DEF1: "DEF1",
    DEF_1: "DEF1",
    DEF_UNDER_1: "DEF1",
    DEF2: "DEF1", // legacy migration support

    DEF2_ACTUAL: "DEF2",
    DEF_2: "DEF2",
    DEF_UNDER_2: "DEF2",
    DEF3: "DEF2", // legacy migration support

    DEF3_ACTUAL: "DEF3",
    DEF_3: "DEF3",
    DEF_UNDER_3: "DEF3",
    DEF4: "DEF3", // legacy migration support

    DEF4_ACTUAL: "DEF4",
    DEF_4: "DEF4",
    DEF_UNDER_4: "DEF4",
    DEF5: "DEF4", // legacy migration support

    S1: "S1",
    DEF_S1: "S1",
    S_1: "S1",
    DEF6: "S1",
    DEF_6: "S1",

    S2: "S2",
    DEF_S2: "S2",
    S_2: "S2",
    DEF7: "S2",
    DEF_7: "S2",
  };
  return map[clean] || clean;
};

// Labels saved before the stat dropdown existed, mapped to the key their value
// has in /admin/totw/player-stats. Mirrors statLabelKeys in the backend
// (domain/stat_lines.go).
const LEGACY_STAT_KEYS: Record<string, string> = {
  "pass td": "passing_tds",
  "pass yds": "passing_yards",
  "cmp %": "cmp_pct",
  completions: "completed_passes",
  "rush yds": "rushing_yards",
  "rush td": "rushing_tds",
  catches: "receptions",
  "rec yds": "receiving_yards",
  "rec td": "receiving_tds",
  drops: "drops",
  sacks: "def_sacks",
  "flag pulls": "flag_pulls",
  tackles: "flag_pulls",
  "pass def": "pass_defended",
  int: "interceptions",
};

// The stat a card line shows, found from its saved label: the stats table's own
// short label, or one of the older typed labels.
const statKeyForLabel = (label: string | undefined): string | undefined => {
  const clean = (label || "").trim().toLowerCase();
  if (!clean) return undefined;
  return (
    ALL_STAT_DEFINITIONS.find((d) => d.shortLabel.toLowerCase() === clean)?.key ??
    LEGACY_STAT_KEYS[clean]
  );
};

// The stats-table position whose stats a slot can show. The female QB / running
// back spot takes the offensive stats of a QB and a receiver; centres count as
// receivers, as in the stats table.
const statsForSlot = (slotPosition: string) => {
  const pos = slotPosition.toUpperCase();
  const stats =
    pos === "FQB/RB"
      ? getStatsForPosition("QB", "REC")
      : getStatsForPosition(
          pos === "QB" ? "QB" : pos === "R" ? "RUSH" : pos === "DEF" || pos === "S" ? "DEF" : "REC",
        );
  // Appearances is a season count; it means nothing on a one-week card.
  return stats.filter((d) => d.key !== "apps");
};

function applyDayStats<
  T extends {
    rating: number;
    stat1_label?: string;
    stat1_value?: string;
    stat2_label?: string;
    stat2_value?: string;
    stat3_label?: string;
    stat3_value?: string;
  },
>(slot: T, stats: Record<string, string>): T {
  const valueFor = (label: string | undefined, current: string | undefined) => {
    const key = statKeyForLabel(label);
    return key && stats[key] !== undefined ? stats[key] : current;
  };
  const rating = stats["rating"] ? parseFloat(stats["rating"]) : NaN;
  return {
    ...slot,
    stat1_value: valueFor(slot.stat1_label, slot.stat1_value),
    stat2_value: valueFor(slot.stat2_label, slot.stat2_value),
    stat3_value: valueFor(slot.stat3_label, slot.stat3_value),
    rating: Number.isFinite(rating) ? rating : slot.rating,
  };
}

interface SlotFormData extends TOTWPlayerSlot {
  label?: string;
  player_name?: string;
  player_image?: string;
  player_jersey?: number;
  player_gender?: string;
  team_name?: string;
  unit_x?: string;
  unit_y?: string;
  is_player_of_the_week?: boolean;
}

// Every position of the edition's format (14 for 7v7, 10 for 5v5), all unassigned.
const emptySlots = (defs: TOTWSlotDef[]): SlotFormData[] =>
  defs.map((s) => ({
    player_id: "",
    slot_code: s.slot_code,
    position: s.position,
    unit: s.unit,
    label: s.label,
    coord_x: s.coord_x,
    coord_y: s.coord_y,
    unit_x: s.unit_x,
    unit_y: s.unit_y,
    rating: 9.0,
    stat1_label: s.default_stat1_label,
    stat1_value: "",
    stat2_label: s.default_stat2_label,
    stat2_value: "",
    stat3_label: s.default_stat3_label,
    stat3_value: "",
    is_player_of_the_week: false,
  }));

type TOTWPayload = Parameters<typeof createAdminTOTW>[0];

type PendingAction =
  | { kind: "save"; payload: TOTWPayload }
  | { kind: "publish"; item: TOTWListItem; publish: boolean }
  | { kind: "delete"; item: TOTWListItem }
  | { kind: "clearLineup" }
  | { kind: "switchCompetition"; compId: string };

const FAILURE: Record<
  Exclude<PendingAction["kind"], "clearLineup" | "switchCompetition">,
  string
> = {
  save: "Failed to save Team of the Week.",
  publish: "Failed to toggle publish status.",
  delete: "Failed to delete Team of the Week.",
};

const formatCreated = (iso: string) =>
  new Date(iso).toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });

const NO_PLAYERS: Player[] = [];

export const AdminTOTW = () => {
  const queryClient = useQueryClient();
  const { canEdit } = usePermissions();
  const canManage = canEdit("totw");

  // Filters & Mode State
  const [selectedCompId, setSelectedCompId] = useState<string>("");
  const [isEditing, setIsEditing] = useState<boolean>(false);
  const [editingTotwId, setEditingTotwId] = useState<string | null>(null);

  // Every write waits here for the confirm dialog
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(
    null,
  );
  const [busy, setBusy] = useState(false);

  // Form metadata state
  const [formCompId, setFormCompId] = useState<string>("");
  const [formEventDayId, setFormEventDayId] = useState<string>("");
  const [formWeekTitle, setFormWeekTitle] = useState<string>("");
  const [formHeadline, setFormHeadline] = useState<string>("TEAM OF THE WEEK");
  const [formSubHeadline, setFormSubHeadline] = useState<string>(
    "Starting XIV honors for top performers",
  );
  const [formIsPublished, setFormIsPublished] = useState<boolean>(false);

  // Attached Editorial Story state
  const [storyTitle, setStoryTitle] = useState<string>("");
  const [storyExcerpt, setStoryExcerpt] = useState<string>("");
  const [storyContent, setStoryContent] = useState<string>("");
  const [storyMediaType, setStoryMediaType] = useState<"image" | "youtube">("image");
  const [storyImage, setStoryImage] = useState<string>("");
  const [storyYoutubeUrl, setStoryYoutubeUrl] = useState<string>("");
  const [storyAuthor, setStoryAuthor] = useState<string>("Showtime Editorial");
  const [isStoryExpanded, setIsStoryExpanded] = useState<boolean>(false);

  // Pitch & Slot State
  const [pitchTab, setPitchTab] = useState<"all" | "offence" | "defence">(
    "all",
  );
  const [selectedSlotIndex, setSelectedSlotIndex] = useState<number>(0);

  const [slots, setSlots] = useState<SlotFormData[]>(() =>
    emptySlots(DEFAULT_TOTW_SLOTS),
  );

  // Player picker modal state (Default to slot position tab with ALL and Women available)
  const [pickingSlotIndex, setPickingSlotIndex] = useState<number | null>(null);
  const [playerSearchQuery, setPlayerSearchQuery] = useState<string>("");
  const [positionFilter, setPositionFilter] = useState<string>("ALL");

  // Queries
  // The edition's fan vote, if any. While one exists the vote (or an override in
  // the vote panel) decides Player of the Week, so the manual toggle is locked.
  const { data: potwPoll } = useQuery({
    queryKey: potwPollQueryKey(editingTotwId ?? ""),
    queryFn: () => getAdminPOTWPoll(editingTotwId!),
    enabled: Boolean(editingTotwId),
  });
  const potwDecidedByVote = Boolean(editingTotwId && potwPoll);

  const { data: competitionsData } = useQuery({
    queryKey: ["adminCompetitions"],
    queryFn: () => getCompetitions(1, 100),
  });
  const competitions: Competition[] = competitionsData?.data || [];

  // The competition decides the lineup shape: cups are 5v5 (10 players), all
  // others 7v7 (14). The slot set, counts and women's quota all follow from it.
  const formFormat = gameFormatOf(competitions.find((c) => c.id === formCompId));
  const slotDefs = slotDefsFor(formFormat);

  const { data: eventDays = [] } = useQuery<EventDayResponse[]>({
    queryKey: ["adminAllEventDays"],
    queryFn: getAllEventDays,
  });

  const { data: totwList = [], isLoading: loadingList } = useQuery<
    TOTWListItem[]
  >({
    queryKey: ["adminTOTWList", selectedCompId],
    queryFn: () => getAdminTOTWs(selectedCompId || undefined),
  });

  // Players list for picker
  const { data: playersData, isLoading: loadingPlayers } = useQuery({
    queryKey: ["adminPlayersForPicker", playerSearchQuery],
    queryFn: () =>
      getPlayers(undefined, 1, 200, playerSearchQuery || undefined),
  });
  const availablePlayers = playersData?.data ?? NO_PLAYERS;

  // Optional quick filter tabs in picker modal
  const filteredAvailablePlayers = useMemo(() => {
    let list = availablePlayers;
    if (positionFilter === "FEMALE") {
      list = list.filter((p) => isFemale(p.gender));
    } else if (positionFilter === "QB") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return pos === "QB" || sec === "QB";
      });
    } else if (positionFilter === "WR") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return (
          pos === "WR" ||
          pos === "RECEIVER" ||
          sec === "WR" ||
          sec === "RECEIVER"
        );
      });
    } else if (positionFilter === "C") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return (
          pos === "C" || pos === "CENTER" || sec === "C" || sec === "CENTER"
        );
      });
    } else if (positionFilter === "RUSH") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return (
          pos === "R" ||
          pos === "RUSH" ||
          pos === "RUSHER" ||
          sec === "RUSH" ||
          sec === "RUSHER"
        );
      });
    } else if (positionFilter === "DEF") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return (
          pos === "DEF" ||
          pos === "DEFENDER" ||
          sec === "DEF" ||
          sec === "DEFENDER" ||
          pos === "DB" ||
          pos === "CB" ||
          pos === "LB"
        );
      });
    } else if (positionFilter === "S") {
      list = list.filter((p) => {
        const pos = (p.position || "").toUpperCase();
        const sec = (p.secondary_position || "").toUpperCase();
        return (
          pos === "S" || pos === "SAFETY" || sec === "S" || sec === "SAFETY"
        );
      });
    }
    return list;
  }, [availablePlayers, positionFilter]);

  // Helper to retrieve slot player's gender
  const getSlotGender = (slot: SlotFormData): string => {
    if (slot.player_gender) return slot.player_gender;
    if (slot.player_id) {
      const found = availablePlayers.find((p) => p.id === slot.player_id);
      if (found?.gender) return found.gender;
    }
    return "";
  };

  // Assigned players counts
  const filledCount = useMemo(
    () => slots.filter((s) => s.player_id.trim() !== "").length,
    [slots],
  );
  const filledOffenceCount = useMemo(
    () =>
      slots.filter((s) => s.unit === "Offence" && s.player_id.trim() !== "")
        .length,
    [slots],
  );
  const filledDefenceCount = useMemo(
    () =>
      slots.filter((s) => s.unit === "Defence" && s.player_id.trim() !== "")
        .length,
    [slots],
  );

  // Female quota counts (the format's minimum is required in Offence and in Defence)
  const offenseFemalesCount = slots.filter(
    (s) => s.unit === "Offence" && s.player_id && isFemale(getSlotGender(s)),
  ).length;
  const defenseFemalesCount = slots.filter(
    (s) => s.unit === "Defence" && s.player_id && isFemale(getSlotGender(s)),
  ).length;
  const offenseFemalesValid = offenseFemalesCount >= formFormat.minFemalePerUnit;
  const defenseFemalesValid = defenseFemalesCount >= formFormat.minFemalePerUnit;

  // Active slot being inspected
  const activeSlot = slots[selectedSlotIndex] || slots[0];

  const confirmPendingAction = async () => {
    const action = pendingAction;
    if (!action) return;
    if (action.kind === "clearLineup") {
      // Only the form changes; nothing is saved until the edition is.
      setSlots(emptySlots(slotDefs));
      setSelectedSlotIndex(0);
      setPendingAction(null);
      return;
    }
    if (action.kind === "switchCompetition") {
      // A different game format has different positions, so the board starts again.
      setFormCompId(action.compId);
      setSlots(
        emptySlots(
          slotDefsFor(gameFormatOf(competitions.find((c) => c.id === action.compId))),
        ),
      );
      setSelectedSlotIndex(0);
      setPendingAction(null);
      return;
    }
    if (!canManage) {
      toast.error("View-only access: your role can view Team of the Week but not make changes.");
      setPendingAction(null);
      return;
    }
    setBusy(true);
    try {
      switch (action.kind) {
        case "save":
          if (editingTotwId) {
            await updateAdminTOTW(editingTotwId, action.payload);
            toast.success("Team of the Week updated successfully!");
          } else {
            await createAdminTOTW(action.payload);
            toast.success("Team of the Week created successfully!");
          }
          setIsEditing(false);
          setEditingTotwId(null);
          break;
        case "publish": {
          const data = await publishAdminTOTW(action.item.id, action.publish);
          toast.success(
            data.is_published
              ? "Edition published successfully! Badges synced."
              : "Edition set to draft.",
          );
          break;
        }
        case "delete":
          await deleteAdminTOTW(action.item.id);
          toast.success("Team of the Week edition deleted.");
          break;
      }
      queryClient.invalidateQueries({ queryKey: ["adminTOTWList"] });
      queryClient.invalidateQueries({ queryKey: ["totw"] });
      queryClient.invalidateQueries({ queryKey: ["totwArchive"] });
    } catch (err) {
      toast.error(getApiErrorMessage(err, FAILURE[action.kind]));
    } finally {
      setBusy(false);
      setPendingAction(null);
    }
  };

  // Choosing another competition can change the game format (a cup is 5v5), and
  // with it the whole board. Ask before clearing a lineup that's already filled.
  const handleFormCompChange = (compId: string) => {
    const next = gameFormatOf(competitions.find((c) => c.id === compId));
    if (next.id === formFormat.id) {
      setFormCompId(compId);
    } else if (filledCount === 0) {
      setFormCompId(compId);
      setSlots(emptySlots(slotDefsFor(next)));
      setSelectedSlotIndex(0);
    } else {
      setPendingAction({ kind: "switchCompetition", compId });
    }
  };

  // Initialize or Reset Form
  const handleNewTOTW = () => {
    setIsEditing(true);
    setEditingTotwId(null);
    const newCompId = selectedCompId || competitions[0]?.id || "";
    const newFormat = gameFormatOf(competitions.find((c) => c.id === newCompId));
    setFormCompId(newCompId);
    setFormEventDayId("");
    setFormWeekTitle("Week " + (totwList.length + 1));
    setFormHeadline("TEAM OF THE WEEK");
    setFormSubHeadline(`${newFormat.totw.title} honors for top performers`);
    setFormIsPublished(false);
    setPitchTab("all");
    setSelectedSlotIndex(0);
    setSlots(emptySlots(slotDefsFor(newFormat)));
    setStoryTitle("");
    setStoryExcerpt("");
    setStoryContent("");
    setStoryMediaType("image");
    setStoryImage("");
    setStoryYoutubeUrl("");
    setStoryAuthor("Showtime Editorial");
    setIsStoryExpanded(false);
  };

  /**
   * Edit existing TOTW:
   * Maps loaded players to canonical OFF1..OFF7 and DEF1..DEF7 slots without duplication.
   */
  const handleEditTOTW = useCallback(async (id: string) => {
    try {
      const fullTotw = await getAdminTOTWById(id);
      setEditingTotwId(fullTotw.id);
      setFormCompId(fullTotw.competition_id);
      setFormEventDayId(fullTotw.event_day_id || "");
      setFormWeekTitle(fullTotw.week_title);
      setFormHeadline(fullTotw.headline || "TEAM OF THE WEEK");
      setFormSubHeadline(fullTotw.sub_headline || "");
      setFormIsPublished(fullTotw.is_published);
      setPitchTab("all");

      if (fullTotw.news) {
        setStoryTitle(fullTotw.news.title || "");
        setStoryExcerpt(fullTotw.news.excerpt || "");
        setStoryContent(fullTotw.news.content || "");
        setStoryMediaType(fullTotw.news.featured_media_type || "image");
        setStoryImage(fullTotw.news.featured_image || "");
        setStoryYoutubeUrl(fullTotw.news.featured_youtube_url || "");
        setStoryAuthor(fullTotw.news.author || "Showtime Editorial");
        setIsStoryExpanded(true);
      } else {
        setStoryTitle(fullTotw.week_title ? `${fullTotw.week_title} Editorial Breakdown` : "");
        setStoryExcerpt("");
        setStoryContent("");
        setStoryMediaType("image");
        setStoryImage("");
        setStoryYoutubeUrl("");
        setStoryAuthor("Showtime Editorial");
        setIsStoryExpanded(false);
      }

      // Start from the edition's own format: 14 slots for 7v7, 10 for a cup (5v5).
      const defs = slotDefsFor(gameFormatOf(fullTotw.competition));
      const newSlots = emptySlots(defs);

      if (fullTotw.players && fullTotw.players.length > 0) {
        const assignedPlayerIds = new Set<string>();
        const filledSlotIndices = new Set<number>();

        // Pass 1: Match by exact normalized slot_code (supports OFF1..OFF7, DEF1..DEF7 and legacy QB/WR/etc.)
        for (const p of fullTotw.players) {
          if (!p.player_id || assignedPlayerIds.has(p.player_id)) continue;
          const normCode = normalizeSlotCode(p.slot_code);
          const slotIdx = newSlots.findIndex(
            (s, idx) => !filledSlotIndices.has(idx) && s.slot_code === normCode,
          );
          if (slotIdx !== -1) {
            filledSlotIndices.add(slotIdx);
            assignedPlayerIds.add(p.player_id);
            const defSlot = defs[slotIdx];
            newSlots[slotIdx] = {
              player_id: p.player_id,
              slot_code: defSlot.slot_code,
              position: defSlot.position,
              unit: (p.unit as "Offence" | "Defence") || defSlot.unit,
              label: defSlot.label,
              coord_x: defSlot.coord_x,
              coord_y: defSlot.coord_y,
              unit_x: defSlot.unit_x,
              unit_y: defSlot.unit_y,
              rating: p.rating || 9.0,
              stat1_label: p.stat1_label || defSlot.default_stat1_label,
              stat1_value: p.stat1_value || "",
              stat2_label: p.stat2_label || defSlot.default_stat2_label,
              stat2_value: p.stat2_value || "",
              stat3_label: p.stat3_label || defSlot.default_stat3_label,
              stat3_value: p.stat3_value || "",
              is_player_of_the_week: Boolean(
                p.is_player_of_the_week ||
                (fullTotw.player_of_the_week_id &&
                  fullTotw.player_of_the_week_id === p.player_id),
              ),
              player_name: p.player?.name,
              player_image: p.player?.image,
              player_jersey: p.player?.jersey_number,
              player_gender: p.player?.gender,
              team_name: p.player?.team?.name,
            };
          }
        }

        // Pass 2: Fallback for any leftover players, matching by unit into remaining unfilled slots
        for (const p of fullTotw.players) {
          if (!p.player_id || assignedPlayerIds.has(p.player_id)) continue;
          const slotIdx = newSlots.findIndex(
            (s, idx) => !filledSlotIndices.has(idx) && s.unit === p.unit,
          );
          if (slotIdx !== -1) {
            filledSlotIndices.add(slotIdx);
            assignedPlayerIds.add(p.player_id);
            const defSlot = defs[slotIdx];
            newSlots[slotIdx] = {
              player_id: p.player_id,
              slot_code: defSlot.slot_code,
              position: defSlot.position,
              unit: (p.unit as "Offence" | "Defence") || defSlot.unit,
              label: defSlot.label,
              coord_x: defSlot.coord_x,
              coord_y: defSlot.coord_y,
              unit_x: defSlot.unit_x,
              unit_y: defSlot.unit_y,
              rating: p.rating || 9.0,
              stat1_label: p.stat1_label || defSlot.default_stat1_label,
              stat1_value: p.stat1_value || "",
              stat2_label: p.stat2_label || defSlot.default_stat2_label,
              stat2_value: p.stat2_value || "",
              stat3_label: p.stat3_label || defSlot.default_stat3_label,
              stat3_value: p.stat3_value || "",
              is_player_of_the_week: Boolean(
                p.is_player_of_the_week ||
                (fullTotw.player_of_the_week_id &&
                  fullTotw.player_of_the_week_id === p.player_id),
              ),
              player_name: p.player?.name,
              player_image: p.player?.image,
              player_jersey: p.player?.jersey_number,
              player_gender: p.player?.gender,
              team_name: p.player?.team?.name,
            };
          }
        }
      }

      setSlots(newSlots);

      // An edition built for another format (e.g. 14 players on a cup) has players
      // with no place on this board. Say so, so none are dropped unnoticed.
      const placed = newSlots.filter((slot) => slot.player_id).length;
      const onEdition = (fullTotw.players || []).filter((p) => p.player_id).length;
      if (onEdition > placed) {
        toast.error(
          `${onEdition - placed} player${onEdition - placed === 1 ? "" : "s"} on this edition don't fit its ${gameFormatOf(fullTotw.competition).label} lineup and were left out. Review it before saving.`,
          { duration: 8000 },
        );
      }
      setSelectedSlotIndex(0);
      setIsEditing(true);
    } catch {
      toast.error("Failed to load Team of the Week details.");
    }
  }, []);

  /**
   * Open player picker modal for any slot index
   */
  const handleOpenPicker = (slotIndex: number) => {
    setPickingSlotIndex(slotIndex);
    setPlayerSearchQuery("");
    const slot = slots[slotIndex];
    if (slot) {
      if (slot.slot_code === "FQB") {
        setPositionFilter("FEMALE");
      } else if (slot.slot_code === "QB") {
        setPositionFilter("QB");
      } else if (slot.slot_code.startsWith("WR")) {
        setPositionFilter("WR");
      } else if (slot.slot_code === "C") {
        setPositionFilter("C");
      } else if (slot.slot_code === "R") {
        setPositionFilter("RUSH");
      } else if (slot.slot_code.startsWith("DEF")) {
        setPositionFilter("DEF");
      } else if (slot.slot_code.startsWith("S")) {
        setPositionFilter("S");
      } else {
        setPositionFilter("ALL");
      }
    } else {
      setPositionFilter("ALL");
    }
  };

  /**
   * Assigns a player to a slot.
   * Enforces the single rule: the same player cannot be chosen twice on the board.
   * If the player was in another slot, they are unassigned from that slot automatically.
   */
  const handleSelectPlayer = async (slotIndex: number, player: Player) => {
    setSlots((prev) => {
      const copy = [...prev];
      // Clear player from any other slot on the board so no duplicate can exist
      const otherIdx = copy.findIndex(
        (s, idx) => idx !== slotIndex && s.player_id === player.id,
      );
      if (otherIdx !== -1) {
        copy[otherIdx] = {
          ...copy[otherIdx],
          player_id: "",
          player_name: undefined,
          player_image: undefined,
          player_jersey: undefined,
          player_gender: undefined,
          team_name: undefined,
          stat1_value: "",
          stat2_value: "",
          stat3_value: "",
          is_player_of_the_week: false,
        };
      }
      copy[slotIndex] = {
        ...copy[slotIndex],
        player_id: player.id,
        player_name: player.name,
        player_image: player.image,
        player_jersey: player.jersey_number,
        player_gender: player.gender,
        team_name: player.team?.name,
        stat1_value: "",
        stat2_value: "",
        stat3_value: "",
      };
      return copy;
    });

    setSelectedSlotIndex(slotIndex);
    setPickingSlotIndex(null);
    setPlayerSearchQuery("");

    // If an event day is selected, autofill day stats
    if (formEventDayId) {
      try {
        const stats = await getAdminPlayerDayStats(player.id, formEventDayId);
        if (stats && Object.keys(stats).length > 0) {
          setSlots((prev) => {
            const copy = [...prev];
            copy[slotIndex] = applyDayStats(copy[slotIndex], stats);
            return copy;
          });
        }
      } catch {
        // Non-blocking
      }
    }
  };

  /**
   * Unassign a slot
   */
  const handleClearSlotPlayer = (slotIndex: number) => {
    setSlots((prev) => {
      const copy = [...prev];
      copy[slotIndex] = {
        ...copy[slotIndex],
        player_id: "",
        player_name: undefined,
        player_image: undefined,
        player_jersey: undefined,
        team_name: undefined,
        stat1_value: "",
        stat2_value: "",
        stat3_value: "",
        is_player_of_the_week: false,
      };
      return copy;
    });
  };

  /**
   * Toggles Player of the Week designation for a given slot.
   * Enforces the rule: exactly one player can be Player of the Week per edition.
   */
  const handleTogglePlayerOfTheWeek = (slotIndex: number) => {
    const targetSlot = slots[slotIndex];
    if (!targetSlot || !targetSlot.player_id) {
      toast.error(
        "Please assign a player to this position before designating them as Player of the Week.",
      );
      return;
    }

    setSlots((prev) => {
      const wasPOTW = Boolean(prev[slotIndex].is_player_of_the_week);
      return prev.map((s, i) => ({
        ...s,
        is_player_of_the_week: !wasPOTW && i === slotIndex,
      }));
    });
  };

  const handleSlotChange = <K extends keyof SlotFormData>(
    slotIndex: number,
    field: K,
    value: SlotFormData[K],
  ) => {
    setSlots((prev) => {
      const copy = [...prev];
      copy[slotIndex] = {
        ...copy[slotIndex],
        [field]: value,
      };
      return copy;
    });
  };

  // Picks the stat a card line shows and fills its number from the player's box
  // score for the linked event day, so nothing is typed.
  const handleStatPick = async (
    slotIndex: number,
    n: 1 | 2 | 3,
    key: string,
  ) => {
    const def = ALL_STAT_DEFINITIONS.find((d) => d.key === key);
    const slot = slots[slotIndex];
    if (!def || !slot) return;

    const setLine = (value: string) =>
      setSlots((prev) =>
        prev[slotIndex]?.player_id !== slot.player_id
          ? prev
          : prev.map((s, i) =>
              i === slotIndex
                ? { ...s, [`stat${n}_label`]: def.shortLabel, [`stat${n}_value`]: value }
                : s,
            ),
      );
    setLine("");

    if (!formEventDayId) return;
    try {
      const stats = await getAdminPlayerDayStats(slot.player_id, formEventDayId);
      if (!stats || Object.keys(stats).length === 0) {
        toast.error(
          `No box score statistics found for ${slot.player_name || "this player"} on the selected Event Day.`,
        );
        return;
      }
      setLine(stats[key] ?? "0");
    } catch {
      toast.error("Could not retrieve player statistics for this Event Day.");
    }
  };

  // Auto-fill all slots that have players assigned
  const handleAutofillAll = async () => {
    if (!formEventDayId) {
      toast.error("Please select an Event Day first.");
      return;
    }

    const filledSlots = slots
      .map((s, idx) => ({ ...s, index: idx }))
      .filter((s) => s.player_id);

    if (filledSlots.length === 0) {
      toast.error("No players are assigned to any slots yet.");
      return;
    }

    let updated = 0;
    for (const item of filledSlots) {
      try {
        const stats = await getAdminPlayerDayStats(
          item.player_id,
          formEventDayId,
        );
        if (stats && Object.keys(stats).length > 0) {
          setSlots((prev) => {
            const copy = [...prev];
            copy[item.index] = applyDayStats(copy[item.index], stats);
            return copy;
          });
          updated++;
        }
      } catch {
        // Continue to next player
      }
    }

    toast.success(
      `Autofilled statistics for ${updated} of ${filledSlots.length} assigned players.`,
    );
  };

  // Validates the board and builds the save payload, or reports the first problem and returns null.
  const buildSavePayload = (): TOTWPayload | null => {
    if (!formCompId) {
      toast.error("Please select a Competition.");
      return null;
    }
    if (!formWeekTitle.trim()) {
      toast.error("Please enter a Week Title (e.g. Week 1).");
      return null;
    }

    const validSlots = slots.filter((s) => s.player_id.trim() !== "");
    if (validSlots.length === 0) {
      toast.error(`Please assign at least one player to the ${formFormat.totw.title}.`);
      return null;
    }

    // Strict validation: The same player cannot be chosen twice on the board
    const playerIds = validSlots.map((s) => s.player_id);
    const uniqueIds = new Set(playerIds);
    if (uniqueIds.size !== playerIds.length) {
      toast.error(
        "A player cannot be chosen twice on the Team of the Week board.",
      );
      return null;
    }

    // Female quota validation: the format's minimum of women in Offence and in Defence
    const offFilled = validSlots.filter((s) => s.unit === "Offence");
    const defFilled = validSlots.filter((s) => s.unit === "Defence");
    const offFemales = offFilled.filter((s) =>
      isFemale(getSlotGender(s)),
    ).length;
    const defFemales = defFilled.filter((s) =>
      isFemale(getSlotGender(s)),
    ).length;

    if (formIsPublished) {
      if (validSlots.length < formFormat.startersTotal) {
        toast.error(
          `Cannot publish incomplete Team of the Week: all ${formFormat.startersTotal} starting positions must be filled.`,
        );
        return null;
      }
      if (offFemales < formFormat.minFemalePerUnit) {
        toast.error(
          `Cannot publish: Offence requires at least ${formFormat.minFemalePerUnit} female players (currently has ${offFemales} of ${formFormat.minFemalePerUnit}).`,
        );
        return null;
      }
      if (defFemales < formFormat.minFemalePerUnit) {
        toast.error(
          `Cannot publish: Defence requires at least ${formFormat.minFemalePerUnit} female players (currently has ${defFemales} of ${formFormat.minFemalePerUnit}).`,
        );
        return null;
      }
    } else {
      // In draft mode: if unit is complete, enforce female quota
      if (
        offFilled.length === formFormat.offenseSize &&
        offFemales < formFormat.minFemalePerUnit
      ) {
        toast.error(
          `Offence requires at least ${formFormat.minFemalePerUnit} female players (currently has ${offFemales} of ${formFormat.minFemalePerUnit}).`,
        );
        return null;
      }
      if (
        defFilled.length === formFormat.defenseSize &&
        defFemales < formFormat.minFemalePerUnit
      ) {
        toast.error(
          `Defence requires at least ${formFormat.minFemalePerUnit} female players (currently has ${defFemales} of ${formFormat.minFemalePerUnit}).`,
        );
        return null;
      }
    }

    const potwSlot = validSlots.find((s) => s.is_player_of_the_week);

    // An editorial story is optional, but one that is attached needs a cover.
    const storyAttached = storyTitle.trim() !== "" && !isRichTextEmpty(storyContent);
    const storyHasCover =
      storyMediaType === "image"
        ? storyImage.trim() !== ""
        : parseYouTubeId(storyYoutubeUrl) !== null;
    if (storyAttached && !storyHasCover) {
      toast.error("Add a cover photo or a YouTube video to the editorial story before saving.");
      setIsStoryExpanded(true);
      return null;
    }

    const newsArticlePayload: CreateNewsPayload | undefined =
      storyAttached
        ? {
            title: storyTitle.trim(),
            excerpt: storyExcerpt.trim(),
            content: storyContent.trim(),
            featured_image: storyMediaType === "image" ? storyImage.trim() : undefined,
            featured_media_type: storyMediaType,
            featured_youtube_url: storyMediaType === "youtube" ? storyYoutubeUrl.trim() : undefined,
            author: storyAuthor.trim() || "Showtime Editorial",
            category: "Team of the Week",
            comments_enabled: true,
          }
        : undefined;

    return {
      competition_id: formCompId,
      event_day_id: formEventDayId || undefined,
      player_of_the_week_id: potwSlot ? potwSlot.player_id : undefined,
      week_title: formWeekTitle.trim(),
      headline: formHeadline.trim() || "TEAM OF THE WEEK",
      sub_headline: formSubHeadline.trim(),
      is_published: formIsPublished,
      news_article: newsArticlePayload,
      players: validSlots.map((s) => ({
        player_id: s.player_id,
        slot_code: s.slot_code,
        position: s.position,
        unit: s.unit,
        coord_x: s.coord_x,
        coord_y: s.coord_y,
        rating: Number(s.rating) || 9.0,
        stat1_label: s.stat1_label || "Stat 1",
        stat1_value: s.stat1_value || "0",
        stat2_label: s.stat2_label || "Stat 2",
        stat2_value: s.stat2_value || "0",
        stat3_label: s.stat3_label || "Stat 3",
        stat3_value: s.stat3_value || "0",
        is_player_of_the_week: Boolean(s.is_player_of_the_week),
      })),
    };
  };

  // Save TOTW: validate first, then confirm, then write.
  const requestSave = () => {
    const payload = buildSavePayload();
    if (payload) setPendingAction({ kind: "save", payload });
  };

  const leaveEditor = () => {
    setIsEditing(false);
    setEditingTotwId(null);
  };

  // Opening an edition shows it the way fans see it. A draft isn't on the site
  // yet, so it opens in the editor instead.
  const navigate = useNavigate();
  const openEdition = useCallback(
    (item: TOTWListItem) => {
      if (item.is_published) navigate(`/totw/${item.id}`);
      else void handleEditTOTW(item.id);
    },
    [navigate, handleEditTOTW],
  );

  const editionColumns = useMemo<Column<TOTWListItem>[]>(
    () => [
      {
        header: "Week Edition",
        accessor: "week_title",
        sortable: true,
        cell: (item) =>
          item.is_published ? (
            <Link
              to={`/totw/${item.id}`}
              onClick={(e) => e.stopPropagation()}
              className="font-black text-sffl-navy dark:text-white wrap-break-word hover:text-sffl-red underline-offset-2 hover:underline"
            >
              {item.week_title}
            </Link>
          ) : (
            <div className="font-black text-sffl-navy dark:text-white wrap-break-word">
              {item.week_title}
              <span className="block text-xs font-semibold text-gray-500 dark:text-gray-400">
                Draft — opens in the editor
              </span>
            </div>
          ),
      },
      {
        header: "Headline",
        cell: (item) => (
          <span className="text-gray-600 dark:text-gray-300">
            {item.headline || "TEAM OF THE WEEK"}
          </span>
        ),
      },
      {
        header: "Status",
        sortable: true,
        sortValue: (item) => (item.is_published ? 1 : 0),
        cell: (item) => (
          <span
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-bold border whitespace-nowrap ${
              item.is_published
                ? "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800"
                : "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800"
            }`}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full ${item.is_published ? "bg-emerald-500" : "bg-amber-500"}`}
            />
            {item.is_published ? "Published" : "Draft"}
          </span>
        ),
      },
      {
        header: "Created",
        sortable: true,
        sortValue: (item) => item.created_at,
        cell: (item) => (
          <span className="whitespace-nowrap text-xs text-gray-500 dark:text-gray-400">
            {formatCreated(item.created_at)}
          </span>
        ),
      },
      {
        header: "Actions",
        align: "right",
        cell: (item) => (
          // Keep menu clicks from also opening the row.
          <div onClick={(e) => e.stopPropagation()}>
            <RowActions
              label={`Actions for ${item.week_title}`}
              actions={[
                {
                  label: "View Team of the Week",
                  icon: EyeIcon,
                  disabled: !item.is_published,
                  hint: item.is_published ? undefined : "Drafts aren't on the site yet. Publish it first.",
                  onSelect: () => navigate(`/totw/${item.id}`),
                },
                {
                  label: "Edit",
                  icon: PencilSquareIcon,
                  onSelect: () => handleEditTOTW(item.id),
                },
                item.is_published
                  ? {
                      label: "Unpublish",
                      icon: EyeSlashIcon,
                      disabled: !canManage,
                      hint: canManage ? undefined : "View-only access to Team of the Week",
                      onSelect: () =>
                        setPendingAction({
                          kind: "publish",
                          item,
                          publish: false,
                        }),
                    }
                  : {
                      label: "Publish",
                      icon: CheckCircleIcon,
                      disabled: !canManage,
                      hint: canManage ? undefined : "View-only access to Team of the Week",
                      onSelect: () =>
                        setPendingAction({
                          kind: "publish",
                          item,
                          publish: true,
                        }),
                    },
                {
                  label: "Delete",
                  icon: TrashIcon,
                  danger: true,
                  disabled: !canManage,
                  hint: canManage ? undefined : "View-only access to Team of the Week",
                  onSelect: () => setPendingAction({ kind: "delete", item }),
                },
              ]}
            />
          </div>
        ),
      },
    ],
    [handleEditTOTW, canManage, navigate],
  );

  const dialog = (() => {
    switch (pendingAction?.kind) {
      case "publish": {
        const { item, publish } = pendingAction;
        return {
          title: publish ? "Publish this edition?" : "Unpublish this edition?",
          description: publish
            ? "It appears on the landing page and its players' badges are synced."
            : "It goes back to draft, leaves the landing page, and its players lose the badges it gave them.",
          confirmLabel: publish ? "Publish" : "Unpublish",
          tone: publish ? ("success" as const) : ("info" as const),
          icon: publish ? CheckCircleIcon : EyeSlashIcon,
          body: (
            <ConfirmSummary
              rows={[
                ["Week", item.week_title],
                ["Headline", item.headline || "TEAM OF THE WEEK"],
                ["Created", formatCreated(item.created_at)],
              ]}
            />
          ),
        };
      }
      case "delete": {
        const { item } = pendingAction;
        return {
          title: "Delete this edition?",
          description: "This action cannot be undone.",
          confirmLabel: "Delete Edition",
          tone: "warning" as const,
          icon: TrashIcon,
          body: (
            <ConfirmSummary
              rows={[
                ["Week", item.week_title],
                ["Headline", item.headline || "TEAM OF THE WEEK"],
                ["Status", item.is_published ? "Published" : "Draft"],
              ]}
            />
          ),
        };
      }
      case "clearLineup":
        return {
          title: "Clear the lineup?",
          description:
            `This empties all ${formFormat.startersTotal} positions on the board. Nothing is saved until you save the edition.`,
          confirmLabel: "Clear Lineup",
          tone: "warning" as const,
          icon: XMarkIcon,
          body: (
            <ConfirmSummary
              rows={[["Starters", `${filledCount} / ${formFormat.startersTotal}`]]}
            />
          ),
        };
      case "switchCompetition": {
        const next = gameFormatOf(
          competitions.find((c) => c.id === pendingAction.compId),
        );
        return {
          title: `Switch to a ${next.label} Team of the Week?`,
          description: `${next.label} lineups have ${next.startersTotal} positions with at least ${next.minFemalePerUnit} women in each unit, so the board is cleared. Nothing is saved until you save the edition.`,
          confirmLabel: "Switch and clear",
          tone: "warning" as const,
          icon: XMarkIcon,
          body: (
            <ConfirmSummary
              rows={[
                ["From", `${formFormat.label} (${formFormat.startersTotal} players)`],
                ["To", `${next.label} (${next.startersTotal} players)`],
                ["Players on the board", String(filledCount)],
              ]}
            />
          ),
        };
      }
      default:
        return {
          title: editingTotwId
            ? "Save changes to this edition?"
            : "Create this Team of the Week?",
          description: formIsPublished
            ? "It will be published and shown on the landing page."
            : "It will be saved as a draft.",
          confirmLabel: editingTotwId ? "Save Changes" : "Create & Save",
          tone: "info" as const,
          icon: editingTotwId ? PencilSquareIcon : PlusIcon,
          body: (
            <ConfirmSummary
              rows={[
                [
                  "Competition",
                  competitions.find((c) => c.id === formCompId)?.name,
                ],
                ["Week", formWeekTitle.trim()],
                ["Starters", `${filledCount} / ${formFormat.startersTotal}`],
                [
                  "Player of the Week",
                  slots.find((s) => s.is_player_of_the_week)?.player_name,
                ],
                ["Status", formIsPublished ? "Published" : "Draft"],
              ]}
            />
          ),
        };
    }
  })();

  // Filter slots according to active pitch tab
  const visibleSlots = useMemo(() => {
    return slots
      .map((s, idx) => ({ ...s, index: idx }))
      .filter((s) => {
        if (pitchTab === "offence") return s.unit === "Offence";
        if (pitchTab === "defence") return s.unit === "Defence";
        return true;
      });
  }, [slots, pitchTab]);

  return (
    <div className="space-y-6 md:space-y-8 animate-fade-in pb-16">
      <DashboardPageHeader
        title="Team of the Week"
        subtitle="Manage the Starting XIV (7v7) or Starting X (cup 5v5) selections, ratings, and player honours."
        actions={
          !isEditing && (
            <Button icon={PlusIcon} onClick={handleNewTOTW} className="w-full sm:w-auto shrink-0">
              Create New Edition
            </Button>
          )
        }
      />

      {!isEditing ? (
        /* ── LIST VIEW ────────────────────────────────────────────── */
        <DataTable
          data={totwList}
          columns={editionColumns}
          getRowId={(item) => item.id}
          onRowClick={openEdition}
          loading={loadingList}
          searchPlaceholder="Search editions"
          emptyMessage={
            selectedCompId
              ? "No Team of the Week editions for this competition."
              : "No Team of the Week editions yet. Create the first edition to highlight your star performers."
          }
          headerActions={
            <>
              <label className="flex flex-col sm:flex-row sm:items-center gap-1 sm:gap-3 w-full sm:w-auto">
                <span className="text-xs font-black uppercase tracking-wider text-gray-500 dark:text-gray-400">
                  Competition
                </span>
                <Select
                  aria-label="Filter by competition"
                  value={selectedCompId}
                  onChange={(e) => setSelectedCompId(e.target.value)}
                  className="w-full sm:w-64"
                >
                  <option value="">All Competitions</option>
                  {competitions.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </label>
              <span className="text-xs font-bold text-gray-500 dark:text-gray-400">
                {totwList.length}{" "}
                {totwList.length === 1 ? "Edition" : "Editions"} Recorded
              </span>
            </>
          }
        />
      ) : (
        /* ── EDIT / CREATE VIEW ────────────────────────────────────── */
        <div className="space-y-6">
          {/* Top Action Bar */}
          <div className="flex flex-wrap items-center justify-between gap-4 bg-white dark:bg-gray-800 p-4 md:p-6 rounded-xl border border-gray-200 dark:border-gray-700 shadow-sm">
            <div className="flex flex-wrap items-center gap-3 min-w-0">
              <Button variant="secondary" icon={ArrowLeftIcon} onClick={leaveEditor} className="shrink-0">
                Back to Editions
              </Button>
              <div className="min-w-0">
                <h2 className="text-xl md:text-2xl font-black text-sffl-navy dark:text-white">
                  {editingTotwId
                    ? "Edit Team of the Week"
                    : "Create Team of the Week"}
                </h2>
                <p className="text-xs text-gray-500 dark:text-gray-400">
                  Click any slot on the pitch to assign any player (
                  {formFormat.label}: {formFormat.offenseSize} attack,{" "}
                  {formFormat.defenseSize} defence, at least{" "}
                  {formFormat.minFemalePerUnit} women in each)
                </p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <Button variant="secondary" onClick={leaveEditor}>
                Cancel
              </Button>
              <Button
                onClick={requestSave}
                disabled={busy || !canManage}
                title={canManage ? undefined : "View-only access to Team of the Week"}
              >
                {editingTotwId ? "Save Changes" : "Create & Save"}
              </Button>
            </div>
          </div>

          {/* Metadata Settings Card */}
          <div className="bg-white dark:bg-gray-800 p-4 sm:p-6 rounded-xl border border-gray-200 dark:border-gray-700 shadow-sm space-y-4">
            <h3 className="text-sm font-black uppercase tracking-wider text-sffl-navy dark:text-white border-b border-gray-100 dark:border-gray-700 pb-2">
              Edition Details
            </h3>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
              <Field label="Competition *" htmlFor="totw-competition">
                <Select
                  id="totw-competition"
                  value={formCompId}
                  onChange={(e) => handleFormCompChange(e.target.value)}
                >
                  <option value="">Select Competition</option>
                  {competitions.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Linked event day (for stat autofill)" htmlFor="totw-event-day">
                <Select
                  id="totw-event-day"
                  value={formEventDayId}
                  onChange={(e) => setFormEventDayId(e.target.value)}
                >
                  <option value="">None / Custom</option>
                  {eventDays.map((ed) => (
                    <option key={ed.id} value={ed.id}>
                      {ed.title || ed.date} (
                      {new Date(ed.date).toLocaleDateString()})
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Week title *" htmlFor="totw-week-title">
                <Input
                  id="totw-week-title"
                  type="text"
                  value={formWeekTitle}
                  onChange={(e) => setFormWeekTitle(e.target.value)}
                  placeholder="e.g. Week 4 or Divisional Finals"
                />
              </Field>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-3 gap-4 pt-2">
              <Field label="Banner headline" htmlFor="totw-headline">
                <Input
                  id="totw-headline"
                  type="text"
                  value={formHeadline}
                  onChange={(e) => setFormHeadline(e.target.value)}
                  placeholder="TEAM OF THE WEEK"
                />
              </Field>
              <Field label="Sub-headline / description" htmlFor="totw-sub-headline">
                <Input
                  id="totw-sub-headline"
                  type="text"
                  value={formSubHeadline}
                  onChange={(e) => setFormSubHeadline(e.target.value)}
                  placeholder="Honoring top performers from Game Day 4"
                />
              </Field>
              <div className="flex flex-col justify-end">
                <Checkbox
                  label="Publish immediately (Visible on Landing Page)"
                  checked={formIsPublished}
                  onChange={(e) => setFormIsPublished(e.target.checked)}
                />
              </div>
            </div>
          </div>

          {/* ── THE INTERACTIVE PITCH UI BUILDER ───────────────────────── */}
          <div className="bg-white dark:bg-gray-800 rounded-xl md:rounded-2xl border border-gray-200 dark:border-gray-700 p-4 md:p-6 shadow-sm space-y-4">
            {/* Pitch Controls Bar */}
            <div className="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-gray-100 dark:border-gray-700">
              {/* View Switcher Tabs */}
              <div className="flex flex-wrap items-center bg-gray-100 dark:bg-gray-700/60 p-1 rounded-xl">
                <Button
                  variant={pitchTab === "all" ? "navy" : "ghost"}
                  onClick={() => setPitchTab("all")}
                  aria-pressed={pitchTab === "all"}
                >
                  Full pitch ({formFormat.startersTotal})
                </Button>
                <Button
                  variant={pitchTab === "offence" ? "navy" : "ghost"}
                  onClick={() => setPitchTab("offence")}
                  aria-pressed={pitchTab === "offence"}
                >
                  Offence ({filledOffenceCount}/{formFormat.offenseSize})
                </Button>
                <Button
                  variant={pitchTab === "defence" ? "navy" : "ghost"}
                  onClick={() => setPitchTab("defence")}
                  aria-pressed={pitchTab === "defence"}
                >
                  Defence ({filledDefenceCount}/{formFormat.defenseSize})
                </Button>
              </div>

              {/* Batch Action Buttons & Female Quota Badges */}
              <div className="flex flex-wrap items-center gap-2">
                {/* Offence Female Quota */}
                <div
                  className={`flex items-center gap-1.5 px-3 py-1 rounded-xl border text-xs font-bold transition-colors ${
                    offenseFemalesValid
                      ? "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800"
                      : "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800"
                  }`}
                  title="Offence requires at least 3 female players"
                >
                  <span className="inline-flex items-center gap-0.5">
                    Offence
                    <FemaleIcon className="w-3.5 h-3.5" aria-hidden="true" />
                    <span className="sr-only">women</span>
                  </span>
                  <span className="font-black">{offenseFemalesCount}/3</span>
                  {offenseFemalesValid ? (
                    <CheckCircleIcon className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
                  ) : (
                    <span className="text-[10px] text-amber-600 dark:text-amber-400 font-black">
                      NEED 3
                    </span>
                  )}
                </div>

                {/* Defence Female Quota */}
                <div
                  className={`flex items-center gap-1.5 px-3 py-1 rounded-xl border text-xs font-bold transition-colors ${
                    defenseFemalesValid
                      ? "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800"
                      : "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800"
                  }`}
                  title="Defence requires at least 3 female players"
                >
                  <span className="inline-flex items-center gap-0.5">
                    Defence
                    <FemaleIcon className="w-3.5 h-3.5" aria-hidden="true" />
                    <span className="sr-only">women</span>
                  </span>
                  <span className="font-black">{defenseFemalesCount}/3</span>
                  {defenseFemalesValid ? (
                    <CheckCircleIcon className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
                  ) : (
                    <span className="text-[10px] text-amber-600 dark:text-amber-400 font-black">
                      NEED 3
                    </span>
                  )}
                </div>

                <span className="text-xs font-black uppercase tracking-wider px-3 py-1.5 rounded-xl border bg-gray-50 dark:bg-gray-700 text-gray-700 dark:text-gray-200 border-gray-200 dark:border-gray-600">
                  {filledCount} / {formFormat.startersTotal} Starters
                </span>
                {formEventDayId && (
                  <Button variant="navy" icon={SparklesIcon} onClick={handleAutofillAll}>
                    Autofill all stats
                  </Button>
                )}
                <Button variant="danger" onClick={() => setPendingAction({ kind: "clearLineup" })}>
                  Clear lineup
                </Button>
              </div>
            </div>

            {/* Interactive Pitch Canvas */}
            <div
              className="relative w-full h-155 md:h-175 rounded-2xl overflow-hidden border-2 border-emerald-500/30 shadow-2xl select-none"
              style={{
                background: `repeating-linear-gradient(to bottom, transparent 0, transparent calc(20% - 1px), rgba(229, 243, 220, 0.12) calc(20% - 1px), rgba(229, 243, 220, 0.12) 20%),
                                             repeating-linear-gradient(to bottom, #174C3A 0, #174C3A 20%, #134332 20%, #134332 40%)`,
                boxShadow: "inset 0 0 100px rgba(0, 20, 12, 0.85)",
              }}
              role="group"
              aria-label="Team of the Week Formation Pitch"
            >
              {/* Sidelines & Markings */}
              <div className="absolute top-[10%] bottom-[10%] left-[3%] right-[3%] border border-white/20 rounded-lg pointer-events-none" />

              {/* Top Endzone */}
              <div className="absolute top-0 left-0 right-0 h-[10%] flex items-center justify-center text-white/25 bg-[#0C2D28]/80 border-b border-white/20 font-black italic tracking-[0.25em] text-lg md:text-2xl pointer-events-none">
                {pitchTab === "offence" ? "END ZONE" : "DEFENCE"}
              </div>

              {/* Bottom Endzone */}
              <div className="absolute bottom-0 left-0 right-0 h-[10%] flex items-center justify-center text-white/25 bg-[#0C2D28]/80 border-t border-white/20 font-black italic tracking-[0.25em] text-lg md:text-2xl pointer-events-none">
                {pitchTab === "defence" ? "LINE OF SCRIMMAGE" : "OFFENCE"}
              </div>

              {/* Line of Scrimmage (visible in full pitch view) */}
              {pitchTab === "all" && (
                <>
                  <div className="absolute top-1/2 left-[2%] right-[2%] border-t-2 border-dashed border-yellow-300/70 -translate-y-1/2 z-10 pointer-events-none" />
                  <span className="absolute top-1/2 right-[4%] -translate-y-1/2 z-20 px-2 py-0.5 rounded bg-yellow-300/90 text-sffl-navy text-[8px] md:text-[9px] font-black tracking-wider uppercase shadow-xs pointer-events-none">
                    Line of Scrimmage
                  </span>
                </>
              )}

              {/* Interactive position nodes on the pitch: every slot of the format */}
              {visibleSlots.map((slot) => {
                const isSelected = selectedSlotIndex === slot.index;
                const isOccupied = Boolean(slot.player_id);
                const isDef = slot.unit === "Defence";

                // Choose coordinates based on current tab
                const posX =
                  pitchTab === "all"
                    ? slot.coord_x
                    : slot.unit_x || slot.coord_x;
                const posY =
                  pitchTab === "all"
                    ? slot.coord_y
                    : slot.unit_y || slot.coord_y;

                return (
                  <div
                    key={slot.slot_code}
                    style={{ left: posX, top: posY }}
                    className="absolute -translate-x-1/2 -translate-y-1/2 text-center z-20"
                  >
                    {isOccupied ? (
                      /* Occupied Position Node */
                      <div className="relative group">
                        {/* Player of the Week Star Badge floating atop */}
                        {slot.is_player_of_the_week && (
                          <div className="absolute -top-3.5 left-1/2 -translate-x-1/2 z-40 px-2 py-0.5 rounded-full bg-linear-to-r from-amber-400 via-yellow-300 to-amber-400 text-sffl-navy font-black text-[8px] md:text-[9px] uppercase tracking-wider shadow-lg border border-white flex items-center gap-0.5 whitespace-nowrap animate-bounce-slow">
                            <StarIcon
                              className="w-3 h-3 shrink-0"
                              aria-hidden="true"
                            />
                            <span>POTW</span>
                          </div>
                        )}
                        <button
                          type="button"
                          onClick={() => setSelectedSlotIndex(slot.index)}
                          className={`cursor-pointer transition-all duration-200 focus:outline-none flex flex-col items-center ${
                            isSelected
                              ? "scale-110 z-30 drop-shadow-2xl"
                              : "hover:scale-105 active:scale-95 opacity-95 hover:opacity-100"
                          }`}
                        >
                          {/* Avatar Ring */}
                          <div
                            className={`relative w-12 h-12 md:w-14 md:h-14 rounded-full p-0.5 transition-all ${
                              slot.is_player_of_the_week
                                ? "ring-4 ring-amber-400 shadow-xl shadow-amber-400/50"
                                : isSelected
                                  ? "ring-4 ring-yellow-400 shadow-xl"
                                  : isDef
                                    ? "ring-2 ring-blue-400 shadow-lg"
                                    : "ring-2 ring-sffl-red shadow-lg"
                            }`}
                          >
                            {slot.player_image ? (
                              <img
                                src={slot.player_image}
                                alt={slot.player_name || "Player"}
                                className="w-full h-full rounded-full object-cover object-top bg-gray-200"
                              />
                            ) : (
                              <div
                                className={`w-full h-full rounded-full flex items-center justify-center font-black text-xs md:text-sm text-white ${
                                  isDef ? "bg-blue-600" : "bg-red-600"
                                }`}
                              >
                                {slot.player_jersey
                                  ? `#${slot.player_jersey}`
                                  : slot.slot_code}
                              </div>
                            )}

                            {/* Rating badge on bottom right */}
                            <span className="absolute -bottom-1 -right-1 px-1.5 py-0.2 rounded-full bg-sffl-navy text-amber-300 font-black text-[9px] border border-white/60 shadow-sm flex items-center gap-0.5">
                              <StarIcon
                                className="w-2.5 h-2.5"
                                aria-hidden="true"
                              />
                              <span>{slot.rating}</span>
                            </span>

                            {/* Slot code badge on top left */}
                            <span
                              className={`absolute -top-1 -left-1 px-1.5 py-0.2 rounded-full text-[8px] font-black text-white border border-white/50 shadow-sm flex items-center gap-0.5 ${
                                isDef ? "bg-blue-700" : "bg-sffl-red"
                              }`}
                            >
                              <span>{slot.slot_code}</span>
                              {isFemale(getSlotGender(slot)) && (
                                <span
                                  className="inline-flex text-yellow-300"
                                  role="img"
                                  aria-label="Female player (counts towards quota)"
                                >
                                  <FemaleIcon
                                    className="w-2.5 h-2.5"
                                    aria-hidden="true"
                                  />
                                </span>
                              )}
                            </span>
                          </div>

                          {/* Player Name Badge */}
                          <div className="mt-1 max-w-16 sm:max-w-21.25 md:max-w-26.25">
                            <div className="truncate px-1.5 py-0.5 rounded bg-black/85 text-white font-black text-[10px] md:text-xs leading-tight shadow-sm">
                              {slot.player_name || "Assigned"}
                            </div>
                            {slot.team_name && (
                              <div className="truncate text-[8px] md:text-[9px] font-bold text-gray-300/90 mt-0.2">
                                {slot.team_name}
                              </div>
                            )}
                          </div>
                        </button>

                        {/* Clear Button (Top Right Corner) */}
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            handleClearSlotPlayer(slot.index);
                          }}
                          className="absolute -top-2 -right-2 w-5 h-5 rounded-full bg-red-600 hover:bg-red-700 text-white flex items-center justify-center shadow-md transition-opacity opacity-100 pointer-fine:opacity-0 pointer-fine:group-hover:opacity-100 focus-visible:opacity-100 after:absolute after:-inset-3 cursor-pointer"
                          aria-label={`Remove ${slot.player_name || "player"} from ${slot.slot_code}`}
                        >
                          <XMarkIcon
                            className="w-3.5 h-3.5 stroke-[2.5]"
                            aria-hidden="true"
                          />
                        </button>
                      </div>
                    ) : (
                      /* Empty Position Pin */
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedSlotIndex(slot.index);
                          handleOpenPicker(slot.index);
                        }}
                        className={`cursor-pointer group flex flex-col items-center focus:outline-none transition-transform ${
                          isSelected
                            ? "scale-110"
                            : "hover:scale-105 active:scale-95"
                        }`}
                      >
                        <div
                          className={`w-11 h-11 md:w-13 md:h-13 rounded-full border-2 border-dashed flex flex-col items-center justify-center shadow-lg transition-colors ${
                            isSelected
                              ? "border-yellow-400 bg-yellow-400/20 text-yellow-300"
                              : "border-white/60 group-hover:border-white bg-black/35 group-hover:bg-black/60 text-white/90"
                          }`}
                        >
                          <UserPlusIcon className="w-5 h-5 group-hover:scale-110 transition-transform" />
                        </div>
                        <span className="text-[10px] md:text-xs font-black text-white drop-shadow mt-1 inline-flex items-center gap-0.5 max-w-21.25">
                          <PlusIcon
                            className="w-3 h-3 shrink-0"
                            aria-hidden="true"
                          />
                          <span className="truncate">{slot.slot_code}</span>
                        </span>
                        <span className="text-[8px] font-bold text-amber-300 uppercase tracking-widest leading-none">
                          {slot.unit}
                        </span>
                      </button>
                    )}
                  </div>
                );
              })}
            </div>

            {/* Quick slot navigation strip */}
            <div className="space-y-1.5 pt-2">
              <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs font-bold text-gray-500 dark:text-gray-400">
                <span>{formFormat.totw.title} Position Navigator</span>
                <span>Click any slot to inspect & edit</span>
              </div>
              <div className="flex items-center gap-1.5 overflow-x-auto pb-1 scrollbar-thin">
                {slots.map((s, idx) => {
                  const isSelected = selectedSlotIndex === idx;
                  const isFilled = Boolean(s.player_id);
                  return (
                    <button
                      key={s.slot_code}
                      type="button"
                      onClick={() => setSelectedSlotIndex(idx)}
                      className={`px-2.5 min-h-11 rounded-lg text-xs font-bold transition-all shrink-0 flex items-center gap-1.5 cursor-pointer ${
                        isSelected
                          ? s.is_player_of_the_week
                            ? "bg-sffl-navy text-white shadow-sm ring-2 ring-amber-400"
                            : "bg-sffl-navy text-white shadow-sm ring-2 ring-sffl-red"
                          : s.is_player_of_the_week
                            ? "bg-amber-50 hover:bg-amber-100 dark:bg-amber-950/40 dark:hover:bg-amber-900/40 text-amber-900 dark:text-amber-200 border border-amber-300 dark:border-amber-700"
                            : "bg-gray-100 hover:bg-gray-200 dark:bg-gray-700 dark:hover:bg-gray-600 text-gray-700 dark:text-gray-300"
                      }`}
                    >
                      <span
                        className={`w-2 h-2 rounded-full ${
                          s.is_player_of_the_week
                            ? "bg-amber-400"
                            : isFilled
                              ? "bg-emerald-500"
                              : "bg-gray-400"
                        }`}
                      />
                      <span className="font-black">{s.slot_code}</span>
                      {s.is_player_of_the_week && (
                        <>
                          <StarIcon
                            className="w-3.5 h-3.5 text-amber-400"
                            aria-hidden="true"
                          />
                          <span className="sr-only">Player of the Week</span>
                        </>
                      )}
                      {isFilled && (
                        <>
                          <span className="text-[10px] opacity-80 max-w-17.5 truncate hidden sm:inline">
                            {s.player_name}
                          </span>
                          {isFemale(getSlotGender(s)) && (
                            <>
                              <FemaleIcon
                                className="w-3 h-3 text-amber-500 dark:text-amber-400"
                                aria-hidden="true"
                              />
                              <span className="sr-only">Female player</span>
                            </>
                          )}
                        </>
                      )}
                    </button>
                  );
                })}
              </div>
            </div>

            {/* ── SELECTED SLOT INSPECTOR & QUICK EDITOR CARD ───────── */}
            {activeSlot && (
              <div className="bg-gray-50 dark:bg-gray-750 p-4 md:p-6 rounded-xl border border-gray-200 dark:border-gray-700 space-y-4 shadow-sm animate-fade-in">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 dark:border-gray-700 pb-3">
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className={`px-2.5 py-1 rounded-md text-xs font-black uppercase text-white ${
                        activeSlot.unit === "Offence"
                          ? "bg-sffl-red"
                          : "bg-blue-600"
                      }`}
                    >
                      {activeSlot.unit}
                    </span>
                    <h4 className="text-base font-black text-sffl-navy dark:text-white flex flex-wrap items-center gap-2 min-w-0">
                      <span>
                        Slot: {activeSlot.slot_code} (
                        {activeSlot.label || activeSlot.unit})
                      </span>
                      {activeSlot.is_player_of_the_week && (
                        <span className="px-2 py-0.5 rounded-full bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300 border border-amber-300 dark:border-amber-700 text-[10px] font-black uppercase tracking-wider flex items-center gap-1">
                          <StarIcon
                            className="w-3 h-3 shrink-0"
                            aria-hidden="true"
                          />
                          <span>Player of the Week</span>
                        </span>
                      )}
                    </h4>
                  </div>

                  {/* Slot Carousel / Navigation */}
                  <div className="flex items-center gap-1.5">
                    <IconButton
                      variant="secondary"
                      icon={ChevronLeftIcon}
                      label="Previous slot"
                      onClick={() =>
                        setSelectedSlotIndex(
                          (selectedSlotIndex - 1 + slots.length) % slots.length,
                        )
                      }
                    />
                    <span className="text-xs font-bold text-gray-500 dark:text-gray-400 px-2">
                      {selectedSlotIndex + 1} of {slots.length}
                    </span>
                    <IconButton
                      variant="secondary"
                      icon={ChevronRightIcon}
                      label="Next slot"
                      onClick={() =>
                        setSelectedSlotIndex(
                          (selectedSlotIndex + 1) % slots.length,
                        )
                      }
                    />
                  </div>
                </div>

                {activeSlot.player_id ? (
                  <div className="space-y-4">
                    {/* Player Summary Row */}
                    <div className="flex flex-wrap items-center justify-between gap-4 bg-white dark:bg-gray-800 p-4 rounded-xl border border-gray-200 dark:border-gray-700">
                      <div className="flex items-center gap-3.5 min-w-0">
                        <div className="w-12 h-12 rounded-full bg-gray-200 dark:bg-gray-700 overflow-hidden border border-gray-300 dark:border-gray-600 shrink-0">
                          {activeSlot.player_image ? (
                            <img
                              src={activeSlot.player_image}
                              alt={activeSlot.player_name || "Player"}
                              className="w-full h-full object-cover object-top"
                            />
                          ) : (
                            <div className="w-full h-full flex items-center justify-center font-black text-sm text-gray-500">
                              #{activeSlot.player_jersey || "?"}
                            </div>
                          )}
                        </div>
                        <div className="min-w-0">
                          <div className="text-lg font-black text-sffl-navy dark:text-white flex flex-wrap items-center gap-2">
                            <PlayerLink id={activeSlot.player_id} className="wrap-break-word">
                              {activeSlot.player_name}
                            </PlayerLink>
                            {activeSlot.is_player_of_the_week && (
                              <span className="text-xs font-black px-2.5 py-0.5 rounded-full bg-linear-to-r from-amber-400 to-yellow-300 text-sffl-navy border border-amber-200 shadow-sm flex items-center gap-1">
                                <StarIcon
                                  className="w-3 h-3 shrink-0"
                                  aria-hidden="true"
                                />
                                <span>POTW</span>
                              </span>
                            )}
                            {isFemale(getSlotGender(activeSlot)) ? (
                              <span className="inline-flex items-center gap-1 text-xs font-black px-2 py-0.5 rounded-full bg-amber-50 text-amber-700 border border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800">
                                <FemaleIcon
                                  className="w-3.5 h-3.5"
                                  aria-hidden="true"
                                />
                                Female (Quota)
                              </span>
                            ) : (
                              <span className="inline-flex items-center gap-1 text-xs font-bold px-2 py-0.5 rounded-full bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-300 border border-gray-200 dark:border-gray-600">
                                <MaleIcon
                                  className="w-3.5 h-3.5"
                                  aria-hidden="true"
                                />
                                Male
                              </span>
                            )}
                          </div>
                          <div className="text-xs font-bold text-gray-500 dark:text-gray-400 flex flex-wrap items-center gap-x-2">
                            <span className="text-sffl-red font-black">
                              {activeSlot.slot_code}
                            </span>
                            <span>•</span>
                            <span>{activeSlot.team_name || "Free Agent"}</span>
                            {activeSlot.player_jersey && (
                              <>
                                <span>•</span>
                                <span>#{activeSlot.player_jersey}</span>
                              </>
                            )}
                          </div>
                        </div>
                      </div>

                      {/* Action Buttons */}
                      <div className="flex flex-wrap items-center gap-2">
                        {/* Player of the Week Toggle */}
                        <Button
                          variant={activeSlot.is_player_of_the_week ? "warning" : "secondary"}
                          icon={StarIcon}
                          disabled={potwDecidedByVote}
                          onClick={() =>
                            handleTogglePlayerOfTheWeek(selectedSlotIndex)
                          }
                          title={
                            potwDecidedByVote
                              ? "Decided by the fan vote — use the Player of the Week panel below to override"
                              : activeSlot.is_player_of_the_week
                                ? "Remove Player of the Week designation"
                                : "Designate as Player of the Week"
                          }
                        >
                          {activeSlot.is_player_of_the_week
                            ? "Player of the week"
                            : "Make POTW"}
                        </Button>

                        <Button
                          variant="secondary"
                          icon={ArrowsRightLeftIcon}
                          onClick={() => handleOpenPicker(selectedSlotIndex)}
                        >
                          Change player
                        </Button>
                        <Button
                          variant="link"
                          onClick={() =>
                            handleClearSlotPlayer(selectedSlotIndex)
                          }
                        >
                          Remove
                        </Button>
                      </div>
                    </div>

                    {/* Match Rating & 3 Stats Row */}
                    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 bg-white dark:bg-gray-800 p-4 rounded-xl border border-gray-200 dark:border-gray-700">
                      {/* Rating */}
                      <Field label="Match rating" htmlFor="slot-rating">
                        <Input
                          id="slot-rating"
                          type="number"
                          step="0.1"
                          min="5"
                          max="10"
                          value={activeSlot.rating}
                          onChange={(e) =>
                            handleSlotChange(
                              selectedSlotIndex,
                              "rating",
                              parseFloat(e.target.value) || 0,
                            )
                          }
                          className="text-center font-black"
                        />
                      </Field>

                      {/* Stats 1-3: pick the stat from the position's stats table; the number fills in from the box score */}
                      {(
                        [
                          { n: 1, label: activeSlot.stat1_label, value: activeSlot.stat1_value },
                          { n: 2, label: activeSlot.stat2_label, value: activeSlot.stat2_value },
                          { n: 3, label: activeSlot.stat3_label, value: activeSlot.stat3_value },
                        ] as const
                      ).map((stat) => {
                        const options = statsForSlot(activeSlot.position);
                        const picked = statKeyForLabel(stat.label);
                        const inList = options.some((d) => d.key === picked);
                        // A label saved before the dropdown that isn't one of this
                        // position's stats stays selectable until it is changed.
                        const keepsOldLabel = Boolean(stat.label) && !inList;
                        const takenElsewhere = [
                          activeSlot.stat1_label,
                          activeSlot.stat2_label,
                          activeSlot.stat3_label,
                        ].filter((_, i) => i + 1 !== stat.n).map(statKeyForLabel);
                        return (
                          <Field
                            key={stat.n}
                            label={`Stat ${stat.n}`}
                            htmlFor={`slot-stat${stat.n}`}
                            hint={
                              formEventDayId
                                ? undefined
                                : "Link an event day above to fill in the number."
                            }
                          >
                            <Select
                              id={`slot-stat${stat.n}`}
                              value={inList ? picked : keepsOldLabel ? "__current" : ""}
                              onChange={(e) =>
                                handleStatPick(selectedSlotIndex, stat.n, e.target.value)
                              }
                            >
                              {!stat.label && <option value="">Choose a stat</option>}
                              {keepsOldLabel && (
                                <option value="__current" disabled>
                                  {stat.label}
                                </option>
                              )}
                              {options.map((d) => (
                                <option
                                  key={d.key}
                                  value={d.key}
                                  disabled={takenElsewhere.includes(d.key)}
                                >
                                  {d.label}
                                </option>
                              ))}
                            </Select>
                            <div
                              className="mt-1.5 rounded-xl border border-gray-200 dark:border-gray-700 bg-gray-50 dark:bg-gray-900/40 py-2 text-center text-base font-black text-sffl-navy dark:text-white"
                              aria-label={`Stat ${stat.n} value`}
                            >
                              {stat.value || "—"}
                            </div>
                          </Field>
                        );
                      })}
                    </div>
                  </div>
                ) : (
                  /* Empty slot call to action */
                  <div className="flex flex-col sm:flex-row items-center justify-between gap-4 p-5 rounded-xl border-2 border-dashed border-gray-300 dark:border-gray-600 text-center sm:text-left bg-white dark:bg-gray-800">
                    <div>
                      <h5 className="font-black text-base text-sffl-navy dark:text-white">
                        Position Unassigned: {activeSlot.slot_code} (
                        {activeSlot.label || activeSlot.unit})
                      </h5>
                      <p className="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                        Click to select any player from the roster for this
                        {formFormat.totw.title} spot.
                      </p>
                    </div>
                    <Button
                      icon={UserPlusIcon}
                      onClick={() => handleOpenPicker(selectedSlotIndex)}
                      className="shrink-0"
                    >
                      Assign player to {activeSlot.slot_code}
                    </Button>
                  </div>
                )}
              </div>
            )}
          </div>

          {/* ── PLAYER OF THE WEEK FAN VOTE ─────────────────────────────── */}
          {editingTotwId ? (
            <AdminPOTWPanel totwId={editingTotwId} canManage={canManage} />
          ) : (
            <p className="rounded-xl border border-dashed border-gray-300 dark:border-gray-600 p-4 text-sm text-gray-500 dark:text-gray-400">
              Save this Team of the Week first, then you can run a Player of the Week fan vote from its lineup.
            </p>
          )}

          {/* ── ATTACHED EDITORIAL STORY ACCORDION ───────────────────────── */}
          <div className="bg-white dark:bg-gray-800 rounded-xl md:rounded-2xl border border-gray-200 dark:border-gray-700 shadow-sm overflow-hidden transition-all">
            <button
              type="button"
              onClick={() => setIsStoryExpanded((prev) => !prev)}
              className="w-full flex items-center justify-between p-4 md:p-6 text-left hover:bg-gray-50 dark:hover:bg-gray-700/40 transition-colors cursor-pointer"
            >
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-xl bg-sffl-red/10 text-sffl-red flex items-center justify-center font-bold shrink-0">
                  <NewspaperIcon className="w-5 h-5" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="text-base md:text-lg font-black italic tracking-tight text-sffl-navy dark:text-white">
                      Attached Editorial Story (Gameweek Breakdown)
                    </h3>
                    {storyTitle.trim() && !isRichTextEmpty(storyContent) ? (
                      <span className="px-2 py-0.5 rounded-full text-[10px] font-black uppercase tracking-wider bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">
                        Story Attached
                      </span>
                    ) : (
                      <span className="px-2 py-0.5 rounded-full text-[10px] font-black uppercase tracking-wider bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-300">
                        Optional
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                    Write official matchday coverage, player highlights, and analysis to accompany this {formFormat.totw.title}.
                  </p>
                </div>
              </div>
              <div className="p-2 text-gray-400">
                {isStoryExpanded ? (
                  <ChevronUpIcon className="w-5 h-5" />
                ) : (
                  <ChevronDownIcon className="w-5 h-5" />
                )}
              </div>
            </button>

            {isStoryExpanded && (
              <div className="p-4 md:p-6 border-t border-gray-200 dark:border-gray-700 space-y-5 bg-gray-50/40 dark:bg-gray-800/50">
                {/* Title */}
                <Field label="Headline title" htmlFor="story-title">
                  <Input
                    id="story-title"
                    type="text"
                    value={storyTitle}
                    onChange={(e) => setStoryTitle(e.target.value)}
                    placeholder="e.g. Week 4: Offensive Masterclasses & Defensive Dominance"
                  />
                </Field>

                {/* Excerpt */}
                <Field label="Lead summary / excerpt" htmlFor="story-excerpt">
                  <Textarea
                    id="story-excerpt"
                    rows={2}
                    value={storyExcerpt}
                    onChange={(e) => setStoryExcerpt(e.target.value)}
                    placeholder="A high-impact lead excerpt highlighting key game storylines..."
                  />
                </Field>

                {/* Author */}
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Byline / author" htmlFor="story-author">
                    <Input
                      id="story-author"
                      type="text"
                      value={storyAuthor}
                      onChange={(e) => setStoryAuthor(e.target.value)}
                      placeholder="Showtime Editorial"
                    />
                  </Field>
                </div>

                {/* Featured Cover Media */}
                <div className="space-y-3 bg-white dark:bg-gray-700/40 p-4 rounded-xl border border-gray-200 dark:border-gray-600">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-black uppercase tracking-wider text-gray-700 dark:text-gray-300">
                      Featured Cover Media (Optional)
                    </span>
                    <div className="inline-flex gap-1.5">
                      <Button
                        size="sm"
                        variant={storyMediaType === "image" ? "navy" : "secondary"}
                        icon={PhotoIcon}
                        onClick={() => setStoryMediaType("image")}
                        aria-pressed={storyMediaType === "image"}
                      >
                        Image
                      </Button>
                      <Button
                        size="sm"
                        variant={storyMediaType === "youtube" ? "navy" : "secondary"}
                        icon={PlayCircleIcon}
                        onClick={() => setStoryMediaType("youtube")}
                        aria-pressed={storyMediaType === "youtube"}
                      >
                        YouTube
                      </Button>
                    </div>
                  </div>

                  {storyMediaType === "image" ? (
                    <ImageUploadField
                      label="Cover photo *"
                      value={storyImage}
                      onChange={setStoryImage}
                      folder="news"
                      helperText="High-resolution landscape hero banner"
                    />
                  ) : (
                    <div>
                      <Input
                        type="url"
                        aria-label="YouTube video link"
                        value={storyYoutubeUrl}
                        onChange={(e) => setStoryYoutubeUrl(e.target.value)}
                        placeholder="https://www.youtube.com/watch?v=..."
                      />
                      <p className="text-[11px] text-gray-500 dark:text-gray-400 mt-1">
                        Paste YouTube video link for matchday highlights or breakdown.
                      </p>
                    </div>
                  )}
                </div>

                {/* Story Content Editor */}
                <div>
                  <span className="block text-xs font-black uppercase tracking-wider text-gray-700 dark:text-gray-300 mb-1.5">
                    Story Content
                  </span>
                  <RichTextEditor
                    aria-label="Story content"
                    value={storyContent}
                    onChange={setStoryContent}
                  />
                </div>
              </div>
            )}
          </div>

          {/* Bottom Save Action Bar */}
          <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-3 pt-6 border-t border-gray-200 dark:border-gray-700">
            <Button variant="secondary" onClick={leaveEditor}>
              Cancel
            </Button>
            <Button
              onClick={requestSave}
              disabled={busy || !canManage}
              title={canManage ? undefined : "View-only access to Team of the Week"}
            >
              {editingTotwId ? "Save Changes" : "Create & Save"}
            </Button>
          </div>
        </div>
      )}

      {/* ── PLAYER PICKER MODAL (NO RESTRICTIONS) ────────────────────── */}
      {pickingSlotIndex !== null && (
        <Modal
          open
          onClose={() => setPickingSlotIndex(null)}
          title={`Assign Player: ${slots[pickingSlotIndex]?.slot_code} (${slots[pickingSlotIndex]?.unit})`}
          subtitle="Select any player from the roster at admin discretion"
          maxWidth="xl"
        >
            {/* Search & Optional Filters */}
            <div className="p-3 sm:p-4 border-b border-gray-200 dark:border-gray-700 bg-gray-50/50 dark:bg-gray-800/50 space-y-3 shrink-0">
              <Input
                type="text"
                placeholder="Search by player name or jersey #"
                aria-label="Search players"
                icon={MagnifyingGlassIcon}
                value={playerSearchQuery}
                onChange={(e) => setPlayerSearchQuery(e.target.value)}
                autoFocus
              />

              {/* Position Chips for convenience */}
              <div className="flex gap-1.5 overflow-x-auto sm:flex-wrap sm:overflow-visible pb-1 text-xs font-black">
                {[
                  { key: "ALL", label: "All Players" },
                  { key: "FEMALE", label: "Women (Quota)" },
                  { key: "QB", label: "QBs" },
                  { key: "WR", label: "Receivers" },
                  { key: "C", label: "Centers" },
                  { key: "RUSH", label: "Rushers" },
                  { key: "DEF", label: "Defenders" },
                  { key: "S", label: "Safeties" },
                ].map((tab) => (
                  <Button
                    key={tab.key}
                    variant={positionFilter === tab.key ? "primary" : "secondary"}
                    size="sm"
                    onClick={() => setPositionFilter(tab.key)}
                    className="shrink-0"
                  >
                    {tab.key === "FEMALE" && (
                      <FemaleIcon className="w-3.5 h-3.5" aria-hidden="true" />
                    )}
                    {tab.label}
                  </Button>
                ))}
              </div>
            </div>

            {/* Player List */}
            <div className="p-3 sm:p-4 overflow-y-auto overscroll-contain flex-1 min-h-0 divide-y divide-gray-100 dark:divide-gray-700/50 space-y-1">
              {loadingPlayers ? (
                <Loader />
              ) : filteredAvailablePlayers.length === 0 ? (
                <div className="text-center py-8 text-xs font-bold text-gray-400">
                  No players found matching your criteria.
                </div>
              ) : (
                filteredAvailablePlayers.map((player) => {
                  // Check if this player is currently assigned anywhere on the board
                  const assignedSlot = slots.find(
                    (s) => s.player_id === player.id,
                  );
                  const isAssignedToThisSlot =
                    pickingSlotIndex !== null &&
                    slots[pickingSlotIndex]?.player_id === player.id;

                  return (
                    <button
                      key={player.id}
                      type="button"
                      onClick={() =>
                        handleSelectPlayer(pickingSlotIndex, player)
                      }
                      className={`w-full min-h-11 flex items-center justify-between gap-3 p-3 rounded-xl transition-colors text-left group cursor-pointer ${
                        isAssignedToThisSlot
                          ? "bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800"
                          : "hover:bg-gray-50 dark:hover:bg-gray-700/60"
                      }`}
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-10 h-10 rounded-full bg-gray-100 dark:bg-gray-700 overflow-hidden border border-gray-200 dark:border-gray-600 shrink-0">
                          {player.image ? (
                            <img
                              src={player.image}
                              alt={player.name}
                              className="w-full h-full object-cover object-top"
                            />
                          ) : (
                            <div className="w-full h-full flex items-center justify-center text-xs font-black text-gray-400">
                              #{player.jersey_number || "?"}
                            </div>
                          )}
                        </div>
                        <div className="min-w-0">
                          <div className="font-black text-sm text-sffl-navy dark:text-white group-hover:text-sffl-red transition-colors flex flex-wrap items-center gap-x-2">
                            <span>{player.name}</span>
                            {assignedSlot && (
                              <span className="text-[10px] px-1.5 py-0.2 rounded font-bold bg-amber-100 text-amber-800 dark:bg-amber-950/50 dark:text-amber-300">
                                {isAssignedToThisSlot
                                  ? "Current"
                                  : `In ${assignedSlot.slot_code}`}
                              </span>
                            )}
                          </div>
                          <div className="text-xs text-gray-500 dark:text-gray-400 flex flex-wrap items-center gap-x-2">
                            <span className="font-bold text-gray-600 dark:text-gray-300">
                              {player.position}
                            </span>
                            {isFemale(player.gender) && (
                              <span className="inline-flex items-center gap-0.5 text-[10px] font-black px-1.5 py-0.5 rounded bg-amber-50 text-amber-700 border border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800">
                                <FemaleIcon
                                  className="w-3 h-3"
                                  aria-hidden="true"
                                />
                                Female
                              </span>
                            )}
                            {player.team?.name && (
                              <span>• {player.team.name}</span>
                            )}
                            {player.jersey_number && (
                              <span>• #{player.jersey_number}</span>
                            )}
                          </div>
                        </div>
                      </div>
                      <span className="shrink-0 hidden sm:inline-flex items-center gap-1 text-xs font-black text-sffl-red opacity-0 group-hover:opacity-100 transition-opacity">
                        {isAssignedToThisSlot ? (
                          <>
                            Selected{" "}
                            <CheckIcon className="w-4 h-4" aria-hidden="true" />
                          </>
                        ) : (
                          <>
                            {assignedSlot
                              ? `Move to ${slots[pickingSlotIndex]?.slot_code}`
                              : "Select"}{" "}
                            <ArrowRightIcon
                              className="w-4 h-4"
                              aria-hidden="true"
                            />
                          </>
                        )}
                      </span>
                    </button>
                  );
                })
              )}
            </div>
        </Modal>
      )}

      <ConfirmDialog
        open={pendingAction !== null}
        title={dialog.title}
        description={dialog.description}
        body={dialog.body}
        confirmLabel={dialog.confirmLabel}
        tone={dialog.tone}
        icon={dialog.icon}
        pending={busy}
        onConfirm={confirmPendingAction}
        onCancel={() => setPendingAction(null)}
      />
    </div>
  );
};
