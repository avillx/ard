package secrets_test

import (
	"ard/internal/secrets"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"testing"
)

type fakeRepo struct {
	secrets map[string]string
}

func (r *fakeRepo) Load() (map[string]string, error) {
	return maps.Clone(r.secrets), nil
}

func (r *fakeRepo) Save(secrets map[string]string) error {
	r.secrets = maps.Clone(secrets)
	return nil
}

type recordingSubscriber struct {
	received map[string]string
}

func (s *recordingSubscriber) UpdateSecrets(secrets map[string]string) error {
	s.received = secrets
	return nil
}

func TestService_Reload_NotifiesSubscribers(t *testing.T) {
	first := &recordingSubscriber{}
	second := &recordingSubscriber{}

	stored := map[string]string{"api_key": "stored-value"}
	repo := &fakeRepo{secrets: maps.Clone(stored)}

	service := secrets.New(repo, []secrets.Subscriber{first, second}, slog.New(slog.DiscardHandler))

	if err := service.Reload(context.Background()); err != nil {
		t.Fatalf("reload error = %v", err)
	}

	for i, subscriber := range []*recordingSubscriber{first, second} {
		if !reflect.DeepEqual(subscriber.received, stored) {
			t.Errorf("subscriber %d received %v, want %v", i, subscriber.received, stored)
		}
	}
}

func TestService_Operations(t *testing.T) {
	tests := []struct {
		desc    string
		initial map[string]string
		run     func(service *secrets.Service) error
	}{
		{
			desc:    "get returns stored secret",
			initial: map[string]string{"api_key": "stored-value"},
			run: func(service *secrets.Service) error {
				value, ok := service.Get("api_key")
				if !ok || value != "stored-value" {
					return fmt.Errorf("get(api_key) = %q, %t; want %q, true", value, ok, "stored-value")
				}
				return nil
			},
		},
		{
			desc:    "get returns false for missing secret",
			initial: map[string]string{},
			run: func(service *secrets.Service) error {
				value, ok := service.Get("absent")
				if ok || value != "" {
					return fmt.Errorf("get(absent) = %q, %t; want \"\", false", value, ok)
				}
				return nil
			},
		},
		{
			desc:    "put stores a new secret",
			initial: map[string]string{},
			run: func(service *secrets.Service) error {
				if err := service.Put("api_key", "new-value"); err != nil {
					return fmt.Errorf("put error = %w", err)
				}
				value, ok := service.Get("api_key")
				if !ok || value != "new-value" {
					return fmt.Errorf("get after put = %q, %t; want %q, true", value, ok, "new-value")
				}
				return nil
			},
		},
		{
			desc:    "put overwrites an existing secret",
			initial: map[string]string{"api_key": "old-value"},
			run: func(service *secrets.Service) error {
				if err := service.Put("api_key", "new-value"); err != nil {
					return fmt.Errorf("put error = %w", err)
				}
				value, ok := service.Get("api_key")
				if !ok || value != "new-value" {
					return fmt.Errorf("get after put = %q, %t; want %q, true", value, ok, "new-value")
				}
				return nil
			},
		},
		{
			desc:    "delete removes an existing secret",
			initial: map[string]string{"api_key": "value"},
			run: func(service *secrets.Service) error {
				if err := service.Delete("api_key"); err != nil {
					return fmt.Errorf("delete error = %w", err)
				}
				if _, ok := service.Get("api_key"); ok {
					return errors.New("secret still present after delete")
				}
				return nil
			},
		},
		{
			desc:    "delete of a missing secret is a no-op",
			initial: map[string]string{"api_key": "value"},
			run: func(service *secrets.Service) error {
				if err := service.Delete("absent"); err != nil {
					return fmt.Errorf("delete error = %w", err)
				}
				if all := service.All(); len(all) != 1 {
					return fmt.Errorf("all after delete = %v; want one entry", all)
				}
				return nil
			},
		},
		{
			desc:    "all returns every secret",
			initial: map[string]string{"a": "1", "b": "2"},
			run: func(service *secrets.Service) error {
				want := map[string]string{"a": "1", "b": "2"}
				if got := service.All(); !reflect.DeepEqual(got, want) {
					return fmt.Errorf("all = %v; want %v", got, want)
				}
				return nil
			},
		},
		{
			desc:    "all returns empty map when there are no secrets",
			initial: map[string]string{},
			run: func(service *secrets.Service) error {
				if got := service.All(); len(got) != 0 {
					return fmt.Errorf("all = %v; want empty map", got)
				}
				return nil
			},
		},
	}

	repo := &fakeRepo{}
	service := secrets.New(repo, nil, slog.New(slog.DiscardHandler))

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			repo.secrets = maps.Clone(test.initial)
			if err := service.Reload(context.Background()); err != nil {
				t.Fatalf("reload error = %v", err)
			}

			if err := test.run(service); err != nil {
				t.Error(err)
			}
		})
	}
}
