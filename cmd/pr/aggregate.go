package pr

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v2"
)

//nolint:exhaustruct // Other fields are unnecessary.
var aggregateCommand = &cli.Command{
	Name:   "aggregate",
	Usage:  "Aggregate pull request metrics from stdin",
	Action: runAggregate,
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:  "per-quarter",
			Usage: "Aggregate metrics per quarter",
		},
		&cli.BoolFlag{
			Name:  "per-month",
			Usage: "Aggregate metrics per month",
		},
		&cli.BoolFlag{
			Name:  "per-year",
			Usage: "Aggregate metrics per year",
		},
	},
}

// TimeBucket represents a time period with associated PRs.
type TimeBucket struct {
	From time.Time
	To   time.Time
	PRs  []PRMetric
}

// DiffStatistics holds statistical information about PR time differences.
type DiffStatistics struct {
	Average time.Duration
	Max     time.Duration
	Min     time.Duration
	P75     time.Duration
	P95     time.Duration
}

// runAggregate executes the pr aggregate command to analyze pull request data from stdin.
//
//nolint:funlen // It's fine.
func runAggregate(ctx *cli.Context) error {
	perQuarter := ctx.Bool("per-quarter")
	perMonth := ctx.Bool("per-month")
	perYear := ctx.Bool("per-year")

	// Validate that exactly one aggregation type is selected
	aggregationCount := 0

	if perQuarter {
		aggregationCount++
	}

	if perMonth {
		aggregationCount++
	}

	if perYear {
		aggregationCount++
	}

	if aggregationCount == 0 {
		return fmt.Errorf("must specify one aggregation type: --per-quarter, --per-month, or --per-year")
	}

	if aggregationCount > 1 {
		return fmt.Errorf("can only specify one aggregation type at a time")
	}

	// Parse PR entries from stdin
	prs, err := parsePREntriesFromStdin()
	if err != nil {
		return fmt.Errorf("failed to parse PR entries: %w", err)
	}

	if len(prs) == 0 {
		fmt.Fprintf(os.Stderr, "No PR entries found in input\n")
		return nil
	}

	// Group PRs by the specified time period
	var buckets []TimeBucket

	switch {
	case perQuarter:
		if buckets, err = groupByQuarter(prs); err != nil {
			return err
		}
	case perMonth:
		if buckets, err = groupByMonth(prs); err != nil {
			return err
		}
	case perYear:
		buckets = groupByYear(prs)
	}

	// Calculate statistics for each bucket and output
	fmt.Println("Buckets:")

	for _, bucket := range buckets {
		// Calculate differences for merged PRs in this bucket
		var diffs []time.Duration

		for _, pr := range bucket.PRs {
			if pr.MergedAt != nil {
				diff := pr.MergedAt.Sub(pr.CreatedAt)
				diffs = append(diffs, diff)
			}
		}

		fmt.Printf("  - From: %s\n", bucket.From.Format("2006-01-02"))
		fmt.Printf("    To: %s\n", bucket.To.Format("2006-01-02"))

		if len(diffs) > 0 {
			stats := calculateStatistics(diffs)

			fmt.Printf("    Avg: %s\n", stats.Average)
			fmt.Printf("    p75: %s\n", stats.P75)
			fmt.Printf("    p95: %s\n", stats.P95)
		} else {
			fmt.Printf("    Avg: N/A (no merged PRs)\n")
			fmt.Printf("    p75: N/A (no merged PRs)\n")
			fmt.Printf("    p95: N/A (no merged PRs)\n")
		}

		fmt.Printf("    Count: %d PRs\n", len(bucket.PRs))
	}

	fmt.Println()
	fmt.Println("Entries:")

	for i, bucket := range buckets {
		fmt.Printf("  - Bucket %d (%s to %s):\n", i+1, bucket.From.Format("2006-01-02"), bucket.To.Format("2006-01-02"))

		for _, pr := range bucket.PRs {
			createdStr := pr.CreatedAt.Format("2006-01-02T15:04:05Z")
			mergedStr := "N/A"

			if pr.MergedAt != nil {
				mergedStr = pr.MergedAt.Format("2006-01-02T15:04:05Z")
			}

			fmt.Printf("    - %s %s [#%d] %s: %s\n",
				createdStr, mergedStr, pr.Number, pr.Author, pr.Title)
		}
	}

	return nil
}

// calculateStatistics computes various statistics for a slice of time durations.
func calculateStatistics(diffs []time.Duration) DiffStatistics {
	if len(diffs) == 0 {
		return DiffStatistics{} //nolint:exhaustruct // Empty return type.
	}

	// Sort durations for percentile calculations
	sortedDiffs := make([]time.Duration, len(diffs))
	copy(sortedDiffs, diffs)
	slices.Sort(sortedDiffs)

	// Calculate dmin and max
	dmin := sortedDiffs[0]
	dmax := sortedDiffs[len(sortedDiffs)-1]

	// Calculate average
	var total time.Duration

	for _, diff := range diffs {
		total += diff
	}

	average := total / time.Duration(len(diffs))

	// Calculate 75th percentile
	//nolint:mnd // 75th percentile index calculation.
	p75Index := int(math.Ceil(float64(len(sortedDiffs))*0.75)) - 1
	if p75Index < 0 {
		p75Index = 0
	}

	if p75Index >= len(sortedDiffs) {
		p75Index = len(sortedDiffs) - 1
	}

	p75 := sortedDiffs[p75Index]

	// Calculate 95th percentile
	//nolint:mnd // 95th percentile index calculation.
	p95Index := int(math.Ceil(float64(len(sortedDiffs))*0.95)) - 1
	if p95Index < 0 {
		p95Index = 0
	}

	if p95Index >= len(sortedDiffs) {
		p95Index = len(sortedDiffs) - 1
	}

	p95 := sortedDiffs[p95Index]

	return DiffStatistics{
		Average: average,
		Max:     dmax,
		Min:     dmin,
		P75:     p75,
		P95:     p95,
	}
}

// parsePREntriesFromStdin reads PR entries from stdin and parses them into PRMetric structs.
func parsePREntriesFromStdin() ([]PRMetric, error) {
	var prs []PRMetric

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		pr, err := parsePREntry(line)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to parse line '%s': %v\n", line, err)
			continue
		}

		prs = append(prs, pr)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading stdin: %w", err)
	}

	return prs, nil
}

// parsePREntry parses a single PR entry line into a PRMetric struct.
// Expected format: <create-time> <merge-time> [<pr-number>] <author-username>: <title>.
func parsePREntry(line string) (PRMetric, error) {
	// Split by space to get individual components
	parts := strings.Fields(line)
	if len(parts) < 4 { //nolint:mnd // At least 4 parts are required: create time, merge time, PR number, author.
		return PRMetric{}, fmt.Errorf("insufficient parts in line")
	}

	// Parse creation time
	createdAt, err := time.Parse("2006-01-02T15:04:05Z", parts[0])
	if err != nil {
		return PRMetric{}, fmt.Errorf("invalid creation time: %w", err)
	}

	// Parse merge time (could be "N/A")
	var mergedAt *time.Time

	if parts[1] != "N/A" {
		t, err := time.Parse("2006-01-02T15:04:05Z", parts[1])
		if err != nil {
			return PRMetric{}, fmt.Errorf("invalid merge time: %w", err)
		}

		mergedAt = &t
	}

	// Parse PR number (format: [#123])
	prNumberStr := strings.Trim(parts[2], "[]#")
	prNumber, err := strconv.Atoi(prNumberStr) //nolint:wsl_v5 // Still readable.
	if err != nil {
		return PRMetric{}, fmt.Errorf("invalid PR number: %w", err)
	}

	// Parse author (ends with :)
	author := strings.TrimSuffix(parts[3], ":")

	// The rest is the title
	title := strings.Join(parts[4:], " ")

	//nolint:exhaustruct // Other fields are unnecessary.
	return PRMetric{
		Number:    prNumber,
		Title:     title,
		Author:    author,
		CreatedAt: createdAt,
		MergedAt:  mergedAt,
	}, nil
}

// groupByQuarter groups PRs by calendar quarter based on creation date.
func groupByQuarter(prs []PRMetric) ([]TimeBucket, error) {
	bucketMap := make(map[string][]PRMetric)

	for _, pr := range prs {
		quarter := getQuarter(pr.CreatedAt)
		bucketMap[quarter] = append(bucketMap[quarter], pr)
	}

	// Convert map to sorted slice
	buckets := make([]TimeBucket, 0, len(bucketMap))

	for quarter, quarterPRs := range bucketMap {
		from, to, err := parseQuarterRange(quarter)
		if err != nil {
			return nil, fmt.Errorf("groupByQuarter: failed to parse quarter range, %w", err)
		}

		buckets = append(buckets, TimeBucket{
			From: from,
			To:   to,
			PRs:  quarterPRs,
		})
	}

	// Sort buckets by time
	sort.Slice(buckets, func(i, j int) bool {
		return buckets[i].From.Before(buckets[j].From)
	})

	return buckets, nil
}

// groupByMonth groups PRs by calendar month based on creation date.
func groupByMonth(prs []PRMetric) ([]TimeBucket, error) {
	bucketMap := make(map[string][]PRMetric)

	for _, pr := range prs {
		month := pr.CreatedAt.Format("2006-01")
		bucketMap[month] = append(bucketMap[month], pr)
	}

	// Convert map to sorted slice
	buckets := make([]TimeBucket, 0, len(bucketMap))

	for month, monthPRs := range bucketMap {
		from, to, err := parseMonthRange(month)
		if err != nil {
			return nil, fmt.Errorf("groupByMonth: failed to parse month range, %w", err)
		}

		buckets = append(buckets, TimeBucket{
			From: from,
			To:   to,
			PRs:  monthPRs,
		})
	}

	// Sort buckets by time
	sort.Slice(buckets, func(i, j int) bool {
		return buckets[i].From.Before(buckets[j].From)
	})

	return buckets, nil
}

// groupByYear groups PRs by calendar year based on creation date.
func groupByYear(prs []PRMetric) []TimeBucket {
	bucketMap := make(map[int][]PRMetric)

	for _, pr := range prs {
		year := pr.CreatedAt.Year()
		bucketMap[year] = append(bucketMap[year], pr)
	}

	// Convert map to sorted slice
	buckets := make([]TimeBucket, 0, len(bucketMap))

	for year, yearPRs := range bucketMap {
		from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(year, 12, 31, 23, 59, 59, 999999999, time.UTC)
		buckets = append(buckets, TimeBucket{
			From: from,
			To:   to,
			PRs:  yearPRs,
		})
	}

	// Sort buckets by time
	sort.Slice(buckets, func(i, j int) bool {
		return buckets[i].From.Before(buckets[j].From)
	})

	return buckets
}

// getQuarter returns a string representation of the quarter for a given time.
func getQuarter(t time.Time) string {
	//nolint:mnd // 1 = Q1, 2 = Q2, 3 = Q3, 4 = Q4.
	quarter := ((int(t.Month()) - 1) / 3) + 1

	return fmt.Sprintf("%d-Q%d", t.Year(), quarter)
}

// parseQuarterRange parses a quarter string (e.g., "2023-Q1") and returns the start and end times.
func parseQuarterRange(quarter string) (from, to time.Time, err error) {
	parts := strings.Split(quarter, "-Q")

	year, err := strconv.Atoi(parts[0])
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parseQuarterRange: invalid year format: %w", err)
	}

	q, err := strconv.Atoi(parts[1])
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parseQuarterRange: invalid quarter format: %w", err)
	}

	var startMonth time.Month

	//nolint:mnd // 1 = January, 4 = April, 7 = July, 10 = October.
	switch q {
	case 1:
		startMonth = 1
	case 2:
		startMonth = 4
	case 3:
		startMonth = 7
	case 4:
		startMonth = 10
	}

	from = time.Date(year, startMonth, 1, 0, 0, 0, 0, time.UTC)
	to = time.Date(year, startMonth+2, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1).Add(time.Hour*23 + time.Minute*59 + time.Second*59 + time.Nanosecond*999999999)

	return from, to, nil
}

// parseMonthRange parses a month string (e.g., "2023-01") and returns the start and end times.
func parseMonthRange(month string) (from, to time.Time, err error) {
	from, err = time.Parse("2006-01", month)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parseMonthRange: invalid month format: %w", err)
	}

	to = from.
		AddDate(0, 1, -1).
		Add(time.Hour*23 + time.Minute*59 + time.Second*59 + time.Nanosecond*999999999)

	return from, to, nil
}
