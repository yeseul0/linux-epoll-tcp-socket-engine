package main

import "github.com/prometheus/client_golang/prometheus"

var (
	// 1) receiver 처리 시간 (ReceivedAt → EnqueuedAt)
	receiverHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_receiver_seconds",
		Help:    "receiver 처리 시간 (ReceivedAt → EnqueuedAt)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
	// 2) 큐 대기 시간 (EnqueuedAt → DequeuedAt)
	queueWaitHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_queue_wait_seconds",
		Help:    "채널 대기 시간 (EnqueuedAt → worker 픽업)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
	// 3) worker 처리 시간 (DequeuedAt → WriteStart)
	workerHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_worker_seconds",
		Help:    "worker 처리 시간 (DequeuedAt → WriteStart)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
	// 4) 전송 시간 (WriteStart → WriteFinish)
	writeHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_write_seconds",
		Help:    "WriteFrame 소요 시간 (구독자 전원)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
	// 5) e2e latency (ReceivedAt → WriteFinish)
	totalLatencyHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_total_latency_seconds",
		Help:    "e2e latency (ReceivedAt → WriteFrame 완료)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
)

var (
	// receiver ReadMessage() 대기 시간 (≈0이면 TCP 버퍼 포화, 크면 receiver 여유)
	readWaitHist = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "tickcast_read_wait_seconds",
		Help:    "ReadMessage() 대기 시간 (0에 가까울수록 receiver 포화)",
		Buckets: prometheus.ExponentialBuckets(0.00001, 2, 20),
	})
)

func init() {
	prometheus.MustRegister(receiverHist, queueWaitHist, workerHist, writeHist, totalLatencyHist, readWaitHist)
}
