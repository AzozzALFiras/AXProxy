package handlers

import "sync"

// stateKind represents what the bot is waiting for from the user.
type stateKind int

const (
	stateNone stateKind = iota
	stateAwaitCode
	stateAwaitOwnerCreditUID
	stateAwaitOwnerCreditQty
	stateAwaitOwnerRoleUID
	stateAwaitOwnerBanUID
)

type userState struct {
	Kind stateKind
	// Auxiliary data carried between steps:
	UID      int64 // target user (e.g. reseller being credited)
	PlanDays int   // chosen plan
}

type stateStore struct {
	mu sync.Mutex
	m  map[int64]userState
}

func newStateStore() *stateStore {
	return &stateStore{m: make(map[int64]userState)}
}

func (s *stateStore) get(uid int64) userState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[uid]
}

func (s *stateStore) set(uid int64, st userState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st.Kind == stateNone {
		delete(s.m, uid)
		return
	}
	s.m[uid] = st
}

func (s *stateStore) clear(uid int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, uid)
}
