package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"syscall"
)

const (
	connHandlerCount     = 50   //connHandler 고루틴 수
	broadcastWorkerCount = 10   //broadcast 고루틴 수
	acceptBacklog        = 4096 // 커널 Accept 큐 크기
	connEventBufSize     = 1000 // connEventChannel(연결 이벤트) 버퍼 크기
	broadcastBufSize     = 1000 // broadcastChannel(가격 이벤트) 버퍼 크기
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

	// ── 5. broadcast 채널 생성 및 워커풀(broadcastWorker) 시작 ───────────────────────────────
	broadcastChannel := make(chan PriceEvent, broadcastBufSize)
	startBroadcastWorkers(broadcastWorkerCount, broadcastChannel)

	// ── 6. KIS 실시간 수신 시작 ────────────────────────────────
	go startKISReceiver(broadcastChannel)

	// ── 7. 이벤트 루프 (블로킹) ────────────────────────────────
	runEventLoop(epollFd, serverFd, connEventChannel)
}
