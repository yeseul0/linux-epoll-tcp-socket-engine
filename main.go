package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	connHandlerCount      = 50   // connHandler 고루틴 수
	broadcastChannelCount = 4    // 일반 broadcast 채널 수 (hash % N)
	broadcastWorkerCount  = 1    // 채널당 워커 수
	eventLoopCount        = 1    // SO_REUSEPORT 이벤트 루프 수 (Before=1, After=4)
	acceptBacklog         = 4096 // 커널 Accept 큐 크기
	connEventBufSize      = 1000 // connEventChannel(연결 이벤트) 버퍼 크기
)

// 전체 구독 레지스트리 (패키지 전역)
// broadcast.go, conn_handler.go에서 공유
var globalRegistry = NewRegistry()

func main() {
	// 포트 설정
	port := 8080
	if p := os.Getenv("SERVER_PORT"); p != "" {
		if v, err := strconv.Atoi(p); err == nil {
			port = v
		}
	}

	// ── 1. connHandler 워커풀 시작 ───────────────────────────────
	connEventChannel := make(chan int, connEventBufSize)
	startConnHandlers(connHandlerCount, connEventChannel)

	// ── 2. 핫 종목 전용 채널 맵 생성 (KIS_HOT_STOCKS=005930,000660) ──
	hotStockChannel = make(map[string]int)
	if hotEnv := os.Getenv("KIS_HOT_STOCKS"); hotEnv != "" {
		for i, code := range strings.Split(hotEnv, ",") {
			code = strings.TrimSpace(code)
			if code != "" {
				hotStockChannel[code] = broadcastChannelCount + i
			}
		}
	}

	// ── 3. broadcast 워커풀 시작 (일반 4채널 + 핫 종목 전용 채널) ──
	broadcastChannels := startBroadcastWorkers(broadcastChannelCount+len(hotStockChannel), broadcastWorkerCount)

	// ── 4. KIS 실시간 수신 시작 ────────────────────────────────
	go startKISReceiver(broadcastChannels)

	// ── 5. /metrics 엔드포인트 (Prometheus scrape용, :9091) ────
	go func() {
		http.Handle("/metrics", promhttp.Handler())
		log.Fatal(http.ListenAndServe(":9091", nil))
	}()

	// ── 6. SO_REUSEPORT: eventLoopCount개 소켓 → 각자 epoll + 이벤트 루프 ──
	fmt.Printf("[Server] :%d 수신 대기 중 (이벤트 루프 %d개)\n", port, eventLoopCount)
	for i := 0; i < eventLoopCount; i++ {
		serverFd, err := createServerSocket(port)
		if err != nil {
			log.Fatalf("서버 소켓 생성 실패: %v", err)
		}
		epollFd, err := setupEpoll(serverFd)
		if err != nil {
			log.Fatalf("epoll 설정 실패: %v", err)
		}
		if i < eventLoopCount-1 {
			go runEventLoop(epollFd, serverFd, connEventChannel)
		} else {
			runEventLoop(epollFd, serverFd, connEventChannel) // 마지막은 메인 고루틴에서 블로킹
		}
	}
}
