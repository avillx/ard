package tools_test

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"ard/internal/session"
	"ard/internal/subagent"
	"ard/internal/tools"
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
)

// errProfilesOrigin is a profile.Origin whose All() always fails.
type errProfilesOrigin struct{}

var _ profile.Origin = errProfilesOrigin{}

func (errProfilesOrigin) Get(profile.ID) (profile.Profile, error) {
	return nil, profile.ErrProfileIsNotExist
}

func (errProfilesOrigin) All() ([]profile.Profile, error) {
	return nil, errors.New("all profiles failed")
}

// stubSubAgentCaller records nothing and returns a canned result/error.
type stubSubAgentCaller struct {
	res string
	err error
}

var _ tools.SubAgentCaller = (*stubSubAgentCaller)(nil)

func (s *stubSubAgentCaller) Call(context.Context, session.ID, profile.ID, string, []string) (string, error) {
	return s.res, s.err
}

func subAgentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newSubAgentServer(t *testing.T, caller tools.SubAgentCaller, origin profile.Origin) *tools.SubAgentToolServer {
	t.Helper()
	return tools.NewSubAgentToolServer(caller, origin, subAgentLogger())
}

func subAgentCall(
	t *testing.T,
	srv *tools.SubAgentToolServer,
	ctx context.Context,
	args tools.SubAgentToolArgs,
) ([]agent.ContentPart, error) {
	t.Helper()

	tool, ok := srv.Tools()[0].(interface {
		CallWith(context.Context, tools.SubAgentToolArgs) ([]agent.ContentPart, error)
	})
	if !ok {
		t.Fatalf("sub agent tool %T does not expose CallWith(SubAgentToolArgs)", srv.Tools()[0])
	}

	return tool.CallWith(ctx, args)
}

func TestSubAgentToolServer_Instruction_AllErrorReturnsEmpty(t *testing.T) {
	srv := newSubAgentServer(t, &stubSubAgentCaller{}, errProfilesOrigin{})

	if got := srv.Instruction(); got != "" {
		t.Fatalf("Instruction() on All() error = %q, want empty string", got)
	}
}

func TestSubAgentTool_SchemaEnumContainsOnlyAllowedProfiles(t *testing.T) {
	base := profile.NewProfile(profile.BaseProfileID, "base", "prompt", "", nil, false)
	alpha := profile.NewProfile("alpha", "alpha", "prompt", "", nil, false)
	beta := profile.NewProfile("beta", "beta", "prompt", "", nil, false)

	origin := &mockProfilesOrigin{profiles: []profile.Profile{base, alpha, beta}}
	srv := newSubAgentServer(t, &stubSubAgentCaller{}, origin)

	// Instruction() populates the allowed profiles as a side effect.
	srv.Instruction()

	schema := srv.Tools()[0].Schema()

	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema has no properties map: %#v", schema)
	}
	pidSchema, ok := props["profile_id"].(map[string]any)
	if !ok {
		t.Fatalf("schema has no profile_id property: %#v", schema)
	}
	enumRaw, ok := pidSchema["enum"]
	if !ok {
		t.Fatalf("profile_id schema has no enum: %#v", pidSchema)
	}
	enumList, ok := enumRaw.([]any)
	if !ok {
		t.Fatalf("enum is not a list: %#v", enumRaw)
	}

	got := make([]string, 0, len(enumList))
	for _, v := range enumList {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("enum entry %v is not a string", v)
		}
		got = append(got, s)
	}

	want := []string{"alpha", "beta", "default"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("profile_id enum = %v, want %v (full schema: %#v)", got, want, schema)
	}
	for _, g := range got {
		if g == string(profile.BaseProfileID) {
			t.Fatalf("base profile leaked into enum: %v", got)
		}
	}
}

func TestSubAgentTool_CallWith_ErrorMapping(t *testing.T) {
	cases := []struct {
		name             string
		err              error
		wantAgentMistake bool
	}{
		{"profile_or_session_required", subagent.ErrProfileOrSessIDRequired, true},
		{"profile_not_exist", profile.ErrProfileIsNotExist, true},
		{"profile_specified", subagent.ErrProfileSpecified, true},
		{"not_a_subagent_session", subagent.ErrNotASubAgentSession, true},
		{"not_allowed_session", subagent.ErrNotAllowedSession, true},
		{"self_session_as_subagent", subagent.ErrSelfSessionAsSubAgent, true},
		{"session_not_exist", session.ErrSessionNotExist, true},
		{"unknown_error_is_not_agent_mistake", errors.New("unexpected err"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newSubAgentServer(t, &stubSubAgentCaller{err: tc.err}, &mockProfilesOrigin{})
			_, err := subAgentCall(t, srv, context.Background(), tools.SubAgentToolArgs{Request: "do the thing"})

			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			_, isMistake := err.(*agent.AgentMistakeError)
			if isMistake != tc.wantAgentMistake {
				t.Fatalf("AgentMistakeError = %t, want %t (err: %v)", isMistake, tc.wantAgentMistake, err)
			}
			if !tc.wantAgentMistake && !errors.Is(err, tc.err) {
				t.Fatalf("original error not preserved, got %v", err)
			}
		})
	}
}

func TestSubAgentTool_CallWith_Success(t *testing.T) {
	srv := newSubAgentServer(t, &stubSubAgentCaller{res: "task done"}, &mockProfilesOrigin{})

	parts, err := subAgentCall(t, srv, context.Background(), tools.SubAgentToolArgs{Request: "do the thing"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parts) == 0 {
		t.Fatalf("expected content parts, got none")
	}
}
