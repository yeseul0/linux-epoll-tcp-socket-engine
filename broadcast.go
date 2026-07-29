package main

import (
	"fmt"
	"hash/fnv"
	"syscall"
	"time"
)

// hash(종목코드) % N 으로 채널 인덱스 결정
// 같은 종목은 항상 같은 채널 → 같은 워커 → 순서 보장
func routeChannel(stockCode string, channels []chan PriceEvent) chan PriceEvent {
	h := fnv.New32a()
	h.Write([]byte(stockCode))
	idx := int(h.Sum32()) % len(channels)
	return channels[idx]
}

// broadcast 워커: 전담 채널에서 PriceEvent 꺼내 구독자 전원에게 전송
// 채널 1개 = 워커 1개 → 같은 채널로 온 이벤트는 항상 순서대로 처리
func broadcastWorker(id int, ch chan PriceEvent) {
	for event := range ch {
		dequeuedAt := time.Now()
		queueWaitHist.Observe(dequeuedAt.Sub(event.EnqueuedAt).Seconds())

		data, err := event.ToJSON()
		if err != nil {
			continue
		}

		subscribers := globalRegistry.GetSubscribers(event.StockCode)
		writeStart := time.Now()
		for _, fd := range subscribers {
			if err := WriteFrame(fd, data); err != nil {
				globalRegistry.Remove(fd)
				syscall.Close(fd)
			}
		}
		writeFinish := time.Now()
		writeHist.Observe(writeFinish.Sub(writeStart).Seconds())
		totalLatencyHist.Observe(writeFinish.Sub(event.ReceivedAt).Seconds())
		fmt.Printf("[Broadcast #%d] %s → %d명, latency: %v\n", id, event.StockCode, len(subscribers), writeFinish.Sub(event.ReceivedAt))
	}
}

// broadcast 워커풀 시작: N개 채널 생성, 각 채널마다 전용 워커 1개
func startBroadcastWorkers(n int) []chan PriceEvent {
	channels := make([]chan PriceEvent, n)
	for i := 0; i < n; i++ {
		channels[i] = make(chan PriceEvent, 1000)
		go broadcastWorker(i+1, channels[i])
	}
	fmt.Printf("[Broadcast] 워커 %d개 가동 (hash 라우팅)\n", n)
	return channels
}
