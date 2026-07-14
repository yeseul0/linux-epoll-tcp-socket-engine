package main

import "encoding/json"

// KIS API 응답 원본 구조체 (파싱용)
type KISResponse struct {
	MKSC_SHRN_ISCD               string  `json:"MKSC_SHRN_ISCD"`               // 종목코드 ← 라우팅 키
	STCK_CNTG_HOUR               string  `json:"STCK_CNTG_HOUR"`               // 체결 시간
	STCK_PRPR                    float64 `json:"STCK_PRPR"`                    // 현재가
	PRDY_VRSS_SIGN               string  `json:"PRDY_VRSS_SIGN"`               // 전일 대비 부호 (1:상한/2:상승/3:보합/4:하한/5:하락)
	PRDY_VRSS                    float64 `json:"PRDY_VRSS"`                    // 전일 대비
	PRDY_CTRT                    float64 `json:"PRDY_CTRT"`                    // 전일 대비율
	WGHN_AVRG_STCK_PRC           float64 `json:"WGHN_AVRG_STCK_PRC"`           // 가중 평균가
	STCK_OPRC                    float64 `json:"STCK_OPRC"`                    // 시가
	STCK_HGPR                    float64 `json:"STCK_HGPR"`                    // 최고가
	STCK_LWPR                    float64 `json:"STCK_LWPR"`                    // 최저가
	ASKP1                        float64 `json:"ASKP1"`                        // 매도호가1
	BIDP1                        float64 `json:"BIDP1"`                        // 매수호가1
	CNTG_VOL                     float64 `json:"CNTG_VOL"`                     // 체결 거래량
	ACML_VOL                     float64 `json:"ACML_VOL"`                     // 누적 거래량
	ACML_TR_PBMN                 float64 `json:"ACML_TR_PBMN"`                 // 누적 거래 대금
	SELN_CNTG_CSNU               float64 `json:"SELN_CNTG_CSNU"`               // 매도 체결 건수
	SHNU_CNTG_CSNU               float64 `json:"SHNU_CNTG_CSNU"`               // 매수 체결 건수
	NTBY_CNTG_CSNU               float64 `json:"NTBY_CNTG_CSNU"`               // 순매수 체결 건수
	CTTR                         float64 `json:"CTTR"`                         // 체결강도
	SELN_CNTG_SMTN               float64 `json:"SELN_CNTG_SMTN"`               // 총 매도 수량
	SHNU_CNTG_SMTN               float64 `json:"SHNU_CNTG_SMTN"`               // 총 매수 수량
	CCLD_DVSN                    string  `json:"CCLD_DVSN"`                    // 체결구분
	SHNU_RATE                    float64 `json:"SHNU_RATE"`                    // 매수비율
	PRDY_VOL_VRSS_ACML_VOL_RATE  float64 `json:"PRDY_VOL_VRSS_ACML_VOL_RATE"`  // 전일 거래량 대비 등락율
	OPRC_HOUR                    string  `json:"OPRC_HOUR"`                    // 시가 시간
	OPRC_VRSS_PRPR_SIGN          string  `json:"OPRC_VRSS_PRPR_SIGN"`          // 시가대비구분
	OPRC_VRSS_PRPR               float64 `json:"OPRC_VRSS_PRPR"`               // 시가대비
	HGPR_HOUR                    string  `json:"HGPR_HOUR"`                    // 최고가 시간
	HGPR_VRSS_PRPR_SIGN          string  `json:"HGPR_VRSS_PRPR_SIGN"`          // 고가대비구분
	HGPR_VRSS_PRPR               float64 `json:"HGPR_VRSS_PRPR"`               // 고가대비
	LWPR_HOUR                    string  `json:"LWPR_HOUR"`                    // 최저가 시간
	LWPR_VRSS_PRPR_SIGN          string  `json:"LWPR_VRSS_PRPR_SIGN"`          // 저가대비구분
	LWPR_VRSS_PRPR               float64 `json:"LWPR_VRSS_PRPR"`               // 저가대비
	BSOP_DATE                    string  `json:"BSOP_DATE"`                    // 영업 일자
	NEW_MKOP_CLS_CODE            string  `json:"NEW_MKOP_CLS_CODE"`            // 신 장운영 구분 코드
	TRHT_YN                      string  `json:"TRHT_YN"`                      // 거래정지 여부
	ASKP_RSQN1                   float64 `json:"ASKP_RSQN1"`                   // 매도호가 잔량1
	BIDP_RSQN1                   float64 `json:"BIDP_RSQN1"`                   // 매수호가 잔량1
	TOTAL_ASKP_RSQN              float64 `json:"TOTAL_ASKP_RSQN"`              // 총 매도호가 잔량
	TOTAL_BIDP_RSQN              float64 `json:"TOTAL_BIDP_RSQN"`              // 총 매수호가 잔량
	VOL_TNRT                     float64 `json:"VOL_TNRT"`                     // 거래량 회전율
	PRDY_SMNS_HOUR_ACML_VOL      float64 `json:"PRDY_SMNS_HOUR_ACML_VOL"`      // 전일 동시간 누적 거래량
	PRDY_SMNS_HOUR_ACML_VOL_RATE float64 `json:"PRDY_SMNS_HOUR_ACML_VOL_RATE"` // 전일 동시간 누적 거래량 비율
	HOUR_CLS_CODE                string  `json:"HOUR_CLS_CODE"`                // 시간 구분 코드
	MRKT_TRTM_CLS_CODE           string  `json:"MRKT_TRTM_CLS_CODE"`           // 임의종료구분코드
	VI_STND_PRC                  float64 `json:"VI_STND_PRC"`                  // 정적VI발동기준가
}

// 내부 라우팅 및 브로드캐스트용 경량 구조체
type PriceEvent struct {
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

// KISResponse → PriceEvent 변환 (워커에서 호출)
func (r *KISResponse) ToPriceEvent() PriceEvent {
	return PriceEvent{
		StockCode:   r.MKSC_SHRN_ISCD,
		Time:        r.STCK_CNTG_HOUR,
		Price:       r.STCK_PRPR,
		ChangeSign:  r.PRDY_VRSS_SIGN,
		Change:      r.PRDY_VRSS,
		ChangeRate:  r.PRDY_CTRT,
		Volume:      r.CNTG_VOL,
		AccumVolume: r.ACML_VOL,
		AskPrice:    r.ASKP1,
		BidPrice:    r.BIDP1,
	}
}

// PriceEvent → JSON bytes (클라이언트에게 브로드캐스트할 형태)
func (e *PriceEvent) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}
