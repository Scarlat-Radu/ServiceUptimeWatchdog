# Service Watchdog

A cross-platform terminal application for monitoring service uptime with a beautiful dashboard, configurable alerts, and YAML-based configuration.

![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go)
![Platform](https://img.shields.io/badge/Platform-Windows%20|%20Linux%20|%20macOS-blue)

## Features

- **📊 Real-time Dashboard**: Compact terminal UI showing service status, response times, and uptime percentages
- **🔍 Multi-Protocol Support**: Monitor HTTP(S), TCP, ICMP (Ping), DNS, and SSL Certificate expiry
- **📁 YAML Configuration**: Organize services in groups using multiple YAML files
- **⏰ Flexible Intervals**: Set global or per-service check intervals
- **📧 Email Alerts**: Get notified when services go down or recover
- **✏️ Built-in Config Editor**: Edit configurations without leaving the dashboard
- **🖥️ Cross-platform**: Works on Windows, Linux, and macOS terminals

## Installation

### From Source

```bash
# Clone the repository
git clone https://github.com/yourusername/service-watchdog.git
cd service-watchdog

# Build the application
go build -o watchdog ./cmd/watchdog

# Or install directly
go install ./cmd/watchdog
```

### Pre-built Binaries

Download the latest release for your platform from the [Releases](https://github.com/yourusername/service-watchdog/releases) page.

## Quick Start

1. **Initialize configuration files:**
   ```bash
   ./watchdog --init
   ```

2. **Edit the configuration** (optional):
   - Edit `config.yaml` for global settings and alerts
   - Edit files in `configs/` directory for service groups

3. **Run the application:**
   ```bash
   ./watchdog
   ```

## Configuration

### Global Configuration (`config.yaml`)

```yaml
# Default check interval for all services
default_interval: 30s
default_timeout: 10s

# Directory containing service group files
config_dir: configs

# Alert configuration
alerts:
  enabled: true
  alert_interval: 5m  # Minimum time between alerts for same service
  email:
    enabled: true
    smtp_host: smtp.gmail.com
    smtp_port: 587
    username: your-email@gmail.com
    password: your-app-password
    from: your-email@gmail.com
    to:
      - admin@example.com
    use_starttls: true

# Dashboard settings
dashboard:
  refresh_rate: 5s
  show_response_time: true
  show_last_check: true
  compact_mode: true
```

### Service Group Files (`configs/*.yaml`)

Each YAML file in the `configs` directory represents a service group:

```yaml
name: Production Services
description: Critical production endpoints
default_interval: 30s
default_timeout: 10s

services:
  - name: Main Website
    type: http          # Optional, default is http
    url: https://example.com
    expected_status: 200
    method: GET

  - name: Database Server
    type: tcp
    host: db.example.com
    port: 5432
    timeout: 5s

  - name: Gateway Ping
    type: icmp
    host: 192.168.1.1
    interval: 10s

  - name: DNS Resolution
    type: dns
    host: example.com
    query_type: A       # A, AAAA, CNAME
    
  - name: SSL Certificate
    type: ssl
    url: https://secure.example.com
    port: 443
    interval: 24h       # Check daily
```

### Service Configuration Options

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `name` | string | Yes | - | Display name for the service |
| `type` | string | No | http | Service type: `http`, `tcp`, `icmp`, `dns`, `ssl` |
| `url` | string | Cond | - | URL (for HTTP/SSL) or Host helper |
| `host` | string | Cond | - | Hostname/IP for TCP/ICMP/DNS |
| `port` | int | Cond | - | Port for TCP/SSL |
| `query_type` | string | No | A | DNS query type (A, AAAA, CNAME) |
| `expected_status` | int | No | 200 | Expected HTTP status code |
| `method` | string | No | GET | HTTP method (GET, POST, HEAD, etc.) |
| `interval` | duration | No | group default | Check interval (e.g., "30s", "1m") |
| `timeout` | duration | No | group default | Request timeout |
| `headers` | array | No | [] | Custom HTTP headers |

## Usage

### Dashboard Mode (Default)

```bash
./watchdog
```

### Headless Mode

Run without the interactive dashboard (useful for servers):

```bash
./watchdog --no-dashboard
```

### Command Line Options

```
Usage: watchdog [options]

Options:
  -config string
        Path to global configuration file (default "config.yaml")
  -configs string
        Path to service configuration directory (default "configs")
  -no-dashboard
        Run without the dashboard (headless mode)
  -init
        Initialize default configuration files
  -version
        Show version information
```

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `q` / `Ctrl+C` | Quit application |
| `r` | Refresh all services immediately |
| `R` | Reload configuration files |
| `?` | Show help |
| `↑/↓` | Navigate services |
| `Enter` | Force check selected service |
| `e` | Open configuration editor |
| `a` | Open alerts configuration |
| `Escape` | Close dialogs/help |

## Building for Multiple Platforms

```bash
# Windows
GOOS=windows GOARCH=amd64 go build -o watchdog.exe ./cmd/watchdog

# Linux
GOOS=linux GOARCH=amd64 go build -o watchdog-linux ./cmd/watchdog

# macOS
GOOS=darwin GOARCH=amd64 go build -o watchdog-mac ./cmd/watchdog

# macOS ARM (M1/M2)
GOOS=darwin GOARCH=arm64 go build -o watchdog-mac-arm ./cmd/watchdog
```

## Project Structure

```
service-watchdog/
├── cmd/
│   └── watchdog/
│       └── main.go           # Application entry point
├── internal/
│   ├── alerts/
│   │   └── alerts.go         # Alert management and email sending
│   ├── config/
│   │   └── config.go         # Configuration types and loading
│   ├── dashboard/
│   │   └── dashboard.go      # Terminal UI dashboard
│   ├── editor/
│   │   └── editor.go         # Configuration editor UI
│   └── monitor/
│       └── monitor.go        # Service monitoring logic
├── configs/                   # Service group configuration files
│   ├── web-services.yaml
│   └── internal-services.yaml
├── config.yaml               # Global configuration
├── go.mod
├── go.sum
└── README.md
```

## Email Alert Setup

### Gmail

1. Enable 2-Factor Authentication on your Google account
2. Generate an App Password: Google Account → Security → App passwords
3. Use the app password in your configuration

### Other SMTP Providers

Configure your SMTP settings accordingly:

```yaml
alerts:
  email:
    smtp_host: smtp.yourprovider.com
    smtp_port: 587
    username: your-username
    password: your-password
    use_starttls: true  # or use_tls: true for port 465
```

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT License - see [LICENSE](LICENSE) for details.
