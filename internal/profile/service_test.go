package profile_test

import (
	"ard/internal/agent"
	"ard/internal/profile"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

var (
	errModelNotRegistered         = errors.New("model is not registered")
	errRepoLoad                   = errors.New("repo load failed")
	errRepoSave                   = errors.New("repo save failed")
	errToolServerAlreadyConnected = errors.New("tool server already connected")
)

type stubModel struct{}

func (stubModel) Settings() agent.ModelSettings { return nil }
func (stubModel) Complete(context.Context, []agent.Tool, []agent.Message) (*agent.Completion, error) {
	return &agent.Completion{Done: true}, nil
}
func (stubModel) ContextLimit() int64                   { return 0 }
func (stubModel) SupportedModalities() []agent.Modality { return nil }

type stubModelRegistry struct {
	models map[string]struct{}
}

func newStubModelRegistry(names ...string) *stubModelRegistry {
	registry := &stubModelRegistry{models: map[string]struct{}{}}
	for _, name := range names {
		registry.models[name] = struct{}{}
	}
	return registry
}

func (r *stubModelRegistry) Get(name string) (agent.Model, error) {
	if _, ok := r.models[name]; !ok {
		return nil, fmt.Errorf("%s: %w", name, errModelNotRegistered)
	}
	return stubModel{}, nil
}

type stubToolServer struct{}

func (stubToolServer) Tools() []agent.Tool { return nil }

type stubToolRegistry struct {
	servers map[string]struct{}
}

func newStubToolRegistry(names ...string) *stubToolRegistry {
	registry := &stubToolRegistry{servers: map[string]struct{}{}}
	for _, name := range names {
		registry.servers[name] = struct{}{}
	}
	return registry
}

func (r *stubToolRegistry) ToolServers(names ...string) ([]agent.ToolServer, error) {
	servers := make([]agent.ToolServer, 0, len(names))
	var errs []error
	for _, name := range names {
		if _, ok := r.servers[name]; !ok {
			errs = append(errs, fmt.Errorf("tool server %s: %w", name, agent.ErrToolServerIsNotExist))
			continue
		}
		servers = append(servers, stubToolServer{})
	}
	return servers, errors.Join(errs...)
}

func (r *stubToolRegistry) Connect(name string, _ agent.ToolServer) error {
	if _, ok := r.servers[name]; ok {
		return fmt.Errorf("tool server %s: %w", name, errToolServerAlreadyConnected)
	}
	r.servers[name] = struct{}{}
	return nil
}

func (r *stubToolRegistry) Disconnect(name string) {
	delete(r.servers, name)
}

type mockPatchRepo struct {
	mu      sync.Mutex
	patches map[profile.ID]profile.Patch
	saves   []map[profile.ID]profile.Patch
	loads   int

	loadErr error
	saveErr error
}

func newMockPatchRepo(patches ...profile.Patch) *mockPatchRepo {
	repo := &mockPatchRepo{patches: map[profile.ID]profile.Patch{}}
	for _, patch := range patches {
		repo.patches[patch.ID] = patch
	}
	return repo
}

func (r *mockPatchRepo) seed(patch profile.Patch) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.patches[patch.ID] = patch
}

func (r *mockPatchRepo) Load() (map[profile.ID]profile.Patch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.loads++
	if r.loadErr != nil {
		return nil, r.loadErr
	}

	return maps.Clone(r.patches), nil
}

func (r *mockPatchRepo) Save(patches map[profile.ID]profile.Patch) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.saves = append(r.saves, maps.Clone(patches))
	if r.saveErr != nil {
		return r.saveErr
	}

	r.patches = maps.Clone(patches)
	return nil
}

func (r *mockPatchRepo) patch(id profile.ID) (profile.Patch, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	patch, ok := r.patches[id]
	return patch, ok
}

func (r *mockPatchRepo) saveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.saves)
}

func (r *mockPatchRepo) loadCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.loads
}

type mockSyncer struct {
	name string
	err  error

	mu     sync.Mutex
	called []profile.ID
}

func (s *mockSyncer) ProfileSyncerName() string { return s.name }

func (s *mockSyncer) DeleteProfile(id profile.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.called = append(s.called, id)
	return s.err
}

func (s *mockSyncer) calledWith() []profile.ID {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.called)
}

func newTestService(
	t *testing.T,
	repo profile.PatchRepo,
	models *stubModelRegistry,
	tools *stubToolRegistry,
) *profile.Service {
	t.Helper()

	if models == nil {
		models = newStubModelRegistry()
	}
	if tools == nil {
		tools = newStubToolRegistry()
	}

	return profile.NewService(tools, models, repo, slog.New(slog.DiscardHandler))
}

func reload(t *testing.T, svc *profile.Service) {
	t.Helper()

	if err := svc.Reload(context.Background()); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}
}

func mergedPrompt(parts ...string) string {
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

func defaultBasePrompt() string {
	return profile.NewDefaultBaseProfile().SystemPrompt()
}

func assertProfile(t *testing.T, got, want profile.Profile) {
	t.Helper()

	if got.ID() != want.ID() {
		t.Fatalf("ID() = %q, want %q", got.ID(), want.ID())
	}
	if got.Description() != want.Description() {
		t.Fatalf("Description() = %q, want %q", got.Description(), want.Description())
	}
	if got.SystemPrompt() != want.SystemPrompt() {
		t.Fatalf("SystemPrompt() = %q, want %q", got.SystemPrompt(), want.SystemPrompt())
	}
	if got.Model() != want.Model() {
		t.Fatalf("Model() = %q, want %q", got.Model(), want.Model())
	}
	if !slices.Equal(got.ToolServers(), want.ToolServers()) {
		t.Fatalf("ToolServers() = %v, want %v", got.ToolServers(), want.ToolServers())
	}
	if got.HasMemory() != want.HasMemory() {
		t.Fatalf("HasMemory() = %v, want %v", got.HasMemory(), want.HasMemory())
	}
}

func TestSave_RejectsDefaultProfile(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, newStubModelRegistry("model-a"), newStubToolRegistry("shell"))

	err := svc.Save(profile.Patch{
		ID:          profile.DefaultProfileID,
		Description: new("default override"),
		Model:       new("model-a"),
		ToolServers: []string{"shell"},
	})
	if !errors.Is(err, profile.ErrDefaultReserved) {
		t.Fatalf("Save() error = %v, want %v", err, profile.ErrDefaultReserved)
	}

	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
	patches, err := svc.AllPatches()
	if err != nil {
		t.Fatalf("AllPatches() error = %v", err)
	}
	if len(patches) != 0 {
		t.Fatalf("expected no patches, got %v", patches)
	}
}

func TestDelete_RejectsDefaultProfile(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, nil, nil)
	syncer := &mockSyncer{name: "sessions"}
	svc.AttachSyncer(syncer)

	err := svc.Delete(profile.DefaultProfileID)
	if !errors.Is(err, profile.ErrDeleteDefault) {
		t.Fatalf("Delete() error = %v, want %v", err, profile.ErrDeleteDefault)
	}

	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
	if got := syncer.calledWith(); len(got) != 0 {
		t.Fatalf("expected no sync calls, got %v", got)
	}
}

func TestReload_RejectsDefaultProfilePatch(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          profile.DefaultProfileID,
		Description: new("default"),
	})
	svc := newTestService(t, repo, nil, nil)

	err := svc.Reload(context.Background())
	if !errors.Is(err, profile.ErrDefaultReserved) {
		t.Fatalf("Reload() error = %v, want %v", err, profile.ErrDefaultReserved)
	}
}

func TestReload_RejectsEmptyProfilePatchID(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          "",
		Description: new("empty id"),
	})
	svc := newTestService(t, repo, nil, nil)

	err := svc.Reload(context.Background())
	if !errors.Is(err, profile.ErrProfileIDRequired) {
		t.Fatalf("Reload() error = %v, want %v", err, profile.ErrProfileIDRequired)
	}
}

func TestReload_RepoErrorKeepsExistingPatches(t *testing.T) {
	writer := profile.Patch{ID: "writer", Description: new("writer")}
	repo := newMockPatchRepo(writer)
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	repo.loadErr = errRepoLoad

	err := svc.Reload(context.Background())
	if !errors.Is(err, errRepoLoad) {
		t.Fatalf("Reload() error = %v, want %v", err, errRepoLoad)
	}

	patches, err := svc.AllPatches()
	if err != nil {
		t.Fatalf("AllPatches() error = %v", err)
	}
	if _, ok := patches["writer"]; !ok {
		t.Fatalf("expected writer patch to be kept, got %v", patches)
	}

	got, err := svc.Get("writer")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Description() != "writer" {
		t.Fatalf("Description() = %q, want %q", got.Description(), "writer")
	}
}

func TestService_ReadOperationsDoNotLoadRepo(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{ID: "writer", Description: new("writer")})
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	loads := repo.loadCount()
	repo.loadErr = errRepoLoad

	if _, err := svc.Get("writer"); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if _, err := svc.Get("missing"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get(missing) error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
	if _, err := svc.GetPatch("writer"); err != nil {
		t.Fatalf("GetPatch() error = %v", err)
	}
	if _, err := svc.GetPatch("missing"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("GetPatch(missing) error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
	if _, err := svc.All(); err != nil {
		t.Fatalf("All() error = %v", err)
	}
	if _, err := svc.AllPatches(); err != nil {
		t.Fatalf("AllPatches() error = %v", err)
	}
	if exists, err := svc.IsExist("writer"); err != nil || !exists {
		t.Fatalf("IsExist(writer) = %v, %v, want true, nil", exists, err)
	}
	if exists, err := svc.IsExist("missing"); err != nil || exists {
		t.Fatalf("IsExist(missing) = %v, %v, want false, nil", exists, err)
	}
	if got := repo.loadCount(); got != loads {
		t.Fatalf("expected no repo loads after Reload, got %d extra", got-loads)
	}
}

func TestGet_WithoutBasePatchUsesDefaultBaseProfile(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	want := profile.NewDefaultBaseProfile()

	for _, id := range []profile.ID{profile.BaseProfileID, profile.DefaultProfileID} {
		got, err := svc.Get(id)
		if err != nil {
			t.Fatalf("Get(%q) error = %v", id, err)
		}
		assertProfile(t, got, want)
	}
}

func TestGet_DefaultProfileIncludesUserBaseOverride(t *testing.T) {
	const basePrompt = "user base prompt"

	repo := newMockPatchRepo(profile.Patch{
		ID:           profile.BaseProfileID,
		Description:  new("user base description"),
		SystemPrompt: new(basePrompt),
		Model:        new("model-a"),
		ToolServers:  []string{"shell"},
		HasMemory:    new(true),
	})
	svc := newTestService(t, repo, newStubModelRegistry("model-a"), newStubToolRegistry("shell"))
	reload(t, svc)

	want := profile.NewProfile(
		profile.BaseProfileID,
		"user base description",
		mergedPrompt(defaultBasePrompt(), basePrompt),
		"model-a",
		[]string{"shell"},
		true,
	)

	got, err := svc.Get(profile.DefaultProfileID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, got, want)
}

func TestBasePatch_CRUD(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(
		t,
		repo,
		newStubModelRegistry("model-a", "model-b"),
		newStubToolRegistry("shell", "filesystem"),
	)
	reload(t, svc)

	created := profile.Patch{
		ID:           profile.BaseProfileID,
		Description:  new("base description"),
		SystemPrompt: new("base prompt"),
		Model:        new("model-a"),
		ToolServers:  []string{"shell"},
		HasMemory:    new(true),
	}
	if err := svc.Save(created); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	stored, ok := repo.patch(profile.BaseProfileID)
	if !ok {
		t.Fatal("expected base patch to be persisted")
	}
	if !reflect.DeepEqual(stored, created) {
		t.Fatalf("stored patch = %+v, want %+v", stored, created)
	}

	gotPatch, err := svc.GetPatch(profile.BaseProfileID)
	if err != nil {
		t.Fatalf("GetPatch() error = %v", err)
	}
	if !reflect.DeepEqual(gotPatch, created) {
		t.Fatalf("GetPatch() = %+v, want %+v", gotPatch, created)
	}

	gotProfile, err := svc.Get(profile.DefaultProfileID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, gotProfile, profile.NewProfile(
		profile.BaseProfileID,
		"base description",
		mergedPrompt(defaultBasePrompt(), "base prompt"),
		"model-a",
		[]string{"shell"},
		true,
	))

	updated := profile.Patch{
		ID:           profile.BaseProfileID,
		Description:  new("updated base description"),
		SystemPrompt: new("updated base prompt"),
		Model:        new("model-b"),
		ToolServers:  []string{"filesystem"},
		HasMemory:    new(false),
	}
	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	gotProfile, err = svc.Get(profile.DefaultProfileID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, gotProfile, profile.NewProfile(
		profile.BaseProfileID,
		"updated base description",
		mergedPrompt(defaultBasePrompt(), "updated base prompt"),
		"model-b",
		[]string{"filesystem"},
		false,
	))

	if err := svc.Delete(profile.BaseProfileID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok := repo.patch(profile.BaseProfileID); ok {
		t.Fatal("expected base patch to be deleted from repo")
	}

	gotProfile, err = svc.Get(profile.DefaultProfileID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, gotProfile, profile.NewDefaultBaseProfile())

	err = svc.Delete(profile.BaseProfileID)
	if !errors.Is(err, profile.ErrBaseProfilePersistent) {
		t.Fatalf("Delete() error = %v, want %v", err, profile.ErrBaseProfilePersistent)
	}
}

func TestDelete_BaseWithoutUserPatchReturnsPersistent(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	err := svc.Delete(profile.BaseProfileID)
	if !errors.Is(err, profile.ErrBaseProfilePersistent) {
		t.Fatalf("Delete() error = %v, want %v", err, profile.ErrBaseProfilePersistent)
	}
	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
}

func TestGet_SelectedProfileWithoutBasePatch(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:           "writer",
		Description:  new("writer description"),
		SystemPrompt: new("writer prompt"),
		Model:        new("model-b"),
		ToolServers:  []string{"filesystem"},
		HasMemory:    new(true),
	})
	svc := newTestService(
		t,
		repo,
		newStubModelRegistry("model-b"),
		newStubToolRegistry("filesystem"),
	)
	reload(t, svc)

	got, err := svc.Get("writer")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, got, profile.NewProfile(
		"writer",
		"writer description",
		mergedPrompt(defaultBasePrompt(), "writer prompt"),
		"model-b",
		[]string{"filesystem"},
		true,
	))
}

func TestGet_SelectedProfileIncludesBaseAndSelectedPatches(t *testing.T) {
	repo := newMockPatchRepo(
		profile.Patch{
			ID:           profile.BaseProfileID,
			Description:  new("base description"),
			SystemPrompt: new("base prompt"),
			Model:        new("model-a"),
			ToolServers:  []string{"shell"},
			HasMemory:    new(true),
		},
		profile.Patch{
			ID:           "writer",
			Description:  new("writer description"),
			SystemPrompt: new("writer prompt"),
			Model:        new("model-b"),
			ToolServers:  []string{"filesystem"},
			HasMemory:    new(false),
		},
	)
	svc := newTestService(
		t,
		repo,
		newStubModelRegistry("model-a", "model-b"),
		newStubToolRegistry("shell", "filesystem"),
	)
	reload(t, svc)

	got, err := svc.Get("writer")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	assertProfile(t, got, profile.NewProfile(
		"writer",
		"writer description",
		mergedPrompt(defaultBasePrompt(), "base prompt", "writer prompt"),
		"model-b",
		[]string{"shell", "filesystem"},
		false,
	))
}

func TestGet_NotExistPatchReturnsErr(t *testing.T) {
	svc := newTestService(t, newMockPatchRepo(), nil, nil)
	reload(t, svc)

	if _, err := svc.Get("missing"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
}

func TestGetPatch_NotExistPatchReturnsErr(t *testing.T) {
	svc := newTestService(t, newMockPatchRepo(), nil, nil)
	reload(t, svc)

	if _, err := svc.GetPatch("missing"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("GetPatch() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
}

func TestAll_ReturnsBaseAndSelectableProfiles(t *testing.T) {
	repo := newMockPatchRepo(
		profile.Patch{
			ID:          profile.BaseProfileID,
			Description: new("base description"),
			Model:       new("model-a"),
			ToolServers: []string{"shell"},
		},
		profile.Patch{
			ID:          "writer",
			Description: new("writer description"),
			Model:       new("model-b"),
			ToolServers: []string{"filesystem"},
		},
	)
	svc := newTestService(
		t,
		repo,
		newStubModelRegistry("model-a", "model-b"),
		newStubToolRegistry("shell", "filesystem"),
	)
	reload(t, svc)

	profiles, err := svc.All()
	if err != nil {
		t.Fatalf("All() error = %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("expected 2 profiles, got %d", len(profiles))
	}

	byID := map[profile.ID]profile.Profile{}
	for _, p := range profiles {
		if _, ok := byID[p.ID()]; ok {
			t.Fatalf("duplicate profile %q in All()", p.ID())
		}
		byID[p.ID()] = p
	}

	base, ok := byID[profile.BaseProfileID]
	if !ok {
		t.Fatalf("expected base profile in All(), got %v", byID)
	}
	assertProfile(t, base, profile.NewProfile(
		profile.BaseProfileID,
		"base description",
		defaultBasePrompt(),
		"model-a",
		[]string{"shell"},
		false,
	))

	writer, ok := byID["writer"]
	if !ok {
		t.Fatalf("expected writer profile in All(), got %v", byID)
	}
	assertProfile(t, writer, profile.NewProfile(
		"writer",
		"writer description",
		defaultBasePrompt(),
		"model-b",
		[]string{"shell", "filesystem"},
		false,
	))
}

func TestSave_RejectsEmptyID(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, nil, nil)

	err := svc.Save(profile.Patch{Description: new("no id")})
	if !errors.Is(err, profile.ErrProfileIDRequired) {
		t.Fatalf("Save() error = %v, want %v", err, profile.ErrProfileIDRequired)
	}
	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
}

func TestSave_RejectsUnknownModel(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, newStubModelRegistry(), nil)

	err := svc.Save(profile.Patch{
		ID:    "writer",
		Model: new("ghost-model"),
	})
	if !errors.Is(err, errModelNotRegistered) {
		t.Fatalf("Save() error = %v, want %v", err, errModelNotRegistered)
	}
	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
	if _, err := svc.Get("writer"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
}

func TestSave_RejectsUnknownToolServer(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, nil, newStubToolRegistry())

	err := svc.Save(profile.Patch{
		ID:          "writer",
		ToolServers: []string{"ghost"},
	})
	if !errors.Is(err, agent.ErrToolServerIsNotExist) {
		t.Fatalf("Save() error = %v, want %v", err, agent.ErrToolServerIsNotExist)
	}
	if got := repo.saveCount(); got != 0 {
		t.Fatalf("expected no repo saves, got %d", got)
	}
	if _, err := svc.Get("writer"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
}

func TestSave_AllowsAnyModel(t *testing.T) {
	repo := newMockPatchRepo()
	svc := newTestService(t, repo, newStubModelRegistry(), nil)

	err := svc.Save(profile.Patch{
		ID:    "writer",
		Model: new(profile.AnyModel),
	})
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if got := repo.saveCount(); got != 1 {
		t.Fatalf("expected one repo save, got %d", got)
	}
}

func TestSave_RepoErrorRestoresPatches(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          "writer",
		Description: new("original"),
	})
	svc := newTestService(t, repo, newStubModelRegistry("model-a"), newStubToolRegistry("shell"))
	reload(t, svc)

	repo.saveErr = errRepoSave

	err := svc.Save(profile.Patch{
		ID:          "writer",
		Description: new("changed"),
		Model:       new("model-a"),
		ToolServers: []string{"shell"},
	})
	if !errors.Is(err, errRepoSave) {
		t.Fatalf("Save() error = %v, want %v", err, errRepoSave)
	}

	got, err := svc.Get("writer")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Description() != "original" {
		t.Fatalf("Description() = %q, want %q", got.Description(), "original")
	}

	err = svc.Save(profile.Patch{
		ID:          "new",
		Description: new("new"),
		Model:       new("model-a"),
		ToolServers: []string{"shell"},
	})
	if !errors.Is(err, errRepoSave) {
		t.Fatalf("Save(new) error = %v, want %v", err, errRepoSave)
	}
	if _, err := svc.Get("new"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get(new) error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}

	patches, err := svc.AllPatches()
	if err != nil {
		t.Fatalf("AllPatches() error = %v", err)
	}
	if len(patches) != 1 {
		t.Fatalf("expected one patch after failed saves, got %d", len(patches))
	}
	if _, ok := patches["writer"]; !ok {
		t.Fatalf("expected writer patch after failed saves, got %v", patches)
	}
}

func TestDelete_RepoErrorRestoresPatches(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          "writer",
		Description: new("original"),
	})
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)
	syncer := &mockSyncer{name: "sessions"}
	svc.AttachSyncer(syncer)

	repo.saveErr = errRepoSave

	err := svc.Delete("writer")
	if !errors.Is(err, errRepoSave) {
		t.Fatalf("Delete() error = %v, want %v", err, errRepoSave)
	}

	got, err := svc.Get("writer")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Description() != "original" {
		t.Fatalf("Description() = %q, want %q", got.Description(), "original")
	}
	if got := syncer.calledWith(); len(got) != 0 {
		t.Fatalf("expected no sync calls, got %v", got)
	}

	patches, err := svc.AllPatches()
	if err != nil {
		t.Fatalf("AllPatches() error = %v", err)
	}
	if len(patches) != 1 {
		t.Fatalf("expected one patch after failed delete, got %d", len(patches))
	}
	if _, ok := patches["writer"]; !ok {
		t.Fatalf("expected writer patch after failed delete, got %v", patches)
	}
}

func TestDelete_NotifiesAllSyncers(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          "writer",
		Description: new("writer"),
	})
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	sessionsSync := &mockSyncer{name: "sessions"}
	tasksSync := &mockSyncer{name: "tasks"}
	svc.AttachSyncer(sessionsSync)
	svc.AttachSyncer(tasksSync)

	if err := svc.Delete("writer"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	want := []profile.ID{"writer"}
	if got := sessionsSync.calledWith(); !slices.Equal(got, want) {
		t.Fatalf("sessions syncer called with %v, want %v", got, want)
	}
	if got := tasksSync.calledWith(); !slices.Equal(got, want) {
		t.Fatalf("tasks syncer called with %v, want %v", got, want)
	}
	if _, ok := repo.patch("writer"); ok {
		t.Fatal("expected writer patch to be deleted from repo")
	}
	if _, err := svc.Get("writer"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
}

func TestDelete_SyncErrorKeepsDeletionAndReturnsErrSync(t *testing.T) {
	repo := newMockPatchRepo(profile.Patch{
		ID:          "writer",
		Description: new("writer"),
	})
	svc := newTestService(t, repo, nil, nil)
	reload(t, svc)

	syncErr := errors.New("sync failed")
	failingSync := &mockSyncer{name: "sessions", err: syncErr}
	nextSync := &mockSyncer{name: "tasks"}
	svc.AttachSyncer(failingSync)
	svc.AttachSyncer(nextSync)

	err := svc.Delete("writer")
	if !errors.Is(err, syncErr) {
		t.Fatalf("Delete() error = %v, want %v", err, syncErr)
	}
	if !errors.Is(err, profile.ErrSyncProfileDeletion) {
		t.Fatalf("Delete() error = %v, want %v", err, profile.ErrSyncProfileDeletion)
	}
	if !strings.Contains(err.Error(), "sessions") {
		t.Fatalf("Delete() error = %q, want syncer name in error", err.Error())
	}

	if _, ok := repo.patch("writer"); ok {
		t.Fatal("expected writer patch to stay deleted from repo")
	}
	if _, err := svc.Get("writer"); !errors.Is(err, profile.ErrProfileIsNotExist) {
		t.Fatalf("Get() error = %v, want %v", err, profile.ErrProfileIsNotExist)
	}
	want := []profile.ID{"writer"}
	if got := nextSync.calledWith(); !slices.Equal(got, want) {
		t.Fatalf("next syncer called with %v, want %v", got, want)
	}
}
