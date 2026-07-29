package main

import "github.com/prometheus/client_golang/prometheus"

var (
	queueWaitHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "broadcast_queue_wait_seconds",
		Help:    "채널 대기 시간 (EnqueuedAt → worker 픽업)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20), // 10µs ~ 10s
	})
	writeHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "broadcast_write_seconds",
		Help:    "WriteFrame 소요 시간",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
	totalLatencyHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "broadcast_total_latency_seconds",
		Help:    "e2e latency (ReceivedAt → WriteFrame 완료)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
)

func init() {
	prometheus.MustRegister(queueWaitHist, writeHist, totalLatencyHist)
}
