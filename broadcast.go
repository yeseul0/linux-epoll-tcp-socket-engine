package main

import (
	"fmt"
	"syscall"
)

// KIS Receiver에서 가격 이벤트를 밀어넣는 채널
// broadcastWorker들이 여기서 꺼내서 fan-out 처리
var broadcastChannel = make(chan PriceEvent, 1000)

// broadcast 워커: broadcastChannel에서 PriceEvent를 꺼내 구독자 전원에게 전송
// [Before 버전] 여러 워커가 하나의 채널을 공유 →
// 같은 종목의 이벤트 A, B가 서로 다른 워커에 배분될 수 있어 순서 보장 안 됨
func broadcastWorker(id int) {
	for event := range broadcastChannel {
		data, err := event.ToJSON()
		if err != nil {
			continue
		}

		subscribers := globalRegistry.GetSubscribers(event.StockCode)
		fmt.Printf("[Broadcast #%d] %s → %d명 전송\n", id, event.StockCode, len(subscribers))

		for _, fd := range subscribers {
			if err := WriteFrame(fd, data); err != nil {
				// 전송 실패 = dead connection → 레지스트리에서 제거
				globalRegistry.Remove(fd)
				syscall.Close(fd)
			}
		}
	}
}

// broadcast 워커풀 시작 (main.go에서 호출)
func startBroadcastWorkers(count int) {
	for i := 1; i <= count; i++ {
		go broadcastWorker(i)
	}
	fmt.Printf("[Broadcast] 워커 %d개 가동\n", count)
}
