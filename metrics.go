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
	// 채널별 종목 수 (hash % N 분포가 균등한가)
	channelStockCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tickcast_channel_stock_count",
		Help: "채널별 배정된 종목 수",
	}, []string{"channel"})

	// 채널별 누적 이벤트 수 (거래량 가중 실제 부하)
	channelEventCount = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tickcast_channel_events_total",
		Help: "채널별 누적 이벤트 수 (거래량 많은 종목이 쏠리면 불균등)",
	}, []string{"channel"})

	// 종목별 누적 이벤트 수 (hot stock 선별 기준)
	stockEventCount = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tickcast_stock_events_total",
		Help: "종목별 누적 이벤트 수",
	}, []string{"stock_code"})
)

func init() {
	prometheus.MustRegister(
		receiverHist, queueWaitHist, workerHist, writeHist, totalLatencyHist,
		channelStockCount, channelEventCount, stockEventCount,
	)
}
