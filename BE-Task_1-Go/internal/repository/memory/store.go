package memory

import (
	"fmt"
	"sync"
	"sync/atomic"

	"gotest/internal/domain/entities"
)

type Store struct {
	mu            sync.RWMutex
	agents        map[string]entities.Agent
	purchases     map[string]entities.Purchase
	refunds       map[string]entities.Refund
	refundCounter atomic.Int64
}

func NewStore() *Store {
	return &Store{
		agents:    make(map[string]entities.Agent),
		purchases: make(map[string]entities.Purchase),
		refunds:   make(map[string]entities.Refund),
	}
}

func (s *Store) NextRefundID() string {
	id := s.refundCounter.Add(1)
	return fmt.Sprintf("REF-%04d", id)
}
