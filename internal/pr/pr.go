// Package pr provides functionality to perform analysis and other
// operations on pull requests in GitHub repositories.
package pr

import (
	"math"
	"time"
)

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
	Max BusinessDays `json:"max"`
	Min BusinessDays `json:"min"`
	Avg BusinessDays `json:"avg"`
	P75 BusinessDays `json:"p75"`
	P95 BusinessDays `json:"p95"`
}

// BusinessDays represents a number of business days, as in 8 hours per day.
type BusinessDays float64

// ToBusinessDays converts a time.Duration in business days,
func ToBusinessDays(totalHours time.Duration) BusinessDays {
	const (
		hoursPerWorkingDay = 8.0
		workingDaysPerWeek = 5.0
		totalDaysPerWeek   = 7.0
	)

	// Convert to calendar days first
	calendarDays := totalHours.Hours() / 24.0

	// Estimate business days (excluding weekends)
	businessDays := calendarDays * (workingDaysPerWeek / totalDaysPerWeek)

	// Convert to working days based on hours per day
	return BusinessDays(math.Ceil(businessDays))
}
