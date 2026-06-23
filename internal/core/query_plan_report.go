package core

import (
	"fmt"
	"sort"
	"strings"
)

type PlanIssueLevel string

const (
	PlanInfo    PlanIssueLevel = "info"
	PlanWarning PlanIssueLevel = "warning"
)

type PlanIssue struct {
	Level   PlanIssueLevel
	Code    string
	Message string
}

type PlanReport struct {
	Plan         QueryPlan
	Summary      string
	PredicateMap map[string][]PredicateSummary
	Issues       []PlanIssue
}

func BuildPlanReport(plan QueryPlan) PlanReport {
	report := PlanReport{
		Plan:         plan,
		PredicateMap: groupPredicatesByPath(plan.Predicates),
	}
	report.Issues = analyzePlan(plan)
	report.Summary = summarizePlan(plan, report.Issues)
	return report
}

func FormatPlan(plan QueryPlan) string {
	return BuildPlanReport(plan).String()
}

func (r PlanReport) String() string {
	lines := []string{
		"table: " + r.Plan.Table,
		"query: " + r.Plan.Query,
		"options: " + r.Plan.Options,
		"estimated_access: " + r.Plan.EstimatedAccess,
		"summary: " + r.Summary,
	}

	if len(r.Plan.Predicates) > 0 {
		lines = append(lines, "predicates:")
		for _, predicate := range r.Plan.Predicates {
			line := "  - " + predicate.Path + " " + string(predicate.Kind)
			if predicate.Operand != "" {
				line += " " + predicate.Operand
			}
			if predicate.Negated {
				line += " [negated]"
			}
			lines = append(lines, line)
		}
	}

	if len(r.Issues) > 0 {
		lines = append(lines, "issues:")
		for _, issue := range r.Issues {
			lines = append(lines, fmt.Sprintf("  - [%s] %s: %s", issue.Level, issue.Code, issue.Message))
		}
	}

	return joinLines(lines)
}

func groupPredicatesByPath(predicates []PredicateSummary) map[string][]PredicateSummary {
	grouped := make(map[string][]PredicateSummary)
	for _, predicate := range predicates {
		grouped[predicate.Path] = append(grouped[predicate.Path], predicate)
	}
	for path := range grouped {
		sort.SliceStable(grouped[path], func(i, j int) bool {
			if grouped[path][i].Kind == grouped[path][j].Kind {
				return grouped[path][i].Operand < grouped[path][j].Operand
			}
			return grouped[path][i].Kind < grouped[path][j].Kind
		})
	}
	return grouped
}

func analyzePlan(plan QueryPlan) []PlanIssue {
	issues := make([]PlanIssue, 0)

	if plan.PredicateCount == 0 {
		issues = append(issues, PlanIssue{
			Level:   PlanInfo,
			Code:    "full_scan",
			Message: "查询没有过滤条件，将扫描整张表",
		})
	}
	if plan.HasSort && plan.PredicateCount == 0 {
		issues = append(issues, PlanIssue{
			Level:   PlanWarning,
			Code:    "sort_after_scan",
			Message: "查询会先扫描全部记录，再进行排序",
		})
	}
	if plan.HasWindow && !plan.HasSort {
		issues = append(issues, PlanIssue{
			Level:   PlanInfo,
			Code:    "window_without_sort",
			Message: "分页窗口未显式排序，结果稳定性依赖记录顺序",
		})
	}
	if plan.HasWindow && plan.PredicateCount == 0 {
		issues = append(issues, PlanIssue{
			Level:   PlanWarning,
			Code:    "window_after_scan",
			Message: "分页会在全表扫描后生效",
		})
	}
	if !plan.CanUseCache {
		issues = append(issues, PlanIssue{
			Level:   PlanInfo,
			Code:    "cache_disabled",
			Message: "当前查询未启用结果缓存",
		})
	}
	if conflictingPredicates(plan.Predicates) {
		issues = append(issues, PlanIssue{
			Level:   PlanWarning,
			Code:    "predicate_overlap",
			Message: "同一路径上存在多个过滤条件，建议检查是否有冗余或冲突",
		})
	}
	return issues
}

func summarizePlan(plan QueryPlan, issues []PlanIssue) string {
	parts := make([]string, 0, 5)
	parts = append(parts, "predicate_count="+fmt.Sprintf("%d", plan.PredicateCount))
	if plan.HasSort {
		parts = append(parts, "sorted")
	}
	if plan.HasWindow {
		parts = append(parts, "windowed")
	}
	if plan.CanUseCache {
		parts = append(parts, "cacheable")
	}
	if len(issues) > 0 {
		parts = append(parts, "issues="+fmt.Sprintf("%d", len(issues)))
	}
	return strings.Join(parts, ", ")
}

func conflictingPredicates(predicates []PredicateSummary) bool {
	seen := make(map[string]int)
	for _, predicate := range predicates {
		if predicate.Path == "" {
			continue
		}
		seen[predicate.Path]++
		if seen[predicate.Path] > 1 {
			return true
		}
	}
	return false
}
