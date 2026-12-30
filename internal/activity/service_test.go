package activity_test

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/model"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestService_DefaultIntervalIsSeconds(t *testing.T) {
	env := newServiceEnv(t, activity.Config{})

	if got := env.svc.Config().Interval; got != defaultIntervalSeconds {
		t.Fatalf("Config().Interval = %d, want %d seconds", got, defaultIntervalSeconds)
	}
}

func TestService_RunAppliesConfig(t *testing.T) {
	cfg := activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	}
	env := newServiceEnv(t, cfg)

	if got := env.svc.Config(); !reflect.DeepEqual(got, cfg) {
		t.Fatalf("Config() = %+v, want %+v", got, cfg)
	}
}

func TestService_RunClosesOnContextDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := activity.NewService(
		activity.NewAggregator(&stubLogSink{}, testLogger()),
		&stubModelRegistry{models: map[string]agent.Model{}},
		&stubConfigRepo{},
		testLogger(),
	)

	if err := svc.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
}

func TestService_RunSurvivesBrokenConfig(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfgRepo := &stubConfigRepo{}
	cfgRepo.failLoad(errors.New("broken config"))

	svc := activity.NewService(
		activity.NewAggregator(&stubLogSink{}, testLogger()),
		&stubModelRegistry{models: map[string]agent.Model{}},
		cfgRepo,
		testLogger(),
	)

	if err := svc.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
}

func TestService_EmptyConfigKeepsDefaults(t *testing.T) {
	env := newServiceEnv(t, activity.Config{})

	got := env.svc.Config()
	if got.Enabled {
		t.Fatal("service is enabled with zero config")
	}
	if got.ModelName != "" {
		t.Fatalf("Config().ModelName = %q, want empty", got.ModelName)
	}
	if got.Interval != defaultIntervalSeconds {
		t.Fatalf("Config().Interval = %d, want %d seconds", got.Interval, defaultIntervalSeconds)
	}
}

func TestService_ReloadErrorKeepsConfig(t *testing.T) {
	cfg := activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	}
	env := newServiceEnv(t, cfg)
	before := env.svc.Config()

	env.cfgRepo.failLoad(errors.New("broken config"))

	if err := env.svc.Reload(context.TODO()); err == nil {
		t.Fatal("expected Reload to fail")
	}

	if got := env.svc.Config(); !reflect.DeepEqual(got, before) {
		t.Fatalf("config changed after failed reload: got %+v, want %+v", got, before)
	}
}

func TestService_ReloadUnknownModelKeepsConfig(t *testing.T) {
	cfg := activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	}
	env := newServiceEnv(t, cfg)
	before := env.svc.Config()

	env.cfgRepo.set(activity.Config{
		Enabled:   true,
		Interval:  60,
		ModelName: "unknown-model",
	})

	if err := env.svc.Reload(context.TODO()); !errors.Is(err, model.ErrModelNotExist) {
		t.Fatalf("Reload() error = %v, want %v", err, model.ErrModelNotExist)
	}

	if got := env.svc.Config(); !reflect.DeepEqual(got, before) {
		t.Fatalf("config changed after failed reload: got %+v, want %+v", got, before)
	}
}

func TestService_ReloadAppliesNewInterval(t *testing.T) {
	env := newServiceEnv(t, activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	})

	env.cfgRepo.set(activity.Config{
		Enabled:   true,
		Interval:  60,
		ModelName: otherModelName,
	})

	if err := env.svc.Reload(context.TODO()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	got := env.svc.Config()
	if got.Interval != 60 || got.ModelName != otherModelName {
		t.Fatalf("Config() = %+v, want interval 60 and model %q", got, otherModelName)
	}
}

func TestService_SaveConfigAppliesOnlyOnReload(t *testing.T) {
	cfg := activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	}
	env := newServiceEnv(t, cfg)
	before := env.svc.Config()

	saved := activity.Config{
		Enabled:   false,
		Interval:  45,
		ModelName: otherModelName,
	}
	if err := env.svc.SaveConfig(saved); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	if got := env.svc.Config(); !reflect.DeepEqual(got, before) {
		t.Fatalf("SaveConfig changed service config: got %+v, want %+v", got, before)
	}

	if stored := env.cfgRepo.config(); !reflect.DeepEqual(stored, saved) {
		t.Fatalf("stored config = %+v, want %+v", stored, saved)
	}

	if err := env.svc.Reload(context.TODO()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}

	if got := env.svc.Config(); !reflect.DeepEqual(got, saved) {
		t.Fatalf("Reload did not apply saved config: got %+v, want %+v", got, saved)
	}
}

func TestService_SaveConfigRejectsUnknownModel(t *testing.T) {
	initial := activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	}
	env := newServiceEnv(t, initial)
	env.registry.fail(model.ErrModelNotExist)

	err := env.svc.SaveConfig(activity.Config{
		Enabled:   true,
		Interval:  45,
		ModelName: "unknown-model",
	})
	if !errors.Is(err, model.ErrModelNotExist) {
		t.Fatalf("SaveConfig() error = %v, want %v", err, model.ErrModelNotExist)
	}

	if stored := env.cfgRepo.config(); !reflect.DeepEqual(stored, initial) {
		t.Fatalf("stored config changed after failed save: got %+v, want %+v", stored, initial)
	}
}

func TestService_SaveConfigReturnsRepoError(t *testing.T) {
	env := newServiceEnv(t, activity.Config{
		Enabled:   true,
		Interval:  30,
		ModelName: testModelName,
	})

	saveErr := errors.New("disk is broken")
	env.cfgRepo.failSave(saveErr)

	err := env.svc.SaveConfig(activity.Config{
		Enabled:   true,
		Interval:  45,
		ModelName: testModelName,
	})
	if !errors.Is(err, saveErr) {
		t.Fatalf("SaveConfig() error = %v, want %v", err, saveErr)
	}
}

func TestService_CommitDroppedWhenDisabled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		env := newServiceEnv(t, activity.Config{
			Enabled:   false,
			Interval:  1,
			ModelName: testModelName,
		})

		env.svc.Commit(testSessionID, userMessages("hello"))

		time.Sleep(2 * time.Second)
		synctest.Wait()

		if got := env.sink.Records(); len(got) != 0 {
			t.Fatalf("disabled service logged %d records, want 0", len(got))
		}
		if got := env.model.Requests(); len(got) != 0 {
			t.Fatalf("disabled service called model %d times, want 0", len(got))
		}
	})
}

func TestService_CommitFlushesOnInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		env := newServiceEnv(t, activity.Config{
			Enabled:   true,
			Interval:  1,
			ModelName: testModelName,
		})

		env.svc.Commit(testSessionID, userMessages("hello"))

		time.Sleep(time.Second)
		synctest.Wait()

		records := env.sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}
		if records[0].Content != testSummary {
			t.Fatalf("logged content = %q, want %q", records[0].Content, testSummary)
		}

		requests := env.model.Requests()
		if len(requests) != 1 {
			t.Fatalf("model called %d times, want 1", len(requests))
		}
		if len(requests[0]) != 2 {
			t.Fatalf("model got %d messages, want 2", len(requests[0]))
		}
		if requests[0][0].Role() != agent.SystemMessageRole {
			t.Fatalf("first message role = %q, want %q", requests[0][0].Role(), agent.SystemMessageRole)
		}
	})
}

func TestService_CommitAfterEnable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		env := newServiceEnv(t, activity.Config{
			Enabled:   false,
			Interval:  1,
			ModelName: testModelName,
		})

		env.svc.Commit(testSessionID, userMessages("dropped"))

		env.cfgRepo.set(activity.Config{
			Enabled:   true,
			Interval:  1,
			ModelName: testModelName,
		})
		if err := env.svc.Reload(context.TODO()); err != nil {
			t.Fatalf("Reload() error = %v", err)
		}

		env.svc.Commit(testSessionID, userMessages("logged"))

		time.Sleep(time.Second)
		synctest.Wait()

		records := env.sink.Records()
		if len(records) != 1 {
			t.Fatalf("logged %d records, want 1", len(records))
		}

		transcript := messageText(env.model.Requests()[0][1])
		if strings.Contains(transcript, "dropped") {
			t.Fatalf("disabled commit leaked into transcript: %q", transcript)
		}
	})
}
