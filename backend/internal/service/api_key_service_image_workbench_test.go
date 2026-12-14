//go:build unit

package service

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type imageWorkbenchAPIKeyRepoStub struct {
	quotaBaseAPIKeyRepoStub

	mu          sync.Mutex
	nextID      int64
	keys        map[int64]APIKey
	createCalls int
}

func newImageWorkbenchAPIKeyRepoStub(keys ...APIKey) *imageWorkbenchAPIKeyRepoStub {
	repo := &imageWorkbenchAPIKeyRepoStub{nextID: 1, keys: make(map[int64]APIKey)}
	for _, key := range keys {
		if key.ID == 0 {
			key.ID = repo.nextID
		}
		if key.ID >= repo.nextID {
			repo.nextID = key.ID + 1
		}
		repo.keys[key.ID] = key
	}
	return repo
}

func (s *imageWorkbenchAPIKeyRepoStub) Create(_ context.Context, key *APIKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key.ID = s.nextID
	s.nextID++
	s.keys[key.ID] = *key
	s.createCalls++
	return nil
}

func (s *imageWorkbenchAPIKeyRepoStub) GetByID(_ context.Context, id int64) (*APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.keys[id]
	if !ok {
		return nil, ErrAPIKeyNotFound
	}
	return cloneImageWorkbenchAPIKey(key), nil
}

func (s *imageWorkbenchAPIKeyRepoStub) Update(_ context.Context, key *APIKey, _ APIKeyUpdateFields) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[key.ID] = *key
	return nil
}

func (s *imageWorkbenchAPIKeyRepoStub) ExistsByKey(_ context.Context, credential string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range s.keys {
		if key.Key == credential {
			return true, nil
		}
	}
	return false, nil
}

func (s *imageWorkbenchAPIKeyRepoStub) SearchAPIKeys(_ context.Context, userID int64, keyword string, limit int) ([]APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]APIKey, 0)
	for _, key := range s.keys {
		if key.UserID != userID || (!strings.Contains(key.Name, keyword) && !strings.Contains(key.Key, keyword)) {
			continue
		}
		keys = append(keys, *cloneImageWorkbenchAPIKey(key))
		if limit > 0 && len(keys) >= limit {
			break
		}
	}
	return keys, nil
}

func (s *imageWorkbenchAPIKeyRepoStub) snapshot() ([]APIKey, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]APIKey, 0, len(s.keys))
	for _, key := range s.keys {
		keys = append(keys, *cloneImageWorkbenchAPIKey(key))
	}
	return keys, s.createCalls
}

func cloneImageWorkbenchAPIKey(key APIKey) *APIKey {
	clone := key
	if key.GroupID != nil {
		groupID := *key.GroupID
		clone.GroupID = &groupID
	}
	return &clone
}

type imageWorkbenchGroupRepoStub struct {
	groupRepoNoop
	groups []Group
}

func (s *imageWorkbenchGroupRepoStub) GetByID(_ context.Context, id int64) (*Group, error) {
	for i := range s.groups {
		if s.groups[i].ID == id {
			group := s.groups[i]
			return &group, nil
		}
	}
	return nil, ErrGroupNotFound
}

func (s *imageWorkbenchGroupRepoStub) ListActive(context.Context) ([]Group, error) {
	return append([]Group(nil), s.groups...), nil
}

type imageWorkbenchUserSubRepoStub struct{ userSubRepoNoop }

func (imageWorkbenchUserSubRepoStub) ListActiveByUserID(context.Context, int64) ([]UserSubscription, error) {
	return nil, nil
}

func newImageWorkbenchAPIKeyService(repo *imageWorkbenchAPIKeyRepoStub, groups ...Group) *APIKeyService {
	const userID int64 = 7
	return NewAPIKeyService(
		repo,
		&mockUserRepo{getByIDUser: &User{ID: userID, Status: StatusActive}},
		&imageWorkbenchGroupRepoStub{groups: groups},
		imageWorkbenchUserSubRepoStub{},
		nil,
		nil,
		&config.Config{Default: config.DefaultConfig{APIKeyPrefix: "sk-"}},
	)
}

func availableImageWorkbenchGroup(id int64) Group {
	return Group{
		ID:                   id,
		Platform:             PlatformOpenAI,
		Status:               StatusActive,
		SubscriptionType:     SubscriptionTypeStandard,
		AllowImageGeneration: true,
	}
}

func TestGetOrCreateImageWorkbenchKeyReusesManagedKey(t *testing.T) {
	groupID := int64(12)
	existing := APIKey{
		ID:      41,
		UserID:  7,
		Key:     "sk-iwb-existing-managed-credential",
		Name:    ImageWorkbenchAPIKeyName,
		GroupID: &groupID,
		Status:  StatusActive,
	}
	repo := newImageWorkbenchAPIKeyRepoStub(existing)
	svc := newImageWorkbenchAPIKeyService(repo, availableImageWorkbenchGroup(groupID))

	key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, existing.ID, key.ID)
	_, createCalls := repo.snapshot()
	require.Zero(t, createCalls)
}

func TestGetOrCreateImageWorkbenchKeySkipsSameNamedTeamKey(t *testing.T) {
	groupID, teamID := int64(12), int64(9)
	teamKey := APIKey{
		ID:      41,
		UserID:  7,
		TeamID:  &teamID,
		Key:     teamStoredKey("team-credential"),
		Name:    ImageWorkbenchAPIKeyName,
		GroupID: &groupID,
		Status:  StatusActive,
	}
	repo := newImageWorkbenchAPIKeyRepoStub(teamKey)
	svc := newImageWorkbenchAPIKeyService(repo, availableImageWorkbenchGroup(groupID))
	managed, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.NotEqual(t, teamKey.ID, managed.ID)
	require.Nil(t, managed.TeamID)
	unchanged, err := repo.GetByID(context.Background(), teamKey.ID)
	require.NoError(t, err)
	require.Equal(t, teamKey, *unchanged)
}

func TestGetOrCreateImageWorkbenchKeyRenamesLegacyKeyBeforeCreatingManagedKey(t *testing.T) {
	groupID := int64(12)
	legacy := APIKey{
		ID:      41,
		UserID:  7,
		Key:     "sk-user-known-legacy-credential",
		Name:    ImageWorkbenchAPIKeyName,
		GroupID: &groupID,
		Status:  StatusActive,
	}
	repo := newImageWorkbenchAPIKeyRepoStub(legacy)
	svc := newImageWorkbenchAPIKeyService(repo, availableImageWorkbenchGroup(groupID))

	managed, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.NotEqual(t, legacy.ID, managed.ID)
	require.Equal(t, ImageWorkbenchAPIKeyName, managed.Name)
	require.True(t, strings.HasPrefix(managed.Key, "sk-iwb-"))

	keys, createCalls := repo.snapshot()
	require.Equal(t, 1, createCalls)
	require.Len(t, keys, 2)
	for _, key := range keys {
		if key.ID == legacy.ID {
			require.Equal(t, "image-workbench-legacy-41", key.Name)
			require.Equal(t, legacy.Key, key.Key)
		}
	}
}

func TestGetOrCreateImageWorkbenchKeyReturnsUnavailableWithoutEligibleGroup(t *testing.T) {
	repo := newImageWorkbenchAPIKeyRepoStub()
	svc := newImageWorkbenchAPIKeyService(repo, Group{
		ID:                   12,
		Platform:             PlatformAnthropic,
		Status:               StatusActive,
		SubscriptionType:     SubscriptionTypeStandard,
		AllowImageGeneration: true,
	})

	key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.Nil(t, key)
	require.ErrorIs(t, err, ErrImageWorkbenchUnavailable)
	_, createCalls := repo.snapshot()
	require.Zero(t, createCalls)
}

func TestGetOrCreateImageWorkbenchKeyConcurrentFirstUseCreatesOnce(t *testing.T) {
	repo := newImageWorkbenchAPIKeyRepoStub()
	svc := newImageWorkbenchAPIKeyService(repo, availableImageWorkbenchGroup(12))

	const callers = 32
	start := make(chan struct{})
	results := make(chan *APIKey, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
			results <- key
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	var managedID int64
	for key := range results {
		require.NotNil(t, key)
		if managedID == 0 {
			managedID = key.ID
		}
		require.Equal(t, managedID, key.ID)
	}
	keys, createCalls := repo.snapshot()
	require.Equal(t, 1, createCalls)
	require.Len(t, keys, 1)
}

func imageWorkbenchGroupWithSort(id int64, sortOrder int) Group {
	group := availableImageWorkbenchGroup(id)
	group.SortOrder = sortOrder
	return group
}

// 生产回归：sort_order 最小的分组只有官方账号（过滤器判定不合格），工作台必须改选
// 能连到 chatgpt2api 的分组，否则模型目录会一直回退到内置列表。
func TestGetOrCreateImageWorkbenchKeySkipsGroupWithoutUpstream(t *testing.T) {
	repo := newImageWorkbenchAPIKeyRepoStub()
	svc := newImageWorkbenchAPIKeyService(repo,
		imageWorkbenchGroupWithSort(2, 0),
		imageWorkbenchGroupWithSort(18, 40),
	)
	svc.SetImageWorkbenchGroupFilter(func(_ context.Context, groupID int64) bool {
		return groupID == 18
	})

	key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.NotNil(t, key.GroupID)
	require.Equal(t, int64(18), *key.GroupID)
}

func TestGetImageWorkbenchGroupIDSkipsGroupWithoutUpstream(t *testing.T) {
	repo := newImageWorkbenchAPIKeyRepoStub()
	svc := newImageWorkbenchAPIKeyService(repo,
		imageWorkbenchGroupWithSort(2, 0),
		imageWorkbenchGroupWithSort(18, 40),
	)
	svc.SetImageWorkbenchGroupFilter(func(_ context.Context, groupID int64) bool {
		return groupID == 18
	})

	groupID, err := svc.GetImageWorkbenchGroupID(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, int64(18), groupID)
}

// 生产回归：两个分组都能连到自定义上游时，已绑定在分组 18 的托管 Key 会被保留，
// 模型目录也必须读分组 18，而不是按 sort_order 选到分组 2。
func TestGetImageWorkbenchGroupIDFollowsBoundKeyGroup(t *testing.T) {
	boundGroupID := int64(18)
	existing := APIKey{
		ID:      244,
		UserID:  7,
		Key:     "sk-iwb-existing-managed-credential",
		Name:    ImageWorkbenchAPIKeyName,
		GroupID: &boundGroupID,
		Status:  StatusActive,
	}
	repo := newImageWorkbenchAPIKeyRepoStub(existing)
	svc := newImageWorkbenchAPIKeyService(repo,
		imageWorkbenchGroupWithSort(2, 0),
		imageWorkbenchGroupWithSort(18, 40),
	)
	svc.SetImageWorkbenchGroupFilter(func(context.Context, int64) bool { return true })

	groupID, err := svc.GetImageWorkbenchGroupID(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, int64(18), groupID)

	_, createCalls := repo.snapshot()
	require.Zero(t, createCalls)
}

// 已存在的托管 Key 若仍指向不合格分组，必须被改绑，否则生图依旧打到官方账号上。
func TestGetOrCreateImageWorkbenchKeyRepointsKeyFromIneligibleGroup(t *testing.T) {
	ineligibleGroupID := int64(2)
	existing := APIKey{
		ID:      41,
		UserID:  7,
		Key:     "sk-iwb-existing-managed-credential",
		Name:    ImageWorkbenchAPIKeyName,
		GroupID: &ineligibleGroupID,
		Status:  StatusActive,
	}
	repo := newImageWorkbenchAPIKeyRepoStub(existing)
	svc := newImageWorkbenchAPIKeyService(repo,
		imageWorkbenchGroupWithSort(2, 0),
		imageWorkbenchGroupWithSort(18, 40),
	)
	svc.SetImageWorkbenchGroupFilter(func(_ context.Context, groupID int64) bool {
		return groupID == 18
	})

	key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, existing.ID, key.ID)
	require.NotNil(t, key.GroupID)
	require.Equal(t, int64(18), *key.GroupID)

	keys, createCalls := repo.snapshot()
	require.Zero(t, createCalls)
	require.Len(t, keys, 1)
}

// 没有任何分组能连到上游时退回旧的 sort_order 规则，工作台不能被直接判为不可用。
func TestGetOrCreateImageWorkbenchKeyFallsBackWhenNoGroupHasUpstream(t *testing.T) {
	repo := newImageWorkbenchAPIKeyRepoStub()
	svc := newImageWorkbenchAPIKeyService(repo,
		imageWorkbenchGroupWithSort(2, 0),
		imageWorkbenchGroupWithSort(18, 40),
	)
	svc.SetImageWorkbenchGroupFilter(func(context.Context, int64) bool { return false })

	key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
	require.NoError(t, err)
	require.NotNil(t, key.GroupID)
	require.Equal(t, int64(2), *key.GroupID)
}

// Strict image-chat routing must not create or retain keys on a rejected relay.
func TestImageWorkbenchRejectsAllFilteredGroupsWhenImageChatEnabled(t *testing.T) {
	for _, existingKey := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existingKey], func(t *testing.T) {
			groupID := int64(2)
			repo := newImageWorkbenchAPIKeyRepoStub()
			if existingKey {
				repo = newImageWorkbenchAPIKeyRepoStub(APIKey{ID: 244, UserID: 7, Key: "sk-iwb-existing", Name: ImageWorkbenchAPIKeyName, GroupID: &groupID, Status: StatusActive})
			}
			svc := newImageWorkbenchAPIKeyService(repo, imageWorkbenchGroupWithSort(2, 0), imageWorkbenchGroupWithSort(18, 40))
			svc.cfg.ImageChat.Enabled = true
			svc.SetImageWorkbenchGroupFilter(func(context.Context, int64) bool { return false })
			before, _ := repo.snapshot()
			key, err := svc.GetOrCreateImageWorkbenchKey(context.Background(), 7)
			require.ErrorIs(t, err, ErrImageWorkbenchUnavailable)
			require.Nil(t, key)
			_, err = svc.GetImageWorkbenchGroupID(context.Background(), 7)
			require.ErrorIs(t, err, ErrImageWorkbenchUnavailable)
			after, creates := repo.snapshot()
			require.Zero(t, creates)
			require.Equal(t, before, after)
		})
	}
}
