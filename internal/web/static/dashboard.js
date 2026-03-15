let timeSeriesChart;
let dailyChart;
let recentRecords = [];
let terminal;

async function loadData() {
    try {
        const [trafficRes, dailyRes, statsRes, recentRes, logRes] = await Promise.all([
            fetch('/api/traffic'),
            fetch('/api/daily'),
            fetch('/api/stats'),
            fetch('/api/recent'),
            fetch('/api/actions-log')
        ]);

        const traffic = await trafficRes.json();
        const daily = await dailyRes.json();
        const stats = await statsRes.json();
        recentRecords = await recentRes.json();
        const actionsLog = await logRes.json();

        updateStats(stats);
        updateCharts(traffic, daily);
        updateActionsLog(actionsLog, stats);
    } catch (error) {
        console.error('Error loading data:', error);
    }
}

function updateRecentPopup() {
    const recentList = document.getElementById('recent-list');
    if (!recentRecords || recentRecords.length === 0) {
        recentList.innerHTML = '<div style="color: #999;">No records yet</div>';
        return;
    }

    let html = '';
    recentRecords.forEach((record, index) => {
        const time = new Date(record.end_time).toLocaleString('en-US', {
            month: '2-digit',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit'
        });
        const size = formatBytesPlain(record.bytes_sent);
        html += '<div style="padding: 5px 0; border-bottom: ' + (index < recentRecords.length - 1 ? '1px solid #eee' : 'none') + ';">' +
            '<span style="color: #667eea; font-weight: 500;">' + time + '</span>' +
            '<span style="float: right; color: #333;">' + size + '</span>' +
            '</div>';
    });
    recentList.innerHTML = html;
}

function formatBytes(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    const value = bytes / Math.pow(k, i);
    return value.toFixed(2) + ' <span class="stat-unit">' + sizes[i] + '</span>';
}

function formatBytesPlain(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    const value = bytes / Math.pow(k, i);
    return value.toFixed(2) + ' ' + sizes[i];
}

function updateStats(stats) {
    const statCards = document.querySelectorAll('.stat-card .stat-value');
    statCards[0].innerHTML = formatBytes(stats.today_bytes);
    statCards[1].innerHTML = formatBytes(stats.month_bytes);
    statCards[2].innerHTML = formatBytes(stats.total_bytes);
    statCards[3].textContent = stats.total_records.toLocaleString();
    statCards[4].innerHTML = '<span class="stat-value-compact">' + stats.last_update + '</span>';
    window.thresholdValue = stats.threshold;
    window.volumeValue = stats.volume;

    const slackBadge = document.getElementById('slack-badge');
    slackBadge.style.display = stats.slack_enabled ? 'block' : 'none';

    const dashboardTitle = document.getElementById('dashboard-title');
    if (stats.threshold > 0 && stats.volume > 0) {
        const thresholdBytes = stats.volume * stats.threshold;
        const isExceeded = stats.month_bytes >= thresholdBytes;
        dashboardTitle.classList.toggle('threshold-exceeded', isExceeded);
    } else {
        dashboardTitle.classList.remove('threshold-exceeded');
    }

    updateThresholdDisplay(stats);
}

function updateActionsLog(logData, stats) {
    const logContainer = document.getElementById('actions-log-container');
    const isExceeded = stats.threshold > 0 && stats.volume > 0 &&
        stats.month_bytes >= (stats.volume * stats.threshold);

    if (isExceeded && logData.exists) {
        logContainer.classList.add('show');
        if (!terminal) {
            terminal = new Terminal({
                cols: 120,
                rows: 24,
                theme: {
                    background: '#000000',
                    foreground: '#ffffff',
                    cursor: '#00ff00',
                    selection: '#ffffff40'
                },
                fontSize: 13,
                fontFamily: '"Fira Code", monospace',
                cursorBlink: false,
                disableStdin: true,
                convertEol: true
            });
            terminal.open(document.getElementById('terminal'));
        }
        terminal.clear();
        terminal.write(logData.content);
    } else {
        logContainer.classList.remove('show');
    }
}

function updateThresholdDisplay(stats) {
    let thresholdContainer = document.getElementById('threshold-info');
    if (!thresholdContainer) {
        thresholdContainer = document.createElement('div');
        thresholdContainer.id = 'threshold-info';
        thresholdContainer.style.cssText = 'margin: 20px 0; padding: 15px; background: #f8f9fa; border-radius: 8px; border-left: 4px solid #667eea;';
        document.querySelector('.container').insertBefore(thresholdContainer, document.querySelector('.chart-card'));
    }

    if (stats.threshold > 0 && stats.volume > 0) {
        const thresholdBytes = stats.volume * stats.threshold;
        const currentRatio = (stats.month_bytes / stats.volume) * 100;
        const thresholdPercentage = stats.threshold * 100;
        let statusColor = '#28a745';
        let statusText = 'Normal';
        if (currentRatio >= thresholdPercentage) {
            statusColor = '#dc3545';
            statusText = 'Threshold Exceeded';
        } else if (currentRatio >= thresholdPercentage * 0.9) {
            statusColor = '#ffc107';
            statusText = 'Warning';
        }

        thresholdContainer.innerHTML =
            '<div style="font-size: 1.1em; font-weight: 600; margin-bottom: 10px; color: #333;">📊 Traffic Threshold Configuration</div>' +
            '<div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 15px;">' +
            '<div><div style="font-size: 0.9em; color: #666;">Monthly Limit</div><div style="font-size: 1.2em; font-weight: 600; color: #667eea;">' + formatBytesPlain(stats.volume) + '</div></div>' +
            '<div><div style="font-size: 0.9em; color: #666;">Threshold</div><div style="font-size: 1.2em; font-weight: 600; color: #764ba2;">' + thresholdPercentage.toFixed(0) + '% (' + formatBytesPlain(thresholdBytes) + ')</div></div>' +
            '<div><div style="font-size: 0.9em; color: #666;">Current Usage</div><div style="font-size: 1.2em; font-weight: 600; color: ' + statusColor + ';">' + currentRatio.toFixed(2) + '% (' + formatBytesPlain(stats.month_bytes) + ')</div></div>' +
            '<div><div style="font-size: 0.9em; color: #666;">Status</div><div style="font-size: 1.2em; font-weight: 600; color: ' + statusColor + ';">' + statusText + '</div></div>' +
            '</div>';
        thresholdContainer.style.display = 'block';
    } else {
        thresholdContainer.style.display = 'none';
    }
}

function updateCharts(data, dailyData) {
    const timeSeriesData = data.map((d) => ({
        x: new Date(d.x).getTime(),
        y: d.mb
    }));

    if (timeSeriesChart) {
        timeSeriesChart.updateSeries([{ name: 'Traffic', data: timeSeriesData }]);
    } else {
        const timeSeriesOptions = {
            series: [{ name: 'Traffic', data: timeSeriesData }],
            chart: { type: 'area', height: 350, zoom: { enabled: true }, toolbar: { show: true } },
            dataLabels: { enabled: false },
            stroke: { curve: 'smooth', width: 2 },
            fill: { type: 'gradient', gradient: { shadeIntensity: 1, opacityFrom: 0.7, opacityTo: 0.3 } },
            colors: ['#667eea'],
            xaxis: { type: 'datetime', labels: { datetimeUTC: false } },
            yaxis: {
                title: { text: 'Cumulative Traffic (MB)' },
                labels: { formatter: function (val) { return val.toFixed(2) + ' MB'; } }
            },
            tooltip: {
                x: { format: 'yyyy-MM-dd HH:mm' },
                y: { formatter: function (val) { return val.toFixed(2) + ' MB'; } }
            }
        };
        timeSeriesChart = new ApexCharts(document.querySelector('#timeSeriesChart'), timeSeriesOptions);
        timeSeriesChart.render();
    }

    const dates = dailyData.map((d) => d.date);
    const values = dailyData.map((d) => d.bytes);
    const thresholdLineValue = (window.thresholdValue && window.volumeValue)
        ? window.volumeValue * window.thresholdValue
        : null;

    if (dailyChart) {
        dailyChart.updateSeries([{ name: 'Daily Traffic', data: values }]);
        dailyChart.updateOptions({
            xaxis: { categories: dates },
            annotations: thresholdLineValue ? {
                yaxis: [{
                    y: thresholdLineValue,
                    borderColor: '#FF0000',
                    strokeDashArray: 5,
                    label: {
                        borderColor: '#FF0000',
                        style: { color: '#fff', background: '#FF0000' },
                        text: 'Threshold: ' + formatBytesPlain(thresholdLineValue)
                    }
                }]
            } : {}
        });
    } else {
        const dailyOptions = {
            series: [{ name: 'Daily Traffic', data: values }],
            chart: { type: 'bar', height: 350 },
            plotOptions: { bar: { borderRadius: 8, dataLabels: { position: 'top' } } },
            dataLabels: {
                enabled: true,
                formatter: function (val) { return formatBytesPlain(val); },
                offsetY: -20,
                style: { fontSize: '12px', colors: ['#304758'] }
            },
            colors: ['#764ba2'],
            xaxis: { categories: dates, position: 'bottom' },
            yaxis: {
                title: { text: 'Traffic' },
                labels: { formatter: function (val) { return formatBytesPlain(val); } }
            },
            annotations: thresholdLineValue ? {
                yaxis: [{
                    y: thresholdLineValue,
                    borderColor: '#FF0000',
                    strokeDashArray: 5,
                    label: {
                        borderColor: '#FF0000',
                        style: { color: '#fff', background: '#FF0000' },
                        text: 'Threshold: ' + formatBytesPlain(thresholdLineValue)
                    }
                }]
            } : {}
        };
        dailyChart = new ApexCharts(document.querySelector('#dailyChart'), dailyOptions);
        dailyChart.render();
    }
}

document.addEventListener('DOMContentLoaded', function () {
    const totalRecordsCard = document.getElementById('total-records-card');
    const recentPopup = document.getElementById('recent-popup');

    totalRecordsCard.addEventListener('mouseenter', function () {
        updateRecentPopup();
        recentPopup.style.display = 'block';
    });

    totalRecordsCard.addEventListener('mouseleave', function () {
        recentPopup.style.display = 'none';
    });

    setInterval(loadData, 60000);
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(protocol + '//' + window.location.host + '/ws');
    ws.onmessage = function (event) {
        console.log('Received update notification:', event.data);
        loadData();
    };
    ws.onclose = function () {
        console.log('WebSocket disconnected, falling back to polling');
    };
    ws.onerror = function (error) {
        console.error('WebSocket error:', error);
    };

    loadData();
});
