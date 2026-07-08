package main

import (
	"fmt"
	"log"
	"net"
	"syscall"
)

const (
	// port        = 8080
	// backlog     = 4096
	// maxEvents   = 100
	workerCount = 50
)

func main() {
	const port = 8080

	// 소켓 생성
	serverFd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0) //(IPv4, TCP)
	if err != nil {
		log.Fatalf("소켓 생성 실패: %v", err)
	}
	defer syscall.Close(serverFd)

	if err := syscall.SetNonblock(serverFd, true); err != nil { //커널은 RAM에 있는 FD 3번 소켓 명세서 속성에 O_NONBLOCK이라는 플래그를 심고, 스레드 안잠재우고 EAGAIN 에러 코드 바로 반환
		log.Fatalf("Non-blocking 설정 실패: %v", err)

	}
	fmt.Println("[2] 대표 소켓 Non-blocking 모드 전환 완료")

	//Bind
	addr := &syscall.SockaddrInet4{Port: port}       //SockaddrInet4 - IPv4 주소와 포트를 커널에 전달하기 위한 리눅스 구조체
	copy(addr.Addr[:], net.ParseIP("0.0.0.0").To4()) //이 컴퓨터에 들어오는 모든 네트워크 카드(NIC)의 전화를 다 받겠다

	if err := syscall.Bind(serverFd, addr); err != nil { //외부 하드웨어 포트 8080번으로 패킷이 들어오면,serverFd (예: FD 3)번 소켓 수신 버퍼로!
		log.Fatalf("Bind 실패 (포트가 이미 사용 중이거나 권한 없음): %v", err)
	}
	fmt.Printf("[3] Bind 완료: 0.0.0.0:%d 포트를 소켓에 결합.\n", port)

	//Listen
	const backlog = 4096 //Accept Queue 최대크기. (완성된 소켓 FD들이 go 프로그램이 가져가길 줄 서 있는 방-RAM)
	// go 프로그램은 Accept() 시스템 콜이라는 빨대를 꽂아서 대기실에 차 있는 손님을 한 명씩 빨아당겨 올 뿐

	if err := syscall.Listen(serverFd, backlog); err != nil {
		log.Fatalf("Listen 실패: %v", err)
	}
	fmt.Printf("[4] Listen 완료: 커널이 대기 큐(Backlog: %d)를 개설하고 전화를 받을 귀를 열었습니다.\n", backlog)
	fmt.Println("\n🔥 1단계 성공! 엔진이 8080 포트에서 완벽한 수신 대기 상태가 되었습니다. 프로그램 종료.")

	// =================================================================
	// epoll 전광판 생성 및 소켓 등록
	// =================================================================
	epollFd, err := syscall.EpollCreate1(0) //커널에 epoll 전광판 인스턴스 생성을 요청, 0은 기본 설정
	if err != nil {
		log.Fatalf("epoll 전광판 생성 실패: %v", err)
	}
	defer syscall.Close(epollFd)
	fmt.Printf("[5] 커널 epoll 전광판 생성 완료 (epoll FD 번호: %d)\n", epollFd)

	//event 구조체를 생성하고, 이벤트 타입과 FD를 설정한 후, epoll 전광판에 소켓을 등록
	//epoll 전광판에 등록할 이벤트 구조체를 생성, 이벤트 타입(EPOLLIN)과 FD를 설정
	var event syscall.EpollEvent
	event.Events = syscall.EPOLLIN //소켓 수신 버퍼에 데이터가 들어왔을 때(EPOLLIN) 커널이 epoll 전광판에 이벤트를 기록하도록 설정
	event.Fd = int32(serverFd)     //epoll 전광판에 등록할 FD 번호를 설정

	//epoll 전광판에 소켓 등록
	err = syscall.EpollCtl(epollFd, syscall.EPOLL_CTL_ADD, serverFd, &event) //3번째 인자 : epoll 전광판의 serverFd 소켓을 등록!, 4번째 인자 : 이벤트 구조체 포인터
	if err != nil {
		log.Fatalf("epoll 소켓 등록 실패: %v", err)
	}
	fmt.Printf("[6] epoll 전광판에 8080 대표 소켓(FD: %d) 등록 완료\n", serverFd)

	taskChannel := make(chan int, 1000)
	for i := 1; i <= workerCount; i++ {
		go worker(i, taskChannel, epollFd)
	}
	fmt.Printf(" [워커 풀] 50개의 고정 일꾼 고루틴 가동 시작 (채널 대기 중...)\n")

	// =================================================================
	//비동기 이벤트 루프 (Event Loop) 구축
	// =================================================================

	events := make([]syscall.EpollEvent, 100) // 커널이 전광판에 불을 켤 때, 불이 켜진 소켓들의 이벤트 리스트를 받아올 빈 배열, 한 번에 최대 100개의 이벤트를 수거할 수 있도록
	for {
		n, err := syscall.EpollWait(epollFd, events, -1) //커널에 epollFd을 감시하라고 요청, -1은 무한 대기
		if err != nil {
			if err == syscall.EINTR { // 시스템 신호 인터럽트 등으로 일시적 에러가 나면 무시하고 다음 루프로 진행
				continue
			}
			log.Fatalf("EpollWait 전광판 감시 중 에러: %v", err)
		}

		fmt.Printf("\n📢 [전광판 알림] 커널이 스레드를 깨웠습니다! 신호가 감지된 소켓 개수: %d개\n", n)
		//불이 켜진 소켓 명단(0번부터 n-1번까지)을 순회하며 어떤 소켓인지 확인
		for i := 0; i < n; i++ {
			triggeredFd := events[i].Fd
			if triggeredFd == int32(serverFd) { //불이 켜진 소켓 번호가 우리가 등록한 '대표 전화기(serverFd)'라면?

				fmt.Println(" 👉 [이벤트 분석] 8080 대표 전화기에 신호 포착! 손님이 대기 큐에 입장했습니다.")
				// ---------------------------------------------------------
				// [케이스 A] 8080 대표 번호에 벨이 울림 (SYN,SYN-ACK,ACK 완료된 애들)
				// ---------------------------------------------------------
				//// 메인 스레드가 즉시 Accept를 때려 손님 전용 소켓 FD를 낚음
				clientFd, _, err := syscall.Accept(serverFd) ////(소켓FD, client IP주소, 에러)
				if err != nil {
					if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
						continue // 가짜 뉴스였으면 패스
					}
					fmt.Printf(" Accept 실패: %v\n", err)
					continue
				}

				syscall.SetNonblock(clientFd, true) //손님 TCP (clientFd)에도 넌블로킹 설정

				//새로 온 손님을 위해 전광판에 붙일 새 포스트잇(clientEvent)
				var clientEvent syscall.EpollEvent
				clientEvent.Events = syscall.EPOLLIN | syscall.EPOLLONESHOT //손님이 처음 전화를 걸어오면(EPOLLIN) 커널이 전광판에 이벤트를 기록하도록 설정
				clientEvent.Fd = int32(clientFd)                            //전광판에 등록할 TCP FD 번호를 설정
				syscall.EpollCtl(epollFd, syscall.EPOLL_CTL_ADD, clientFd, &clientEvent)
			} else { // (serverFd 아님. 핸드세이킹 된 tcp 연결 소켓FD
				taskChannel <- int(triggeredFd)
			}
		}
	}

}
