package main

import (
	"fmt"
	"syscall"
)

// 백그라운드에서 묵묵히 채널만 째려보는 일꾼 고루틴 함수
func worker(id int, taskChannel chan int, epollFd int) {
	buf := make([]byte, 1024) //1바이트짜리 방 1024개(1KB) 동적배열 (소켓에 들어온 데이터 담아올 배열)

	// taskChannel에 데이터(소켓 FD)가 들어올 때까지 이 라인에서 고루틴 blocked.
	for fd := range taskChannel {
		// 채널에서 clientFD를 낚아채서 진짜 데이터를 읽으러 출발
		n, err := syscall.Read(fd, buf) // 여기선 (read) non-blocking임.

		// 넌블로킹 특성상 데이터가 도중에 끊겼거나 빈 방이면 EAGAIN이 뜰수도
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				continue // 멈추지 않고 안전하게 다음 일감 찾으러 루프 복귀
			}
			// 실제 에러가 나거나 클라이언트가 연결을 끊은 경우 소켓 정리 (epoll 전광판에서 자동 이탈됨)
			syscall.Close(fd)
			continue
		}

		// FIN 패킷(n이 0)
		if n == 0 {
			fmt.Printf("[TCP 연결 종료] 손님이 나갔습니다. 전광판 자동 이탈 (Client FD: %d)\n", fd)
			syscall.Close(fd) // 소켓 자원 커널에 반납 (epoll 감시방에서도 자동 이탈됨)
			continue
		}

		// 수거한 패킷 데이터 처리 (테스트용으로 받은 문자열 그대로 돌려주는 Echo 서버 로직 적용)
		receivedData := string(buf[:n])
		fmt.Printf("[워커 #%d] FD %d에서 %d바이트 수신:\n%s\n", id, fd, n, receivedData)
		response := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Length: %d\r\nContent-Type: text/plain\r\n\r\n[Epoll Engine Echo] %s", n, receivedData)

		// 클라이언트 소켓에 응답 데이터 밀어 넣기
		syscall.Write(fd, []byte(response))

		// HTTP 단발성 응답 규격
		syscall.Close(fd)
	}
}
