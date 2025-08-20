// Package pr provides functionality to perform analysis and other
// operations on pull requests in GitHub repositories.
package pr

// AggregationLevel defines different levels of aggregation for pull request metrics.
type AggregationLevel int

// All the supported aggregation levels.
const (
	AggregationLevelTotal AggregationLevel = iota
	AggregationLevelByMonth
	AggregationLevelByQuarter
	AggregationLevelByYear
)

// Stat represents statistical measures at different levels.
type Stat struct {
	Max string `json:"max"`
	Min string `json:"min"`
	Avg string `json:"avg"`
	P75 string `json:"p75"`
	P95 string `json:"p95"`
}
