package tools_test

import (
	"ard/internal/agent"
	"ard/internal/tools"
	"errors"
	"sync"
	"testing"
)

type fakeToolServer struct{}

var _ agent.ToolServer = (*fakeToolServer)(nil)

func (f *fakeToolServer) Tools() []agent.Tool { return nil }

func TestService_Connect(t *testing.T) {
	svc := tools.NewService()

	if err := svc.Connect("alpha", &fakeToolServer{}); err != nil {
		t.Fatalf("Connect: unexpected error: %v", err)
	}

	found, ok := svc.AllToolServers()["alpha"]
	if !ok {
		t.Fatal("Connect: server not retrievable after connect")
	}
	if found == nil {
		t.Fatal("Connect: retrieved server is nil")
	}
}

func TestService_ConnectDuplicate(t *testing.T) {
	svc := tools.NewService()

	if err := svc.Connect("alpha", &fakeToolServer{}); err != nil {
		t.Fatalf("Connect: unexpected error: %v", err)
	}

	err := svc.Connect("alpha", &fakeToolServer{})
	if err == nil {
		t.Fatal("Connect duplicate: expected error, got nil")
	}
	if !errors.Is(err, tools.ErrToolServerAlreadyConnected) {
		t.Fatalf("Connect duplicate: error does not wrap ErrToolServerAlreadyConnected: %v", err)
	}
}

func TestService_Disconnect(t *testing.T) {
	svc := tools.NewService()

	if err := svc.Connect("alpha", &fakeToolServer{}); err != nil {
		t.Fatalf("Connect: unexpected error: %v", err)
	}

	svc.Disconnect("alpha")

	if _, ok := svc.AllToolServers()["alpha"]; ok {
		t.Fatal("Disconnect: server still present after disconnect")
	}
}

func TestService_ToolServersOrder(t *testing.T) {
	svc := tools.NewService()

	alpha := &fakeToolServer{}
	beta := &fakeToolServer{}
	gamma := &fakeToolServer{}

	for name, srv := range map[string]agent.ToolServer{"alpha": alpha, "beta": beta, "gamma": gamma} {
		if err := svc.Connect(name, srv); err != nil {
			t.Fatalf("Connect %s: unexpected error: %v", name, err)
		}
	}

	found, err := svc.ToolServers("gamma", "alpha", "beta")
	if err != nil {
		t.Fatalf("ToolServers: unexpected error: %v", err)
	}
	if len(found) != 3 {
		t.Fatalf("ToolServers: expected 3 servers, got %d", len(found))
	}
	if found[0] != gamma || found[1] != alpha || found[2] != beta {
		t.Fatal("ToolServers: servers not returned in requested order")
	}
}

func TestService_ToolServersMissing(t *testing.T) {
	svc := tools.NewService()

	if err := svc.Connect("alpha", &fakeToolServer{}); err != nil {
		t.Fatalf("Connect: unexpected error: %v", err)
	}

	found, err := svc.ToolServers("alpha", "missing")
	if err == nil {
		t.Fatal("ToolServers missing: expected error, got nil")
	}
	if !errors.Is(err, agent.ErrToolServerIsNotExist) {
		t.Fatalf("ToolServers missing: error does not wrap ErrToolServerIsNotExist: %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("ToolServers missing: expected partial result with 1 server, got %d", len(found))
	}
}

func TestService_ToolServersMixed(t *testing.T) {
	svc := tools.NewService()

	alpha := &fakeToolServer{}
	beta := &fakeToolServer{}

	if err := svc.Connect("alpha", alpha); err != nil {
		t.Fatalf("Connect alpha: unexpected error: %v", err)
	}
	if err := svc.Connect("beta", beta); err != nil {
		t.Fatalf("Connect beta: unexpected error: %v", err)
	}

	found, err := svc.ToolServers("alpha", "ghost-1", "beta", "ghost-2")
	if err == nil {
		t.Fatal("ToolServers mixed: expected joined error, got nil")
	}
	if !errors.Is(err, agent.ErrToolServerIsNotExist) {
		t.Fatalf("ToolServers mixed: error does not wrap ErrToolServerIsNotExist: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("ToolServers mixed: expected 2 partial servers, got %d", len(found))
	}
	if found[0] != alpha || found[1] != beta {
		t.Fatal("ToolServers mixed: partial servers not in requested order")
	}
}

func TestService_Concurrency(t *testing.T) {
	svc := tools.NewService()

	const workers = 8
	const iterations = 50

	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range workers {
		go func(w int) {
			defer wg.Done()
			for i := range iterations {
				name := string(rune('a' + (w+i)%5))
				switch (w + i) % 4 {
				case 0:
					if err := svc.Connect(name, &fakeToolServer{}); err != nil &&
						!errors.Is(err, tools.ErrToolServerAlreadyConnected) {
						t.Errorf("Connect %s: unexpected error: %v", name, err)
					}
				case 1:
					svc.Disconnect(name)
				case 2:
					if _, err := svc.ToolServers(name); err != nil &&
						!errors.Is(err, agent.ErrToolServerIsNotExist) {
						t.Errorf("ToolServers %s: unexpected error: %v", name, err)
					}
				case 3:
					all := svc.AllToolServers()
					if all == nil {
						t.Error("AllToolServers: returned nil map")
					}
				}
			}
		}(w)
	}
	wg.Wait()
}
