package service

import (
	"context"
	"sync"

	"github.com/intamyuto/http-service/internal/domain"
)

type InMemoryUserService struct {
	mu    sync.RWMutex
	users map[string]domain.User
}

func NewInMemoryUserService() *InMemoryUserService {
	return &InMemoryUserService{
		users: make(map[string]domain.User),
	}
}

func (s *InMemoryUserService) Get(_ context.Context) ([]domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]domain.User, 0, len(s.users))
	for _, u := range s.users {
		users = append(users, u)
	}

	return users, nil
}

func (s *InMemoryUserService) GetById(_ context.Context, id string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrUserNotFound
	}

	return u, nil
}

func (s *InMemoryUserService) Create(_ context.Context, id string, in domain.CreateUser) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := domain.User{ID: id, Name: in.Name, Age: in.Age}
	s.users[id] = u

	return u, nil
}

func (s *InMemoryUserService) Update(_ context.Context, id string, u domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return domain.ErrUserNotFound
	}

	u.ID = id
	s.users[id] = u

	return nil
}

func (s *InMemoryUserService) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return domain.ErrUserNotFound
	}

	delete(s.users, id)

	return nil
}
