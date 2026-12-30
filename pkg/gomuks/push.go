// gomuks - A Matrix client written in Go.
// Copyright (C) 2025 Tulir Asokan
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

//go:build !js

package gomuks

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/rs/zerolog"
	"go.mau.fi/util/jsontime"
	"go.mau.fi/util/ptr"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
)

type PushNotification struct {
	Timestamp       jsontime.UnixMilli     `json:"timestamp"`
	Dismiss         []PushDismiss          `json:"dismiss,omitempty"`
	OrigMessages    []*PushNewMessage      `json:"-"`
	RawMessages     []json.RawMessage      `json:"messages,omitempty"`
	ImageAuth       jsoncmd.ImageAuthToken `json:"image_auth,omitempty"`
	ImageAuthExpiry *jsontime.UnixMilli    `json:"image_auth_expiry,omitempty"`

	UnreadCount  *int `json:"unread_count,omitzero"`
	HasImportant bool `json:"-"`

	// When the call that the push rings for expires. Only set for pushes containing a single ringing call.
	RingsUntil time.Time `json:"-"`
}

type PushDismiss struct {
	RoomID id.RoomID `json:"room_id"`
}

var pushClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		ResponseHeaderTimeout: 10 * time.Second,
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          5,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	},
	Timeout: 60 * time.Second,
}

var DisablePush = false

func (gmx *Gomuks) isStaleCallInvite(ctx context.Context, msg *PushNewMessage) bool {
	if !msg.shouldRing() {
		return false
	}
	rtc, err := gmx.Client.GetRoomRTC(ctx, msg.RoomID)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Stringer("event_id", msg.EventID).Msg("Failed to check if call invite is stale")
		return false
	}
	return rtc == nil || rtc.Invite == nil || rtc.Invite.EventID != msg.EventID || !rtc.Invite.Rings
}

func (gmx *Gomuks) SendPushNotifications(sync *jsoncmd.SyncComplete) {
	var ctx context.Context
	var push PushNotification
	var calls []*PushNotification
	for _, room := range sync.Rooms {
		if room.DismissNotifications && len(push.Dismiss) < 10 {
			push.Dismiss = append(push.Dismiss, PushDismiss{RoomID: room.Meta.ID})
		}
		if room.DismissNotifications && gmx.DesktopKey != "" {
			emitDesktopDismiss(room.Meta.ID)
		}
		for _, notif := range room.Notifications {
			if ctx == nil {
				ctx = gmx.Log.With().
					Str("action", "send push notification").
					Logger().WithContext(context.Background())
			}
			msg := gmx.formatPushNotificationMessage(ctx, notif)
			if msg == nil || gmx.isStaleCallInvite(ctx, msg) {
				continue
			}
			if gmx.DesktopKey != "" {
				emitDesktopPush(gmx.toDesktopNotification(ctx, *msg))
			}
			msgJSON, err := json.Marshal(msg)
			if err != nil {
				zerolog.Ctx(ctx).Err(err).
					Int64("event_rowid", int64(notif.RowID)).
					Stringer("event_id", notif.Event.ID).
					Msg("Failed to marshal push notification")
				continue
			} else if len(msgJSON) > 1500 {
				// This should not happen as long as formatPushNotificationMessage doesn't return too long messages
				zerolog.Ctx(ctx).Error().
					Int64("event_rowid", int64(notif.RowID)).
					Stringer("event_id", notif.Event.ID).
					Msg("Push notification too long")
				continue
			}
			if msg.shouldRing() {
				calls = append(calls, &PushNotification{
					RawMessages:  []json.RawMessage{msgJSON},
					HasImportant: true,
					RingsUntil:   msg.Call.ExpiresAt.Time,
				})
				continue
			}
			push.RawMessages = append(push.RawMessages, msgJSON)
			push.OrigMessages = append(push.OrigMessages, msg)
		}
	}
	hasNonCalls := len(push.Dismiss) > 0 || len(push.RawMessages) > 0
	if !hasNonCalls && len(calls) == 0 {
		return
	}
	if ctx == nil {
		ctx = gmx.Log.With().
			Str("action", "send push notification").
			Logger().WithContext(context.Background())
	}
	pushRegs, err := gmx.Client.DB.PushRegistration.GetAll(ctx)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to get push registrations")
		return
	}
	push.Timestamp = jsontime.UnixMilliNow()
	if len(push.RawMessages) > 0 || len(calls) > 0 {
		exp := time.Now().Add(24 * time.Hour)
		push.ImageAuth = gmx.generateImageToken(24 * time.Hour)
		push.ImageAuthExpiry = ptr.Ptr(jsontime.UM(exp))
	}
	var apnsRegs, otherRegs []*database.PushRegistration
	for _, reg := range pushRegs {
		if reg.Type == database.PushTypeAPNs {
			apnsRegs = append(apnsRegs, reg)
		} else {
			otherRegs = append(otherRegs, reg)
		}
	}
	apnsPush := push
	if len(apnsRegs) > 0 {
		unreadCount, err := gmx.Client.DB.Room.GetTotalUnreadNotifications(ctx)
		if err != nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to get unread count for push notification")
		} else {
			apnsPush.UnreadCount = &unreadCount
		}
	}
	for _, call := range calls {
		call.Timestamp = push.Timestamp
		call.ImageAuth = push.ImageAuth
		call.ImageAuthExpiry = push.ImageAuthExpiry
		gmx.SendPushNotification(ctx, otherRegs, call)
		call.UnreadCount = apnsPush.UnreadCount
		gmx.SendPushNotification(ctx, apnsRegs, call)
	}
	if !hasNonCalls {
		return
	}
	if len(otherRegs) > 0 {
		for notif := range push.Split(len(push.RawMessages)) {
			gmx.SendPushNotification(ctx, otherRegs, notif)
		}
	}
	if len(apnsRegs) > 0 {
		// iOS apps can only turn each push into a single visible notification.
		for notif := range apnsPush.Split(1) {
			gmx.SendPushNotification(ctx, apnsRegs, notif)
		}
	}
}

func emitDesktopPush(notif PushNewMessage) {
	data, _ := json.Marshal(map[string]any{"desktop_notification": &notif})
	fmt.Printf("%s\n", data)
}

func emitDesktopDismiss(roomID id.RoomID) {
	data, _ := json.Marshal(map[string]any{"dismiss_notification": roomID})
	fmt.Printf("%s\n", data)
}

func (pn *PushNotification) slice(start, end int) *PushNotification {
	return &PushNotification{
		Timestamp:       pn.Timestamp,
		Dismiss:         pn.Dismiss,
		RawMessages:     pn.RawMessages[start:end],
		ImageAuth:       pn.ImageAuth,
		ImageAuthExpiry: pn.ImageAuthExpiry,
		UnreadCount:     pn.UnreadCount,
		HasImportant: slices.ContainsFunc(pn.OrigMessages[start:end], func(msg *PushNewMessage) bool {
			return msg.Sound
		}),
	}
}

func (pn *PushNotification) Split(maxMessages int) iter.Seq[*PushNotification] {
	const maxSize = 2000
	return func(yield func(*PushNotification) bool) {
		currentSize := 0
		offset := 0
		for i, msg := range pn.RawMessages {
			if len(msg) >= maxSize {
				// This is already checked in SendPushNotifications, so this should never happen
				panic("push notification message too long")
			}
			if currentSize+len(msg) > maxSize || i-offset >= maxMessages {
				if !yield(pn.slice(offset, i)) {
					return
				}
				offset = i
				currentSize = 0
			}
			currentSize += len(msg)
		}
		yield(pn.slice(offset, len(pn.RawMessages)))
	}
}

func (gmx *Gomuks) SendPushNotification(ctx context.Context, pushRegs []*database.PushRegistration, notif *PushNotification) {
	log := zerolog.Ctx(ctx).With().
		Bool("important", notif.HasImportant).
		Int("message_count", len(notif.RawMessages)).
		Int("dismiss_count", len(notif.Dismiss)).
		Logger()
	ctx = log.WithContext(ctx)
	rawPayload, err := json.Marshal(notif)
	if err != nil {
		log.Err(err).Msg("Failed to marshal push notification")
		return
	} else if base64.StdEncoding.EncodedLen(len(rawPayload)) >= 3800 {
		log.Error().Msg("Generated push payload too long")
		return
	}
	for _, reg := range pushRegs {
		devicePayload := rawPayload
		encrypted := false
		if reg.Encryption.Key != nil {
			var err error
			devicePayload, err = encryptPush(rawPayload, reg.Encryption.Key)
			if err != nil {
				log.Err(err).Str("device_id", reg.DeviceID).Msg("Failed to encrypt push payload")
				continue
			}
			encrypted = true
		}
		var shouldDelete bool
		switch reg.Type {
		case database.PushTypeFCM:
			if !encrypted {
				log.Warn().
					Str("device_id", reg.DeviceID).
					Msg("FCM push registration doesn't have encryption key")
				continue
			}
			var token WrappedFCMToken
			if len(reg.Data) > 0 && reg.Data[0] == '"' {
				token.Gateway = strings.TrimPrefix(gmx.Config.Push.FCMGateway, "https://")
				err = json.Unmarshal(reg.Data, &token.Token)
			} else {
				err = json.Unmarshal(reg.Data, &token)
			}
			if err != nil {
				log.Err(err).Str("device_id", reg.DeviceID).Msg("Failed to unmarshal FCM token")
				continue
			}
			shouldDelete = gmx.SendFCMPush(ctx, token, devicePayload, notif)
		case database.PushTypeAPNs:
			if !encrypted {
				log.Warn().
					Str("device_id", reg.DeviceID).
					Msg("APNs push registration doesn't have encryption key")
				continue
			}
			var token WrappedAPNsToken
			err = json.Unmarshal(reg.Data, &token)
			if err != nil {
				log.Err(err).Str("device_id", reg.DeviceID).Msg("Failed to unmarshal APNs token")
				continue
			}
			if !notif.RingsUntil.IsZero() && token.VoIPToken != "" {
				voipTokenInvalid := gmx.SendAPNsVoIPPush(ctx, token, devicePayload, notif)
				if !voipTokenInvalid {
					continue
				}
				log.Debug().Str("device_id", reg.DeviceID).Msg("Removing VoIP push token as gateway returned 404")
				err = gmx.Client.DB.PushRegistration.RemoveVoIPToken(ctx, reg.DeviceID, token.VoIPToken)
				if err != nil {
					log.Err(err).Msg("Failed to remove VoIP push token")
				}
			}
			shouldDelete = gmx.SendAPNsPush(ctx, token, devicePayload, notif)
		case database.PushTypeWeb:
			var sub webpush.Subscription
			err = json.Unmarshal(reg.Data, &sub)
			if err != nil {
				log.Err(err).Str("device_id", reg.DeviceID).Msg("Failed to unmarshal web push subscription")
				continue
			}
			shouldDelete = gmx.SendWebPush(ctx, &sub, devicePayload, notif.HasImportant)
		}
		if shouldDelete {
			log.Debug().Str("device_id", reg.DeviceID).Msg("Expiring push registration as gateway returned 404")
			reg.Expiration = jsontime.UnixNow()
			err = gmx.Client.DB.PushRegistration.Put(ctx, reg)
			if err != nil {
				log.Err(err).Msg("Failed to mark push registration as expired")
			}
		}
	}
}

func encryptPush(payload, key []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes long")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM cipher: %w", err)
	}
	iv := random.Bytes(12)
	encrypted := make([]byte, 12, 12+len(payload))
	copy(encrypted, iv)
	return gcm.Seal(encrypted, iv, payload, nil), nil
}

type PushRequest struct {
	Token        string        `json:"token"`
	Owner        string        `json:"owner"`
	Payload      []byte        `json:"payload"`
	HighPriority bool          `json:"high_priority"`
	AppID        string        `json:"app_id,omitempty"`
	Background   bool          `json:"background,omitzero"`
	Sandbox      bool          `json:"sandbox,omitzero"`
	VoIP         bool          `json:"voip,omitzero"`
	Expiration   jsontime.Unix `json:"expiration,omitzero"`
}

func (gmx *Gomuks) SendFCMPush(ctx context.Context, token WrappedFCMToken, payload []byte, notif *PushNotification) (shouldDelete bool) {
	return gmx.sendToPushGateway(ctx, token.Gateway, "/_gomuks/push/fcm", &PushRequest{
		Token:        token.Token,
		Payload:      payload,
		HighPriority: notif.HasImportant,
		AppID:        token.AppID,
		Expiration:   jsontime.U(notif.RingsUntil),
	})
}

func (gmx *Gomuks) SendAPNsPush(ctx context.Context, token WrappedAPNsToken, payload []byte, notif *PushNotification) (shouldDelete bool) {
	return gmx.sendToPushGateway(ctx, token.Gateway, "/_gomuks/push/apns", &PushRequest{
		Token:        token.Token,
		Payload:      payload,
		HighPriority: notif.HasImportant,
		AppID:        token.AppID,
		Background:   len(notif.RawMessages) == 0,
		Sandbox:      token.Sandbox,
		Expiration:   jsontime.U(notif.RingsUntil),
	})
}

// SendAPNsVoIPPush sends a call through PushKit. iOS requires apps to report an incoming call for every VoIP push,
// so this must not be used for anything other than ringing.
func (gmx *Gomuks) SendAPNsVoIPPush(ctx context.Context, token WrappedAPNsToken, payload []byte, notif *PushNotification) (tokenInvalid bool) {
	return gmx.sendToPushGateway(ctx, token.Gateway, "/_gomuks/push/apns", &PushRequest{
		Token:        token.VoIPToken,
		Payload:      payload,
		HighPriority: true,
		AppID:        token.AppID,
		Sandbox:      token.Sandbox,
		VoIP:         true,
		Expiration:   jsontime.U(notif.RingsUntil),
	})
}

func (gmx *Gomuks) sendToPushGateway(ctx context.Context, gateway, path string, pushReq *PushRequest) (shouldDelete bool) {
	// User ID is sent for debugging purposes and logged in the push gateway, but not sent to Google or Apple
	pushReq.Owner = gmx.Client.Account.UserID.String()
	wrappedPayload, _ := json.Marshal(pushReq)
	u := &url.URL{
		Scheme: "https",
		Host:   gateway,
		Path:   path,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(wrappedPayload))
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to create push request")
		return
	}
	resp, err := pushClient.Do(req)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Str("push_token", pushReq.Token).Msg("Failed to send push request")
	} else if resp.StatusCode != http.StatusOK {
		zerolog.Ctx(ctx).Error().
			Int("status", resp.StatusCode).
			Str("push_token", pushReq.Token).
			Msg("Non-200 status while sending push request")
		shouldDelete = resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone
	} else {
		pushID, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		zerolog.Ctx(ctx).Debug().
			Int("status", resp.StatusCode).
			Str("push_token", pushReq.Token).
			Bytes("push_id", pushID).
			Msg("Sent push request")
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	return
}

type WrappedFCMToken struct {
	Token   string `json:"token"`
	Gateway string `json:"gateway,omitempty"`
	AppID   string `json:"app_id,omitempty"`
}

type WrappedAPNsToken struct {
	Token     string `json:"token"`
	VoIPToken string `json:"voip_token,omitempty"`
	Gateway   string `json:"gateway"`
	AppID     string `json:"app_id"`
	Sandbox   bool   `json:"sandbox,omitzero"`
}

func (gmx *Gomuks) SendWebPush(ctx context.Context, sub *webpush.Subscription, payload []byte, important bool) (shouldDelete bool) {
	if !important {
		// Dismissing notifications isn't supported currently
		return
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, sub, &webpush.Options{
		HTTPClient:      pushClient,
		Subscriber:      "https://gomuks.app",
		Topic:           "", // TODO use topics for collapsing pending notifications on read receipt?
		VAPIDPublicKey:  gmx.Config.Push.VAPIDPublicKey,
		VAPIDPrivateKey: gmx.Config.Push.VAPIDPrivateKey,
	})
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Str("endpoint", sub.Endpoint).Msg("Failed to send push request")
	} else if resp.StatusCode != http.StatusOK {
		zerolog.Ctx(ctx).Error().
			Int("status", resp.StatusCode).
			Str("endpoint", sub.Endpoint).
			Msg("Non-200 status while sending push request")
		shouldDelete = resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone
	} else {
		zerolog.Ctx(ctx).Trace().
			Int("status", resp.StatusCode).
			Str("endpoint", sub.Endpoint).
			Msg("Sent push request")
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	return
}
