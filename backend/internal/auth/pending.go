package auth

import (
	"sync"
	"time"
)

// Pending keeps the sign-ins waiting for their second step (a code, the answer
// of the identity provider) under a random token.
// shortcut: in memory, a restart loses them (sign in again); use the database to run several instances.
type Pending[T any] struct {
	ttl   time.Duration
	mu    sync.Mutex
	items map[string]pendingItem[T]
}

type pendingItem[T any] struct {
	value   T
	expires time.Time
}

// NewPending keeps values for ttl.
func NewPending[T any](ttl time.Duration) *Pending[T] {
	return &Pending[T]{ttl: ttl, items: map[string]pendingItem[T]{}}
}

// Put keeps a value and returns its token.
func (p *Pending[T]) Put(value T) string {
	now := time.Now()
	token := NewToken()
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, item := range p.items {
		if now.After(item.expires) {
			delete(p.items, k)
		}
	}
	p.items[token] = pendingItem[T]{value, now.Add(p.ttl)}
	return token
}

// Get returns the value of a token.
func (p *Pending[T]) Get(token string) (T, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.get(token)
}

// Take returns the value of a token, which then no longer works.
func (p *Pending[T]) Take(token string) (T, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	value, ok := p.get(token)
	delete(p.items, token)
	return value, ok
}

func (p *Pending[T]) get(token string) (T, bool) {
	item, ok := p.items[token]
	if !ok || time.Now().After(item.expires) {
		var none T
		return none, false
	}
	return item.value, true
}
