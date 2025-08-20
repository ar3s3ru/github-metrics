package pr

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"time"
)

// Summarizer performs a summary aggregation on pull request metrics.
type Summarizer struct {
	Logger *slog.Logger
}

// SummaryRequest defines the parameters for summarizing pull request metrics
// through a Summarizer.
type SummaryRequest struct {
	Level           AggregationLevel
	IncludeMatching bool
}

// SummaryBucket represents a time bucket for grouping pull requests
// and their associated metrics.
type SummaryBucket struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	LeadTime  Stat      `json:"lead_time"`
	Count     int64     `json:"count"`
	Matching  []int     `json:"matching,omitempty"`
}

// Summary represents the result of a summary aggregation on pull request metrics.
type Summary struct {
	Buckets []SummaryBucket `json:"buckets"`
}

// Aggregate performs the aggregation of pull request metrics based
// on the provided request and input dataset.
func (a Summarizer) Aggregate(req SummaryRequest, in <-chan PullRequest) (Summary, error) {
	// Collect all pull requests from the channel
	var prs []PullRequest

	for pr := range in {
		// Only include PRs that have been merged (have merge time)
		if pr.MergeTime != nil {
			prs = append(prs, pr)
		}
	}

	if len(prs) == 0 {
		a.Logger.Debug("No merged pull requests found for aggregation")
		return Summary{}, nil
	}

	// Group PRs by time buckets based on aggregation level
	bucketGroups, err := a.groupPRsByTime(prs, req.Level)
	if err != nil {
		return Summary{}, fmt.Errorf("Aggregate: failed to group PRs by time: %w", err)
	}

	// Create aggregation result
	var result Summary
	for bucketKey, bucketPRs := range bucketGroups {
		bucket := SummaryBucket{
			StartTime: bucketKey.startTime,
			EndTime:   bucketKey.endTime,
		}

		// Calculate lead times for this bucket
		leadTimes := make([]time.Duration, 0, len(bucketPRs))
		for _, pr := range bucketPRs {
			leadTime := pr.MergeTime.Sub(pr.CreateTime)
			leadTimes = append(leadTimes, leadTime)
		}

		// Calculate statistics
		stats, err := a.calculateLeadTimeStatistics(leadTimes)
		if err != nil {
			return Summary{}, fmt.Errorf("Aggregate: failed to calculate statistics for bucket %v-%v: %w",
				bucket.StartTime, bucket.EndTime, err)
		}

		bucket.LeadTime = stats
		bucket.Count = int64(len(bucketPRs))

		// Add matching PRs
		if req.IncludeMatching {
			for _, pr := range bucketPRs {
				bucket.Matching = append(bucket.Matching, pr.Number)
			}
		}

		result.Buckets = append(result.Buckets, bucket)
	}

	// Sort buckets by start time
	sort.Slice(result.Buckets, func(i, j int) bool {
		return result.Buckets[i].StartTime.Before(result.Buckets[j].StartTime)
	})

	return result, nil
}

// bucketKey represents a time bucket for grouping pull requests
type bucketKey struct {
	startTime time.Time
	endTime   time.Time
}

// groupPRsByTime groups pull requests by time buckets based on aggregation level
func (a Summarizer) groupPRsByTime(prs []PullRequest, level AggregationLevel) (map[bucketKey][]PullRequest, error) {
	groups := make(map[bucketKey][]PullRequest)

	for _, pr := range prs {
		key, err := a.getBucketKey(pr.CreateTime, level)
		if err != nil {
			return nil, fmt.Errorf("groupPRsByTime: failed to get bucket key for PR #%d: %w", pr.Number, err)
		}

		groups[key] = append(groups[key], pr)
	}

	return groups, nil
}

// getBucketKey determines the bucket key for a given time and aggregation level
func (a Summarizer) getBucketKey(t time.Time, level AggregationLevel) (bucketKey, error) {
	switch level {
	case AggregationLevelTotal:
		// Single bucket containing everything - use min/max time bounds
		return bucketKey{
			startTime: time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC),
			endTime:   time.Date(3000, 12, 31, 23, 59, 59, 0, time.UTC),
		}, nil

	case AggregationLevelByMonth:
		year, month, _ := t.Date()
		startTime := time.Date(year, month, 1, 0, 0, 0, 0, t.Location())
		endTime := startTime.AddDate(0, 1, 0).Add(-time.Nanosecond)

		return bucketKey{startTime: startTime, endTime: endTime}, nil

	case AggregationLevelByQuarter:
		year, month, _ := t.Date()
		// Calculate quarter start month (1, 4, 7, 10)
		quarterStartMonth := ((int(month)-1)/3)*3 + 1
		startTime := time.Date(year, time.Month(quarterStartMonth), 1, 0, 0, 0, 0, t.Location())
		endTime := startTime.AddDate(0, 3, 0).Add(-time.Nanosecond)

		return bucketKey{startTime: startTime, endTime: endTime}, nil

	case AggregationLevelByYear:
		year, _, _ := t.Date()
		startTime := time.Date(year, 1, 1, 0, 0, 0, 0, t.Location())
		endTime := startTime.AddDate(1, 0, 0).Add(-time.Nanosecond)

		return bucketKey{startTime: startTime, endTime: endTime}, nil

	default:
		return bucketKey{}, fmt.Errorf("getBucketKey: unsupported aggregation level: %v", level)
	}
}

// calculateLeadTimeStatistics calculates statistical measures for lead times
func (a Summarizer) calculateLeadTimeStatistics(leadTimes []time.Duration) (Stat, error) {
	var stats Stat

	if len(leadTimes) == 0 {
		return stats, fmt.Errorf("calculateLeadTimeStatistics: no lead times provided")
	}

	// Sort lead times for percentile calculations
	sortedTimes := make([]time.Duration, len(leadTimes))
	copy(sortedTimes, leadTimes)
	slices.Sort(sortedTimes)

	// Calculate min and max
	smin := sortedTimes[0]
	smax := sortedTimes[len(sortedTimes)-1]

	// Calculate average
	var total time.Duration
	for _, lt := range leadTimes {
		total += lt
	}

	savg := total / time.Duration(len(leadTimes))

	// Calculate P75 (75th percentile)
	p75Index := int(math.Ceil(0.75*float64(len(sortedTimes)))) - 1
	if p75Index < 0 {
		p75Index = 0
	} else if p75Index >= len(sortedTimes) {
		p75Index = len(sortedTimes) - 1
	}

	p75 := sortedTimes[p75Index]

	// Calculate P95 (95th percentile)
	p95Index := int(math.Ceil(0.95*float64(len(sortedTimes)))) - 1
	if p95Index < 0 {
		p95Index = 0
	} else if p95Index >= len(sortedTimes) {
		p95Index = len(sortedTimes) - 1
	}

	p95 := sortedTimes[p95Index]

	return Stat{
		Max: smax.String(),
		Min: smin.String(),
		Avg: savg.String(),
		P75: p75.String(),
		P95: p95.String(),
	}, nil
}
