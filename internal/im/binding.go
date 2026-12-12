package im

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	apprepo "github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const bindingLinkTTL = 5 * time.Minute

var (
	// ErrBindingLinkInvalid means a binding link is unknown, expired or no longer pending.
	ErrBindingLinkInvalid = errors.New("invalid or expired binding link")
	// ErrBindingAccountChanged prevents confirming under a different login than the preview.
	ErrBindingAccountChanged = errors.New("binding account changed after preview")
	// ErrBindingIdentityInUse prevents one IM identity from belonging to multiple accounts.
	ErrBindingIdentityInUse = errors.New("IM identity is already bound to another account")
	// ErrBindingUserInUse prevents one account from binding multiple direct identities on the same bot.
	ErrBindingUserInUse = errors.New("account is already bound to another identity for this bot")
	// ErrBindingUnavailable means the selected bot cannot accept account bindings.
	ErrBindingUnavailable = errors.New("IM channel is unavailable for account binding")
	// ErrBindingMembershipInvalid means the user can no longer access the selected workspace.
	ErrBindingMembershipInvalid = errors.New("workspace membership is unavailable")
)

// BindingLinkView shows the target and scope before a user authorizes a workspace.
type BindingLinkView struct {
	UserID           string   `json:"user_id"`
	Platform         string   `json:"platform"`
	ChannelName      string   `json:"channel_name"`
	BindingMode      string   `json:"binding_mode"`
	ChatType         ChatType `json:"chat_type"`
	ExternalUserID   string   `json:"external_user_id"`
	ExternalUserName string   `json:"external_user_name"`
}

// UserBindingView is the authenticated user's projection of an active binding.
type UserBindingView struct {
	ID               string    `json:"id"`
	IMChannelID      string    `json:"im_channel_id"`
	Platform         string    `json:"platform"`
	ChannelName      string    `json:"channel_name"`
	ExternalUserID   string    `json:"external_user_id"`
	ExternalUserName string    `json:"external_user_name"`
	ChatType         ChatType  `json:"chat_type"`
	BindingScope     string    `json:"binding_scope"`
	TenantID         uint64    `json:"tenant_id"`
	TenantName       string    `json:"tenant_name"`
	CreatedAt        time.Time `json:"created_at"`
}

// BindableChannel is the public, credential-free projection shown to signed-in
// users on the binding page.
type BindableChannel struct {
	ID             string `json:"id"`
	Platform       string `json:"platform"`
	Name           string `json:"name"`
	AllowGroupChat bool   `json:"allow_group_chat"`
	BindingMode    string `json:"binding_mode"`
	IsBound        bool   `json:"is_bound"`
}

func hashBindingToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) validateBindingAccess(
	ctx context.Context,
	userID string,
	tenantID uint64,
) (*types.TenantMember, error) {
	if s.userService == nil || s.memberService == nil || s.tenantService == nil {
		return nil, errors.New("binding access services are unavailable")
	}
	user, err := s.userService.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, apprepo.ErrUserNotFound) {
			return nil, ErrBindingMembershipInvalid
		}
		return nil, fmt.Errorf("get binding user: %w", err)
	}
	if user == nil || !user.IsActive {
		return nil, ErrBindingMembershipInvalid
	}
	member, err := s.memberService.GetMembership(ctx, userID, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get binding membership: %w", err)
	}
	if member == nil || member.Status != types.TenantMemberStatusActive {
		return nil, ErrBindingMembershipInvalid
	}
	tenant, err := s.tenantService.GetTenantByID(ctx, tenantID)
	if err != nil {
		if errors.Is(err, apprepo.ErrTenantNotFound) {
			return nil, ErrBindingMembershipInvalid
		}
		return nil, fmt.Errorf("get binding workspace: %w", err)
	}
	if tenant == nil || !strings.EqualFold(strings.TrimSpace(tenant.Status), "active") {
		return nil, ErrBindingMembershipInvalid
	}
	return member, nil
}

func isInactiveBindingError(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrBindingMembershipInvalid)
}

func lockChannel(tx *gorm.DB, channelID string) (*IMChannel, error) {
	// SQLite has no FOR UPDATE. Acquire its write lock before reading the channel
	// so binding, revocation and mode changes cannot use a stale read snapshot.
	if tx.Name() == "sqlite" {
		if err := tx.Model(&IMChannel{}).Where("id = ?", channelID).
			UpdateColumn("updated_at", gorm.Expr("updated_at")).Error; err != nil {
			return nil, err
		}
	}
	var channel IMChannel
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND deleted_at IS NULL", channelID).
		First(&channel).Error; err != nil {
		return nil, err
	}
	return &channel, nil
}

func validateBindingChannel(channel *IMChannel, chatType ChatType) error {
	if !channel.Enabled || !SupportsPersonalBinding(channel.Platform) {
		return ErrBindingUnavailable
	}
	if chatType == ChatTypeGroup && (!channel.AllowGroupChat || !SupportsGroupChat(channel.Platform, channel.Mode)) {
		return ErrBindingUnavailable
	}
	return nil
}

// ListBindableChannels lists enabled system bot installations that have passed
// the product capability gate for account binding.
func (s *Service) ListBindableChannels() ([]BindableChannel, error) {
	platforms := []string{
		string(PlatformWeCom), string(PlatformFeishu), string(PlatformLark),
		string(PlatformSlack), string(PlatformTelegram), string(PlatformDingtalk),
	}
	var channels []IMChannel
	if err := s.db.Where("enabled = ? AND platform IN ? AND deleted_at IS NULL", true, platforms).
		Order("platform ASC, name ASC, created_at ASC").Find(&channels).Error; err != nil {
		return nil, err
	}
	result := make([]BindableChannel, 0, len(channels))
	var boundChannelIDs []string
	if err := s.db.Model(&UserBinding{}).
		Where("binding_scope = ? AND revoked_at IS NULL", BindingScopeChannel).
		Pluck("im_channel_id", &boundChannelIDs).Error; err != nil {
		return nil, err
	}
	boundChannels := make(map[string]bool, len(boundChannelIDs))
	for _, id := range boundChannelIDs {
		boundChannels[id] = true
	}
	for _, channel := range channels {
		result = append(result, BindableChannel{
			ID:             channel.ID,
			Platform:       channel.Platform,
			Name:           channel.Name,
			AllowGroupChat: channel.AllowGroupChat,
			BindingMode:    channel.BindingMode,
			IsBound:        boundChannels[channel.ID],
		})
	}
	return result, nil
}

// createBindingToken is only called with an identity from a verified IM event.
// The channel lock serializes issuance with confirmation and bot configuration changes.
func (s *Service) createBindingToken(
	ctx context.Context, channel *IMChannel, chatType ChatType, externalID, externalName string,
) (string, error) {
	token := rand.Text()
	request := &BindingRequest{
		TokenHash:        hashBindingToken(token),
		IMChannelID:      channel.ID,
		ChatType:         chatType,
		ExternalUserID:   externalID,
		ExternalUserName: externalName,
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		locked, err := lockChannel(tx, channel.ID)
		if err != nil {
			return err
		}
		if !sameChannelRuntimeConfig(channel, locked) {
			return ErrBindingUnavailable
		}
		if err := validateBindingChannel(locked, chatType); err != nil {
			return err
		}
		// A different request may have completed since HandleMessage looked up the binding.
		if err := checkBindingTarget(tx, locked, request); err != nil {
			return err
		}
		request.ExpiresAt = time.Now().UTC().Add(bindingLinkTTL)
		return tx.Create(request).Error
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func pendingBindingRequest(db *gorm.DB, token string) (*BindingRequest, error) {
	var request BindingRequest
	err := db.Where("token_hash = ? AND status = ? AND expires_at > ?",
		hashBindingToken(token), IMBindingRequestPending, time.Now().UTC()).First(&request).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBindingLinkInvalid
	}
	return &request, err
}

// PreviewBindingLink reads the target without claiming it, including when the page is reloaded.
func (s *Service) PreviewBindingLink(ctx context.Context, userID, token string) (*BindingLinkView, error) {
	request, err := pendingBindingRequest(s.db.WithContext(ctx), token)
	if err != nil {
		return nil, err
	}
	channel, err := s.GetChannelByID(request.IMChannelID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBindingUnavailable
	}
	if err != nil {
		return nil, err
	}
	if err := validateBindingChannel(channel, request.ChatType); err != nil {
		return nil, err
	}
	return &BindingLinkView{
		UserID:           userID,
		Platform:         channel.Platform,
		ChannelName:      channel.Name,
		BindingMode:      channel.BindingMode,
		ChatType:         request.ChatType,
		ExternalUserID:   request.ExternalUserID,
		ExternalUserName: request.ExternalUserName,
	}, nil
}

// ConfirmBindingLink binds the IM identity from the link to the signed-in user's workspace.
func (s *Service) ConfirmBindingLink(
	ctx context.Context, userID, expectedUserID string, tenantID uint64, token string,
) (*UserBinding, error) {
	if userID != expectedUserID {
		return nil, ErrBindingAccountChanged
	}
	db := s.db.WithContext(ctx)
	request, err := pendingBindingRequest(db, token)
	if err != nil {
		return nil, err
	}
	if _, err := s.validateBindingAccess(ctx, userID, tenantID); err != nil {
		return nil, err
	}
	binding := &UserBinding{
		IMChannelID:      request.IMChannelID,
		ChatType:         request.ChatType,
		ExternalUserID:   request.ExternalUserID,
		ExternalUserName: request.ExternalUserName,
		UserID:           userID,
		TenantID:         tenantID,
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		channel, err := lockChannel(tx, request.IMChannelID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBindingUnavailable
		}
		if err != nil {
			return err
		}
		if err := validateBindingChannel(channel, request.ChatType); err != nil {
			return err
		}
		if err := checkBindingTarget(tx, channel, request); err != nil {
			return err
		}
		if channel.BindingMode == BindingModeUnified {
			binding.BindingScope = BindingScopeChannel
		} else if request.ChatType == ChatTypeDirect {
			var count int64
			if err := tx.Model(&UserBinding{}).
				Where("im_channel_id = ? AND user_id = ? AND revoked_at IS NULL", channel.ID, userID).
				Where("chat_type = ? AND binding_scope = ?", ChatTypeDirect, BindingScopeConversation).
				Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return ErrBindingUserInUse
			}
		}
		if err := tx.Create(binding).Error; err != nil {
			return err
		}

		// Recheck after the channel lock. A lost race or expiry rolls back the grant as well.
		now := time.Now().UTC()
		result := tx.Model(&BindingRequest{}).
			Where("id = ? AND status = ? AND expires_at > ?", request.ID, IMBindingRequestPending, now).
			Updates(map[string]any{
				"status": IMBindingRequestConsumed, "consumed_at": now, "binding_id": binding.ID,
				"user_id": userID, "tenant_id": tenantID,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrBindingLinkInvalid
		}
		// All outstanding links for the same grant must stay invalid after revocation.
		links := tx
		if binding.BindingScope == BindingScopeConversation {
			links = tx.Where("chat_type = ? AND external_user_id = ?", binding.ChatType, binding.ExternalUserID)
		}
		return cancelBindingLinks(links, channel.ID, now)
	})
	if err != nil {
		return nil, err
	}
	return binding, nil
}

func revokeBindingInTx(tx *gorm.DB, binding *UserBinding, now time.Time) error {
	updates := map[string]any{
		"status": IMBindingStatusRevoked, "revoked_at": now, "updated_at": now,
	}
	if err := tx.Model(&UserBinding{}).Where("id = ? AND revoked_at IS NULL", binding.ID).
		Updates(updates).Error; err != nil {
		return err
	}
	return tx.Model(&ChannelSession{}).Where("binding_id = ? AND deleted_at IS NULL", binding.ID).
		Update("deleted_at", now).Error
}

func revokeChannelBindingsInTx(tx *gorm.DB, channelID string, now time.Time) ([]string, error) {
	var bindingIDs []string
	if err := tx.Model(&UserBinding{}).
		Where("im_channel_id = ? AND revoked_at IS NULL", channelID).
		Pluck("id", &bindingIDs).Error; err != nil {
		return nil, err
	}
	if len(bindingIDs) == 0 {
		return nil, nil
	}
	updates := map[string]any{
		"status": IMBindingStatusRevoked, "revoked_at": now, "updated_at": now,
	}
	if err := tx.Model(&UserBinding{}).
		Where("id IN ?", bindingIDs).
		Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&ChannelSession{}).
		Where("binding_id IN ? AND deleted_at IS NULL", bindingIDs).
		Update("deleted_at", now).Error; err != nil {
		return nil, err
	}
	return bindingIDs, nil
}

// ListUserBindings returns active bindings owned by one web user.
func (s *Service) ListUserBindings(userID string) ([]UserBindingView, error) {
	rows := make([]UserBindingView, 0)
	err := s.db.Table("im_user_bindings AS b").
		Select(`b.id, b.im_channel_id, c.platform, c.name AS channel_name,
                b.external_user_id, b.external_user_name, b.chat_type, b.binding_scope, b.tenant_id,
                t.name AS tenant_name, b.created_at`).
		Joins("JOIN im_channels AS c ON c.id = b.im_channel_id").
		Joins("JOIN tenants AS t ON t.id = b.tenant_id").
		Where("b.user_id = ? AND b.revoked_at IS NULL AND c.deleted_at IS NULL", userID).
		Order("b.created_at DESC").Scan(&rows).Error
	return rows, err
}

// RevokeUserBinding revokes only a binding owned by the authenticated user.
func (s *Service) RevokeUserBinding(userID, bindingID string) error {
	now := time.Now().UTC()
	var owned UserBinding
	if err := s.db.Where("id = ? AND user_id = ? AND revoked_at IS NULL", bindingID, userID).
		First(&owned).Error; err != nil {
		return err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockChannel(tx, owned.IMChannelID); err != nil {
			return err
		}
		var binding UserBinding
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ? AND revoked_at IS NULL", bindingID, userID).
			First(&binding).Error; err != nil {
			return err
		}
		return revokeBindingInTx(tx, &binding, now)
	})
	if err == nil {
		s.cancelBindingRequests(bindingID)
	}
	return err
}

// ResolveActiveBinding loads and validates the current live authority for an
// incoming verified platform identity.
func (s *Service) ResolveActiveBinding(
	ctx context.Context,
	channelID string,
	chatType ChatType,
	externalUserID string,
) (*UserBinding, *types.TenantMember, error) {
	var binding UserBinding
	if err := s.db.WithContext(ctx).Table("im_user_bindings AS b").Select("b.*").
		Joins("JOIN im_channels AS c ON c.id = b.im_channel_id").Where(
		`b.im_channel_id = ? AND b.status = ? AND b.revoked_at IS NULL
		 AND c.enabled = ? AND c.deleted_at IS NULL AND (? != ? OR c.allow_group_chat = ?)
		 AND ((c.binding_mode = ? AND b.binding_scope = ?)
		 OR (c.binding_mode = ? AND b.binding_scope = ? AND b.chat_type = ? AND b.external_user_id = ?))`,
		channelID, IMBindingStatusActive, true, chatType, ChatTypeGroup, true,
		BindingModeUnified, BindingScopeChannel,
		BindingModeFlexible, BindingScopeConversation, chatType, externalUserID,
	).First(&binding).Error; err != nil {
		return nil, nil, err
	}
	member, err := s.validateBindingAccess(ctx, binding.UserID, binding.TenantID)
	if err != nil {
		return nil, nil, err
	}
	return &binding, member, nil
}

// ValidateActiveBinding reloads a binding and its live account/workspace
// authority. Workers call it before work and before delivery so revocation or
// membership changes take effect without waiting for a new IM message.
func (s *Service) ValidateActiveBinding(
	ctx context.Context,
	bindingID string,
) (*UserBinding, *types.TenantMember, error) {
	var binding UserBinding
	if err := s.db.WithContext(ctx).Table("im_user_bindings AS b").
		Joins("JOIN im_channels AS c ON c.id = b.im_channel_id").
		Where(
			`b.id = ? AND b.status = ? AND b.revoked_at IS NULL
				AND c.enabled = ? AND c.deleted_at IS NULL
				AND ((b.binding_scope = ? AND c.binding_mode = ?)
				OR (b.binding_scope = ? AND c.binding_mode = ? AND (b.chat_type != ? OR c.allow_group_chat = ?)))`,
			bindingID, IMBindingStatusActive, true, BindingScopeChannel, BindingModeUnified,
			BindingScopeConversation, BindingModeFlexible, ChatTypeGroup, true,
		).Select("b.*").Scan(&binding).Error; err != nil {
		return nil, nil, err
	}
	if binding.ID == "" {
		return nil, nil, gorm.ErrRecordNotFound
	}
	member, err := s.validateBindingAccess(ctx, binding.UserID, binding.TenantID)
	if err != nil {
		return nil, nil, err
	}
	return &binding, member, nil
}
