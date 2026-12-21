package fakes

import (
	"context"
	"fmt"
	"sync"

	authv1 "atunse-contracts/atunse/auth/v1"
	authv1connect "atunse-contracts/atunse/auth/v1/authv1connect"
	notificationv1 "atunse-contracts/atunse/notification/v1"
	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
)

var _ authv1connect.NotificationPreferencesServiceHandler = (*NotificationPreferencesFake)(nil)

const notificationPreferencesScope = "auth.notification-preferences:read"
const notificationServiceIdentity = "urn:atunse:service:notification"

type NotificationPreferencesFake struct {
	mu       sync.RWMutex
	byUserID map[string]*notificationv1.NotificationPreferences
}

func NewNotificationPreferencesFake() *NotificationPreferencesFake {
	return &NotificationPreferencesFake{
		byUserID: make(map[string]*notificationv1.NotificationPreferences),
	}
}

func (f *NotificationPreferencesFake) SetPreferences(
	userID string,
	preferences *notificationv1.NotificationPreferences,
) error {
	if userID == "" || preferences == nil {
		return fmt.Errorf("user ID and preferences are required")
	}
	if err := validateNotificationPreferences(preferences); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byUserID[userID] = proto.Clone(preferences).(*notificationv1.NotificationPreferences)
	return nil
}

func (f *NotificationPreferencesFake) GetNotificationPreferences(
	ctx context.Context,
	request *authv1.GetNotificationPreferencesRequest,
) (*authv1.GetNotificationPreferencesResponse, error) {
	claims, err := requireServiceScope(ctx, notificationPreferencesScope)
	if err != nil {
		return nil, err
	}
	if claims.GetSubjectId() != notificationServiceIdentity {
		return nil, newError(connect.CodePermissionDenied, fmt.Errorf("caller is not the Notification service"))
	}
	userID := request.GetUserId().GetValue()
	if err := required(userID, "user_id"); err != nil {
		return nil, err
	}

	f.mu.RLock()
	preferences := f.byUserID[userID]
	if preferences != nil {
		preferences = proto.Clone(preferences).(*notificationv1.NotificationPreferences)
	}
	f.mu.RUnlock()
	if preferences == nil {
		preferences = defaultNotificationPreferences()
	}
	return &authv1.GetNotificationPreferencesResponse{Preferences: preferences}, nil
}

func validateNotificationPreferences(preferences *notificationv1.NotificationPreferences) error {
	if len(preferences.GetPreferences()) != 6 {
		return fmt.Errorf("exactly six notification preferences are required")
	}
	seen := make(map[notificationv1.NotificationType]struct{}, len(preferences.GetPreferences()))
	for _, preference := range preferences.GetPreferences() {
		if preference == nil || preference.GetChannels() == nil {
			return fmt.Errorf("each notification preference requires channel settings")
		}
		if !isSupportedNotificationType(preference.GetType()) {
			return fmt.Errorf("unsupported notification type")
		}
		if _, exists := seen[preference.GetType()]; exists {
			return fmt.Errorf("notification types must be unique")
		}
		seen[preference.GetType()] = struct{}{}
	}
	return nil
}

func isSupportedNotificationType(value notificationv1.NotificationType) bool {
	return value >= notificationv1.NotificationType_NOTIFICATION_TYPE_APPROVAL_REQUIRED &&
		value <= notificationv1.NotificationType_NOTIFICATION_TYPE_LOW_BALANCE
}

func defaultNotificationPreferences() *notificationv1.NotificationPreferences {
	preferences := &notificationv1.NotificationPreferences{
		Preferences: make([]*notificationv1.NotificationPreference, 0, 6),
	}
	for notificationType := notificationv1.NotificationType_NOTIFICATION_TYPE_APPROVAL_REQUIRED; notificationType <= notificationv1.NotificationType_NOTIFICATION_TYPE_LOW_BALANCE; notificationType++ {
		preferences.Preferences = append(preferences.Preferences, &notificationv1.NotificationPreference{
			Type: notificationType,
			Channels: &notificationv1.NotificationChannelPreferences{
				Email: true,
				InApp: true,
			},
		})
	}
	return preferences
}
