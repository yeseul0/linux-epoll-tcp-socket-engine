package main

import (
	"hash/fnv"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var seenStocks sync.Map // stockCode → struct{}{} (처음 본 종목 추적)

var hotStockChannel map[string]int // main에서 주입 (stockCode → 전용 채널 인덱스)

// 이벤트 라우팅: 핫 종목은 전용 채널, 나머지는 hash % broadcastChannelCount
func routeChannel(stockCode string, channels []chan PriceEvent) chan PriceEvent {
	stockEventCount.WithLabelValues(stockCode).Inc()

	if idx, ok := hotStockChannel[stockCode]; ok {
		channelEventCount.WithLabelValues(strconv.Itoa(idx)).Inc()
		return channels[idx]
	}

	h := fnv.New32a()
	h.Write([]byte(stockCode))
	idx := int(h.Sum32()) % broadcastChannelCount

	if _, loaded := seenStocks.LoadOrStore(stockCode, struct{}{}); !loaded {
		channelStockCount.WithLabelValues(strconv.Itoa(idx)).Inc()
	}
	channelEventCount.WithLabelValues(strconv.Itoa(idx)).Inc()

	return channels[idx]
}

// broadcast 워커: 전담 채널에서 PriceEvent 꺼내 구독자 전원에게 전송
// 채널 1개 = 워커 1개 → 같은 채널로 온 이벤트는 항상 순서대로 처리
func broadcastWorker(id int, ch chan PriceEvent) {
	for event := range ch {
		dequeuedAt := time.Now()
		queueWaitHist.Observe(dequeuedAt.Sub(event.EnqueuedAt).Seconds())

		parsePriceEvent(event.RawFields, &event)

		data, err := event.ToJSON()
		if err != nil {
			continue
		}

		subscribers := globalRegistry.GetSubscribers(event.StockCode)
		writeStart := time.Now()
		workerHist.Observe(writeStart.Sub(dequeuedAt).Seconds()) // ③
		for _, fd := range subscribers {
			if err := WriteFrame(fd, data); err != nil {
				if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
					// slow consumer: 이번 틱 skip (다음 틱으로 자연스럽게 복구)
					continue
				}
				globalRegistry.Remove(fd)
				syscall.Close(fd)
			}
		}
		writeFinish := time.Now()
		writeHist.Observe(writeFinish.Sub(writeStart).Seconds())
		totalLatencyHist.Observe(writeFinish.Sub(event.ReceivedAt).Seconds())
		// fmt.Printf("[Broadcast #%d] %s → %d명, latency: %v\n", id, event.StockCode, len(subscribers), writeFinish.Sub(event.ReceivedAt))
	}
}

// broadcast 워커풀 시작
// channelCount: 채널 수 (hash 라우팅 분산 단위)
// workerCount:  채널당 워커 수 (1이면 순서 보장, >1이면 병렬 처리 but 순서 미보장)
func startBroadcastWorkers(channelCount, workerCount int) []chan PriceEvent {
	channels := make([]chan PriceEvent, channelCount)
	for i := 0; i < channelCount; i++ {
		channels[i] = make(chan PriceEvent, 1000)
		for w := 0; w < workerCount; w++ {
			id := i*workerCount + w + 1
			go broadcastWorker(id, channels[i])
		}
	}
	return channels
}
