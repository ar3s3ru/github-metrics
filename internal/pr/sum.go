package pr

import (
	"fmt"
	"log/slog"
	"sort"
	"time"
)

// Summer performs a sum aggregation on pull request metrics.
type Summer struct {
	Logger *slog.Logger
}

// SumRequest defines the parameters for summing pull request metrics
// through a Summer.
type SumRequest struct {
	Level           AggregationLevel
	IncludeMatching bool
}

// SumBucket represents a time bucket for grouping pull requests
// and their associated metrics.
type SumBucket struct {
	StartTime time.Time    `json:"start_time"`
	EndTime   time.Time    `json:"end_time"`
	Sum       BusinessDays `json:"sum_business_days"`
	Count     int64        `json:"count"`
	Matching  []int        `json:"matching,omitempty"`
}

// Sum represents the result of a sum aggregation on pull request metrics.
type Sum struct {
	Buckets []SumBucket `json:"buckets"`
}

// Sum performs the sum aggregation of pull request metrics based
// on the provided request and input dataset.
func (s Summer) Sum(req SumRequest, in <-chan PullRequest) (Sum, error) {
	// Collect all pull requests from the channel
	var prs []PullRequest

	for pr := range in {
		// Only include PRs that have been merged (have merge time)
		if pr.MergeTime != nil {
			prs = append(prs, pr)
		}
	}

	if len(prs) == 0 {
		s.Logger.Debug("No merged pull requests found for aggregation")
		return Sum{}, nil //nolint:exhaustruct // Empty return.
	}

	// Group PRs by time buckets based on aggregation level
	bucketGroups, err := groupPRsByTime(prs, req.Level)
	if err != nil {
		return Sum{}, fmt.Errorf("Aggregate: failed to group PRs by time: %w", err)
	}

	// Create aggregation result
	var result Sum

	for bucketKey, bucketPRs := range bucketGroups {
		var sum time.Duration
		for _, pr := range bucketPRs {
			sum += pr.MergeTime.Sub(pr.CreateTime)
		}

		var matching []int

		// Add matching PRs
		if req.IncludeMatching {
			for _, pr := range bucketPRs {
				matching = append(matching, pr.Number)
			}
		}

		result.Buckets = append(result.Buckets, SumBucket{
			StartTime: bucketKey.startTime,
			EndTime:   bucketKey.endTime,
			Sum:       ToBusinessDays(sum),
			Count:     int64(len(bucketPRs)),
			Matching:  matching,
		})
	}

	// Sort buckets by start time
	sort.Slice(result.Buckets, func(i, j int) bool {
		return result.Buckets[i].StartTime.Before(result.Buckets[j].StartTime)
	})

	return result, nil
}
