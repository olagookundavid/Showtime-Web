-- +goose Up

-- Arena rules: the league's standing rulebook (eligibility, gameplay, restarts,
-- results and disputes), editable from the organiser's Rules page and shown on
-- the public site. One global rulebook, not tied to a season.
-- Clubs Arena migration (tagged "arena" in the file name so the product's files
-- are easy to find and lift out later: ls *_arena_*.sql).

-- A section is one numbered heading (e.g. "1.0 Administration and eligibility").
CREATE TABLE IF NOT EXISTS arena_rule_sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    number TEXT NOT NULL,
    title TEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- A rule under a section (e.g. "1.1"). is_active lets an admin draft or retire a
-- rule without losing its text. A rule with sub-points keeps them as separate
-- lines within body, rather than as further rows.
CREATE TABLE IF NOT EXISTS arena_rule_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    section_id UUID NOT NULL REFERENCES arena_rule_sections(id) ON DELETE CASCADE,
    number TEXT NOT NULL,
    body TEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_arena_rule_items_section ON arena_rule_items (section_id, sort_order);

INSERT INTO arena_rule_sections (number, title, sort_order) VALUES
    ('0.0', 'Overview', 0),
    ('1.0', 'Administration and eligibility', 1),
    ('2.0', 'Height limits and player builds', 2),
    ('3.0', 'Readiness and hosting', 3),
    ('4.0', 'Poor connection, early restarts', 4),
    ('5.0', 'Set pieces and goalkeeper protection', 5),
    ('6.0', 'Chip shots and time wasting', 6),
    ('7.0', 'Points', 7),
    ('8.0', 'Timing, defaults and penalties', 8),
    ('9.0', 'Recordings and results', 9);

INSERT INTO arena_rule_items (section_id, number, body, sort_order) VALUES
    ((SELECT id FROM arena_rule_sections WHERE number = '0.0'), '0.1', 'These rules govern eligibility, gameplay, restarts, results and disputes. They apply to every registered player, manager and team. Before registration closes, the organiser must publish the event name, game edition, platform, schedule, divisions, roster deadline, qualification places and official communication channel.', 0),

    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.1', 'Managers are responsible for their team''s conduct, registration, punctuality, recordings and result submissions. Only a manager or nominated captain may lodge a formal claim. Administrators must not decide disputes involving their own team.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.2', 'All players must be registered and approved under their correct gaming accounts before playing. Impersonation, account sharing and unregistered players are prohibited.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.3', 'A player may represent only one team across all divisions and stages of this tournament.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.4', 'Transfers require an open transfer window, player acceptance and registration approval. Pending or rejected contracts do not establish eligibility. A player who has already appeared remains tied to that team for this tournament; a later transfer may apply to future competitions.', 3),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.5', 'Teams must start with at least nine human players, including a human goalkeeper. The ANY position is optional. The minimum applies to every restart. Subsequent in-match disconnections do not automatically invalidate play.', 4),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.6', 'Submit the starting team sheet and formation at least ten minutes before the fixture. Formation changes are permitted if height rules remain satisfied. Live substitutions are prohibited. Permitted restarts may restore disconnected starters but cannot introduce replacement players.', 5),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.7', 'An ineligible player, impersonation or live substitution results in a default loss for the affected fixture.', 6),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.8', 'Maximum of 15 players per team and each team gets two releases per season. No player can be signed once playoffs starts.', 7),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.9', 'Each team must declare their respective EU/non-NG server players ahead. In cases where the away team has no EU and the home team has an EU player, the away team would be responsible for hosting.', 8),
    ((SELECT id FROM arena_rule_sections WHERE number = '1.0'), '1.10', 'GK is a must for all teams.', 9),

    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.1', E'Heights must be recorded in imperial format:\nGoalkeeper - 6ft 4\nUp to three designated centre backs - 6ft 2\nOne designated defensive midfielder in a back-four formation - 6ft 2\nAll other outfield players, including fullbacks and wingbacks - 5ft 10\nWildcard player - can be any player in the team - 6ft', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.2', 'A back-four formation permits two centre backs and one designated defensive midfielder at 6ft 2 inches. A back-three or back-five formation permits three centre backs at 6ft 2 inches. There can be one outfield player at 6ft per team. A player above 5ft 10 inches cannot move into a role that does not qualify for the taller allowance and cannot push up to play as a striker before the 75th minute. Submitted positions and roles actually played must comply.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.3', 'Perk glitches, manipulated builds, unauthorised software and deliberate exploitation of game bugs are prohibited. Otherwise permitted perks remain allowed unless the event notice explicitly bans them.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.4', 'At half-time, each team must record the score and every player''s identity, height and perks. Record equivalent checks during shortened continuation matches and retain the starting team sheet.', 3),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.5', 'Either team may request build evidence through the official channel within five minutes of the first result submission. Reposting a result does not restart the deadline. Both teams retain this right after a half-time restart.', 4),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.6', 'A display glitch alone does not establish a breach. Record the error, ask teammates to try accessing the information and promptly notify the administrator. Provide alternative evidence where available. Do not abandon a live match merely to collect heights. Unexplained refusal to provide available evidence may be sanctioned separately.', 5),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.7', 'A proven height breach or prohibited build results in a replay of the match and 1 goal awarded for every player that breached the height rule. The decision to replay the match lies with the team that has not breached the height rule. Where both teams breached the height rule, the match must be replayed. A default is only handed if more than 2 players breach the height rule.', 6),
    ((SELECT id FROM arena_rule_sections WHERE number = '2.0'), '2.8', 'Breaching the height rule more than twice in the season results in a 1-point deduction.', 7),

    ((SELECT id FROM arena_rule_sections WHERE number = '3.0'), '3.1', 'Teams have a 10-minute readiness allowance after the scheduled kickoff. To claim a no-show, a team must show that it was ready and attempted to contact its opponent. Failure to meet the minimum player count within this allowance, including after an authorised restart, results in a default unless an administrator confirms a wider technical problem.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '3.0'), '3.2', 'Confirm the opponent, kits and settings before kickoff. Raise hosting disputes before play begins.', 1),

    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.1', 'A captain may request a connection restart before the in-game clock reaches 10:00. Notify the opponent and leave while the ball is dead or safely away from an immediate scoring opportunity. A timely request remains valid where the team reasonably waits for the first safe stoppage. Record the timing and reason.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.2', 'No more than three early connection restarts are permitted per fixture in total. After the third restart, the next attempt must be played despite individual lag. Administrators may suspend play for a widespread server failure. Deliberately causing disconnections is misconduct.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.3', 'Goals scored before an authorised early restart carry forward if the conceding team had at least nine human players connected when the goal was scored. A team cannot deliberately leave during an attack to erase a goal. Administrators review the full sequence where avoidance is alleged.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.4', 'Managers must record the retained score before restarting. An early connection restart begins a fresh 90-minute match, with valid carried goals added to the result. Disallowed goals never carry forward.', 3),
    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.5', 'After the early restart window, individual connection problems do not permit immediate abandonment. Continue until an authorised break.', 4),
    ((SELECT id FROM arena_rule_sections WHERE number = '4.0'), '4.6', 'Where sync errors require repeated attempts, each team may use a direct long kickoff once across those attempts. Later kickoffs must be played short and built from the back. This restriction does not apply in extra time. An attributable goal may be removed for a proven breach; repeated deliberate breaches may result in a default.', 5),

    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.1', 'Deliberately tackling, pushing or knocking over an opponent before a set piece is taken is prohibited. A missed tackle animation alone does not justify a penalty. Evidence must establish contact and its effect.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.2', 'If prohibited contact directly creates a goal, remove that goal. If it materially prevents a clear scoring opportunity, repeatedly disrupts play or makes a fair result impossible, an administrator may order a continuation, replay or default, explaining the remedy in writing.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.3', 'At attacking set pieces, no more than one attacker may stand near the goalkeeper. That attacker must remain stationary, avoid contact and stay outside the six-yard box.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.4', 'Attackers must not run into, bump, surround or circle the goalkeeper. Stationary attackers may occupy positions in the goalkeeper''s anticipated path outside the six-yard box, provided they respect the one-player-near-the-goalkeeper limit. Moving into the goalkeeper or coordinating an obstructive ring is prohibited. These positioning restrictions apply to set pieces; ordinary legal open-play challenges remain subject to the game''s rules and the exploit ban.', 3),
    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.5', 'At free kicks, defenders must respect the required distance. No defender may stand on the goal line between the posts; the goalkeeper may do so. Obstructive animations and tackles before the kick are prohibited.', 4),
    ((SELECT id FROM arena_rule_sections WHERE number = '5.0'), '5.6', 'Remove a goal directly caused by prohibited interference. Do not award a goal for an opportunity that might have been scored. Defensive misconduct may justify a continuation, replay or default where its effect warrants that remedy.', 5),

    ((SELECT id FROM arena_rule_sections WHERE number = '6.0'), '6.1', 'A direct chip-shot goal is disallowed unless the opposing goalkeeper was outside the penalty area when the shot was taken. Measure the exception at the moment of the shot.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '6.0'), '6.2', 'Ordinary lofted passes and crosses followed by a separate legal finish are permitted. Disguising a chip-shot action does not avoid the restriction.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '6.0'), '6.3', 'Deliberately keeping the ball in a corner, or repeatedly shielding it without a reasonable attempt to play, solely to run down the clock, is prohibited. Normal possession, backward passing and protecting the ball while seeking a pass are allowed.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '6.0'), '6.4', 'A time-wasting claim must show the sustained sequence and match context. An isolated short clip is insufficient to establish intent. Proven deliberate time wasting results in a one-goal deduction. Time wasting happens when the ball is held around the corner flag and guarded away from the opponent.', 3),

    ((SELECT id FROM arena_rule_sections WHERE number = '7.0'), '7.1', 'There will be three points for a win, one for a draw and zero for a loss. Knockout fixtures must produce a winner.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '7.0'), '7.2', E'Group teams level on points are ranked by:\nHead-to-head points.\nHead-to-head goal difference.\nOverall goal difference.\nOverall goals scored.', 1),

    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.1', 'Only an Admin can award a default. Defaults are the last resort and are only awarded when every other effort to remedy the situation has been explored.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.2', 'There will be 2 matches per gameday: 11pm and 11:30pm Lagos time.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.3', 'A default loss is recorded as 3-0. If the innocent team already holds a valid result with a goal difference greater than three, retain that result. Remove invalid goals before comparison. Administrative goals are not credited to players.', 2),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.4', 'Where both teams commit default offences, an administrator may declare a double forfeit: neither receives points or goal-difference credit.', 3),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.5', 'A height violation leads to a 2-goal deduction. A height check must be called on or before half-time, or it can no longer be called.', 4),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.6', 'A playstyle violation leads to a 1-goal deduction and 1 goal for each player that violated the playstyle.', 5),
    ((SELECT id FROM arena_rule_sections WHERE number = '8.0'), '8.7', 'All games must start on time. A team may call for a 10-minute delay, but afterwards the game must be played or a default is handed to the late team.', 6),

    ((SELECT id FROM arena_rule_sections WHERE number = '9.0'), '9.1', 'Every team must have at least one player record or stream the full fixture with an accessible replay. Include restarts, half-time checks, extra time and penalties. A live stream without a retrievable recording is insufficient.', 0),
    ((SELECT id FROM arena_rule_sections WHERE number = '9.0'), '9.2', 'Retain evidence until seven days after the match ends or until all disputes and appeals are resolved, whichever is later. Recording failure may be sanctioned separately but does not automatically prove an alleged gameplay offence.', 1),
    ((SELECT id FROM arena_rule_sections WHERE number = '9.0'), '9.3', 'Submit or confirm results within five minutes of the final whistle. Show carried goals, continuation scores and the combined regulation score. Record shootouts separately. Mark disputed results as provisional.', 2);

-- The organiser's Rules page (feature "arena_rules"), same as every other
-- Clubs Arena feature granted to the arena_admin role in 143_arena_roles.sql.
INSERT INTO role_permissions (role_key, feature, level)
SELECT 'arena_admin', 'arena_rules', 'full'
WHERE EXISTS (SELECT 1 FROM roles WHERE key = 'arena_admin')
ON CONFLICT (role_key, feature) DO NOTHING;

-- +goose Down

DELETE FROM role_permissions WHERE feature = 'arena_rules';
DROP TABLE IF EXISTS arena_rule_items;
DROP TABLE IF EXISTS arena_rule_sections;
