#!/bin/bash

# Slack Notification Script for Traffic Guard
# This script sends a notification to Slack when traffic threshold is exceeded

set -e

echo "=========================================="
echo "Slack Notification Script"
echo "=========================================="
echo ""

# Check if SLACK_WEBHOOK_URL is set
if [ -z "$SLACK_WEBHOOK_URL" ]; then
    echo "⚠️  SLACK_WEBHOOK_URL environment variable is not set"
    echo ""
    echo "To enable Slack notifications, set the webhook URL:"
    echo "  export SLACK_WEBHOOK_URL='https://hooks.slack.com/services/YOUR/WEBHOOK/URL'"
    echo ""
    echo "Skipping Slack notification."
    exit 0
fi

echo "✓ SLACK_WEBHOOK_URL is configured"
echo ""

# Get current system information
HOSTNAME=$(hostname)
CURRENT_TIME=$(date +'%Y-%m-%d %H:%M:%S')
INTERFACE="${TRAFFIC_INTERFACE:-eth0}"

# Get current month traffic from environment variable
if [ -n "$TRAFFIC_GUARD_CURRENT_TX" ]; then
    CURRENT_TX_BYTES="$TRAFFIC_GUARD_CURRENT_TX"
    CURRENT_TX_GB=$(echo "scale=1; $CURRENT_TX_BYTES / 1024 / 1024 / 1024" | bc)
else
    CURRENT_TX_BYTES="N/A"
    CURRENT_TX_GB="N/A"
fi

# Get threshold configuration from environment variables
VOLUME="${TRAFFIC_VOLUME:-N/A}"
THRESHOLD="${TRAFFIC_THRESHOLD:-N/A}"

# Calculate threshold in GB if available
if [ "$VOLUME" != "N/A" ] && [ "$THRESHOLD" != "N/A" ]; then
    # Convert volume to bytes (simple parsing for G/T suffixes)
    VOLUME_UPPER=$(echo "$VOLUME" | tr '[:lower:]' '[:upper:]')
    VOLUME_NUM=$(echo "$VOLUME_UPPER" | sed 's/[GT]B*//g')
    
    if [[ "$VOLUME_UPPER" =~ T ]]; then
        VOLUME_GB=$(echo "scale=1; $VOLUME_NUM * 1024" | bc)
    else
        VOLUME_GB="$VOLUME_NUM"
    fi
    
    THRESHOLD_GB=$(echo "scale=1; $VOLUME_GB * $THRESHOLD" | bc)
    THRESHOLD_PERCENT=$(echo "scale=1; $THRESHOLD * 100" | bc)
else
    VOLUME_GB="N/A"
    THRESHOLD_GB="N/A"
    THRESHOLD_PERCENT="N/A"
fi

echo "Preparing Slack message..."
echo "  Hostname: $HOSTNAME"
echo "  Time: $CURRENT_TIME"
echo "  Interface: $INTERFACE"
echo "  Volume Limit: $VOLUME ($VOLUME_GB GB)"
echo "  Threshold: $THRESHOLD_PERCENT% ($THRESHOLD_GB GB)"
echo "  Current Month TX: $CURRENT_TX_GB GB"
echo ""

# Create Slack message with rich formatting
SLACK_MESSAGE=$(cat <<SLACKMSG
{
  "blocks": [
    {
      "type": "header",
      "text": {
        "type": "plain_text",
        "text": "🚨 Traffic Threshold Exceeded",
        "emoji": true
      }
    },
    {
      "type": "section",
      "fields": [
        {
          "type": "mrkdwn",
          "text": "*Server:*\n\`$HOSTNAME\`"
        },
        {
          "type": "mrkdwn",
          "text": "*Time:*\n$CURRENT_TIME"
        }
      ]
    },
    {
      "type": "section",
      "fields": [
        {
          "type": "mrkdwn",
          "text": "*Interface:*\n\`$INTERFACE\`"
        },
        {
          "type": "mrkdwn",
          "text": "*Current Month TX:*\n*$CURRENT_TX_GB GB*"
        }
      ]
    },
    {
      "type": "divider"
    },
    {
      "type": "section",
      "fields": [
        {
          "type": "mrkdwn",
          "text": "*Monthly Limit:*\n$VOLUME ($VOLUME_GB GB)"
        },
        {
          "type": "mrkdwn",
          "text": "*Threshold:*\n$THRESHOLD_PERCENT% ($THRESHOLD_GB GB)"
        }
      ]
    },
    {
      "type": "section",
      "text": {
        "type": "mrkdwn",
        "text": ":warning: *Action Required:* Traffic usage has exceeded the configured threshold. Please review network activity and take appropriate measures."
      }
    },
    {
      "type": "context",
      "elements": [
        {
          "type": "mrkdwn",
          "text": "Sent by Traffic Guard monitoring system"
        }
      ]
    }
  ]
}
SLACKMSG
)

# Send to Slack
echo "Sending notification to Slack..."
HTTP_RESPONSE=$(curl -s -w "\n%{http_code}" -X POST \
    -H 'Content-Type: application/json' \
    -d "$SLACK_MESSAGE" \
    "$SLACK_WEBHOOK_URL")

HTTP_CODE=$(echo "$HTTP_RESPONSE" | tail -n1)
HTTP_BODY=$(echo "$HTTP_RESPONSE" | head -n-1)

if [ "$HTTP_CODE" = "200" ]; then
    echo "✓ Slack notification sent successfully!"
    echo "  Response: $HTTP_BODY"
else
    echo "❌ Failed to send Slack notification"
    echo "  HTTP Code: $HTTP_CODE"
    echo "  Response: $HTTP_BODY"
    exit 1
fi

echo ""
echo "=========================================="
echo "Slack Notification Completed"
echo "=========================================="
