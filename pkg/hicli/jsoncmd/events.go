// Copyright (c) 2024 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package jsoncmd

import (
	"encoding/json"
	"fmt"

	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/database"
)

func EventTypeName(evt any) Name {
	switch evt.(type) {
	case *SyncComplete:
		return EventSyncComplete
	case *SyncStatus:
		return EventSyncStatus
	case *EventsDecrypted:
		return EventEventsDecrypted
	case *Typing:
		return EventTyping
	case *RTCKey:
		return EventRTCKey
	case *SendComplete:
		return EventSendComplete
	case *ClientState:
		return EventClientState
	case *InitComplete:
		return EventInitComplete
	default:
		panic(fmt.Errorf("unknown event type %T", evt))
	}
}

type SyncRoom struct {
	// Metadata about the room. The frontend should replace the entire cached object rather than merging.
	Meta *database.Room `json:"meta,omitempty"`
	// New timeline events to append to the existing list
	// (except if `reset` is set, in which case this replaces the existing list).
	Timeline []database.TimelineRowTuple `json:"timeline,omitempty"`
	// If true, the frontend should discard the existing timeline cache for this room.
	Reset bool `json:"reset,omitempty"`
	// New state events. This nested map should be deeply merged into the existing state map.
	State map[event.Type]map[string]database.EventRowID `json:"state,omitempty"`
	// New room account data events. Like global account data, only changes are listed,
	// but the entire content of changed events should be replaced.
	AccountData map[event.Type]*database.AccountData `json:"account_data,omitempty"`
	// Events that the frontend needs to handle this sync. This may include old events, as well as
	// events the frontend already has. The `timeline` and `state` fields are the ones that decide
	// where the events are actually used.
	Events []*database.Event `json:"events,omitempty"`
	// New read receipts. The frontend should only keep the latest receipt per user.
	Receipts map[id.EventID][]*database.Receipt `json:"receipts,omitempty"`
	// New MSC4354 sticky events that aren't included in timeline.
	Sticky []database.EventRowID `json:"sticky,omitempty"`
	// The room's call, if it changed.
	RTC *RoomRTC `json:"rtc,omitempty"`

	DismissNotifications bool                `json:"dismiss_notifications,omitempty"`
	Notifications        []*SyncNotification `json:"notifications,omitempty"`
}

type SyncNotification = database.SyncNotification

type SyncToDevice struct {
	Sender    id.UserID       `json:"sender"`
	Type      event.Type      `json:"type"`
	Content   json.RawMessage `json:"content"`
	Encrypted bool            `json:"encrypted"`
}

type SyncComplete struct {
	// The `since` token sent to the server in the /sync request.
	// This is only for debugging, the frontend doesn't need to care about it.
	Since *string `json:"since,omitempty"`
	// Server timestamp which can be used for catchup syncs after a longer disconnect
	// that doesn't allow stream resumption.
	ServerTimestamp int64 `json:"server_timestamp,omitempty"`
	// Catchup is set to true when the previous server timestamp was used for a catchup sync.
	Catchup bool `json:"catchup,omitempty"`
	// If true, the frontend should throw away all state it has before applying this sync.
	// This is used on the first payload after connecting if resuming wasn't used or didn't succeed.
	ClearState bool `json:"clear_state,omitempty"`
	// New global account data events. Only changed events are listed here, but the entire content
	// of each changed event should be replaced.
	AccountData map[event.Type]*database.AccountData `json:"account_data,omitempty"`
	// List of rooms that the user is participating in that have new data available.
	Rooms map[id.RoomID]*SyncRoom `json:"rooms,omitempty"`
	// List of rooms that the user has left. The frontend should delete all state associated with these rooms.
	LeftRooms []id.RoomID `json:"left_rooms,omitempty"`
	// List of new rooms that the user has been invited to.
	InvitedRooms []*database.InvitedRoom `json:"invited_rooms,omitempty"`
	// List of spaces and their edges. When an edge in a space changes, all edges in that space are resent,
	// so the frontend should replace the entire list for that space.
	SpaceEdges map[id.RoomID][]*database.SpaceEdge `json:"space_edges,omitempty"`
	// List of room IDs that should be considered as top-level spaces.
	// The frontend should replace the entire list if this field is set.
	TopLevelSpaces []id.RoomID `json:"top_level_spaces,omitempty"`

	// New to-device events. This is only used for widgets and only emitted
	// if opted in with the send_to_device command.
	ToDevice []*SyncToDevice `json:"to_device,omitempty"`
}

func (c *SyncComplete) Notifications(yield func(*SyncNotification) bool) {
	for _, room := range c.Rooms {
		for _, notif := range room.Notifications {
			if !yield(notif) {
				return
			}
		}
	}
}

func (c *SyncComplete) IsEmpty() bool {
	return len(c.Rooms) == 0 && len(c.LeftRooms) == 0 && len(c.InvitedRooms) == 0 && len(c.AccountData) == 0 && len(c.ToDevice) == 0
}

type SyncStatusType string

const (
	SyncStatusOK       SyncStatusType = "ok"
	SyncStatusWaiting  SyncStatusType = "waiting"
	SyncStatusErroring SyncStatusType = "erroring"
	SyncStatusFailed   SyncStatusType = "permanently-failed"
)

type SyncStatus struct {
	Type       SyncStatusType     `json:"type"`
	Error      string             `json:"error,omitempty"`
	ErrorCount int                `json:"error_count"`
	LastSync   jsontime.UnixMilli `json:"last_sync,omitzero"`
}

type EventsDecrypted struct {
	RoomID            id.RoomID           `json:"room_id"`
	PreviewEventRowID database.EventRowID `json:"preview_event_rowid,omitzero"`
	SortingTimestamp  jsontime.UnixMilli  `json:"sorting_timestamp,omitzero"`
	Events            []*database.Event   `json:"events"`
	RTC               *RoomRTC            `json:"rtc,omitzero"`
}

type Typing struct {
	RoomID id.RoomID `json:"room_id"`
	event.TypingEventContent
}

type SendComplete struct {
	Event *database.Event `json:"event"`
	Error error           `json:"error"`
}

type VerificationState struct {
	IsVerified      bool `json:"is_verified"`
	StateChecked    bool `json:"state_checked"`
	HasCrossSigning bool `json:"has_cross_signing"`
	HasSSSS         bool `json:"has_ssss"`
}

type ClientState struct {
	Initialized       bool              `json:"is_initialized"`
	IsLoggedIn        bool              `json:"is_logged_in"`
	IsVerified        bool              `json:"is_verified"`
	VerificationState VerificationState `json:"verification_state"`
	UserID            id.UserID         `json:"user_id,omitempty"`
	DeviceID          id.DeviceID       `json:"device_id,omitempty"`
	HomeserverURL     string            `json:"homeserver_url,omitempty"`

	Displayname string              `json:"displayname,omitempty"`
	AvatarURL   id.ContentURIString `json:"avatar_url,omitempty"`
}

type ImageAuthToken string

type InitComplete struct{}

type RunData struct {
	// RunID is a random string that changes whenever the backend is restarted.
	// This is sent with the last received event ID when resuming connections, as resume data is only stored in memory.
	RunID string `json:"run_id"`
	// ETag is a hash of the frontend. If the ETag meta value in index.html doesn't match this,
	// the web interface will reload itself to update. Non-web clients don't need to care about this.
	ETag string `json:"etag"`
	// VAPIDKey is the server key used for web push sent by the gomuks backend.
	VAPIDKey string `json:"vapid_key"`
	// ListenerID is an ID used to acknowledge events received via server-sent events.
	ListenerID uint64 `json:"listener_id,omitempty"`
}

// RoomRTC is the call in a room's default MSC4143 MatrixRTC slot, as sync sends it
// whenever it changes. The frontend should replace the previous one.
type RoomRTC struct {
	// Whether the room's default call slot is open, with the encryption the room requires.
	// Joining opens it if it isn't.
	SlotOpen bool `json:"slot_open"`
	// Whether the room is encrypted. Calls in encrypted rooms must use media encryption,
	// and calls in unencrypted rooms must not.
	Encrypted bool `json:"encrypted"`
	// The joined members, earliest first.
	Members []*RTCMember `json:"members"`
	// The newest active MSC4075 invite that the user hasn't acted on, as invites from
	// different members are coalesced.
	Invite *RTCInvite `json:"invite,omitempty"`
	// Whether everyone the user's active invite named declined it (MSC4310), which ends 1:1 calls.
	Declined bool `json:"declined,omitzero"`
}

type RTCMember struct {
	UserID   id.UserID  `json:"user_id"`
	MemberID string     `json:"member_id"`
	EventID  id.EventID `json:"event_id"`
	// The Megolm session of the member event, whose sender is the device keys are exchanged with.
	SessionID id.SessionID `json:"-"`
	// The member's MSC4195 LiveKit participant identity.
	Identity  string              `json:"identity"`
	Transport *event.RTCTransport `json:"transport,omitempty"`
	JoinedAt  jsontime.UnixMilli  `json:"joined_at"`
	ExpiresAt jsontime.UnixMilli  `json:"expires_at"`
}

type RTCInvite struct {
	RoomID    id.RoomID          `json:"room_id"`
	EventID   id.EventID         `json:"event_id"`
	Sender    id.UserID          `json:"sender"`
	ExpiresAt jsontime.UnixMilli `json:"expires_at"`
	// Whether the invite should ring, rather than only notify.
	Rings bool `json:"rings"`
}

type RTCKey struct {
	RoomID   id.RoomID `json:"room_id"`
	Identity string    `json:"identity"`
	Index    int       `json:"index"`
	Key      []byte    `json:"key"`
	// For the user's own keys, whether to start encrypting with it.
	Use bool `json:"use,omitzero"`
}
