#!/bin/bash
# Example action script: Send notification when threshold is exceeded

echo "========================================="
echo "🚨 TRAFFIC THRESHOLD EXCEEDED!"
echo "Current Time: $(date)"
echo "Interface: ${TRAFFIC_INTERFACE:-eth0}"
echo "Threshold: ${TRAFFIC_THRESHOLD:-N/A}"
echo "Volume Limit: ${TRAFFIC_VOLUME:-N/A}"
echo "Current TX (bytes): ${TRAFFIC_GUARD_CURRENT_TX:-0}"
echo "========================================="

sleep 1
echo "✓ Notification sent successfully"

# Add your notification logic here
# Examples:
# - Send email
# - Post to Slack webhook
# - Send SMS via Twilio
# - Log to external monitoring system

# Example: Write to system log
logger -t traffic-guard "Traffic threshold exceeded at $(date)"
