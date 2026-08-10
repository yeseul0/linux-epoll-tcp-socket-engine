package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	connHandlerCount      = 50   // connHandler 고루틴 수
	broadcastChannelCount = 4    // 일반 broadcast 채널 수 (hash % N)
	broadcastWorkerCount  = 1    // 채널당 워커 수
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

	// ── 1. 서버 소켓 생성 ──────────────────────────────────────
	serverFd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		log.Fatalf("소켓 생성 실패: %v", err)
	}
	defer syscall.Close(serverFd)

	// 서버 재시작 시 포트 즉시 재사용 가능하게
	syscall.SetsockoptInt(serverFd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)

	if err := syscall.SetNonblock(serverFd, true); err != nil {
		log.Fatalf("Non-blocking 설정 실패: %v", err)
	}

	// ── 2. Bind + Listen ───────────────────────────────────────
	addr := &syscall.SockaddrInet4{Port: port}
	copy(addr.Addr[:], net.ParseIP("0.0.0.0").To4())

	if err := syscall.Bind(serverFd, addr); err != nil {
		log.Fatalf("Bind 실패: %v", err)
	}
	if err := syscall.Listen(serverFd, acceptBacklog); err != nil {
		log.Fatalf("Listen 실패: %v", err)
	}
	fmt.Printf("[Server] :%d 수신 대기 중\n", port)

	// ── 3. epoll 설정 ──────────────────────────────────────────
	epollFd, err := setupEpoll(serverFd)
	if err != nil {
		log.Fatalf("epoll 설정 실패: %v", err)
	}
	defer syscall.Close(epollFd)

	// ── 4. connEent 채널 생성 및 워커풀(connHandler) 시작 ─────────────────────────────
	connEventChannel := make(chan int, connEventBufSize)
	startConnHandlers(connHandlerCount, connEventChannel, epollFd)

	// ── 5. 핫 종목 전용 채널 맵 생성 (KIS_HOT_STOCKS=005930,000660) ──
	hotStockChannel = make(map[string]int)
	if hotEnv := os.Getenv("KIS_HOT_STOCKS"); hotEnv != "" {
		for i, code := range strings.Split(hotEnv, ",") {
			code = strings.TrimSpace(code)
			if code != "" {
				hotStockChannel[code] = broadcastChannelCount + i // N ~ M까지 전용채널
			}
		}
	}

	// ── 6. broadcast 워커풀 시작 (일반 4채널 + 핫 종목 전용 채널) ──
	broadcastChannels := startBroadcastWorkers(broadcastChannelCount+len(hotStockChannel), broadcastWorkerCount)

	// ── 6. KIS 실시간 수신 시작 ────────────────────────────────
	go startKISReceiver(broadcastChannels)

	// ── 7. /metrics 엔드포인트 (Prometheus scrape용, :9091) ────
	go func() {
		http.Handle("/metrics", promhttp.Handler())
		log.Fatal(http.ListenAndServe(":9091", nil))
	}()

	// ── 8. 이벤트 루프 (블로킹) ────────────────────────────────
	runEventLoop(epollFd, serverFd, connEventChannel)
}
