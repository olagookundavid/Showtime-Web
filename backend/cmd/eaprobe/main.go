// eaprobe is the proof of concept for reading Pro Clubs matches from EA's
// undocumented feed. It touches no database. It saves every raw response to a
// folder, decodes them, and reports what it found, so we learn what EA really
// returns before building anything on it.
//
// Run it before a friendly, play the friendly, run it again: the second run
// lists the new match and whether both clubs' histories agree on it.
//
//	go run ./cmd/eaprobe -clubs 1111111,2222222
//	go run ./cmd/eaprobe -clubs 1111111,2222222 -type friendlyMatch -out ./eaprobe-out
//
// Be gentle: it spaces requests out and stops at the first 403 or 429.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"showtime-backend/internal/arena/eaclubs"
)

// What the integration brief expects. The report says which of these the feed
// actually sent.
var expectedPlayerKeys = []string{
	"playername", "pos", "rating", "goals", "assists", "shots", "passattempts", "passesmade",
	"tackleattempts", "tacklesmade", "saves", "goalsconceded", "secondsPlayed", "mom",
	"match_event_aggregate_0", "match_event_aggregate_1", "match_event_aggregate_2", "match_event_aggregate_3",
}
var expectedMatchKeys = []string{"matchId", "timestamp", "clubs", "players"}
var expectedClubKeys = []string{"goals", "goalsAgainst", "result"}

func main() {
	platform := flag.String("platform", eaclubs.PlatformPS5, "EA platform identifier")
	clubsFlag := flag.String("clubs", "", "comma separated EA club ids (one or two)")
	matchType := flag.String("type", eaclubs.MatchTypeFriendly, "friendlyMatch, leagueMatch or playoffMatch")
	count := flag.Int("count", eaclubs.MaxMatches, "matches to request (EA caps at 10)")
	out := flag.String("out", "./eaprobe-out", "folder for raw responses")
	ua := flag.String("user-agent", "", "override the User-Agent header (default is an honest probe name)")
	flag.Parse()

	var clubs []string
	for _, c := range strings.Split(*clubsFlag, ",") {
		if c = strings.TrimSpace(c); c != "" {
			clubs = append(clubs, c)
		}
	}
	if len(clubs) == 0 {
		fmt.Fprintln(os.Stderr, "need -clubs <ea club id>[,<ea club id>]")
		os.Exit(1)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}

	client := eaclubs.New()
	if *ua != "" {
		client.UserAgent = *ua
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	stamp := time.Now().UTC().Format("20060102T150405")

	fmt.Printf("platform=%s type=%s clubs=%v\n\n", *platform, *matchType, clubs)

	histories := map[string][]eaclubs.Result{}
	var allMatches []eaclubs.Match
	for _, id := range clubs {
		fmt.Printf("== club %s\n", id)

		if body, err := client.ClubInfo(ctx, *platform, id); err != nil {
			report(err)
		} else {
			save(*out, fmt.Sprintf("info_%s_%s.json", id, stamp), body)
			fmt.Printf("   clubs/info ok (%d bytes)\n", len(body))
		}

		previous := latestSnapshotIDs(*out, id, *matchType)
		body, matches, err := client.Matches(ctx, *platform, id, *matchType, *count)
		if err != nil {
			report(err)
			continue
		}
		save(*out, fmt.Sprintf("matches_%s_%s_%s.json", id, *matchType, stamp), body)
		fmt.Printf("   clubs/matches ok: %d matches (%d bytes)\n", len(matches), len(body))
		allMatches = append(allMatches, matches...)

		for _, m := range matches {
			r, err := eaclubs.Normalize(id, m)
			if err != nil {
				fmt.Printf("   ! %v\n", err)
				continue
			}
			histories[id] = append(histories[id], r)
			mark := "     "
			if previous != nil && !previous[r.EAMatchID] {
				mark = "NEW  "
			}
			fmt.Printf("   %s%s  %s  vs %s  %d-%d  (%d players)\n", mark, r.EAMatchID,
				r.PlayedAt.Format("2006-01-02 15:04Z"), r.OpponentID, r.GoalsFor, r.GoalsAgainst, len(r.Players))
		}
		fmt.Println()
	}

	if len(clubs) == 2 {
		crossCheck(clubs[0], clubs[1], histories)
	}
	fieldReport(allMatches)
	fmt.Printf("\nRaw responses are in %s\n", *out)
}

// crossCheck lists matches between the two clubs and whether both histories
// agree on each.
func crossCheck(a, b string, h map[string][]eaclubs.Result) {
	fmt.Printf("== %s vs %s\n", a, b)
	byIDB := map[string]*eaclubs.Result{}
	for i := range h[b] {
		byIDB[h[b][i].EAMatchID] = &h[b][i]
	}
	found := 0
	for _, ra := range h[a] {
		if ra.OpponentID != b {
			continue
		}
		found++
		v, why := eaclubs.Verify(ra, byIDB[ra.EAMatchID])
		fmt.Printf("   %s  %d-%d  %s %s\n", ra.EAMatchID, ra.GoalsFor, ra.GoalsAgainst, v, why)
	}
	if found == 0 {
		fmt.Println("   no match between these two clubs in either history yet")
	}
	fmt.Println()
}

// fieldReport says which expected fields were seen, and lists unexpected ones.
func fieldReport(ms []eaclubs.Match) {
	if len(ms) == 0 {
		return
	}
	mk, ck, pk := eaclubs.ObservedFields(ms)
	fmt.Println("== fields seen (count = how many objects carried the field)")
	printKeys("match", mk, expectedMatchKeys)
	printKeys("club side", ck, expectedClubKeys)
	printKeys("player", pk, expectedPlayerKeys)
}

func printKeys(label string, seen map[string]int, expected []string) {
	var missing, extra []string
	want := map[string]bool{}
	for _, k := range expected {
		want[k] = true
		if seen[k] == 0 {
			missing = append(missing, k)
		}
	}
	for k, n := range seen {
		if !want[k] {
			extra = append(extra, fmt.Sprintf("%s(%d)", k, n))
		}
	}
	sort.Strings(extra)
	fmt.Printf("   %s: %d fields seen\n", label, len(seen))
	if len(missing) > 0 {
		fmt.Printf("     MISSING (expected, never seen): %s\n", strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		fmt.Printf("     extra: %s\n", strings.Join(extra, ", "))
	}
}

func latestSnapshotIDs(dir, club, matchType string) map[string]bool {
	files, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("matches_%s_%s_*.json", club, matchType)))
	if len(files) == 0 {
		return nil
	}
	sort.Strings(files)
	body, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		return nil
	}
	ms, err := eaclubs.ParseMatches(body)
	if err != nil {
		return nil
	}
	ids := map[string]bool{}
	for _, m := range ms {
		ids[m.MatchID.String()] = true
	}
	return ids
}

func save(dir, name string, body []byte) {
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
		fail(err)
	}
}

func report(err error) {
	var blocked *eaclubs.BlockedError
	if errors.As(err, &blocked) {
		fmt.Printf("   BLOCKED: %v\n   %s\n", blocked, blocked.Body)
		fmt.Println("   EA's edge refused this machine. Stopping: no retries, no tricks.")
		os.Exit(2)
	}
	fmt.Printf("   error: %v\n", err)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
