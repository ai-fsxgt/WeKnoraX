package im

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// ErrChannelAlreadyBound prevents replacing an existing unified grant.
var ErrChannelAlreadyBound = errors.New("unified bot is already bound; revoke its binding first")

// ErrBindingModeConfirmationRequired prevents silently revoking bindings during a mode change.
var ErrBindingModeConfirmationRequired = errors.New("confirm revoking all bot bindings before changing binding mode")

// checkBindingTarget runs under the channel lock. A unified grant covers
// the whole bot, while a flexible grant covers only one conversation.
func checkBindingTarget(tx *gorm.DB, channel *IMChannel, request *BindingRequest) error {
	query := tx.Model(&UserBinding{}).Where("im_channel_id = ? AND revoked_at IS NULL", channel.ID)
	conflict := ErrChannelAlreadyBound
	if channel.BindingMode == BindingModeUnified {
		query = query.Where("binding_scope = ?", BindingScopeChannel)
	} else {
		query = query.Where("binding_scope = ? AND chat_type = ? AND external_user_id = ?",
			BindingScopeConversation, request.ChatType, request.ExternalUserID)
		conflict = ErrBindingIdentityInUse
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return conflict
	}
	return nil
}

func cancelBindingLinks(tx *gorm.DB, channelID string, now time.Time) error {
	return tx.Model(&BindingRequest{}).
		Where("im_channel_id = ? AND status = ?", channelID, IMBindingRequestPending).
		Updates(map[string]any{
			"status":       IMBindingRequestCancelled,
			"cancelled_at": now,
			"updated_at":   now,
		}).Error
}
