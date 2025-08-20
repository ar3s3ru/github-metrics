package pr

import (
	"fmt"
	"log/slog"
	"sort"
	"time"
)

// Summarizer performs a sum aggregation on pull request metrics.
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
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Sum       string    `json:"sum"`
	Count     int64     `json:"count"`
	Matching  []int     `json:"matching,omitempty"`
}

// Sum represents the result of a sum aggregation on pull request metrics.
type Sum struct {
	Buckets []SumBucket `json:"buckets"`
}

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
		return Sum{}, nil
	}

	// Group PRs by time buckets based on aggregation level
	bucketGroups, err := groupPRsByTime(prs, req.Level)
	if err != nil {
		return Sum{}, fmt.Errorf("Aggregate: failed to group PRs by time: %w", err)
	}

	// Create aggregation result
	var result Sum
	for bucketKey, bucketPRs := range bucketGroups {
		bucket := SumBucket{
			StartTime: bucketKey.startTime,
			EndTime:   bucketKey.endTime,
		}

		var sum time.Duration
		for _, pr := range bucketPRs {
			sum += pr.MergeTime.Sub(pr.CreateTime)
		}

		bucket.Sum = sum.String()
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
