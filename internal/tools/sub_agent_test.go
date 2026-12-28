package tools_test

import (
	"ard/internal/profile"
	"ard/internal/tools"
	"io"
	"log/slog"
	"reflect"
	"testing"
)

type mockProfilesOrigin struct {
	profiles []profile.Profile
}

var _ profile.Origin = (*mockProfilesOrigin)(nil)

func (m *mockProfilesOrigin) Get(id profile.ID) (profile.Profile, error) {
	for _, p := range m.profiles {
		if p.ID() == id {
			return p, nil
		}
	}
	return nil, profile.ErrProfileIsNotExist
}

func (m *mockProfilesOrigin) All() ([]profile.Profile, error) {
	return m.profiles, nil
}

func TestSubAgentToolServer_SetAllowedProfiles_Idempotent(t *testing.T) {
	base := profile.NewProfile(profile.BaseProfileID, "base", "prompt", "", nil, false)
	alpha := profile.NewProfile("alpha", "alpha", "prompt", "", nil, false)
	beta := profile.NewProfile("beta", "beta", "prompt", "", nil, false)

	origin := &mockProfilesOrigin{profiles: []profile.Profile{base, alpha, beta}}
	srv := tools.NewSubAgentToolServer(nil, origin, slog.New(slog.NewTextHandler(io.Discard, nil)))

	srv.Instruction()
	first := srv.Tools()[0].Schema()

	origin.profiles = []profile.Profile{beta, base, alpha}

	srv.Instruction()
	second := srv.Tools()[0].Schema()

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("setAllowedProfiles is not idempotent:\n first:  %#v\n second: %#v", first, second)
	}
}
