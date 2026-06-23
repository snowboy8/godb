package core

import (
	"strings"

	"godb/internal/query"
)

type PredicateKind string

const (
	PredicateUnknown  PredicateKind = "unknown"
	PredicateEq       PredicateKind = "eq"
	PredicateNe       PredicateKind = "ne"
	PredicateGt       PredicateKind = "gt"
	PredicateGte      PredicateKind = "gte"
	PredicateLt       PredicateKind = "lt"
	PredicateLte      PredicateKind = "lte"
	PredicateExists   PredicateKind = "exists"
	PredicateContains PredicateKind = "contains"
	PredicateMatches  PredicateKind = "matches"
	PredicateAny      PredicateKind = "any"
)

type PredicateSummary struct {
	Path    string
	Kind    PredicateKind
	Operand string
	Negated bool
}

type QueryPlan struct {
	Table           string
	Query           string
	Options         string
	CanUseCache     bool
	HasSort         bool
	HasWindow       bool
	PredicateCount  int
	EstimatedAccess string
	Predicates      []PredicateSummary
}

type QueryExplain struct {
	Plan    QueryPlan
	Stats   QueryStats
	Preview []Record
}

func (t *Table) Explain(q query.Query, opts SearchOptions) QueryPlan {
	normalized := opts.normalize()
	predicates := summarizePredicates(q.String())
	plan := QueryPlan{
		Table:          t.name,
		Query:          q.String(),
		Options:        normalized.Signature(),
		CanUseCache:    normalized.UseCache,
		HasSort:        len(normalized.OrderBy) > 0,
		HasWindow:      normalized.Offset > 0 || normalized.Limit > 0,
		PredicateCount: len(predicates),
		Predicates:     predicates,
	}
	plan.EstimatedAccess = estimateAccess(plan)
	return plan
}

func (db *DB) Explain(q query.Query, opts SearchOptions) QueryPlan {
	return db.defaultTableHandle().Explain(q, opts)
}

func (t *Table) ExplainAndRun(q query.Query, opts SearchOptions) QueryExplain {
	plan := t.Explain(q, opts)
	records, stats := t.SearchWithStats(q, opts)
	preview := records
	if len(preview) > 10 {
		preview = preview[:10]
	}
	return QueryExplain{
		Plan:    plan,
		Stats:   stats,
		Preview: cloneRecords(preview),
	}
}

func (db *DB) ExplainAndRun(q query.Query, opts SearchOptions) QueryExplain {
	return db.defaultTableHandle().ExplainAndRun(q, opts)
}

func summarizePredicates(signature string) []PredicateSummary {
	fragments := extractFieldPredicates(signature)
	if len(fragments) == 0 {
		return nil
	}

	out := make([]PredicateSummary, 0, len(fragments))
	for _, fragment := range fragments {
		summary := parsePredicateFragment(fragment)
		out = append(out, summary)
	}
	return out
}

func extractFieldPredicates(signature string) []string {
	parts := make([]string, 0)
	current := strings.Builder{}
	depth := 0
	for _, r := range signature {
		switch r {
		case '(':
			depth++
			current.WriteRune(r)
		case ')':
			if depth > 0 {
				depth--
			}
			current.WriteRune(r)
		case ',':
			if depth == 0 {
				part := strings.TrimSpace(current.String())
				if looksLikeFieldPredicate(part) {
					parts = append(parts, part)
				}
				current.Reset()
			} else {
				current.WriteRune(r)
			}
		default:
			current.WriteRune(r)
		}
	}
	part := strings.TrimSpace(current.String())
	if looksLikeFieldPredicate(part) {
		parts = append(parts, part)
	}
	return flattenFragments(parts)
}

func flattenFragments(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch {
		case strings.HasPrefix(part, "and(") && strings.HasSuffix(part, ")"):
			out = append(out, flattenFragments(extractFieldPredicates(strings.TrimSuffix(strings.TrimPrefix(part, "and("), ")")))...)
		case strings.HasPrefix(part, "or(") && strings.HasSuffix(part, ")"):
			out = append(out, flattenFragments(extractFieldPredicates(strings.TrimSuffix(strings.TrimPrefix(part, "or("), ")")))...)
		case strings.HasPrefix(part, "not(") && strings.HasSuffix(part, ")"):
			nested := strings.TrimSuffix(strings.TrimPrefix(part, "not("), ")")
			nestedParts := flattenFragments(extractFieldPredicates(nested))
			for _, nestedPart := range nestedParts {
				out = append(out, "not:"+nestedPart)
			}
		default:
			out = append(out, part)
		}
	}
	return out
}

func looksLikeFieldPredicate(part string) bool {
	if part == "" {
		return false
	}
	if strings.Contains(part, ".eq(") ||
		strings.Contains(part, ".ne(") ||
		strings.Contains(part, ".gt(") ||
		strings.Contains(part, ".gte(") ||
		strings.Contains(part, ".lt(") ||
		strings.Contains(part, ".lte(") ||
		strings.Contains(part, ".exists(") ||
		strings.Contains(part, ".contains(") ||
		strings.Contains(part, ".matches(") ||
		strings.Contains(part, ".any(") {
		return true
	}
	return strings.HasPrefix(part, "and(") || strings.HasPrefix(part, "or(") || strings.HasPrefix(part, "not(")
}

func parsePredicateFragment(fragment string) PredicateSummary {
	summary := PredicateSummary{Kind: PredicateUnknown}
	if strings.HasPrefix(fragment, "not:") {
		summary.Negated = true
		fragment = strings.TrimPrefix(fragment, "not:")
	}

	for _, marker := range []struct {
		token string
		kind  PredicateKind
	}{
		{".eq(", PredicateEq},
		{".ne(", PredicateNe},
		{".gt(", PredicateGt},
		{".gte(", PredicateGte},
		{".lt(", PredicateLt},
		{".lte(", PredicateLte},
		{".exists(", PredicateExists},
		{".contains(", PredicateContains},
		{".matches(", PredicateMatches},
		{".any(", PredicateAny},
	} {
		index := strings.Index(fragment, marker.token)
		if index < 0 {
			continue
		}
		summary.Path = fragment[:index]
		summary.Kind = marker.kind
		summary.Operand = strings.TrimSuffix(fragment[index+len(marker.token):], ")")
		return summary
	}

	summary.Path = fragment
	return summary
}

func estimateAccess(plan QueryPlan) string {
	switch {
	case plan.PredicateCount == 0 && !plan.HasSort && !plan.HasWindow:
		return "full_scan"
	case plan.PredicateCount == 0:
		return "scan_then_shape"
	case plan.HasSort || plan.HasWindow:
		return "filter_sort_window"
	default:
		return "filter_scan"
	}
}
