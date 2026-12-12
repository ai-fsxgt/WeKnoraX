package im

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	apprepo "github.com/Tencent/WeKnora/internal/application/repository"
	appservice "github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/database"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestConfirmBindingLinkMultiGroupUniqueness(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	previousDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(repoRoot))
	t.Cleanup(func() { require.NoError(t, os.Chdir(previousDir)) })

	dbPath := filepath.Join(t.TempDir(), "im-bindings.db")
	require.NoError(t, database.RunMigrationsWithOptions("sqlite3://unused",
		database.MigrationOptions{SQLiteDBPath: dbPath}))
	db, err := gorm.Open(sqlite.Open(dbPath+"?_foreign_keys=on"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

	require.NoError(t, db.Exec(
		"INSERT INTO tenants (id, name, business, status) VALUES (9001, 'im-workspace', 'im-test', 'active')",
	).Error)
	for _, userID := range []string{"im-user-1", "im-user-2"} {
		require.NoError(t, db.Exec(
			"INSERT INTO users (id, username, email, password_hash, is_active) VALUES (?, ?, ?, 'unused', 1)",
			userID, userID, userID+"@example.invalid",
		).Error)
		require.NoError(t, db.Exec(
			"INSERT INTO tenant_members (user_id, tenant_id, role, status) VALUES (?, 9001, 'owner', 'active')",
			userID,
		).Error)
	}
	require.NoError(t, db.Create(&IMChannel{
		ID: "im-bot", Platform: string(PlatformDingtalk), Enabled: true, AllowGroupChat: true,
	}).Error)

	userRepo := apprepo.NewUserRepository(db)
	tenantService := appservice.NewTenantService(apprepo.NewTenantRepository(db), nil)
	memberService := appservice.NewTenantMemberService(apprepo.NewTenantMemberRepository(db), nil, nil, nil)
	svc := &Service{
		db:            db,
		userService:   appservice.NewUserService(nil, userRepo, nil, tenantService, memberService, nil),
		tenantService: tenantService,
		memberService: memberService,
	}
	ctx := context.Background()
	channel, err := svc.GetChannelByID("im-bot")
	require.NoError(t, err)

	bind := func(userID string, chatType ChatType, externalID string) *UserBinding {
		t.Helper()
		token, err := svc.createBindingToken(ctx, channel, chatType, externalID, "")
		require.NoError(t, err)
		view, err := svc.PreviewBindingLink(ctx, userID, token)
		require.NoError(t, err)
		require.Equal(t, userID, view.UserID)
		require.Equal(t, chatType, view.ChatType)
		require.Equal(t, externalID, view.ExternalUserID)
		binding, err := svc.ConfirmBindingLink(ctx, userID, view.UserID, 9001, token)
		require.NoError(t, err)
		require.Equal(t, userID, binding.UserID)
		require.Equal(t, uint64(9001), binding.TenantID)
		require.Equal(t, chatType, binding.ChatType)
		require.Equal(t, externalID, binding.ExternalUserID)
		_, err = svc.ConfirmBindingLink(ctx, userID, view.UserID, 9001, token)
		require.ErrorIs(t, err, ErrBindingLinkInvalid)
		return binding
	}

	otherLink, err := svc.createBindingToken(ctx, channel, ChatTypeGroup, "group-1", "")
	require.NoError(t, err)
	view, err := svc.PreviewBindingLink(ctx, "im-user-1", otherLink)
	require.NoError(t, err)
	_, err = svc.ConfirmBindingLink(ctx, "im-user-2", view.UserID, 9001, otherLink)
	require.ErrorIs(t, err, ErrBindingAccountChanged)
	_, err = svc.PreviewBindingLink(ctx, "im-user-2", otherLink)
	require.NoError(t, err)
	group1 := bind("im-user-1", ChatTypeGroup, "group-1")
	group2 := bind("im-user-1", ChatTypeGroup, "group-2")
	direct := bind("im-user-1", ChatTypeDirect, "direct-1")
	require.NotEqual(t, group1.ID, group2.ID)
	require.NotEqual(t, group1.ID, direct.ID)

	_, err = svc.ConfirmBindingLink(ctx, "im-user-2", "im-user-2", 9001, otherLink)
	require.ErrorIs(t, err, ErrBindingLinkInvalid)
	_, err = svc.createBindingToken(ctx, channel, ChatTypeGroup, "group-1", "")
	require.ErrorIs(t, err, ErrBindingIdentityInUse)

	token, err := svc.createBindingToken(ctx, channel, ChatTypeDirect, "direct-2", "")
	require.NoError(t, err)
	binding, err := svc.ConfirmBindingLink(ctx, "im-user-1", "im-user-1", 9001, token)
	require.ErrorIs(t, err, ErrBindingUserInUse)
	require.Nil(t, binding)
	_, err = svc.PreviewBindingLink(ctx, "im-user-1", token)
	require.NoError(t, err)

	bindings, err := svc.ListUserBindings("im-user-1")
	require.NoError(t, err)
	var bindingIDs []string
	for _, binding := range bindings {
		bindingIDs = append(bindingIDs, binding.ID)
	}
	require.ElementsMatch(t, []string{group1.ID, group2.ID, direct.ID}, bindingIDs)
	otherBindings, err := svc.ListUserBindings("im-user-2")
	require.NoError(t, err)
	require.Equal(t, []UserBindingView{}, otherBindings)
}
