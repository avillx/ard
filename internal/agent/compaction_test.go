package agent_test

import (
	"ard/internal/agent"
	"context"
	"errors"
	"testing"
)

func TestDoCompact_EmptyMessages(t *testing.T) {
	model := &mockModel{}

	_, err := agent.DoCompact(
		context.Background(),
		model,
		[]agent.Message{},
		make(chan agent.Event, 1),
	)
	if !errors.Is(err, agent.ErrNothingToCompact) {
		t.Fatalf("expected ErrNothingToCompact, got %v", err)
	}
}

func TestDoCompact_CompactsByRatio(t *testing.T) {
	model := &mockModel{
		settings: agent.ModelSettings{},
		ctxLimit: 100_000,
		responses: []mockCompletion{
			{completion: &agent.Completion{Content: "compacted summary"}},
		},
	}

	msgs := []agent.Message{
		agent.NewSystemMessage("system"),
		agent.NewUserMessage("turn 1"),
		agent.NewUserMessage("turn 2"),
		agent.NewUserMessage("turn 3"),
		agent.NewUserMessage("turn 4"),
		agent.NewUserMessage("turn 5"),
		agent.NewUserMessage("turn 6"),
		agent.NewUserMessage("turn 7"),
		agent.NewUserMessage("turn 8"),
		agent.NewUserMessage("turn 9"),
	}

	// system message + tail: 9 - int(9*0.7) = 3 kept messages
	const expectedLen = 4

	compacted, err := agent.DoCompact(
		context.Background(),
		model,
		msgs,
		make(chan agent.Event, 64),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(compacted) != expectedLen {
		t.Fatalf("expected %d messages, got %d", expectedLen, len(compacted))
	}
	if compacted[0].Role() != agent.SystemMessageRole {
		t.Fatalf("expected first message to be system, got %q", compacted[0].Role())
	}
	if compacted[1].Role() != agent.UserMessageRole {
		t.Fatalf("expected second message to be user, got %q", compacted[1].Role())
	}
}

func TestDoCompact_CompactionEvent(t *testing.T) {
	msgs := []agent.Message{
		agent.NewSystemMessage("system"),
		agent.NewUserMessage("turn 1"),
		agent.NewUserMessage("turn 2"),
	}

	t.Run("emits compaction event on success", func(t *testing.T) {
		model := &mockModel{
			settings: agent.ModelSettings{},
			ctxLimit: 100_000,
			responses: []mockCompletion{
				{completion: &agent.Completion{Content: "compacted summary"}},
			},
		}

		evCh := make(chan agent.Event, 64)
		_, err := agent.DoCompact(context.Background(), model, msgs, evCh)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		close(evCh)

		var events []agent.Event
		for ev := range evCh {
			events = append(events, ev)
		}

		compaction, ok := findEvent[*agent.CompactionEvent](events)
		if !ok {
			t.Fatalf("expected compaction event, got %#v", events)
		}
		if compaction.Summary() != "compacted summary" {
			t.Fatalf("unexpected summary: %q", compaction.Summary())
		}
	})

	t.Run("emits no event on model error", func(t *testing.T) {
		model := &mockModel{
			settings: agent.ModelSettings{},
			ctxLimit: 100_000,
			responses: []mockCompletion{
				{err: errors.New("model unavailable")},
			},
		}

		evCh := make(chan agent.Event, 64)
		_, err := agent.DoCompact(context.Background(), model, msgs, evCh)
		if err == nil {
			t.Fatal("expected error from model call")
		}
		close(evCh)

		var events []agent.Event
		for ev := range evCh {
			events = append(events, ev)
		}

		if _, ok := findEvent[*agent.CompactionEvent](events); ok {
			t.Fatalf("expected no compaction event on error, got %#v", events)
		}
	})
}
