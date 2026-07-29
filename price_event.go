package main

import (
	"encoding/json"
	"time"
)

// 내부 라우팅 및 브로드캐스트용 구조체
type PriceEvent struct {
	ReceivedAt time.Time `json:"-"`       // KIS ReadMessage 직후 시각
	EnqueuedAt time.Time `json:"-"`       // 채널 투입 직전 시각 (큐 대기 측정용)
	SeqNum     int64     `json:"seq_num"` // KIS 시퀀스 번호 (e2e latency 측정용)

	StockCode   string  `json:"stock_code"`   // 종목코드 (라우팅 키)
	Time        string  `json:"time"`         // 체결 시간
	Price       float64 `json:"price"`        // 현재가
	ChangeSign  string  `json:"change_sign"`  // 전일 대비 부호 (프론트 빨간/파란 표시용)
	Change      float64 `json:"change"`       // 전일 대비
	ChangeRate  float64 `json:"change_rate"`  // 전일 대비율(%)
	Volume      float64 `json:"volume"`       // 체결 거래량
	AccumVolume float64 `json:"accum_volume"` // 누적 거래량 (대시보드 그래프용)
	AskPrice    float64 `json:"ask_price"`    // 매도호가1
	BidPrice    float64 `json:"bid_price"`    // 매수호가1
}

// PriceEvent → JSON bytes (클라이언트에게 브로드캐스트할 형태)
func (e *PriceEvent) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}
