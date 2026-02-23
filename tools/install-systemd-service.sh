#!/bin/bash

# Traffic Guard - Systemd Service Installer
# This script installs traffic-guard as a systemd service

set -e

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Traffic Guard - Systemd Service Installer${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""

# Check if running as root
if [ "$EUID" -ne 0 ]; then 
    echo -e "${RED}❌ Error: This script must be run as root${NC}"
    echo "Please run: sudo $0"
    exit 1
fi

# Get script directory and project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Check if release binary exists
BINARY_PATH="$PROJECT_ROOT/build/linux-amd64/release/traffic-guard"

if [ ! -f "$BINARY_PATH" ]; then
    echo -e "${RED}❌ Error: Release binary not found at: $BINARY_PATH${NC}"
    echo ""
    echo "Please build the release binary first:"
    echo "  cd $PROJECT_ROOT"
    echo "  make release-linux-amd64"
    exit 1
fi

echo -e "${GREEN}✓${NC} Found release binary: $BINARY_PATH"

# Install binary to /usr/local/bin
INSTALL_PATH="/usr/local/bin/traffic-guard"
echo ""
echo -e "${BLUE}Installing binary...${NC}"
cp "$BINARY_PATH" "$INSTALL_PATH"
chmod +x "$INSTALL_PATH"
echo -e "${GREEN}✓${NC} Installed: $INSTALL_PATH"

# Create data directory
DATA_DIR="/var/lib/traffic-guard"
echo ""
echo -e "${BLUE}Creating data directory...${NC}"
mkdir -p "$DATA_DIR"
chmod 755 "$DATA_DIR"
echo -e "${GREEN}✓${NC} Created: $DATA_DIR"

# Create actions directory
ACTIONS_DIR="$DATA_DIR/actions.d"
mkdir -p "$ACTIONS_DIR"
chmod 755 "$ACTIONS_DIR"
echo -e "${GREEN}✓${NC} Created: $ACTIONS_DIR"

# Copy action scripts if they exist
if [ -d "$PROJECT_ROOT/actions.d" ]; then
    echo ""
    echo -e "${BLUE}Copying action scripts...${NC}"
    cp -r "$PROJECT_ROOT/actions.d/"* "$ACTIONS_DIR/" 2>/dev/null || true
    chmod +x "$ACTIONS_DIR/"*.sh 2>/dev/null || true
    SCRIPT_COUNT=$(find "$ACTIONS_DIR" -name "*.sh" 2>/dev/null | wc -l)
    if [ "$SCRIPT_COUNT" -gt 0 ]; then
        echo -e "${GREEN}✓${NC} Copied $SCRIPT_COUNT action script(s)"
    fi
fi

# Prompt for configuration
echo ""
echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Service Configuration${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""

# Get network interface
echo -e "${YELLOW}Available network interfaces:${NC}"
ip -o link show | awk -F': ' '{print "  - " $2}' | grep -v lo

echo ""
read -p "Enter network interface to monitor (e.g., eth0, ens5): " INTERFACE
if [ -z "$INTERFACE" ]; then
    echo -e "${RED}❌ Error: Interface cannot be empty${NC}"
    exit 1
fi

# Validate interface exists
if ! ip link show "$INTERFACE" &>/dev/null; then
    echo -e "${YELLOW}⚠️  Warning: Interface '$INTERFACE' not found${NC}"
    read -p "Continue anyway? (y/N): " CONFIRM
    if [[ ! "$CONFIRM" =~ ^[Yy]$ ]]; then
        exit 1
    fi
fi

# Get volume
echo ""
read -p "Enter monthly traffic volume (e.g., 500G, 1T, 2T): " VOLUME
if [ -z "$VOLUME" ]; then
    echo -e "${RED}❌ Error: Volume cannot be empty${NC}"
    exit 1
fi

# Get threshold
echo ""
read -p "Enter threshold percentage (e.g., 0.95 for 95%): " THRESHOLD
if [ -z "$THRESHOLD" ]; then
    echo -e "${RED}❌ Error: Threshold cannot be empty${NC}"
    exit 1
fi

# Ask about Slack webhook
echo ""
echo -e "${YELLOW}Slack Integration (optional):${NC}"
read -p "Enter Slack webhook URL (leave empty to skip): " SLACK_WEBHOOK

# Create environment file
ENV_FILE="/etc/traffic-guard.env"
echo ""
echo -e "${BLUE}Creating environment file...${NC}"

cat > "$ENV_FILE" <<EOF
# Traffic Guard Configuration
TRAFFIC_INTERFACE=$INTERFACE
TRAFFIC_VOLUME=$VOLUME
TRAFFIC_THRESHOLD=$THRESHOLD
EOF

if [ -n "$SLACK_WEBHOOK" ]; then
    echo "SLACK_WEBHOOK_URL=$SLACK_WEBHOOK" >> "$ENV_FILE"
fi

chmod 600 "$ENV_FILE"
echo -e "${GREEN}✓${NC} Created: $ENV_FILE"

# Create systemd service file
SERVICE_FILE="/etc/systemd/system/traffic-guard.service"
echo ""
echo -e "${BLUE}Creating systemd service...${NC}"

cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Traffic Guard - Network Traffic Monitoring Daemon
After=network.target

[Service]
Type=simple
EnvironmentFile=/etc/traffic-guard.env
ExecStart=/usr/local/bin/traffic-guard daemon \\
    --interface=\${TRAFFIC_INTERFACE} \\
    --volume=\${TRAFFIC_VOLUME} \\
    --threshold=\${TRAFFIC_THRESHOLD} \\
    --data-file=$DATA_DIR/traffic.json \\
    --actions-dir=$ACTIONS_DIR
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal
SyslogIdentifier=traffic-guard

# Security hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$DATA_DIR
ReadOnlyPaths=/sys/class/net

[Install]
WantedBy=multi-user.target
EOF

echo -e "${GREEN}✓${NC} Created: $SERVICE_FILE"

# Reload systemd
echo ""
echo -e "${BLUE}Reloading systemd...${NC}"
systemctl daemon-reload
echo -e "${GREEN}✓${NC} Systemd reloaded"

# Summary
echo ""
echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Installation Complete!${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""
echo -e "${GREEN}Configuration:${NC}"
echo "  Interface:     $INTERFACE"
echo "  Volume:        $VOLUME"
echo "  Threshold:     $THRESHOLD"
echo "  Data Dir:      $DATA_DIR"
echo "  Actions Dir:   $ACTIONS_DIR"
echo "  Binary:        $INSTALL_PATH"
echo "  Service File:  $SERVICE_FILE"
echo "  Env File:      $ENV_FILE"
echo ""
echo -e "${YELLOW}Next Steps:${NC}"
echo ""
echo "1. Start the service:"
echo "   ${GREEN}sudo systemctl start traffic-guard${NC}"
echo ""
echo "2. Check service status:"
echo "   ${GREEN}sudo systemctl status traffic-guard${NC}"
echo ""
echo "3. View logs:"
echo "   ${GREEN}sudo journalctl -u traffic-guard -f${NC}"
echo ""
echo "4. Enable auto-start on boot:"
echo "   ${GREEN}sudo systemctl enable traffic-guard${NC}"
echo ""
echo "5. Start web dashboard (optional):"
echo "   ${GREEN}/usr/local/bin/traffic-guard web --data-file=$DATA_DIR/traffic.json${NC}"
echo ""
echo -e "${YELLOW}Configuration Files:${NC}"
echo "  Edit environment: ${GREEN}sudo nano $ENV_FILE${NC}"
echo "  Edit service:     ${GREEN}sudo nano $SERVICE_FILE${NC}"
echo "  Then reload:      ${GREEN}sudo systemctl daemon-reload && sudo systemctl restart traffic-guard${NC}"
echo ""
