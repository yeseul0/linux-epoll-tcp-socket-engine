package main

import "sync"

// 종목코드 → 구독 중인 클라이언트 fd 목록
type Registry struct {
	mu   sync.RWMutex
	subs map[string]map[int]struct{} // map[종목코드]map[clientFd]{} //이 fd가 존재하냐/안하냐"만 필요,Go에서 Set(집합) 만드는 관용적 방법
}

func NewRegistry() *Registry {
	return &Registry{
		subs: make(map[string]map[int]struct{}),
	}
}

// 구독 등록
func (r *Registry) Subscribe(stockCode string, fd int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.subs[stockCode] == nil {
		r.subs[stockCode] = make(map[int]struct{})
	}
	r.subs[stockCode][fd] = struct{}{}
}

// 사용자가 명시적으로 구독 해제 (특정 종목) - 근데 이거 언제 호출되는지 한번 제대로 고민해보자..
func (r *Registry) Unsubscribe(stockCode string, fd int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.subs[stockCode], fd)
}

// 연결 종료 시 해당 fd의 모든 구독 제거
func (r *Registry) Remove(fd int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for stockCode := range r.subs {
		delete(r.subs[stockCode], fd)
	}
}

// 종목 구독자 fd 목록 조회 (브로드캐스트용)
func (r *Registry) GetSubscribers(stockCode string) []int {
	r.mu.RLock() //Read Lock
	defer r.mu.RUnlock()

	fds := make([]int, 0, len(r.subs[stockCode]))
	for fd := range r.subs[stockCode] {
		fds = append(fds, fd)
	}
	return fds
}
