package store

import (
	"context"

	"showtime-backend/internal/arena/domain"
)

const ruleSectionCols = `rs.id, rs.number, rs.title, rs.sort_order, rs.created_at, rs.updated_at`
const ruleItemCols = `ri.id, ri.section_id, ri.number, ri.body, ri.sort_order, ri.is_active, ri.created_at, ri.updated_at`

func scanRuleSection(row interface{ Scan(dest ...any) error }) (domain.RuleSection, error) {
	var s domain.RuleSection
	err := row.Scan(&s.ID, &s.Number, &s.Title, &s.SortOrder, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

func scanRuleItem(row interface{ Scan(dest ...any) error }) (domain.RuleItem, error) {
	var it domain.RuleItem
	err := row.Scan(&it.ID, &it.SectionID, &it.Number, &it.Body, &it.SortOrder, &it.Active, &it.CreatedAt, &it.UpdatedAt)
	return it, err
}

// ListRuleSections returns every rule section, in order, each with every item
// under it (active and inactive) also in order. Callers that serve the public
// rulebook are responsible for dropping inactive items themselves.
func (s *Store) ListRuleSections(ctx context.Context) ([]domain.RuleSection, error) {
	rows, err := s.db.Query(ctx, `SELECT `+ruleSectionCols+` FROM arena_rule_sections rs ORDER BY rs.sort_order, rs.number`)
	if err != nil {
		return nil, err
	}
	sections := []domain.RuleSection{}
	byID := map[string]int{}
	for rows.Next() {
		sec, err := scanRuleSection(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		sec.Items = []domain.RuleItem{}
		byID[sec.ID] = len(sections)
		sections = append(sections, sec)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	items, err := s.db.Query(ctx, `SELECT `+ruleItemCols+` FROM arena_rule_items ri ORDER BY ri.sort_order, ri.number`)
	if err != nil {
		return nil, err
	}
	defer items.Close()
	for items.Next() {
		it, err := scanRuleItem(items)
		if err != nil {
			return nil, err
		}
		if i, ok := byID[it.SectionID]; ok {
			sections[i].Items = append(sections[i].Items, it)
		}
	}
	return sections, items.Err()
}

func (s *Store) GetRuleSection(ctx context.Context, id string) (*domain.RuleSection, error) {
	sec, err := scanRuleSection(s.db.QueryRow(ctx, `SELECT `+ruleSectionCols+` FROM arena_rule_sections rs WHERE rs.id = $1`, id))
	if err != nil {
		return nil, notFound(err)
	}
	return &sec, nil
}

func (s *Store) GetRuleItem(ctx context.Context, id string) (*domain.RuleItem, error) {
	it, err := scanRuleItem(s.db.QueryRow(ctx, `SELECT `+ruleItemCols+` FROM arena_rule_items ri WHERE ri.id = $1`, id))
	if err != nil {
		return nil, notFound(err)
	}
	return &it, nil
}

// RuleSectionInput is what a rule section is created or updated from.
type RuleSectionInput struct {
	Number    string
	Title     string
	SortOrder int
}

func (s *Store) CreateRuleSection(ctx context.Context, in RuleSectionInput) (*domain.RuleSection, error) {
	sec, err := scanRuleSection(s.db.QueryRow(ctx, `
		INSERT INTO arena_rule_sections AS rs (number, title, sort_order)
		VALUES ($1, $2, $3) RETURNING `+ruleSectionCols, in.Number, in.Title, in.SortOrder))
	if err != nil {
		return nil, err
	}
	sec.Items = []domain.RuleItem{}
	return &sec, nil
}

func (s *Store) UpdateRuleSection(ctx context.Context, id string, in RuleSectionInput) (*domain.RuleSection, error) {
	sec, err := scanRuleSection(s.db.QueryRow(ctx, `
		UPDATE arena_rule_sections AS rs SET number = $2, title = $3, sort_order = $4, updated_at = NOW()
		WHERE rs.id = $1 RETURNING `+ruleSectionCols, id, in.Number, in.Title, in.SortOrder))
	if err != nil {
		return nil, notFound(err)
	}
	return &sec, nil
}

func (s *Store) DeleteRuleSection(ctx context.Context, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM arena_rule_sections WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RuleItemInput is what a rule item is created or updated from.
type RuleItemInput struct {
	Number    string
	Body      string
	SortOrder int
	Active    bool
}

func (s *Store) CreateRuleItem(ctx context.Context, sectionID string, in RuleItemInput) (*domain.RuleItem, error) {
	it, err := scanRuleItem(s.db.QueryRow(ctx, `
		INSERT INTO arena_rule_items AS ri (section_id, number, body, sort_order, is_active)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+ruleItemCols, sectionID, in.Number, in.Body, in.SortOrder, in.Active))
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *Store) UpdateRuleItem(ctx context.Context, id string, in RuleItemInput) (*domain.RuleItem, error) {
	it, err := scanRuleItem(s.db.QueryRow(ctx, `
		UPDATE arena_rule_items AS ri SET number = $2, body = $3, sort_order = $4, is_active = $5, updated_at = NOW()
		WHERE ri.id = $1 RETURNING `+ruleItemCols, id, in.Number, in.Body, in.SortOrder, in.Active))
	if err != nil {
		return nil, notFound(err)
	}
	return &it, nil
}

func (s *Store) DeleteRuleItem(ctx context.Context, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM arena_rule_items WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
