package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"sync"
	"sync/atomic"

	"github.com/gorilla/websocket"
)

var seqCounters sync.Map

func nextSeq(stockCode string) int64 {
	val, _ := seqCounters.LoadOrStore(stockCode, new(int64))
	return atomic.AddInt64(val.(*int64), 1)
}

const (
	kisWSURL   = "ws://ops.koreainvestment.com:21000"                       // 실전 WebSocket
	kisAuthURL = "https://openapi.koreainvestment.com:9443/oauth2/Approval" // approval_key 발급
	kisTRID    = "H0STCNT0"                                                 // 실전 TR_ID (국내주식 실시간 체결가)
	kisFields  = 46                                                         // 응답 필드 수
)

// KIS WebSocket 수신 시작 (main.go에서 고루틴으로 호출)
// approval_key 만료(24시간) 또는 연결 끊김 시 자동 재연결
func startKISReceiver(broadcastChannels []chan PriceEvent) {
	appKey := os.Getenv("KIS_APP_KEY")
	appSecret := os.Getenv("KIS_APP_SECRET")
	stockCodes := strings.Split(os.Getenv("KIS_STOCK_CODES"), ",")

	if appKey == "" || appSecret == "" {
		log.Fatal("[KIS] KIS_APP_KEY 또는 KIS_APP_SECRET 환경변수 없음")
	}
	if len(stockCodes) == 0 || stockCodes[0] == "" {
		log.Fatal("[KIS] KIS_STOCK_CODES 환경변수 없음")
	}

	for {
		err := runKISSession(appKey, appSecret, stockCodes, broadcastChannels)
		log.Printf("[KIS] 세션 종료 (%v), 5초 후 재연결...", err)
		time.Sleep(5 * time.Second)
	}
}

// 단일 KIS 세션: approval_key 발급 → WS 연결 → 구독 → 수신 루프
// receiveLoop가 리턴하면(연결 끊김 또는 에러) 이 함수도 리턴 → 상위에서 재연결
func runKISSession(appKey, appSecret string, stockCodes []string, broadcastChannels []chan PriceEvent) error {
	// approval_key 발급
	approvalKey, err := getApprovalKey(appKey, appSecret)
	if err != nil {
		return fmt.Errorf("approval_key 발급 실패: %w", err)
	}
	fmt.Println("[KIS] approval_key 발급 완료")

	// WebSocket 연결
	conn, _, err := websocket.DefaultDialer.Dial(kisWSURL, nil)
	if err != nil {
		return fmt.Errorf("WebSocket 연결 실패: %w", err)
	}
	defer conn.Close()
	fmt.Println("[KIS] WebSocket 연결 완료")

	// 종목별 구독 메시지 전송
	for _, code := range stockCodes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if err := subscribe(conn, approvalKey, code); err != nil {
			log.Printf("[KIS] %s 구독 실패: %v", code, err)
			continue
		}
		fmt.Printf("[KIS] %s 구독 완료\n", code)
	}

	// 실시간 데이터 수신 루프 (연결 끊기면 리턴)
	receiveLoop(conn, broadcastChannels)
	return fmt.Errorf("receiveLoop 종료")
}

// KIS REST API로 WebSocket 접속키 발급
func getApprovalKey(appKey, appSecret string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type": "client_credentials",
		"appkey":     appKey,
		"secretkey":  appSecret,
	})

	resp, err := http.Post(kisAuthURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return "", fmt.Errorf("HTTP 요청 실패: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("응답 읽기 실패: %w", err)
	}

	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("응답 파싱 실패: %w", err)
	}

	key, ok := result["approval_key"]
	if !ok || key == "" {
		return "", fmt.Errorf("approval_key 없음, 응답: %s", string(data))
	}

	return key, nil
}

// 종목 구독 메시지 전송
func subscribe(conn *websocket.Conn, approvalKey, stockCode string) error {
	msg := map[string]interface{}{
		"header": map[string]string{
			"approval_key": approvalKey,
			"custtype":     "P",
			"tr_type":      "1",
			"content-type": "utf-8",
		},
		"body": map[string]interface{}{
			"input": map[string]string{
				"tr_id":  kisTRID,
				"tr_key": stockCode,
			},
		},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("메시지 직렬화 실패: %w", err)
	}

	return conn.WriteMessage(websocket.TextMessage, data)
}

// 수신 루프: 텍스트 파싱 → PriceEvent → broadcastChannel
func receiveLoop(conn *websocket.Conn, broadcastChannels []chan PriceEvent) {
	for {
		readStart := time.Now()
		_, raw, err := conn.ReadMessage()
		receivedAt := time.Now()
		readWaitHist.Observe(receivedAt.Sub(readStart).Seconds())
		if err != nil {
			log.Printf("[KIS] 수신 에러 (연결 종료): %v", err)
			return
		} // 수신 즉시 기록 (파싱 전)

		msg := string(raw)

		// 처음 연결시 구독 성공/실패 응답 (JSON) → 로그만 찍고 무시
		if strings.HasPrefix(msg, "{") {
			fmt.Printf("[KIS] 제어 메시지: %s\n", msg)
			continue
		}

		// 실시간 시세: "0|H0STCNT0|001|005930^73100^..."
		parts := strings.Split(msg, "|")
		if len(parts) < 4 { //4개 미만일리 없음. 그렇다면 무시 ㅇㅇ
			continue
		}

		count, err := strconv.Atoi(parts[2]) // 005930^73100^... 건수 46필드씩 count수만큼 값이 들어잇음!!
		if err != nil {
			log.Printf("[KIS] 데이터 건수 파싱 실패: %v", err)
			continue
		}

		fields := strings.Split(parts[3], "^") // 005930^73100^... 필드 배열 파싱

		// count건 × kisFields 필드씩 파싱
		for i := 0; i < count; i++ {
			start := i * kisFields
			if start+kisFields > len(fields) {
				log.Printf("[KIS] 필드 수 부족: 예상 %d, 실제 %d", start+kisFields, len(fields))
				break
			}
			stockCode := fields[start] // 라우팅용으로만 최소 추출
			rawFields := make([]string, kisFields)
			copy(rawFields, fields[start:start+kisFields])
			event := PriceEvent{
				ReceivedAt: receivedAt,
				RawFields:  rawFields,
				StockCode:  stockCode,
				SeqNum:     nextSeq(stockCode),
				EnqueuedAt: time.Now(), // 채널 투입 직전
			}
			receiverHist.Observe(event.EnqueuedAt.Sub(event.ReceivedAt).Seconds()) // ①
			routeChannel(event.StockCode, broadcastChannels) <- event
		}
	}
}

// ^로 split된 필드 배열 → PriceEvent 채움 (인덱스는 KIS 문서 기준)
func parsePriceEvent(f []string, e *PriceEvent) {
	e.StockCode = f[0]
	e.Time = f[1]
	e.Price = toFloat(f[2])
	e.ChangeSign = f[3]
	e.Change = toFloat(f[4])
	e.ChangeRate = toFloat(f[5])
	e.AskPrice = toFloat(f[10])
	e.BidPrice = toFloat(f[11])
	e.Volume = toFloat(f[12])
	e.AccumVolume = toFloat(f[13])
}

func toFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}
