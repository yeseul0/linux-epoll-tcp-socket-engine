// HTTP -> WebSocket Upgrade 처리
package main

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"
)

// 웹소켓 핸드셰이크에 항상 붙이는 고정 문자열 (RFC 6455 표준)
const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// 들어온 HTTP 요청이 웹소켓 업그레이드 요청인지 확인
func IsHandshake(buf []byte) bool {
	return strings.Contains(string(buf), "Upgrade: websocket")
}

// ws HandShake 처리: HTTP → WebSocket 업그레이드
// 클라이언트가 처음 연결할 때 딱 한 번 호출
func Handshake(fd int, buf []byte) error {
	// 1. 클라이언트가 보낸 Sec-WebSocket-Key 추출
	key := extractWSKey(string(buf))
	if key == "" {
		return fmt.Errorf("Sec-WebSocket-Key 없음")
	}

	// 2. Accept 키 계산: SHA1(key + GUID) → Base64
	// 이 계산값을 클라이언트가 검증해서 진짜 웹소켓 서버인지 확인함
	h := sha1.New() //해시 계산기
	h.Write([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil)) //Sum(nil) → SHA1 해시값 20바이트 반환, Base64 인코딩

	// 3. 101 Switching Protocols 응답 전송
	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"

	_, err := syscall.Write(fd, []byte(response))
	return err
}

// HTTP 요청에서 Sec-WebSocket-Key 헤더값 추출
func extractWSKey(request string) string {
	for _, line := range strings.Split(request, "\r\n") {
		if strings.HasPrefix(line, "Sec-WebSocket-Key:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Sec-WebSocket-Key:")) //Prefix 제거 후 공백 제거
		}
	}
	return ""
}

// 클라이언트가 보낸 웹소켓 프레임 읽기 → payload 반환
// 클라이언트→서버 방향은 항상 마스킹되어 있음 (RFC 규정)
func ReadFrame(buf []byte, n int) ([]byte, error) {
	if n < 2 {
		return nil, fmt.Errorf("프레임 너무 짧음")
	}

	// payload 길이 파싱 (웹소켓 프레임 포맷)
	payloadLen := int(buf[1] & 0x7F) // byte 1의 하위 7비트 (payload len)
	maskStart := 2

	if payloadLen == 126 { //payloadLen이 126이면 다음 2바이트가 진짜 길이 (예약 값)
		payloadLen = int(binary.BigEndian.Uint16(buf[2:4]))
		maskStart = 4
	} else if payloadLen == 127 { //payloadLen이 127이면 다음 8바이트가 진짜 길이 (예약 값)
		// 127이면 다음 8바이트가 진짜 길이
		payloadLen = int(binary.BigEndian.Uint64(buf[2:10]))
		maskStart = 10
	}

	//non-blocking -> 데이터 아직 다 안들어왔을 경우.
	if n < maskStart+4+payloadLen {
		return nil, fmt.Errorf("버퍼에 들어온 데이터 부족")
	}

	// 마스크 키 4바이트 + 마스킹 해제
	maskKey := buf[maskStart : maskStart+4]              //maskkey 4Byte
	payload := buf[maskStart+4 : maskStart+4+payloadLen] //maskkey 다음이 payload

	unmasked := make([]byte, payloadLen)
	for i := 0; i < payloadLen; i++ {
		unmasked[i] = payload[i] ^ maskKey[i%4] // XOR로 언마스킹, maskkey 4바이트 반복사용 ㅇㅇ
	}

	return unmasked, nil
}

// 서버→클라이언트 웹소켓 프레임 전송
// 서버는 마스킹 안 해도 됨 (RFC 규정)
func WriteFrame(fd int, data []byte) error {
	payloadLen := len(data)

	// 프레임 헤더 조립
	header := make([]byte, 0, 10)
	header = append(header, 0x81) // FIN=1, opcode=1(text 프레임)

	switch {
	case payloadLen <= 125:
		header = append(header, byte(payloadLen))
	case payloadLen <= 65535:
		// 126: 다음 2바이트에 길이 표시
		header = append(header, 126, //
			byte(payloadLen>>8), //상위 8비트
			byte(payloadLen))    //하위 8비트
	default:
		// 127: 다음 8바이트에 길이 표시
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, uint64(payloadLen))
		header = append(header, 127)  // 헤더 1Byte 위치에 127 넣음
		header = append(header, b...) // 뒤 8바이트에 payloadLen 넣음
	}

	// 헤더 + payload 합쳐서 전송
	frame := append(header, data...)
	_, err := syscall.Write(fd, frame)
	return err
}
