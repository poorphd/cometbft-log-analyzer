# CometBFT Log Analyzer

This tool parses CometBFT node logs and generates an interactive HTML report that summarizes consensus performance across several dimensions, including proposal propagation, execution, commit latency, block times, throughput, and consensus rounds.

## Features

- Extracts block-level metrics (heights, timestamps, num_txs, rounds, etc.) directly from raw CometBFT logs.
- Computes consensus phase durations:
  - **Propagation** time: `received proposal` → `received complete proposal block`.
  - **Execution** time: `finalizing commit of block` → `finalized block`.
  - **Commit** time: `executed block` (fallback to `finalized block`) → `committed state`.
- Derives block time, TPS, max round, and transaction counts.
- Produces an interactive Plotly dashboard (`analysis.html`) with zoom/pan, tooltips, and per-metric min/avg/max summaries.

## Prerequisites

- Go 1.21+ (or any recent Go toolchain compatible with Go modules).
- CometBFT log file (default: `node.log` in the repository root).
- **Millisecond precision timestamps enabled in the node logs.**

  The analyzer relies on millisecond-resolution timestamps so that propagation, execution, and commit durations are accurate. If your chain does not already emit timestamps with millisecond precision, apply the upstream patches referenced below before collecting logs:

  - [basechain commit c79c51b8d0cb8b30496b6eb35bbf8e346d60fbba](https://github.com/b-harvest/basechain/commit/c79c51b8d0cb8b30496b6eb35bbf8e346d60fbba)
  - [cosmos-sdk-private commit c68ddd51a27baa37a925a41f50a063ce90b5c61e](https://github.com/b-harvest/cosmos-sdk-private/commit/c68ddd51a27baa37a925a41f50a063ce90b5c61e)

  After patching, rebuild and restart your node(s) so that newly written logs include millisecond timestamps.

## Usage

1. Ensure your log file is available locally (default name `node.log`).
2. Run the analyzer:

   ```bash
   go run . -log path/to/node.log -out analysis.html
   ```

   Flags:
   - `-log`: path to the CometBFT log file (defaults to `node.log`).
   - `-out`: path for the generated HTML report (defaults to `analysis.html`).

3. Open the generated HTML in a browser to explore the charts. Each plot supports zooming and hovering for precise values.

## Report Overview

- **Consensus Pipeline Durations** (stacked bar): per-block propagation, execution, and commit time.
- **Block Time & Transactions**: bar + line chart correlating block time with transaction counts.
- **Transactions per Second**: line chart of TPS per block.
- **Maximum Round by Height**: consensus round height progression.
- Metric summary cards beneath each chart surface min/avg/max values for quick reference.

## Implementation Notes

- ANSI escape sequences in logs are stripped automatically.
- Scanner buffer is increased to accommodate large log lines.
- If propagation, execution, or commit timestamps are missing for a block, the analyzer gracefully falls back (e.g., delta defaults to zero or derived from neighboring timestamps).
- Generated HTML embeds Plotly via CDN—no additional assets are required.

## Future Ideas

- Support multiple nodes/logs for cross-node propagation analysis.
- Export aggregated metrics as CSV/JSON for external analytics.
- Add CLI filters (height range, time window) to focus on specific epochs.

## License

Copyright (c) 2025 B Harvest

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
