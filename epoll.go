package main

import (
	"fmt"
	"log"
	"net"
	"sync"
	"syscall"
)

// clientFd → epollFd 매핑 (SO_REUSEPORT에서 여러 epoll 인스턴스 사용 시 rearm에 필요)
var fdEpollMap sync.Map

// SO_REUSEPORT 소켓 생성 + bind + listen
// 같은 포트에 N개 호출 가능 → 커널이 연결을 N개 소켓에 분산
func createServerSocket(port int) (int, error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		return 0, fmt.Errorf("소켓 생성 실패: %w", err)
	}
	syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
	syscall.SetNonblock(fd, true)

	addr := &syscall.SockaddrInet4{Port: port}
	copy(addr.Addr[:], net.ParseIP("0.0.0.0").To4())

	if err := syscall.Bind(fd, addr); err != nil {
		syscall.Close(fd)
		return 0, fmt.Errorf("bind 실패: %w", err)
	}
	if err := syscall.Listen(fd, acceptBacklog); err != nil {
		syscall.Close(fd)
		return 0, fmt.Errorf("listen 실패: %w", err)
	}
	return fd, nil
}

// epoll 인스턴스 생성 + serverFd 등록
// 반환값: epollFd (이후 모든 epoll 작업에 사용)
func setupEpoll(serverFd int) (int, error) {
	epollFd, err := syscall.EpollCreate1(0)
	if err != nil {
		return 0, fmt.Errorf("epoll 생성 실패: %w", err)
	}

	// serverFd를 epoll에 등록 (새 연결 감지용)
	//내가 어떤 fd를, 어떤 종류의 이벤트로 감시하고 싶은지
	var event syscall.EpollEvent
	event.Events = syscall.EPOLLIN //읽을 데이터가 준비됐을 때 알려줘
	event.Fd = int32(serverFd)

	if err := syscall.EpollCtl(epollFd, syscall.EPOLL_CTL_ADD, serverFd, &event); err != nil {
		return 0, fmt.Errorf("serverFd epoll 등록 실패: %w", err)
	}

	return epollFd, nil
}

// 이벤트 루프: 커널이 이벤트를 알려줄 때까지 대기 → 분류 → 처리
func runEventLoop(epollFd int, serverFd int, taskChannel chan int) {
	events := make([]syscall.EpollEvent, 100)

	for {
		n, err := syscall.EpollWait(epollFd, events, -1) //epollFd라는 감시 목록, 이벤트 채울 배열,  -1: 무한 대기
		//n에는 events 배열에 채워진 이벤트 개수가 들어옴
		if err != nil {
			if err == syscall.EINTR { //프로세스 관리용 신호
				continue // 시스템 시그널 인터럽트 → 무시하고 재시도
			}
			log.Fatalf("EpollWait 에러: %v", err)
		}

		for i := 0; i < n; i++ {
			fd := int(events[i].Fd)

			if fd == serverFd {
				// ── 새 클라이언트 연결 ──────────────────────────────
				acceptClient(epollFd, serverFd)
			} else {
				// ── 기존 클라이언트에서 데이터 도착 ─────────────────
				// EPOLLONESHOT이라 이 순간 자동 비활성화됨
				// connHandler가 처리 후 rearmEpoll로 재활성화
				taskChannel <- fd
			}
		}
	}
}

// 새 클라이언트 Accept + epoll 등록
func acceptClient(epollFd int, serverFd int) {
	clientFd, _, err := syscall.Accept(serverFd) // serverFd에서 새 연결 수락, clientFd 반환
	if err != nil {
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK { // 커널 수신 버퍼에 아직 연결 없음 → 다시 epoll에게 감시 위임
			return // 대기 큐가 비어있음 (정상)
		}
		fmt.Printf("Accept 실패: %v\n", err)
		return
	}

	// 클라이언트 소켓도 non-blocking으로
	syscall.SetNonblock(clientFd, true) //clientFd를 non-blocking 모드로

	// epoll에 등록 (ONESHOT: 이벤트 1회 발생 후 자동 비활성화)
	var event syscall.EpollEvent
	event.Events = syscall.EPOLLIN | syscall.EPOLLONESHOT
	event.Fd = int32(clientFd)

	if err := syscall.EpollCtl(epollFd, syscall.EPOLL_CTL_ADD, clientFd, &event); err != nil { //epoll에 clientFd 등록(ADD)
		fmt.Printf("clientFd epoll 등록 실패: %v\n", err)
		syscall.Close(clientFd)
		return
	}

	fdEpollMap.Store(clientFd, epollFd) // rearm 시 어느 epoll인지 찾기 위해 저장
	fmt.Printf("[epoll] 새 클라이언트 등록 (FD: %d)\n", clientFd)
}

// EPOLLONESHOT 재등록
// connHandler가 처리를 마친 후 호출 → 다음 이벤트 감시 재개
func rearmEpoll(epollFd int, fd int) {
	var event syscall.EpollEvent
	event.Events = syscall.EPOLLIN | syscall.EPOLLONESHOT
	event.Fd = int32(fd)
	syscall.EpollCtl(epollFd, syscall.EPOLL_CTL_MOD, fd, &event) //fd를 epoll에 재등록 (MOD)
}
