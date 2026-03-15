# Traffic Guard

A Go daemon program that monitors outbound network traffic on Ethernet interfaces.

## Features

- **1-minute interval** measurement of eth0 interface transmission packet volume
- Records measurement timestamps (start/end) and traffic volume to JSON file
- Calculates cumulative traffic from the beginning of the month to present
- Calculates today's cumulative traffic (since 00:00)
- Runs as a daemon in the background
- **📊 Real-time web dashboard powered by ApexCharts**
- **🔄 WebSocket real-time updates** - Auto-refresh every minute
- Suitable for traffic-limited environments (AWS EC2/Lightsail, etc.)

## How It Works

### Traffic Measurement Mechanism

This program uses **Linux kernel network statistics**:

```
/sys/class/net/eth0/statistics/tx_bytes
```

This file contains the **cumulative byte count** transmitted by the network interface since system boot.

### Measurement Principle

1. **First measurement (T0)**: tx_bytes = 1,000,000 bytes → **Save baseline, no record added**
2. **Second measurement (T1, 1 minute later)**: tx_bytes = 1,500,000 bytes
3. **Actual transmission (Delta)**: 1,500,000 - 1,000,000 = **500,000 bytes** → First record saved
4. **Third measurement (T2, 2 minutes later)**: tx_bytes = 2,200,000 bytes
5. **Delta**: 2,200,000 - 1,500,000 = **700,000 bytes** → Second record saved

**Cumulative traffic**: 500,000 + 700,000 = 1,200,000 bytes

Every minute, the difference (delta) from the previous measurement is calculated and recorded to the JSON file.

### tx_bytes vs BPF Comparison

| Feature | tx_bytes | BPF/eBPF |
|---------|----------|----------|
| Measurement Level | Kernel network driver | Packet filtering layer |
| Accuracy | ⭐⭐⭐ high (possible drops when rebooting) | ⭐⭐⭐ High (possible drops) |
| Overhead | Nearly none | Yes (CPU usage) |
| Filtering | Not available (all traffic) | Available (protocol/port specific) |
| Use Case | Total traffic measurement | Detailed analysis, specific traffic |

**Conclusion**: For measuring total outbound traffic, **tx_bytes is more accurate and efficient**.

### Reboot Handling

- The tx_bytes counter resets to 0 on system reboot
- The program automatically detects and handles this
- Records before reboot are preserved in the JSON file

### Monthly Cumulative Traffic Calculation

The program analyzes all records in the JSON file:
1. Sums delta values for each time period
2. Filters only records after the beginning of the month (1st day 00:00)
3. Calculates monthly cumulative traffic

**Limitation**: Measurement starts only from when the program is launched, so for accurate month-to-date measurements, start the daemon at the beginning of the month.

## Build

### Cross-Platform Build

You can build binaries for multiple platforms using the Makefile:

```bash
# Build all platforms and variants
make all

# Build specific platform (debug + release)
make linux-amd64
make linux-arm64

# Build only release variants (static linked, stripped)
make release

# Build only debug variants (with debug symbols)
make debug

# Build specific platform and variant
make debug-linux-amd64
make release-linux-arm64
```

### Build Artifacts

The build system creates binaries in the following directory structure:

```
build/
├── linux-amd64/
│   ├── debug/
│   │   └── traffic-guard        # ~20MB (with debug symbols)
│   └── release/
│       └── traffic-guard        # ~15MB (stripped, static)
└── linux-arm64/
    ├── debug/
    │   └── traffic-guard        # ~19MB (with debug symbols)
    └── release/
        └── traffic-guard        # ~14MB (stripped, static)
```

#### Release Build (Recommended)
- **Static linking**: No external library dependencies
- **Stripped**: Minimized size by removing debug symbols
- **Path**: `build/<platform>/release/traffic-guard`

#### Debug Build
- **Debug symbols included**: Debuggable with gdb/delve
- **Optimizations disabled**: `-N -l` flags
- **Path**: `build/<platform>/debug/traffic-guard`

**Note**: Windows is not supported (requires Linux `/sys/class/net`)

### Makefile Targets

| Target | Description |
|--------|-------------|
| `make all` | Build all debug + release variants (default) |
| `make linux-amd64` | Build Linux AMD64 debug + release |
| `make linux-arm64` | Build Linux ARM64 debug + release |
| `make release` | Build all release variants |
| `make debug` | Build all debug variants |
| `make debug-linux-amd64` | Build Linux AMD64 debug only |
| `make debug-linux-arm64` | Build Linux ARM64 debug only |
| `make release-linux-amd64` | Build Linux AMD64 release only |
| `make release-linux-arm64` | Build Linux ARM64 release only |
| `make dev` | Build Linux AMD64 debug + create symlink |
| `make install` | Install release Linux AMD64 to `/usr/local/bin` |
| `make clean` | Remove build directory |
| `make help` | Show help message |

### Development Workflow

```bash
# Local development (creates symlink ./traffic-guard)
make dev
./traffic-guard web

# Install to system
make install

# Clean build artifacts
make clean
```

## Usage

Traffic Guard is implemented using the **Cobra CLI** framework.

### Command Structure

```bash
traffic-guard [command] [flags]
```

### Global Flags

Options available for all commands:

- `--interface <name>`: Network interface to monitor (default: `eth0`)
- `--interval <duration>`: Measurement interval (default: `1m`, examples: `5m`, `30s`)
- `--data-file <path>`: Data file path (default: `data/traffic.json`)
- `--storage-backend <name>`: Storage backend (default: `json`, available: `json`, `journal`, `memory`)
- `--journal-snapshot-threshold <count>`: Number of journaled writes before `journal` backend folds them into the snapshot (default: `256`)
- `--actions-dir <path>`: Action scripts directory (default: `actions.d`)
- `--threshold <float>`: Traffic threshold (0.0-1.0, env: `TRAFFIC_THRESHOLD`)
- `--volume <size>`: Monthly maximum traffic (examples: `5T`, `500G`, env: `TRAFFIC_VOLUME`)
- `--lang <code>`: UI language code (default: `en`, env: `TRAFFIC_LANG`, supported: `en,ja,ko,zh,es,de,fr,ru,hi`)
- `--pprof <listen-addr>`: Enable runtime profiler endpoint on the given address (example: `127.0.0.1:6060`, env: `TRAFFIC_PPROF`)

`i18n` 번역 리소스는 실행 시점에도 `TRAFFIC_LOCALES_DIR` 경로의 JSON을 오버레이 로드합니다.

### 1. Daemon Mode (Background Monitoring)

```bash
# Basic execution
./traffic-guard daemon

# Custom options
./traffic-guard daemon --interface wlan0 --interval 5m

# Set threshold via environment variables
TRAFFIC_THRESHOLD=0.8 TRAFFIC_VOLUME=5T ./traffic-guard daemon
```

### 2. Web Dashboard Mode (Recommended)

Real-time traffic monitoring dashboard:

```bash
# Basic execution (localhost only, port 8080)
./traffic-guard web

# Custom port
./traffic-guard web --addr 127.0.0.1:3000

# Expose remotely on purpose
./traffic-guard web --addr 0.0.0.0:8080

# All options combined
./traffic-guard web --addr 127.0.0.1:8080 --interface eth0 --interval 1m
```

Access via browser: `http://localhost:8080`

Remote exposure should be explicit. If you bind to `0.0.0.0`, configure OAuth or place the service behind a trusted reverse proxy.

**Dashboard Features:**
- 📈 Time-series traffic graphs (ApexCharts Area Chart)
- 📊 Daily traffic summary (Bar Chart)
- 📌 Real-time statistics: **Today cumulative**, **Monthly cumulative**, **Total cumulative**, Record count, Last update
- 🔔 **WebSocket real-time updates** - Instant push notifications on data measurement
- 🔄 60-second auto-polling (fallback if WebSocket fails)
- 📱 Responsive design
- 💡 **Human-readable display**: Automatic conversion to B, KB, MB, GB, TB
- 🎯 **Total Records hover popup**: Shows last 5 measurements with timestamps and sizes
- 🎨 Custom favicon and logo

### 3. Query Statistics (CLI)

Query all records:
```bash
./traffic-guard query
```

Query only this month's cumulative traffic:
```bash
./traffic-guard query --month
# or
./traffic-guard query -m
```

### 4. Version Information

```bash
./traffic-guard version
```

### 5. Storage Configuration

Show the active backend, current tuning, and registered implementations:

```bash
./traffic-guard storage
```

Validate the current backend and on-disk storage state:

```bash
./traffic-guard storage validate
```

Migrate data from the configured backend to a different one:

```bash
./traffic-guard storage migrate --to journal --dry-run
./traffic-guard storage migrate --to json --backup
./traffic-guard storage migrate --to journal
./traffic-guard storage migrate --from-backend json --to journal --from-file /var/lib/traffic-guard/traffic.json
./traffic-guard storage migrate --to json --from-file /var/lib/traffic-guard/traffic.json --to-file /tmp/traffic.json
./traffic-guard storage rollback --manifest /var/lib/traffic-guard/traffic.json.migration-20260315T120000Z.manifest.json
```

For detailed architecture and behavior of the storage subsystem, see:

- [Storage Architecture Guide](docs/storage-architecture.md)

For end-to-end runtime behavior and sequence examples, see:

- [Runtime Behavior](docs/system-flow.md)

### Help

```bash
# List all commands
./traffic-guard --help

# Specific command help
./traffic-guard web --help
./traffic-guard daemon --help
./traffic-guard query --help
```

## Data Format

Data is stored in `data/traffic.json` by default in the following format:

```json
{
  "records": [
    {
      "start_time": "2026-01-10T02:00:00Z",
      "end_time": "2026-01-10T03:00:00Z",
      "bytes_sent": 1048576,
      "interface": "eth0"
    }
  ],
  "last_system_bytes": 123456789,
  "last_measured_time": "2026-01-10T03:00:00Z"
}
```

## API Endpoints (Web Mode)

When running in web mode, the following APIs are available:

### GET /ws
WebSocket connection (real-time update notifications):
```javascript
const ws = new WebSocket('ws://localhost:8080/ws');
ws.onmessage = (event) => {
  const data = JSON.parse(event.data);
  // { "type": "update", "timestamp": "2026-01-10T14:30:00Z" }
  // Data update notification - client should refresh API calls
};
```

### GET /api/stats
Overall statistics:
```json
{
  "total_records": 100,
  "total_bytes": 5368709120,
  "month_bytes": 4294967296,
  "today_bytes": 1073741824,
  "last_update": "01/10 14:25"
}
```
**Note**: Returns values in bytes, automatically converted to human-readable format (B/KB/MB/GB/TB) on the web page.

### GET /api/traffic
Time-series chart data:
```json
[
  {
    "x": "2026-01-10T14:22:19+09:00",
    "y": 206273,
    "mb": 0.197
  }
]
```

### GET /api/recent
Last 5 measurement records (newest first):
```json
[
  {
    "start_time": "2026-01-10T14:22:19+09:00",
    "end_time": "2026-01-10T14:23:19+09:00",
    "bytes_sent": 206273,
    "interface": "eth0"
  }
]
```

### GET /resources/*
Static file serving (favicon, logo, etc.)

## Configuration

### Configuration via Flags

```bash
./traffic-guard web \
  --interface eth0 \
  --interval 1m \
  --data-file /var/lib/traffic-guard/data.json \
  --storage-backend json \
  --actions-dir /etc/traffic-guard/actions.d \
  --addr 127.0.0.1:8080
```

### Environment Variables

The following environment variables are supported:

- `TRAFFIC_THRESHOLD`: Traffic threshold (0.0 ~ 1.0)
- `TRAFFIC_VOLUME`: Monthly maximum traffic volume (examples: 5T, 500G, 50000M)
- `TRAFFIC_STORAGE_BACKEND`: Storage backend (`json`, `journal`, or `memory`)
- `TRAFFIC_JOURNAL_SNAPSHOT_THRESHOLD`: Snapshot threshold for `journal` backend
- `TRAFFIC_PPROF`: Runtime pprof listen address (for example: `127.0.0.1:6060`)
- `TRAFFIC_LOCALES_DIR`: Optional folder containing locale JSON overrides (for runtime i18n extension)

**Priority**: CLI flags > Environment variables > Default values

```bash
# Environment variable usage example
export TRAFFIC_THRESHOLD=0.8
export TRAFFIC_VOLUME=5T
export TRAFFIC_STORAGE_BACKEND=json
export TRAFFIC_JOURNAL_SNAPSHOT_THRESHOLD=256
./traffic-guard daemon
```

### Storage Backend Selection

- `json`: simplest and most transparent. Good default for small datasets and direct file inspection.
- `journal`: snapshot + append-only sidecar log. Better fit when writes are frequent and full-file rewrites start to dominate. Tune fold-in cadence with `--journal-snapshot-threshold`.
- `memory`: process-local ephemeral backend for tests, demos, and short-lived runs. Data does not survive restart.

## Execution Modes

The program runs in 3 modes via Cobra CLI:

1. **Daemon Mode**: Measures traffic in the background
   ```bash
   ./traffic-guard daemon
   ```

2. **Web Mode**: Runs dashboard and API server + traffic measurement
   ```bash
   ./traffic-guard web --addr 127.0.0.1:8080
   ```

3. **Query Mode**: Query statistics via CLI
   ```bash
   ./traffic-guard query
   ./traffic-guard query --month
   ```

## Usage in AWS EC2/Lightsail Traffic-Limited Environments

### Suitability Assessment

This approach is **suitable** for AWS environments:

✅ **Advantages:**
- tx_bytes measures all bytes actually transmitted from the network interface
- Uses the same criteria as AWS billing/throttling (outbound traffic)
- **1-minute interval** monitoring for fast detection
- Automatic action execution when threshold is exceeded

⚠️ **Considerations:**
- Counter resets on reboot (JSON records are preserved)
- Records only from measurement start time (start at beginning of month for month-to-date tracking)

### Threshold Action System

**Configuration Example:**
```bash
# 5TB monthly limit, notify at 80% (4TB)
export TRAFFIC_THRESHOLD=0.8
export TRAFFIC_VOLUME=5T
```

**Action Scripts:**
- Place `*.sh` files in `actions.d/` directory
- All scripts execute sequentially when threshold is exceeded
- Example scripts provided:
  - `01-notify.sh`: System log recording
  - `02-example-service-stop.sh`: Service stop example

**Adding Custom Actions:**
```bash
# Create actions.d/03-slack-notify.sh
#!/bin/bash
curl -X POST https://hooks.slack.com/services/YOUR/WEBHOOK/URL \
  -d '{"text":"Traffic threshold exceeded!"}'
```

## CI/CD with GitHub Actions

This project includes comprehensive CI/CD workflows:

- **PR Validation**: Enforces 80% test coverage, builds for all platforms, runs linters
- **Dev Branch CI**: Uploads build artifacts and coverage reports
- **Automated Releases**: Auto-increments version tags following `v[major].[minor].[rev]-YYYYMM.seq` format

See [`.github/workflows/README.md`](.github/workflows/README.md) for detailed documentation.

## License

MIT License

## Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

**Note**: All PRs must pass the 80% coverage threshold and linting checks.

## Shutdown

To stop the program, press `Ctrl+C` or send a `SIGTERM` signal.
