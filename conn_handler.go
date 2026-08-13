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
func connHandler(id int, connEventChannel chan int) {
	buf := make([]byte, 4096)

	for fd := range connEventChannel {
		epollFdVal, ok := fdEpollMap.Load(fd)
		if !ok {
			syscall.Close(fd)
			continue
		}
		epollFd := epollFdVal.(int)

		n, err := syscall.Read(fd, buf)

		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				rearmEpoll(epollFd, fd)
				continue
			}
			fmt.Printf("[ConnHandler #%d] FD %d 에러: %v\n", id, fd, err)
			fdEpollMap.Delete(fd)
			globalRegistry.Remove(fd)
			syscall.Close(fd)
			continue
		}

		if n == 0 {
			fmt.Printf("[ConnHandler #%d] FD %d 연결 종료 (FIN)\n", id, fd)
			fdEpollMap.Delete(fd)
			globalRegistry.Remove(fd)
			syscall.Close(fd)
			continue
		}

		if IsHandshake(buf[:n]) {
			if err := Handshake(fd, buf[:n]); err != nil {
				fmt.Printf("[ConnHandler #%d] 핸드셰이크 실패 FD %d: %v\n", id, fd, err)
				fdEpollMap.Delete(fd)
				syscall.Close(fd)
				continue
			}
			fmt.Printf("[ConnHandler #%d] WS 핸드셰이크 완료 FD %d\n", id, fd)
			rearmEpoll(epollFd, fd)
			continue
		}

		payload, err := ReadFrame(buf, n)
		if err != nil {
			rearmEpoll(epollFd, fd)
			continue
		}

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

		rearmEpoll(epollFd, fd)
	}
}

func startConnHandlers(workerCount int, connEventChannel chan int) {
	for i := 1; i <= workerCount; i++ {
		go connHandler(i, connEventChannel)
	}
	fmt.Printf("[Server] connHandler 워커 %d개 가동\n", workerCount)
}
