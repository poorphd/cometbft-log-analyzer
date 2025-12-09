package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type BlockMetrics struct {
	Height            int       `json:"height"`
	Timestamp         time.Time `json:"timestamp"`
	NumTxs            int       `json:"num_txs"`
	BlockTime         float64   `json:"block_time"`
	TPS               float64   `json:"tps"`
	MaxRound          int       `json:"max_round"`
	Propagation       float64   `json:"propagation_time"`
	ExecutionTime     float64   `json:"execution_time"`
	CommitTime        float64   `json:"commit_time"`
	OEDuration        float64   `json:"oe_duration"`
	EndBlockerDuration float64  `json:"endblocker_duration"`
	MempoolSize       int       `json:"mempool_size"`
	MempoolBytes      int64     `json:"mempool_bytes"`
	MempoolCount      int       `json:"mempool_count"`
	MempoolCommittedTxs int     `json:"mempool_committed_txs"`
	GCPauseMS         float64   `json:"gc_pause_ms"`
	GCCount           int       `json:"gc_count"`
	HeapSizeMB        int       `json:"heap_size_mb"`
	ProposalReceived  time.Time `json:"-"`
	ProposalCompleted time.Time `json:"-"`
	FinalizingCommit  time.Time `json:"-"`
	FinalizedTime     time.Time `json:"-"`
	ExecutedTime      time.Time `json:"-"`
	CommittedTime     time.Time `json:"-"`
	NewHeightTime     time.Time `json:"-"`
	OEStarted         time.Time `json:"-"`
	OEFinished        time.Time `json:"-"`
}

type ChartPayload struct {
	Heights            []int     `json:"heights"`
	Timestamps         []string  `json:"timestamps"`
	BlockTimes         []float64 `json:"block_times"`
	NumTxs             []int     `json:"num_txs"`
	TPS                []float64 `json:"tps"`
	MaxRounds          []int     `json:"max_rounds"`
	PropTimes          []float64 `json:"propagation_times"`
	ExecTimes          []float64 `json:"execution_times"`
	CommitTimes        []float64 `json:"commit_times"`
	OEDurations        []float64 `json:"oe_durations"`
	EndBlockerDurations []float64 `json:"endblocker_durations"`
	GCCounts           []int     `json:"gc_counts"`
	GCPauseTimes       []float64 `json:"gc_pause_times"`
	MempoolCounts      []int     `json:"mempool_counts"`
	MempoolCommittedTxs []int    `json:"mempool_committed_txs"`
}

type Summary struct {
	BlockCount    int
	AverageTime   float64
	PeakTPS       float64
	OverallMaxRnd int
}

type MetricStats struct {
	Min float64
	Max float64
	Avg float64
}

type pageData struct {
	ChartData        template.JS
	Summary          Summary
	Generated        string
	LogPath          string
	BlockTimeStats   MetricStats
	TxStats          MetricStats
	TPSStats         MetricStats
	RoundStats       MetricStats
	PropStats        MetricStats
	ExecStats        MetricStats
	CommitStats      MetricStats
	OEStats          MetricStats
	EndBlockerStats  MetricStats
}

var (
	heightRe        = regexp.MustCompile(`height=(\d+)`)
	numTxsRe        = regexp.MustCompile(`num_txs=(\d+)`)
	numTxsResRe     = regexp.MustCompile(`num_txs_res=(\d+)`)
	roundRe         = regexp.MustCompile(`round=(\d+)`)
	proposalRe      = regexp.MustCompile(`proposal="Proposal{(\d+)/`)
	durRe           = regexp.MustCompile(`dur=([0-9.]+)`)
	endBlockerRe    = regexp.MustCompile(`duration_ms=(\d+)`)
	gcRe            = regexp.MustCompile(`^gc\s+(\d+)\s+@([0-9.]+)s\s+\d+%:\s+([0-9.]+)\+([0-9.]+)\+([0-9.]+)\s+ms\s+clock`)
	mempoolCountRe  = regexp.MustCompile(`count=(\d+)`)
	mempoolCommittedRe = regexp.MustCompile(`committed_txs=(\d+)`)
	ansiRe          = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	newFormatRe     = regexp.MustCompile(`^[IWED]\[(\d{4}-\d{2}-\d{2}\|\d{2}:\d{2}:\d{2}\.\d{3})\]\s+(.*)$`)
	oldFormatDateRe = regexp.MustCompile(`^[A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2}`)
)

func main() {
	logPath := flag.String("log", "node.log", "path to CometBFT log file")
	outPath := flag.String("out", "analysis.html", "path to write the visualization html")
	flag.Parse()

	blocks, maxRounds, err := parseLog(*logPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to parse log: %v\n", err)
		os.Exit(1)
	}
	if len(blocks) == 0 {
		fmt.Fprintf(os.Stderr, "no block metrics found in %s\n", *logPath)
		os.Exit(1)
	}

	computeMetrics(blocks, maxRounds)

	// Parse GC logs and associate with blocks (only for height >= 10)
	if err := parseGCLogs(*logPath, blocks); err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to parse GC logs: %v\n", err)
	}

	summary := summarize(blocks)
	blockTimeStats, txStats, tpsStats, roundStats, propStats, execStats, commitStats, oeStats, endBlockerStats := metricStats(blocks)
	chartData := buildChartPayload(blocks)
	dataJSON, err := json.Marshal(chartData)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to marshal chart data: %v\n", err)
		os.Exit(1)
	}

	page := pageData{
		ChartData:        template.JS(dataJSON),
		Summary:          summary,
		Generated:        time.Now().Format(time.RFC3339),
		LogPath:          *logPath,
		BlockTimeStats:   blockTimeStats,
		TxStats:          txStats,
		TPSStats:         tpsStats,
		RoundStats:       roundStats,
		PropStats:        propStats,
		ExecStats:        execStats,
		CommitStats:      commitStats,
		OEStats:          oeStats,
		EndBlockerStats:  endBlockerStats,
	}

	if err := writeHTML(*outPath, page); err != nil {
		fmt.Fprintf(os.Stderr, "failed to write html: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Parsed %d blocks, wrote visualization to %s\n", summary.BlockCount, *outPath)
}

func parseLog(path string) ([]*BlockMetrics, map[int]int, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1024), 1024*1024)

	blocksByHeight := make(map[int]*BlockMetrics)
	maxRounds := make(map[int]int)

	for scanner.Scan() {
		line := scanner.Text()
		clean := ansiRe.ReplaceAllString(line, "")
		clean = strings.TrimSpace(clean)
		if clean == "" {
			continue
		}

		// Parse timestamp and message
		timeStamp, message, err := parseLogLine(clean)
		if err != nil {
			continue
		}

		if strings.Contains(message, "received proposal") {
			height, ok := extractInt(proposalRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.ProposalReceived = timeStamp
		}

		if strings.Contains(message, "received complete proposal block") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.ProposalCompleted = timeStamp
		}

		if strings.Contains(message, "finalized block") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			numTxs, ok := extractInt(numTxsResRe, message)
			if !ok {
				numTxs, _ = extractInt(numTxsRe, message)
			}
			block := ensureBlock(blocksByHeight, height)
			block.Timestamp = timeStamp
			block.FinalizedTime = timeStamp
			block.NumTxs = numTxs
			if block.NumTxs < 0 {
				block.NumTxs = 0
			}
		}

		if strings.Contains(message, "finalizing commit of block") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.FinalizingCommit = timeStamp
		}

		if strings.Contains(message, "executed block") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.ExecutedTime = timeStamp
		}

		if strings.Contains(message, "committed state") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.CommittedTime = timeStamp
		}

		if strings.Contains(message, "Timed out") && strings.Contains(message, "step=RoundStepNewHeight") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.NewHeightTime = timeStamp
		}

		if strings.Contains(message, "OE started") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.OEStarted = timeStamp
		}

		if strings.Contains(message, "OE finished") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.OEFinished = timeStamp
		}

		if strings.Contains(message, "EndBlocker executed") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			durationMs, ok := extractInt(endBlockerRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			// Keep as milliseconds
			block.EndBlockerDuration = float64(durationMs)
		}

		if strings.Contains(message, "Mempool size after block") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			count, ok := extractInt(mempoolCountRe, message)
			if !ok {
				continue
			}
			committedTxs, ok := extractInt(mempoolCommittedRe, message)
			if !ok {
				continue
			}
			block := ensureBlock(blocksByHeight, height)
			block.MempoolCount = count
			block.MempoolCommittedTxs = committedTxs
		}

		if strings.Contains(message, "round=") {
			height, ok := extractInt(heightRe, message)
			if !ok {
				continue
			}
			roundVal, ok := extractInt(roundRe, message)
			if !ok {
				continue
			}
			if roundVal > maxRounds[height] {
				maxRounds[height] = roundVal
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}

	var blocks []*BlockMetrics
	for _, block := range blocksByHeight {
		if block.Timestamp.IsZero() {
			continue
		}
		// Skip blocks with height <= 5
		if block.Height <= 5 {
			continue
		}
		blocks = append(blocks, block)
	}

	if len(blocks) == 0 {
		return nil, nil, errors.New("no finalized blocks found")
	}

	return blocks, maxRounds, nil
}

func computeMetrics(blocks []*BlockMetrics, maxRounds map[int]int) {
	sort.Slice(blocks, func(i, j int) bool {
		return blocks[i].Height < blocks[j].Height
	})

	for i, block := range blocks {
		// Set block time to 0 for height 1
		if block.Height == 1 {
			block.BlockTime = 0
		} else {
			// Calculate block time from NewHeight timestamps
			if !block.NewHeightTime.IsZero() && i > 0 {
				prev := blocks[i-1]
				if !prev.NewHeightTime.IsZero() {
					delta := block.NewHeightTime.Sub(prev.NewHeightTime).Seconds()
					if delta > 0 {
						block.BlockTime = delta
					}
				}
			}

			// Fallback: use finalized block timestamp if NewHeight not available
			if block.BlockTime <= 0 && i > 0 {
				prev := blocks[i-1]
				delta := block.Timestamp.Sub(prev.Timestamp).Seconds()
				if delta > 0 {
					block.BlockTime = delta
				}
			}
		}

		if block.BlockTime > 0 {
			block.TPS = float64(block.NumTxs) / block.BlockTime
		} else {
			block.TPS = 0
		}

		if !block.ProposalReceived.IsZero() && !block.ProposalCompleted.IsZero() {
			delta := block.ProposalCompleted.Sub(block.ProposalReceived).Seconds()
			if delta < 0 {
				delta = 0
			}
			block.Propagation = delta
		}

		if !block.FinalizingCommit.IsZero() && !block.FinalizedTime.IsZero() {
			delta := block.FinalizedTime.Sub(block.FinalizingCommit).Seconds()
			if delta < 0 {
				delta = 0
			}
			block.ExecutionTime = delta
		}

		if !block.CommittedTime.IsZero() {
			start := block.ExecutedTime
			if start.IsZero() {
				start = block.FinalizedTime
			}
			if start.IsZero() {
				start = block.FinalizingCommit
			}
			if !start.IsZero() {
				delta := block.CommittedTime.Sub(start).Seconds()
				if delta < 0 {
					delta = 0
				}
				block.CommitTime = delta
			}
		}

		if !block.OEStarted.IsZero() && !block.OEFinished.IsZero() {
			delta := block.OEFinished.Sub(block.OEStarted).Seconds()
			if delta < 0 {
				delta = 0
			}
			block.OEDuration = delta
		}

		if max, ok := maxRounds[block.Height]; ok {
			block.MaxRound = max
		}
	}
}

func buildChartPayload(blocks []*BlockMetrics) ChartPayload {
	payload := ChartPayload{
		Heights:            make([]int, len(blocks)),
		Timestamps:         make([]string, len(blocks)),
		BlockTimes:         make([]float64, len(blocks)),
		NumTxs:             make([]int, len(blocks)),
		TPS:                make([]float64, len(blocks)),
		MaxRounds:          make([]int, len(blocks)),
		PropTimes:          make([]float64, len(blocks)),
		ExecTimes:          make([]float64, len(blocks)),
		CommitTimes:        make([]float64, len(blocks)),
		OEDurations:        make([]float64, len(blocks)),
		EndBlockerDurations: make([]float64, len(blocks)),
		GCCounts:           make([]int, len(blocks)),
		GCPauseTimes:       make([]float64, len(blocks)),
		MempoolCounts:      make([]int, len(blocks)),
		MempoolCommittedTxs: make([]int, len(blocks)),
	}

	for i, block := range blocks {
		payload.Heights[i] = block.Height
		payload.Timestamps[i] = block.Timestamp.Format("15:04:05.000")
		payload.BlockTimes[i] = roundTo(block.BlockTime, 3)
		payload.NumTxs[i] = block.NumTxs
		payload.TPS[i] = roundTo(block.TPS, 3)
		payload.MaxRounds[i] = block.MaxRound
		payload.PropTimes[i] = roundTo(block.Propagation, 3)
		payload.ExecTimes[i] = roundTo(block.ExecutionTime, 3)
		payload.CommitTimes[i] = roundTo(block.CommitTime, 3)
		payload.OEDurations[i] = roundTo(block.OEDuration, 3)
		payload.EndBlockerDurations[i] = roundTo(block.EndBlockerDuration, 3)
		payload.GCCounts[i] = block.GCCount
		payload.GCPauseTimes[i] = roundTo(block.GCPauseMS, 3)
		payload.MempoolCounts[i] = block.MempoolCount
		payload.MempoolCommittedTxs[i] = block.MempoolCommittedTxs
	}

	return payload
}

func summarize(blocks []*BlockMetrics) Summary {
	var sum float64
	var count float64
	var peak float64
	var maxRound int

	for i, block := range blocks {
		if i > 0 && block.BlockTime > 0 {
			sum += block.BlockTime
			count++
		}
		if block.TPS > peak {
			peak = block.TPS
		}
		if block.MaxRound > maxRound {
			maxRound = block.MaxRound
		}
	}

	avg := 0.0
	if count > 0 {
		avg = sum / count
	}

	return Summary{
		BlockCount:    len(blocks),
		AverageTime:   roundTo(avg, 3),
		PeakTPS:       roundTo(peak, 3),
		OverallMaxRnd: maxRound,
	}
}

func metricStats(blocks []*BlockMetrics) (MetricStats, MetricStats, MetricStats, MetricStats, MetricStats, MetricStats, MetricStats, MetricStats, MetricStats) {
	blockTimeVals := make([]float64, 0, len(blocks))
	txVals := make([]float64, 0, len(blocks))
	tpsVals := make([]float64, 0, len(blocks))
	roundVals := make([]float64, 0, len(blocks))
	propVals := make([]float64, 0, len(blocks))
	execVals := make([]float64, 0, len(blocks))
	commitVals := make([]float64, 0, len(blocks))
	oeVals := make([]float64, 0, len(blocks))
	endBlockerVals := make([]float64, 0, len(blocks))

	for _, block := range blocks {
		blockTimeVals = append(blockTimeVals, block.BlockTime)
		txVals = append(txVals, float64(block.NumTxs))
		tpsVals = append(tpsVals, block.TPS)
		roundVals = append(roundVals, float64(block.MaxRound))
		propVals = append(propVals, block.Propagation)
		execVals = append(execVals, block.ExecutionTime)
		commitVals = append(commitVals, block.CommitTime)
		oeVals = append(oeVals, block.OEDuration)
		endBlockerVals = append(endBlockerVals, block.EndBlockerDuration)
	}

	return calcStats(blockTimeVals), calcStats(txVals), calcStats(tpsVals), calcStats(roundVals), calcStats(propVals), calcStats(execVals), calcStats(commitVals), calcStats(oeVals), calcStats(endBlockerVals)
}

func calcStats(values []float64) MetricStats {
	if len(values) == 0 {
		return MetricStats{}
	}

	minVal := values[0]
	maxVal := values[0]
	sum := 0.0

	for _, v := range values {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
		sum += v
	}

	avg := sum / float64(len(values))

	return MetricStats{
		Min: roundTo(minVal, 3),
		Max: roundTo(maxVal, 3),
		Avg: roundTo(avg, 3),
	}
}

func roundTo(val float64, precision int) float64 {
	factor := math.Pow10(precision)
	return math.Round(val*factor) / factor
}

func extractInt(re *regexp.Regexp, line string) (int, bool) {
	matches := re.FindStringSubmatch(line)
	if len(matches) != 2 {
		return 0, false
	}
	value, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, false
	}
	return value, true
}

func extractFloat(re *regexp.Regexp, line string) (float64, bool) {
	matches := re.FindStringSubmatch(line)
	if len(matches) != 2 {
		return 0, false
	}
	value, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func parseLogLine(line string) (time.Time, string, error) {
	// Try new format first: I[2025-10-22|10:55:11.320] message...
	if matches := newFormatRe.FindStringSubmatch(line); len(matches) == 3 {
		tsStr := strings.Replace(matches[1], "|", " ", 1)
		timestamp, err := time.Parse("2006-01-02 15:04:05.000", tsStr)
		if err != nil {
			return time.Time{}, "", err
		}
		return timestamp, matches[2], nil
	}

	// Try old format: Jan 2 15:04:05.000 node0 consensus: message...
	if oldFormatDateRe.MatchString(line) {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			return time.Time{}, "", errors.New("invalid old format")
		}

		ts := strings.Join(fields[:3], " ")
		timestamp, err := time.ParseInLocation("Jan 2 15:04:05.000", ts, time.Local)
		if err != nil {
			// try without milliseconds
			timestamp, err = time.ParseInLocation("Jan 2 15:04:05", ts, time.Local)
			if err != nil {
				return time.Time{}, "", err
			}
		}

		message := strings.Join(fields[4:], " ")
		return timestamp, message, nil
	}

	return time.Time{}, "", errors.New("unrecognized log format")
}

func ensureBlock(store map[int]*BlockMetrics, height int) *BlockMetrics {
	block, ok := store[height]
	if !ok {
		block = &BlockMetrics{Height: height}
		store[height] = block
	}
	return block
}

// parseGCLogs parses GC log lines and associates them with blocks
// GC logs look like: gc 1 @0.006s 3%: 0.037+0.47+0.18 ms clock, ...
// We need to extract the elapsed time (@XXXs) and map it to blocks based on their timestamps
func parseGCLogs(path string, blocks []*BlockMetrics) error {
	// First, sort blocks by height to ensure proper ordering
	sort.Slice(blocks, func(i, j int) bool {
		return blocks[i].Height < blocks[j].Height
	})

	if len(blocks) == 0 {
		return nil
	}

	// Find the first block timestamp to use as base time
	var baseTime time.Time
	for _, block := range blocks {
		if !block.Timestamp.IsZero() {
			baseTime = block.Timestamp
			break
		}
	}

	if baseTime.IsZero() {
		return errors.New("no valid block timestamps found")
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		clean := ansiRe.ReplaceAllString(line, "")
		clean = strings.TrimSpace(clean)

		// Check if this is a GC log line
		if !strings.HasPrefix(clean, "gc ") {
			continue
		}

		matches := gcRe.FindStringSubmatch(clean)
		if len(matches) < 6 {
			continue
		}

		// Extract elapsed time in seconds
		elapsedSec, err := strconv.ParseFloat(matches[2], 64)
		if err != nil {
			continue
		}

		// Extract pause time components (in milliseconds)
		pause1, err1 := strconv.ParseFloat(matches[3], 64)
		pause2, err2 := strconv.ParseFloat(matches[4], 64)
		pause3, err3 := strconv.ParseFloat(matches[5], 64)

		totalPause := 0.0
		if err1 == nil && err2 == nil && err3 == nil {
			totalPause = pause1 + pause2 + pause3
		}

		// Calculate the actual timestamp of this GC event
		gcTime := baseTime.Add(time.Duration(elapsedSec * float64(time.Second)))

		// Find which block this GC belongs to
		// A GC belongs to a block if it occurred between the previous block's timestamp
		// and the current block's timestamp
		for i, block := range blocks {
			// Skip blocks with height < 10
			if block.Height < 10 {
				continue
			}

			var prevTime time.Time
			if i > 0 {
				prevTime = blocks[i-1].Timestamp
			} else {
				prevTime = baseTime
			}

			// Check if GC occurred during this block
			if !gcTime.Before(prevTime) && gcTime.Before(block.Timestamp) {
				block.GCCount++
				block.GCPauseMS += totalPause
				break
			}
		}
	}

	return scanner.Err()
}

func writeHTML(path string, data pageData) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	tmpl := template.Must(template.New("page").Parse(htmlTemplate))
	return tmpl.Execute(file, data)
}

const htmlTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>CometBFT Log Analysis</title>
<script src="https://cdn.plot.ly/plotly-2.32.0.min.js"></script>
<style>
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; margin: 24px; background-color: #0b0d11; color: #f1f3f5; }
h1 { font-size: 1.8rem; margin-bottom: 0.25rem; }
p.meta { color: #adb5bd; margin-top: 0; }
section { margin-top: 24px; }
div.chart { width: 100%; height: 420px; margin-top: 16px; }
summary-box { display: block; }
ul.summary { list-style: none; padding: 12px 16px; background: rgba(255, 255, 255, 0.05); border-radius: 8px; }
.summary li { margin: 4px 0; }
code { color: #66d9ef; }
.stats { margin-top: 12px; display: flex; flex-direction: column; gap: 4px; font-size: 0.9rem; color: #ced4da; }
.stats strong { color: #f1f3f5; font-weight: 600; }
</style>
</head>
<body>
<h1>CometBFT Log Analysis</h1>
<p class="meta">Log file: <code>{{.LogPath}}</code> &middot; Generated: {{.Generated}}</p>
<section>
<ul class="summary">
<li><strong>Blocks Parsed:</strong> {{.Summary.BlockCount}}</li>
<li><strong>Average Block Time:</strong> {{printf "%.3f" .Summary.AverageTime}} s</li>
<li><strong>Peak TPS:</strong> {{printf "%.3f" .Summary.PeakTPS}}</li>
<li><strong>Overall Max Round:</strong> {{.Summary.OverallMaxRnd}}</li>
</ul>
</section>
<section>
<h2>Consensus Pipeline Durations</h2>
<div id="chartPipeline" class="chart"></div>
<div class="stats">
<div><strong>Propagation:</strong> Min {{printf "%.3f" .PropStats.Min}} s · Avg {{printf "%.3f" .PropStats.Avg}} s · Max {{printf "%.3f" .PropStats.Max}} s</div>
<div><strong>Execution:</strong> Min {{printf "%.3f" .ExecStats.Min}} s · Avg {{printf "%.3f" .ExecStats.Avg}} s · Max {{printf "%.3f" .ExecStats.Max}} s</div>
<div><strong>Commit:</strong> Min {{printf "%.3f" .CommitStats.Min}} s · Avg {{printf "%.3f" .CommitStats.Avg}} s · Max {{printf "%.3f" .CommitStats.Max}} s</div>
</div>
</section>
<section>
<h2>OE Duration</h2>
<div id="chartOE" class="chart"></div>
<div class="stats">
<div><strong>OE Duration:</strong> Min {{printf "%.3f" .OEStats.Min}} s · Avg {{printf "%.3f" .OEStats.Avg}} s · Max {{printf "%.3f" .OEStats.Max}} s</div>
</div>
</section>
<section>
<h2>EndBlocker Execution Duration</h2>
<div id="chartEndBlocker" class="chart"></div>
<div class="stats">
<div><strong>EndBlocker Duration:</strong> Min {{printf "%.3f" .EndBlockerStats.Min}} ms · Avg {{printf "%.3f" .EndBlockerStats.Avg}} ms · Max {{printf "%.3f" .EndBlockerStats.Max}} ms</div>
</div>
</section>
<section>
<h2>Block Time &amp; Transactions</h2>
<div id="chartBlock" class="chart"></div>
<div class="stats">
<div><strong>Block Time:</strong> Min {{printf "%.3f" .BlockTimeStats.Min}} s · Avg {{printf "%.3f" .BlockTimeStats.Avg}} s · Max {{printf "%.3f" .BlockTimeStats.Max}} s</div>
<div><strong>Transactions:</strong> Min {{printf "%.0f" .TxStats.Min}} · Avg {{printf "%.1f" .TxStats.Avg}} · Max {{printf "%.0f" .TxStats.Max}}</div>
</div>
</section>
<section>
<h2>Transactions per Second</h2>
<div id="chartTPS" class="chart"></div>
<div class="stats">
<div><strong>TPS:</strong> Min {{printf "%.3f" .TPSStats.Min}} · Avg {{printf "%.3f" .TPSStats.Avg}} · Max {{printf "%.3f" .TPSStats.Max}}</div>
</div>
</section>
<section>
<h2>Maximum Round by Height</h2>
<div id="chartRound" class="chart"></div>
<div class="stats">
<div><strong>Max Round:</strong> Min {{printf "%.0f" .RoundStats.Min}} · Avg {{printf "%.1f" .RoundStats.Avg}} · Max {{printf "%.0f" .RoundStats.Max}}</div>
</div>
</section>
<section>
<h2>Garbage Collection Events</h2>
<div id="chartGC" class="chart"></div>
<div class="stats">
<div><strong>GC Events:</strong> Count of GC events occurring during each block's processing (height >= 10 only)</div>
</div>
</section>
<section>
<h2>GC Pause Time</h2>
<div id="chartGCPause" class="chart"></div>
<div class="stats">
<div><strong>GC Pause Time:</strong> Total GC pause time in milliseconds during each block's processing (height >= 10 only)</div>
</div>
</section>
<section>
<h2>Mempool Status</h2>
<div id="chartMempool" class="chart"></div>
<div class="stats">
<div><strong>Mempool:</strong> Count (remaining transactions) and Committed Txs per block</div>
</div>
</section>
<script>
const data = {{.ChartData}};
const config = {responsive: true, scrollZoom: true};
const hoverTemplateTime = 'Height %{x}<br>Time %{text}<br>Value %{y}<extra></extra>';
Plotly.newPlot('chartPipeline', [
  {
    x: data.heights,
    y: data.propagation_times,
    type: 'bar',
    name: 'Propagation',
    marker: {color: '#ff922b'},
    hovertemplate: 'Height %{x}<br>Propagation %{y:.3f}s<extra></extra>'
  },
  {
    x: data.heights,
    y: data.execution_times,
    type: 'bar',
    name: 'Execution',
    marker: {color: '#74c0fc'},
    hovertemplate: 'Height %{x}<br>Execution %{y:.3f}s<extra></extra>'
  },
  {
    x: data.heights,
    y: data.commit_times,
    type: 'bar',
    name: 'Commit',
    marker: {color: '#40c057'},
    hovertemplate: 'Height %{x}<br>Commit %{y:.3f}s<extra></extra>'
  }
], {
  title: 'Propagation / Execution / Commit Durations',
  barmode: 'stack',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Seconds', rangemode: 'tozero', gridcolor: '#343a40'},
  legend: {orientation: 'h', y: -0.2},
  margin: {t: 60, r: 30, b: 60, l: 60}
}, config);

Plotly.newPlot('chartBlock', [
  {
    x: data.heights,
    y: data.block_times,
    text: data.timestamps,
    type: 'bar',
    name: 'Block Time (s)',
    marker: {color: '#74c0fc'},
    hovertemplate: 'Height %{x}<br>Time %{text}<br>Block %{y:.3f}s<extra></extra>'
  },
  {
    x: data.heights,
    y: data.num_txs,
    type: 'scatter',
    mode: 'lines+markers',
    name: 'Transactions',
    yaxis: 'y2',
    line: {color: '#ffd43b'},
    marker: {size: 6},
    hovertemplate: 'Height %{x}<br>Txs %{y}<extra></extra>'
  }
], {
  title: 'Block Time & Transaction Count',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Block Time (seconds)', rangemode: 'tozero', gridcolor: '#343a40'},
  yaxis2: {title: 'Transactions', overlaying: 'y', side: 'right', rangemode: 'tozero'},
  legend: {orientation: 'h', y: -0.2},
  margin: {t: 60, r: 60, b: 40, l: 60}
}, config);

Plotly.newPlot('chartTPS', [
  {
    x: data.heights,
    y: data.tps,
    type: 'scatter',
    mode: 'lines+markers',
    line: {color: '#51cf66'},
    marker: {size: 6},
    hovertemplate: 'Height %{x}<br>TPS %{y:.3f}<extra></extra>'
  }
], {
  title: 'Transactions per Second',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'TPS', rangemode: 'tozero', gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartRound', [
  {
    x: data.heights,
    y: data.max_rounds,
    type: 'scatter',
    mode: 'lines+markers',
    line: {color: '#ff8787'},
    marker: {size: 6},
    hovertemplate: 'Height %{x}<br>Max Round %{y}<extra></extra>'
  }
], {
  title: 'Max Consensus Round by Block',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Max Round', rangemode: 'tozero', dtick: 1, gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartOE', [
  {
    x: data.heights,
    y: data.oe_durations,
    type: 'bar',
    marker: {color: '#a78bfa'},
    hovertemplate: 'Height %{x}<br>OE Duration %{y:.3f}s<extra></extra>'
  }
], {
  title: 'Optimistic Execution Duration',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Seconds', rangemode: 'tozero', gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartEndBlocker', [
  {
    x: data.heights,
    y: data.endblocker_durations,
    type: 'bar',
    marker: {color: '#f783ac'},
    hovertemplate: 'Height %{x}<br>EndBlocker Duration %{y:.3f}ms<extra></extra>'
  }
], {
  title: 'EndBlocker Execution Duration',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Milliseconds', rangemode: 'tozero', gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartGC', [
  {
    x: data.heights,
    y: data.gc_counts,
    type: 'scatter',
    mode: 'lines+markers',
    line: {color: '#ffc078'},
    marker: {size: 6},
    hovertemplate: 'Height %{x}<br>GC Count %{y}<extra></extra>'
  }
], {
  title: 'Garbage Collection Events by Block Height',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'GC Count', rangemode: 'tozero', dtick: 1, gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartGCPause', [
  {
    x: data.heights,
    y: data.gc_pause_times,
    type: 'bar',
    marker: {color: '#fd7e14'},
    hovertemplate: 'Height %{x}<br>GC Pause Time %{y:.3f}ms<extra></extra>'
  }
], {
  title: 'GC Pause Time by Block Height',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Milliseconds', rangemode: 'tozero', gridcolor: '#343a40'},
  margin: {t: 60, r: 30, b: 40, l: 60}
}, config);

Plotly.newPlot('chartMempool', [
  {
    x: data.heights,
    y: data.mempool_counts,
    type: 'bar',
    name: 'Mempool Count',
    marker: {color: '#91a7ff'},
    hovertemplate: 'Height %{x}<br>Mempool Count %{y}<extra></extra>'
  },
  {
    x: data.heights,
    y: data.mempool_committed_txs,
    type: 'bar',
    name: 'Committed Txs',
    marker: {color: '#4c6ef5'},
    hovertemplate: 'Height %{x}<br>Committed Txs %{y}<extra></extra>'
  }
], {
  title: 'Mempool Status',
  barmode: 'stack',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Transactions', rangemode: 'tozero', gridcolor: '#343a40'},
  legend: {orientation: 'h', y: -0.2},
  margin: {t: 60, r: 30, b: 60, l: 60}
}, config);
</script>
</body>
</html>
`
