package main

import (
	"encoding/json"
	"fmt"
	"syscall"
)

// 클라이언트가 보내는 구독 메시지 포맷
// 예: {"action":"subscribe","stock_code":"005930"}
type SubscribeMsg struct {
	Action    string `json:"action"`     // "subscribe" | "unsubscribe"
	StockCode string `json:"stock_code"` // KIS 종목코드
}

// epoll 이벤트 워커: connEventChannel에서 clientFd를 받아 WS 프로토콜 처리
func connHandler(id int, connEventChannel chan int, epollFd int) {
	buf := make([]byte, 4096)

	for fd := range connEventChannel {
		n, err := syscall.Read(fd, buf) //fd(소켓)에서 데이터를 읽어서 buf에 채워. n은 읽은 바이트 수,

		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				// 커널 수신 버퍼에 데이터 아직 없음 → 다시 epoll에게 감시 위임
				rearmEpoll(epollFd, fd)
				continue
			}
			// 실제 에러 (연결 리셋 등)
			fmt.Printf("[ConnHandler #%d] FD %d 에러: %v\n", id, fd, err)
			globalRegistry.Remove(fd)
			syscall.Close(fd)
			continue
		}

		// n == 0 → 클라이언트 FIN, 연결 종료
		if n == 0 {
			fmt.Printf("[ConnHandler #%d] FD %d 연결 종료 (FIN)\n", id, fd)
			globalRegistry.Remove(fd)
			syscall.Close(fd)
			continue
		}

		// ──  HTTP → WebSocket 업그레이드 요청 ──────────────
		if IsHandshake(buf[:n]) {
			if err := Handshake(fd, buf[:n]); err != nil {
				fmt.Printf("[ConnHandler #%d] 핸드셰이크 실패 FD %d: %v\n", id, fd, err)
				syscall.Close(fd)
				continue
			}
			fmt.Printf("[ConnHandler #%d] WS 핸드셰이크 완료 FD %d\n", id, fd)
			rearmEpoll(epollFd, fd) // 다음 WS 프레임 대기
			continue
		}

		// ── WebSocket 프레임 파싱 ────────────────────────────────
		payload, err := ReadFrame(buf, n)
		if err != nil {
			// 프레임 수신 미완료 → rearm하고 기다림
			rearmEpoll(epollFd, fd)
			continue
		}

		// ── 구독/해제 메시지 처리 ────────────────────────────────
		var msg SubscribeMsg
		if jsonErr := json.Unmarshal(payload, &msg); jsonErr == nil {
			switch msg.Action {
			case "subscribe":
				globalRegistry.Subscribe(msg.StockCode, fd)
				fmt.Printf("[ConnHandler #%d] FD %d → %s 구독 등록\n", id, fd, msg.StockCode)
			case "unsubscribe":
				globalRegistry.Unsubscribe(msg.StockCode, fd)
				fmt.Printf("[ConnHandler #%d] FD %d → %s 구독 해제\n", id, fd, msg.StockCode)
			}
		}

		// 처리 완료 → 다음 메시지 대기
		rearmEpoll(epollFd, fd)
	}
}

func startConnHandlers(workerCount int, connEventChannel chan int, epollFd int) {
	for i := 1; i <= workerCount; i++ {
		go connHandler(i, connEventChannel, epollFd)
	}
	fmt.Printf("[Server] connHandler 워커 %d개 가동\n", workerCount)

}
