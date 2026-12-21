package activity_test

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestAggregator_Defaults(t *testing.T) {
	aggregator := activity.NewAggregator(&stubLogSink{}, testLogger())

	if got := aggregator.GetInterval(); got != defaultIntervalSeconds*time.Second {
		t.Fatalf("default interval = %v, want %v", got, defaultIntervalSeconds*time.Second)
	}
}

func TestAggregator_SetInterval(t *testing.T) {
	aggregator := activity.NewAggregator(&stubLogSink{}, testLogger())

	aggregator.SetInterval(30 * time.Second)

	if got := aggregator.GetInterval(); got != 30*time.Second {
		t.Fatalf("interval = %v, want %v", got, 30*time.Second)
	}
}

func TestAggregator_FlushesBufferedMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval)
		synctest.Wait()

		records := sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}
		if records[0].Content != testSummary {
			t.Fatalf("logged content = %q, want %q", records[0].Content, testSummary)
		}

		requests := modelStub.Requests()
		if len(requests) != 1 {
			t.Fatalf("model called %d times, want 1", len(requests))
		}
		if !strings.Contains(messageText(requests[0][1]), "hello") {
			t.Fatalf("transcript has no committed message: %q", messageText(requests[0][1]))
		}
	})
}

func TestAggregator_KeepsMessagesUntilInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)
		aggregator.SetInterval(time.Hour)

		aggregator.Aggregate(testSessionID, userMessages("first"))
		aggregator.Aggregate(testSessionID, userMessages("second"))

		time.Sleep(time.Minute)
		synctest.Wait()

		if got := sink.Records(); len(got) != 0 {
			t.Fatalf("logged %d records before interval, want 0", len(got))
		}
		if got := modelStub.Requests(); len(got) != 0 {
			t.Fatalf("model called %d times before interval, want 0", len(got))
		}

		time.Sleep(time.Hour)
		synctest.Wait()

		if got := sink.Records(); len(got) != 1 {
			t.Fatalf("logged %d records after interval, want 1", len(got))
		}

		transcript := messageText(modelStub.Requests()[0][1])
		if !strings.Contains(transcript, "first") || !strings.Contains(transcript, "second") {
			t.Fatalf("transcript lost buffered messages: %q", transcript)
		}
	})
}

func TestAggregator_FlushesSessionsSeparately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)

		first := testSessionID
		second := testSessionID + "-2"

		aggregator.Aggregate(first, userMessages("alpha"))
		aggregator.Aggregate(second, userMessages("beta"))

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 2 {
			t.Fatalf("logged %d records, want 2", len(got))
		}

		var transcripts []string
		for _, request := range modelStub.Requests() {
			transcripts = append(transcripts, messageText(request[1]))
		}
		joined := strings.Join(transcripts, "\n")

		if !strings.Contains(joined, "alpha") || !strings.Contains(joined, "beta") {
			t.Fatalf("sessions are not split: %q", joined)
		}
	})
}

func TestAggregator_StartsNewBufferAfterFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, _, sink := newAggregatorEnv(t)

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval)
		synctest.Wait()

		aggregator.Aggregate(testSessionID, userMessages("again"))

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 2 {
			t.Fatalf("logged %d records, want 2", len(got))
		}
	})
}

func TestAggregator_DoesNotLogWithoutModel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := &stubLogSink{}

		aggregator := activity.NewAggregator(sink, testLogger())
		aggregator.SetInterval(testInterval)

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 0 {
			t.Fatalf("logged %d records without model, want 0", len(got))
		}
	})
}

func TestAggregator_DoesNotLogOnModelError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)
		modelStub.failWith(errors.New("model is broken"))

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 0 {
			t.Fatalf("logged %d records on model error, want 0", len(got))
		}
		if got := modelStub.Requests(); len(got) != 1 {
			t.Fatalf("model called %d times, want 1 for an unretryable error", len(got))
		}
	})
}

func TestAggregator_RetriesRetryableModelError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)
		modelStub.failWith(retryableModelError{message: "rate limited", retention: testRetryDelay})

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval + testRetryDelay)
		synctest.Wait()

		if got := modelStub.Requests(); len(got) != 2 {
			t.Fatalf("model called %d times, want 2 (one retry)", len(got))
		}

		records := sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}
		if records[0].Content != testSummary {
			t.Fatalf("logged content = %q, want %q", records[0].Content, testSummary)
		}
	})
}

func TestAggregator_DropsMessagesAfterModelError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)
		modelStub.failWith(errors.New("model is broken"))

		aggregator.Aggregate(testSessionID, userMessages("lost"))

		time.Sleep(testInterval)
		synctest.Wait()

		aggregator.Aggregate(testSessionID, userMessages("fresh"))

		time.Sleep(testInterval)
		synctest.Wait()

		records := sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}

		transcript := messageText(modelStub.Requests()[1][1])
		if strings.Contains(transcript, "lost") {
			t.Fatalf("failed messages leaked into the next transcript: %q", transcript)
		}
		if !strings.Contains(transcript, "fresh") {
			t.Fatalf("transcript has no fresh messages: %q", transcript)
		}
	})
}

func TestAggregator_DropsMessagesWhenSinkFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)
		sink.fail(errors.New("disk is broken"))

		aggregator.Aggregate(testSessionID, userMessages("lost"))

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 0 {
			t.Fatalf("sink kept %d records after a write error, want 0", len(got))
		}

		sink.fail(nil)

		aggregator.Aggregate(testSessionID, userMessages("fresh"))

		time.Sleep(testInterval)
		synctest.Wait()

		records := sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}

		transcript := messageText(modelStub.Requests()[1][1])
		if strings.Contains(transcript, "lost") {
			t.Fatalf("failed messages leaked into the next transcript: %q", transcript)
		}
	})
}

func TestAggregator_CollectsConcurrentCommits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, sink := newAggregatorEnv(t)

		const commits = 10

		done := make(chan struct{})
		for i := range commits {
			go func() {
				aggregator.Aggregate(testSessionID, userMessages(fmt.Sprintf("message-%d", i)))
				done <- struct{}{}
			}()
		}
		for range commits {
			<-done
		}

		time.Sleep(testInterval)
		synctest.Wait()

		if got := sink.Records(); len(got) != 1 {
			t.Fatalf("logged %d records, want 1", len(got))
		}

		transcript := messageText(modelStub.Requests()[0][1])
		for i := range commits {
			if !strings.Contains(transcript, fmt.Sprintf("message-%d", i)) {
				t.Fatalf("transcript lost message-%d: %q", i, transcript)
			}
		}
	})
}

func TestAggregator_StartsNewBufferWhileFlushInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		modelStub := newBlockingModel(testSummary)
		sink := &stubLogSink{}

		aggregator := activity.NewAggregator(sink, testLogger())
		aggregator.SetModel(modelStub)
		aggregator.SetInterval(testInterval)

		aggregator.Aggregate(testSessionID, userMessages("first"))

		time.Sleep(testInterval)
		synctest.Wait()

		select {
		case <-modelStub.started:
		default:
			t.Fatal("flush did not start")
		}

		aggregator.Aggregate(testSessionID, userMessages("second"))

		close(modelStub.release)

		time.Sleep(testInterval)
		synctest.Wait()

		records := sink.Records()
		if len(records) != 2 {
			t.Fatalf("logged %d records, want 2", len(records))
		}

		var transcripts []string
		for _, request := range modelStub.Requests() {
			transcripts = append(transcripts, messageText(request[1]))
		}
		joined := strings.Join(transcripts, "\n")

		if !strings.Contains(joined, "first") || !strings.Contains(joined, "second") {
			t.Fatalf("messages committed during a flush are lost: %q", joined)
		}
	})
}

func TestAggregator_TranscriptIncludesAllRoles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, _ := newAggregatorEnv(t)

		call := agent.NewToolCall("call-1", "some-tool", agent.ToolArguments(`{"query":"x"}`))
		aggregator.Aggregate(testSessionID, []agent.Message{
			agent.NewUserMessage("user text"),
			agent.NewAgentMessage("agent text", []*agent.ToolCall{call}),
			agent.NewToolResultMessage(agent.NewToolResult("call-1", "tool output")),
		})

		time.Sleep(testInterval)
		synctest.Wait()

		transcript := messageText(modelStub.Requests()[0][1])
		for _, want := range []string{"user:", "user text", "agent:", "agent text", "tool:", "some-tool", "tool output"} {
			if !strings.Contains(transcript, want) {
				t.Fatalf("transcript lost %q: %q", want, transcript)
			}
		}
	})
}

func TestAggregator_RecordStampedOnFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, _, sink := newAggregatorEnv(t)

		start := time.Now()

		aggregator.Aggregate(testSessionID, userMessages("hello"))

		time.Sleep(testInterval)
		synctest.Wait()

		records := sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}
		if records[0].Stamp.Before(start) {
			t.Fatalf("record stamp %v is before the commit %v", records[0].Stamp, start)
		}
		if records[0].Stamp.After(time.Now()) {
			t.Fatalf("record stamp %v is in the future", records[0].Stamp)
		}
	})
}

func TestAggregator_SendsSystemAndUserMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		aggregator, modelStub, _ := newAggregatorEnv(t)

		aggregator.Aggregate(testSessionID, userMessages("hello world"))

		time.Sleep(testInterval)
		synctest.Wait()

		requests := modelStub.Requests()
		if len(requests) != 1 {
			t.Fatalf("model called %d times, want 1", len(requests))
		}
		if len(requests[0]) != 2 {
			t.Fatalf("model got %d messages, want 2", len(requests[0]))
		}

		system, ok := requests[0][0].(*agent.SystemMessage)
		if !ok {
			t.Fatalf("first message is %T, want *agent.SystemMessage", requests[0][0])
		}
		if messageText(system) == "" {
			t.Fatal("system message is empty")
		}

		user, ok := requests[0][1].(*agent.UserMessage)
		if !ok {
			t.Fatalf("second message is %T, want *agent.UserMessage", requests[0][1])
		}

		userText := messageText(user)
		if !strings.Contains(userText, "<transcript>") || !strings.Contains(userText, "</transcript>") {
			t.Fatalf("user message has no transcript tags: %q", userText)
		}
		if !strings.Contains(userText, "hello world") {
			t.Fatalf("user message has no committed text: %q", userText)
		}
	})
}
