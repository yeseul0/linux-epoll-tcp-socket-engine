package main

import (
	"encoding/csv"
	"fmt"
	"hash/fnv"
	"os"
)

// CSV 파일에서 첫 번째 컬럼(단축코드)만 읽어서 리스트로 반환
// header=true면 첫 줄(헤더)은 건너뜀
func readStockCodes(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var codes []string
	for i, row := range records {
		if i == 0 {
			continue // 헤더 스킵
		}
		if len(row) > 0 {
			codes = append(codes, row[0])
		}
	}
	return codes, nil
}

func hashRoute(stockCode string, n int) int {
	h := fnv.New32a()
	h.Write([]byte(stockCode))
	return int(h.Sum32()) % n
}

func main() {
	kospiCodes, err := readStockCodes("kospi_stock_codes.csv")
	if err != nil {
		fmt.Println("코스피 CSV 읽기 실패:", err)
		return
	}
	kosdaqCodes, err := readStockCodes("kosdaq_stock_codes.csv")
	if err != nil {
		fmt.Println("코스닥 CSV 읽기 실패:", err)
		return
	}

	allCodes := append(kospiCodes, kosdaqCodes...)
	fmt.Printf("코스피 %d개 + 코스닥 %d개 = 전체 %d개 종목\n\n",
		len(kospiCodes), len(kosdaqCodes), len(allCodes))

	// N을 여러 값으로 바꿔가며 분포 확인 (실제 실험에서 쓸 채널 개수 후보들)
	for _, n := range []int{4, 8, 16} {
		distribution := make([]int, n)
		for _, code := range allCodes {
			idx := hashRoute(code, n)
			distribution[idx]++
		}

		fmt.Printf("=== N=%d 채널 분포 ===\n", n)
		min, max := distribution[0], distribution[0]
		for i, count := range distribution {
			fmt.Printf("채널 %2d: %4d개 종목\n", i, count)
			if count < min {
				min = count
			}
			if count > max {
				max = count
			}
		}
		avg := float64(len(allCodes)) / float64(n)
		fmt.Printf("평균: %.1f개, 최소: %d개, 최대: %d개, 편차: %.1f%%\n\n",
			avg, min, max, float64(max-min)/avg*100)
	}
}