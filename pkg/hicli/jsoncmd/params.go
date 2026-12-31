// Copyright (c) 2025 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package jsoncmd

import (
	"encoding/json"

	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/attachment"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
	"maunium.net/go/mautrix/oauth"
	"maunium.net/go/mautrix/pushrules"

	"go.mau.fi/gomuks/pkg/hicli/database"
)

type CommandName string

type CancelRequestParams struct {
	RequestID int64  `json:"request_id"`
	Reason    string `json:"reason,omitempty"`
}

type SendMessageParams struct {
	RoomID id.RoomID `json:"room_id"`
	// Non-text event content
	BaseContent *event.MessageEventContent `json:"base_content,omitempty"`
	// Non-text event content that isn't supported by the MessageEventContent struct
	Extra map[string]any `json:"extra,omitempty"`
	// The text to send. If set, this will be used to fill the message `body`, `formatted_body`,
	// `format` and `msgtype` fields. Media captions should be put here even when using
	// `base_content` for the rest of the media. Some special-cased commands are also parsed from
	// this field (but most commands use the MSC4332 fields in base_content).
	Text string `json:"text"`
	// Standard Matrix `m.relates_to` data (replies, threading, edits).
	RelatesTo *event.RelatesTo `json:"relates_to,omitempty"`
	// Standard Matrix `m.mentions` data.
	Mentions *event.Mentions `json:"mentions,omitempty"`
	// Beeper URL previews to attach to the message.
	URLPreviews []*event.BeeperLinkPreview `json:"url_previews,omitempty"`
}

type SendEventParams struct {
	RoomID            id.RoomID       `json:"room_id"`
	EventType         event.Type      `json:"type"`
	Content           json.RawMessage `json:"content"`
	DisableEncryption bool            `json:"disable_encryption,omitempty"`
	Synchronous       bool            `json:"synchronous,omitempty"`
}

type SendStickyEventParams struct {
	RoomID         id.RoomID             `json:"room_id"`
	EventType      event.Type            `json:"type"`
	Content        json.RawMessage       `json:"content"`
	StickyDuration jsontime.Milliseconds `json:"sticky_duration_ms"`
	Delay          jsontime.Milliseconds `json:"delay_ms,omitzero"`
}

type ResendEventParams struct {
	TransactionID string `json:"transaction_id"`
}

type ReportEventParams struct {
	RoomID  id.RoomID  `json:"room_id"`
	EventID id.EventID `json:"event_id"`
	Reason  string     `json:"reason,omitempty"`
}

type RedactEventParams struct {
	RoomID  id.RoomID  `json:"room_id"`
	EventID id.EventID `json:"event_id"`
	Reason  string     `json:"reason,omitempty"`
}

type SendStateEventParams struct {
	RoomID    id.RoomID             `json:"room_id"`
	EventType event.Type            `json:"type"`
	StateKey  string                `json:"state_key"`
	Content   json.RawMessage       `json:"content"`
	DelayMS   jsontime.Milliseconds `json:"delay_ms,omitzero"`
}

type UpdateDelayedEventParams struct {
	DelayID id.DelayID        `json:"delay_id"`
	Action  event.DelayAction `json:"action"`
}

type SetMembershipParams struct {
	Action string    `json:"action"`
	RoomID id.RoomID `json:"room_id"`
	UserID id.UserID `json:"user_id"`
	Reason string    `json:"reason,omitempty"`
	// If true, the ban event will set a flag to suggest that clients hide all the user's messages.
	MSC4293RedactEvents bool `json:"msc4293_redact_events,omitempty"`
}

type SetAccountDataParams struct {
	// If set, the request will set room account data rather than global.
	RoomID  id.RoomID       `json:"room_id,omitempty"`
	Type    string          `json:"type"`
	Content json.RawMessage `json:"content"`
}

type MarkReadParams struct {
	RoomID      id.RoomID         `json:"room_id"`
	EventID     id.EventID        `json:"event_id"`
	ReceiptType event.ReceiptType `json:"receipt_type"`
	ThreadID    string            `json:"thread_id,omitempty"`
}

type SetTypingParams struct {
	RoomID  id.RoomID `json:"room_id"`
	Timeout int       `json:"timeout"`
}

type GetProfileParams struct {
	UserID id.UserID `json:"user_id"`
}

type ResetMasterKeyTOFUParams struct {
	UserID    id.UserID `json:"user_id"`
	MasterKey string    `json:"master_key"`
}

type GetMutualRoomsParams struct {
	UserID    id.UserID `json:"user_id"`
	NextBatch string    `json:"next_batch,omitempty"`
}

type SetProfileFieldParams struct {
	Field string          `json:"field"`
	Value json.RawMessage `json:"value,omitempty"`
}

type SetProfileAnnotationParams struct {
	UserID id.UserID `json:"user_id"`
	Note   string    `json:"note,omitempty"`
}

type GetEventParams struct {
	RoomID   id.RoomID  `json:"room_id"`
	EventID  id.EventID `json:"event_id"`
	Unredact bool       `json:"unredact"`
}

type GetEventByRowIDParams struct {
	RowID database.EventRowID `json:"event_rowid"`
}

type GetEventContextParams struct {
	RoomID  id.RoomID  `json:"room_id"`
	EventID id.EventID `json:"event_id"`
	Limit   int        `json:"limit"`
}

type GetMentionsParams struct {
	// The maximum event timestamp to return. For the first query, this should be set to the current timestamp.
	MaxTimestamp jsontime.UnixMilli `json:"max_timestamp"`
	// The unread type to filter for. Usually you want [database.UnreadTypeHighlight].
	Type database.UnreadType `json:"type"`
	// Maximum number of events to return.
	Limit int `json:"limit"`
	// Optional room ID to filter mentions to a specific room.
	RoomID id.RoomID `json:"room_id,omitempty"`
}

type GetRelatedEventsParams struct {
	RoomID  id.RoomID  `json:"room_id"`
	EventID id.EventID `json:"event_id"`

	RelationType event.RelationType `json:"relation_type,omitempty"`
	EventType    string             `json:"event_type,omitempty"`
}

type GetStickyEventsParams struct {
	RoomID id.RoomID `json:"room_id"`
}

type GetRoomStateParams struct {
	RoomID id.RoomID `json:"room_id"`
	// Force refetch the entire state from the homeserver.
	Refetch bool `json:"refetch,omitempty"`
	// Fetch membership events from homeserver. The client should always set this when opening a
	// room if `has_member_list` is false in the room metadata.
	FetchMembers bool `json:"fetch_members,omitempty"`
	// Whether to include the member list in the response. This can be used with `fetch_members` to
	// tell the backend to fetch the list in the background rather than waiting for it.
	IncludeMembers bool `json:"include_members,omitempty"`
}

type GetSpecificRoomStateParams struct {
	Keys []database.RoomStateGUID `json:"keys"`
}

type EnsureGroupSessionSharedParams struct {
	RoomID id.RoomID `json:"room_id"`
}

type SendToDeviceParams struct {
	*mautrix.ReqSendToDevice
	EventType event.Type `json:"event_type"`
	Encrypted bool       `json:"encrypted"`
}

type ResolveAliasParams struct {
	Alias id.RoomAlias `json:"alias"`
}

type GetLocalAliasesParams struct {
	RoomID id.RoomID `json:"room_id"`
}

type CreateAliasParams struct {
	RoomID      id.RoomID    `json:"room_id"`
	Alias       id.RoomAlias `json:"alias"`
	DeleteFirst bool         `json:"delete_first,omitzero"`
}

type DeleteAliasParams struct {
	Alias id.RoomAlias `json:"alias"`
}

type PublishRoomParams struct {
	RoomID     id.RoomID                       `json:"room_id"`
	Visibility mautrix.RoomDirectoryVisibility `json:"visibility"`
}

type GetRoomVisibilityInDirectoryParams struct {
	RoomID id.RoomID `json:"room_id"`
}

type RoomVisibilityResponse struct {
	Visibility mautrix.RoomDirectoryVisibility `json:"visibility"`
}

type UpgradeRoomParams struct {
	*mautrix.ReqUpgradeRoom
	RoomID id.RoomID `json:"room_id"`
}

type LoginParams struct {
	HomeserverURL string `json:"homeserver_url"`
	Username      string `json:"username"`
	Password      string `json:"password"`
}

type LoginCustomParams struct {
	HomeserverURL string            `json:"homeserver_url"`
	Request       *mautrix.ReqLogin `json:"request"`
}

type VerifyParams struct {
	RecoveryKey string `json:"recovery_key"`
}

type GenerateRecoveryKeyParams struct {
	Passphrase string `json:"passphrase"`
}

type ResetEncryptionParams struct {
	RecoveryKeyResponse
	AccountPassword string `json:"account_password,omitempty"`
}

type DiscoverHomeserverParams struct {
	UserID id.UserID `json:"user_id"`
}

type GetLoginFlowsParams struct {
	HomeserverURL string `json:"homeserver_url"`
}

type PaginateParams struct {
	RoomID id.RoomID `json:"room_id"`
	// The oldest known timeline row ID. All returned messages will have a lower ID than this (hence max ID).
	// This should be omitted or set to zero when resetting.
	MaxTimelineID database.TimelineRowID `json:"max_timeline_id,omitempty"`
	// Maximum number of messages to return.
	Limit int `json:"limit"`
	// If true, the backend will throw away any locally cached timeline state and reload it from the server.
	Reset bool `json:"reset,omitempty"`
}

type PaginateManualParams struct {
	RoomID id.RoomID `json:"room_id"`
	// Root event ID for thread pagination. Omit for non-thread pagination.
	ThreadRoot id.EventID `json:"thread_root,omitempty"`
	// `next_batch` token from previous request or the `start`/`end` fields of `get_event_context`.
	// Can be empty for starting thread pagination.
	Since     string            `json:"since,omitempty"`
	Direction mautrix.Direction `json:"direction"`
	Limit     int               `json:"limit"`
}

type GetThreadsParams struct {
	RoomID id.RoomID `json:"room_id"`
	// Whether to get all threads, or only ones the user has participated in. Defaults to all.
	Include mautrix.ThreadInclude `json:"include,omitempty"`
	// `next_batch` token from a previous request. Omit to start from the most recent threads.
	Since string `json:"since,omitempty"`
	Limit int    `json:"limit,omitzero"`
}

type SearchParams struct {
	// The search term to search for. This is passed directly to an SQLite fts5 MATCH query.
	SearchTerm string `json:"search_term"`
	// An extra search term to match against the raw content JSON.
	RawLike string `json:"raw_like,omitempty"`
	// Maximum number of results to return.
	Limit int `json:"limit"`
	// Rooms in which to search. If empty, all rooms will be searched.
	RoomIDs []id.RoomID `json:"room_ids,omitempty"`
	// Users whose messages to search. If empty, messages from all users will be searched.
	Senders      []id.UserID        `json:"senders,omitempty"`
	MinTimestamp jsontime.UnixMilli `json:"min_timestamp,omitzero"`
	MaxTimestamp jsontime.UnixMilli `json:"max_timestamp,omitzero"`
	// Whether to also search redacted events.
	IncludeRedacted bool `json:"include_redacted,omitzero"`
	// Whether to sort results by timestamp instead of relevance.
	SortByTime bool `json:"sort_by_time,omitzero"`
	// The next batch value from a previous response. All other parameters must remain exactly the same.
	NextBatch string `json:"next_batch,omitempty"`
}

type SearchServerParams struct {
	// The search term to search for. The syntax is up to the homeserver.
	SearchTerm string `json:"search_term"`
	// Maximum number of results to return.
	Limit int `json:"limit"`
	// Rooms in which to search. If empty, all rooms will be searched.
	RoomIDs []id.RoomID `json:"room_ids,omitempty"`
	// Users whose messages to search. If empty, messages from all users will be searched.
	Senders []id.UserID `json:"senders,omitempty"`
	// Whether to sort results by timestamp instead of relevance.
	SortByTime bool `json:"sort_by_time,omitempty"`
	// The next batch value from a previous response. All other parameters must remain exactly the same.
	NextBatch string `json:"next_batch,omitempty"`
}

type JoinRoomParams struct {
	RoomIDOrAlias string `json:"room_id_or_alias"`
	// Via servers to attempt to join through.
	// This is required when using a room ID to join a server that the homeserver isn't participating in.
	Via    []string `json:"via,omitempty"`
	Reason string   `json:"reason,omitempty"`
	// FromInvite indicates whether this join was initiated from accepting an invite.
	// RoomIDOrAlias must be a room ID when using this flag.
	FromInvite bool `json:"from_invite,omitempty"`
}

type GetRoomSummaryParams struct {
	RoomIDOrAlias string `json:"room_id_or_alias"`
	// Via servers to attempt to join through.
	// This is required when using a room ID to join a server that the homeserver isn't participating in.
	Via []string `json:"via,omitempty"`
}

type GetHierarchyParams struct {
	RoomID        id.RoomID `json:"room_id"`
	From          string    `json:"from,omitempty"`
	Limit         int       `json:"limit"`
	MaxDepth      *int      `json:"max_depth,omitempty"`
	SuggestedOnly bool      `json:"suggested_only,omitempty"`
}

type LeaveRoomParams struct {
	RoomID id.RoomID `json:"room_id"`
	Reason string    `json:"reason"`
}

type GetReceiptsParams struct {
	RoomID   id.RoomID    `json:"room_id"`
	EventIDs []id.EventID `json:"event_ids"`
}

type MuteRoomParams struct {
	RoomID id.RoomID `json:"room_id"`
	Muted  bool      `json:"muted"`
}

type UpdatePushRuleAction string

const (
	UpdatePushRuleActionEnable     UpdatePushRuleAction = "enable"
	UpdatePushRuleActionDisable    UpdatePushRuleAction = "disable"
	UpdatePushRuleActionPut        UpdatePushRuleAction = "put"
	UpdatePushRuleActionDelete     UpdatePushRuleAction = "delete"
	UpdatePushRuleActionPutActions UpdatePushRuleAction = "put_actions"
)

type PushRulePutContent struct {
	Actions pushrules.PushActionArray `json:"actions"`
	// The conditions to match in order to trigger this rule.
	// Only applicable to generic underride/override rules.
	Conditions []*pushrules.PushCondition `json:"conditions,omitempty"`
	// Pattern for content-specific push rules
	Pattern string `json:"pattern,omitempty"`
}

type UpdatePushRuleParams struct {
	Kind   pushrules.PushRuleType `json:"kind"`
	RuleID string                 `json:"rule_id"`
	Action UpdatePushRuleAction   `json:"action"`

	// When action is put, the new content for the push rule
	NewContent *mautrix.ReqPutPushRule `json:"new_content,omitempty"`

	// When action is put_actions, the new list of actions for the push rule.
	// This is mostly for default rules that can't be edited otherwise.
	Actions []*pushrules.PushAction `json:"actions,omitempty"`
}

type PingParams struct {
	LastReceivedID int64 `json:"last_received_id"`
}

type CalculateRoomIDParams struct {
	Timestamp       int64           `json:"timestamp"`
	CreationContent json.RawMessage `json:"content"`
}

type UploadMediaParams struct {
	Path string `json:"path"`
	// The file name for the upload. If empty, the base name of Path will be used.
	Filename string `json:"filename,omitempty"`
	// Whether the upload should be encrypted.
	Encrypt bool `json:"encrypt,omitempty"`
	// Whether the upload is a voice message. If true, a waveform will be generated.
	VoiceMessage bool `json:"voice_message,omitempty"`
	// Force sending as `m.file` instead of image/video/audio based on mime type?
	ForceFile bool `json:"force_file,omitempty"`

	// Mime type to re-encode media to. Options below only apply if this is set.
	EncodeTo string `json:"encode_to,omitempty"`
	// Absolute width and height to resize to.
	ResizeWidth  int `json:"resize_width,omitempty"`
	ResizeHeight int `json:"resize_height,omitempty"`
	// Percentage to resize by. Must be between 1 and 100.
	ResizePercent int `json:"resize_percent,omitempty"`
	// For jpeg and webp files, the quality to encode as. Defaults to 80.
	Quality int `json:"quality,omitempty"`
}

type DownloadMediaParams struct {
	MXC id.ContentURI `json:"mxc"`
	// Whether the media is encrypted. The keys are fetched from the local database.
	Encrypted bool `json:"encrypted,omitempty"`
	// Optionally, the raw keys for the file. This is only used if the keys aren't found in the database.
	// Using this field is not recommended, except for custom events which the backend doesn't extract keys from.
	Keys *attachment.EncryptedFile `json:"keys,omitempty"`

	// If the media is an avatar, the backend will ensure that the mime type is acceptable.
	// It will also ignore the server returning application/octet-stream and detect the mime from the data instead.
	IsAvatar bool `json:"is_avatar,omitempty"`
	// Whether the client wants a thumbnail of the avatar. This will always return a square webp image.
	ThumbnailAvatar bool `json:"thumbnail_avatar,omitempty"`
}

type GetURLPreviewParams struct {
	// The URL to generate a preview for.
	URL string `json:"url"`
	// Whether potential preview images should be encrypted.
	Encrypt bool `json:"encrypt,omitempty"`
}

type ExportKeysParams struct {
	Passphrase string    `json:"passphrase"`
	RoomID     id.RoomID `json:"room_id,omitempty"`
}

type RerequestSessionParams struct {
	RoomID    id.RoomID    `json:"room_id"`
	SessionID id.SessionID `json:"session_id"`
	Sender    id.UserID    `json:"sender"`
}

type OAuthSimpleDeviceCodeParams struct {
	HomeserverURL string    `json:"homeserver_url"`
	UserIDHint    id.UserID `json:"user_id_hint,omitempty"`
}

type OAuthRegisterClientParams struct {
	HomeserverURL string `json:"homeserver_url"`
	oauth.ClientMetadata
}

type OAuthGetAuthorizationURLParams struct {
	HomeserverURL string `json:"homeserver_url"`
	StepUpAuth    bool   `json:"step_up_auth"`
	oauth.GetAuthorizationURLParams
}

type OAuthGenerateDeviceCodeParams struct {
	HomeserverURL string `json:"homeserver_url"`
	StepUpAuth    bool   `json:"step_up_auth"`
	oauth.GenerateDeviceCodeParams
}

type OAuthExchangeTokenParams struct {
	HomeserverURL string `json:"homeserver_url"`
	StepUpAuth    bool   `json:"step_up_auth"`
	oauth.ExchangeTokenParams
}

type OAuthPollDeviceCodeParams struct {
	HomeserverURL string `json:"homeserver_url"`
	StepUpAuth    bool   `json:"step_up_auth"`
	oauth.PollDeviceCodeParams
}

type RTCJoinParams struct {
	RoomID id.RoomID `json:"room_id"`
	Video  bool      `json:"video"`
}

type RTCResumeParams struct {
	// The member ID returned by rtc_join.
	MemberID string `json:"member_id"`
}

type RTCLeaveParams struct {
	// The member ID returned by rtc_join. Leaving is ignored if another call was joined since.
	MemberID string `json:"member_id"`
}

type RTCSetVideoParams struct {
	MemberID string `json:"member_id"`
	Video    bool   `json:"video"`
}

type RTCSubscribeParams struct {
	RoomID id.RoomID `json:"room_id"`
	// The transport of a member, as in their member event.
	Transport *event.RTCTransport `json:"transport"`
}

type RTCDeclineParams struct {
	RoomID  id.RoomID  `json:"room_id"`
	EventID id.EventID `json:"event_id"`
}
