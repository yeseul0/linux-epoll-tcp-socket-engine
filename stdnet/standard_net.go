// standard_net.go
package main

import (
	"fmt"
	"log"
	"net"
)

func main() {
	// Go 표준 라이브러리로 8080 서버 오픈 (이러면 내부적으로 OS OS에 따라 자동 설정됨)
	listener, err := net.Listen("tcp", ":8081")
	if err != nil {
		log.Fatalf("표준 서버 구동 실패: %v", err)
	}
	defer listener.Close()
	fmt.Println("🚀 Go 표준 net 서버 가동 완료 (Goroutine-per-Connection 방식)")

	for {
		conn, err := listener.Accept() // 손님 수거
		if err != nil {
			continue
		}

		// ★표준 방식의 핵심: 손님이 올 때마다 고루틴을 무제한으로 새로 생성함!
		go handleStandardClient(conn)
	}
}

func handleStandardClient(conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 1024)

	n, err := conn.Read(buf) // 데이터 읽기 (여기서 블로킹 됨)
	if err != nil {
		return
	}

	receivedData := string(buf[:n])
	response := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Length: %d\r\nContent-Type: text/plain\r\n\r\n[Std Net Echo] %s", n, receivedData)

	conn.Write([]byte(response)) // 응답 전송
}
