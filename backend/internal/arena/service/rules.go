package service

import (
	"context"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
)

// ---- rules (the public rulebook, edited from the organiser's Rules page) --

// RuleSectionInput is a rule section's number, title and place in the rulebook.
type RuleSectionInput struct {
	Number    string `json:"number"`
	Title     string `json:"title"`
	SortOrder int    `json:"sort_order"`
}

func validateRuleSection(in RuleSectionInput) (store.RuleSectionInput, error) {
	number := cleanText(in.Number)
	if number == "" || len(number) > 10 {
		return store.RuleSectionInput{}, badRequest("Give the section a number up to 10 characters, like \"1.0\".")
	}
	title := cleanText(in.Title)
	if len(title) < 2 || len(title) > 120 {
		return store.RuleSectionInput{}, badRequest("Give the section a title of 2 to 120 characters.")
	}
	return store.RuleSectionInput{Number: number, Title: title, SortOrder: in.SortOrder}, nil
}

// RuleItemInput is one rule's number, text and place within its section.
type RuleItemInput struct {
	Number    string `json:"number"`
	Body      string `json:"body"`
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"active"`
}

func validateRuleItem(in RuleItemInput) (store.RuleItemInput, error) {
	number := cleanText(in.Number)
	if number == "" || len(number) > 10 {
		return store.RuleItemInput{}, badRequest("Give the rule a number up to 10 characters, like \"1.1\".")
	}
	body := cleanText(in.Body)
	if body == "" || len(body) > 4000 {
		return store.RuleItemInput{}, badRequest("Give the rule text, up to 4000 characters.")
	}
	return store.RuleItemInput{Number: number, Body: body, SortOrder: in.SortOrder, Active: in.Active}, nil
}

// AdminRules is every rule section and every rule under it, active or not, for
// the organiser's Rules page.
func (s *Service) AdminRules(ctx context.Context) ([]domain.RuleSection, error) {
	out, err := s.store.ListRuleSections(ctx)
	return out, s.wrap(err, "rules")
}

// PublicRules is the rulebook as visitors see it: only active rules, and only
// sections that still have at least one.
func (s *Service) PublicRules(ctx context.Context) ([]domain.RuleSection, error) {
	all, err := s.store.ListRuleSections(ctx)
	if err != nil {
		return nil, s.wrap(err, "rules")
	}
	out := make([]domain.RuleSection, 0, len(all))
	for _, sec := range all {
		active := make([]domain.RuleItem, 0, len(sec.Items))
		for _, it := range sec.Items {
			if it.Active {
				active = append(active, it)
			}
		}
		if len(active) == 0 {
			continue
		}
		sec.Items = active
		out = append(out, sec)
	}
	return out, nil
}

func (s *Service) CreateRuleSection(ctx context.Context, in RuleSectionInput) (*domain.RuleSection, error) {
	v, err := validateRuleSection(in)
	if err != nil {
		return nil, err
	}
	sec, err := s.store.CreateRuleSection(ctx, v)
	return sec, s.wrap(err, "rule section")
}

func (s *Service) UpdateRuleSection(ctx context.Context, id string, in RuleSectionInput) (*domain.RuleSection, error) {
	v, err := validateRuleSection(in)
	if err != nil {
		return nil, err
	}
	sec, err := s.store.UpdateRuleSection(ctx, id, v)
	return sec, s.wrap(err, "Rule section")
}

func (s *Service) DeleteRuleSection(ctx context.Context, id string) error {
	return s.wrap(s.store.DeleteRuleSection(ctx, id), "Rule section")
}

func (s *Service) CreateRuleItem(ctx context.Context, sectionID string, in RuleItemInput) (*domain.RuleItem, error) {
	v, err := validateRuleItem(in)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.GetRuleSection(ctx, sectionID); err != nil {
		return nil, s.wrap(err, "Rule section")
	}
	it, err := s.store.CreateRuleItem(ctx, sectionID, v)
	return it, s.wrap(err, "rule")
}

func (s *Service) UpdateRuleItem(ctx context.Context, id string, in RuleItemInput) (*domain.RuleItem, error) {
	v, err := validateRuleItem(in)
	if err != nil {
		return nil, err
	}
	it, err := s.store.UpdateRuleItem(ctx, id, v)
	return it, s.wrap(err, "Rule")
}

func (s *Service) DeleteRuleItem(ctx context.Context, id string) error {
	return s.wrap(s.store.DeleteRuleItem(ctx, id), "Rule")
}
