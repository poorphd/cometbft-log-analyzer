package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"os"
	"regexp"
	"sort"
	"strconv"
)

type HeightLatency struct {
	Height          int
	ResponseLatency float64 // ms
	ExecuteLatency  float64 // ms
}

type ChartData struct {
	Heights          []int     `json:"heights"`
	ResponseLatency  []float64 `json:"response_latency"`
	ExecuteLatency   []float64 `json:"execute_latency"`
}

type TemplateData struct {
	ChartDataJSON template.JS
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: ./full_log_analyzer <log_file>")
		os.Exit(1)
	}

	logFile := os.Args[1]
	data := parseFullLog(logFile)

	if len(data) == 0 {
		log.Fatal("No blocksync data found in log file")
	}

	// Sort by height
	sort.Slice(data, func(i, j int) bool {
		return data[i].Height < data[j].Height
	})

	chartData := prepareChartData(data)
	generateHTML(chartData)

	fmt.Printf("Analyzed %d heights\n", len(data))
	fmt.Println("Generated: full_log_analysis.html")
}

func parseFullLog(filename string) []*HeightLatency {
	file, err := os.Open(filename)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	// Map to store latencies by height
	heightMap := make(map[int]*HeightLatency)

	// Regex patterns for the two log types
	// Pattern 1: blocksync execute height=4 latency_ms=144
	executePattern := regexp.MustCompile(`blocksync execute.*?height=(\d+).*?latency_ms=(\d+(?:\.\d+)?)`)

	// Pattern 2: Nov  6 05:04:31.488 INF blocksync response height=26 latency_ms=13
	responsePattern := regexp.MustCompile(`blocksync response.*?height=(\d+).*?latency_ms=(\d+(?:\.\d+)?)`)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		// Remove ANSI color codes
		line = removeANSI(line)

		// Check for execute pattern
		if matches := executePattern.FindStringSubmatch(line); matches != nil {
			height, _ := strconv.Atoi(matches[1])
			latency, _ := strconv.ParseFloat(matches[2], 64)

			if _, exists := heightMap[height]; !exists {
				heightMap[height] = &HeightLatency{Height: height}
			}
			heightMap[height].ExecuteLatency = latency
		}

		// Check for response pattern
		if matches := responsePattern.FindStringSubmatch(line); matches != nil {
			height, _ := strconv.Atoi(matches[1])
			latency, _ := strconv.ParseFloat(matches[2], 64)

			if _, exists := heightMap[height]; !exists {
				heightMap[height] = &HeightLatency{Height: height}
			}
			heightMap[height].ResponseLatency = latency
		}
	}

	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}

	// Convert map to slice
	result := make([]*HeightLatency, 0, len(heightMap))
	for _, hl := range heightMap {
		result = append(result, hl)
	}

	return result
}

func removeANSI(str string) string {
	ansiPattern := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	return ansiPattern.ReplaceAllString(str, "")
}

func prepareChartData(data []*HeightLatency) ChartData {
	heights := make([]int, len(data))
	responseLatency := make([]float64, len(data))
	executeLatency := make([]float64, len(data))

	for i, hl := range data {
		heights[i] = hl.Height
		responseLatency[i] = hl.ResponseLatency
		executeLatency[i] = hl.ExecuteLatency
	}

	return ChartData{
		Heights:         heights,
		ResponseLatency: responseLatency,
		ExecuteLatency:  executeLatency,
	}
}

func generateHTML(chartData ChartData) {
	jsonData, err := json.Marshal(chartData)
	if err != nil {
		log.Fatal(err)
	}

	tmplData := TemplateData{
		ChartDataJSON: template.JS(jsonData),
	}

	tmpl := template.Must(template.New("report").Parse(htmlTemplate))

	outFile, err := os.Create("full_log_analysis.html")
	if err != nil {
		log.Fatal(err)
	}
	defer outFile.Close()

	if err := tmpl.Execute(outFile, tmplData); err != nil {
		log.Fatal(err)
	}
}

const htmlTemplate = `<!DOCTYPE html>
<html>
<head>
<meta charset="UTF-8">
<title>Blocksync Latency Analysis</title>
<script src="https://cdn.plot.ly/plotly-2.32.0.min.js" charset="utf-8"></script>
<style>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}
body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
  background: #0b0d11;
  color: #f1f3f5;
  padding: 20px;
}
header {
  text-align: center;
  margin-bottom: 40px;
  padding: 20px;
  background: #1a1d24;
  border-radius: 8px;
}
header h1 {
  font-size: 2rem;
  margin-bottom: 10px;
}
header p {
  color: #adb5bd;
}
section {
  background: #1a1d24;
  border-radius: 8px;
  padding: 30px;
  margin-bottom: 30px;
}
h2 {
  margin-bottom: 20px;
  font-size: 1.5rem;
}
.chart {
  width: 100%;
  height: 500px;
}
</style>
</head>
<body>
<header>
<h1>Blocksync Latency Analysis</h1>
<p>Stacked bar chart showing response and execute latencies per height</p>
</header>
<section>
<h2>Blocksync Response + Execute Latency by Height</h2>
<div id="chartLatency" class="chart"></div>
</section>
<script>
const data = {{.ChartDataJSON}};
const config = {responsive: true, scrollZoom: true};

Plotly.newPlot('chartLatency', [
  {
    x: data.heights,
    y: data.response_latency,
    type: 'bar',
    name: 'Response',
    marker: {color: '#74c0fc'},
    hovertemplate: 'Height %{x}<br>Response %{y:.1f}ms<extra></extra>'
  },
  {
    x: data.heights,
    y: data.execute_latency,
    type: 'bar',
    name: 'Execute',
    marker: {color: '#ff922b'},
    hovertemplate: 'Height %{x}<br>Execute %{y:.1f}ms<extra></extra>'
  }
], {
  title: 'Blocksync Response + Execute Latency',
  barmode: 'stack',
  paper_bgcolor: '#0b0d11',
  plot_bgcolor: '#0b0d11',
  font: {color: '#f1f3f5'},
  xaxis: {title: 'Block Height'},
  yaxis: {title: 'Latency (ms)', rangemode: 'tozero', gridcolor: '#343a40'},
  legend: {orientation: 'h', y: -0.2},
  margin: {t: 60, r: 30, b: 60, l: 60}
}, config);
</script>
</body>
</html>
`