// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"go.mau.fi/util/jsontime"
	"go.mau.fi/util/ptr"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
)

const (
	rtcRenewEvery      = 50 * time.Minute
	rtcRenewRetryEvery = 30 * time.Second

	// MSC4195 recommends at least an hour for delegated leaves
	rtcDelegatedLeaveDelay = time.Hour
	rtcLeaveDelay          = 15 * time.Second
	rtcRestartLeaveEvery   = 5 * time.Second
	rtcCheckSessionEvery   = 10 * time.Second

	rtcStopTimeout = 2 * time.Second

	rtcInviteLifetime = 90 * time.Second

	rtcUseKeyDelay = 5 * time.Second
	// MSC4143 suggests rotating keys periodically too, to limit what a leaked key exposes
	rtcRotateKeyEvery = 30 * time.Minute
	// Members who join within this time of a rotation get the current key instead of a new rotation
	rtcRotationGracePeriod = 10 * time.Second

	rtcKeyRetryMinDelay = 2 * time.Second
	rtcKeyRetryMaxDelay = 5 * time.Minute
	// Frontends only need the newest keys, but others may still be using the ones before them
	rtcMaxStoredKeys = 8
)

var errNoDeviceList = errors.New("server didn't return any devices")

type rtcState struct {
	stopCtx context.Context
	stop    context.CancelFunc

	lock sync.Mutex
	call *rtcCall
	// The room of the call, which can be read without waiting for a join to finish
	callRoom atomic.Pointer[id.RoomID]
	// Own identities in calls that were left. Used to allow ringing soon after leaving.
	leftIdentities map[string]bool

	// Separate from lock so that sync doesn't wait for joins
	stateLock    sync.Mutex
	sent         map[id.RoomID]*jsoncmd.RoomRTC
	expiryTimers map[id.RoomID]*time.Timer
}

type rtcCall struct {
	roomID    id.RoomID
	memberID  string
	identity  string
	encrypted bool
	stop      context.CancelFunc

	delayID       id.DelayID
	membership    *event.RTCMemberEventContent
	memberEventID id.EventID
	// The Megolm session that the latest membership was encrypted with
	memberSessionID id.SessionID
	// The scheduled leave ID, unless it has been delegated to the SFU
	restartDelayID atomic.Pointer[id.DelayID]
	// Whether the membership has been received from the server, after which it disappearing ends the call
	seenOwnMembership bool
	// When the invite sent on starting the call expires, until someone answers it
	inviteExpires time.Time

	key        []byte
	keyIndex   int
	keyCreated time.Time
	useKey     *time.Timer
	others     []*jsoncmd.RTCMember
	// The identities of the members who have been sent the current key
	keySentTo       map[string]bool
	keySendFailures int
	retryKeySend    *time.Timer
	// The latest keys of all members by identity, for frontends that missed the events
	keys map[string][]jsoncmd.RTCKey
	// Keys received before the sender's member event
	pending []*rtcKey
}

type rtcKey struct {
	sender    id.UserID
	senderKey id.SenderKey
	content   *event.RTCEncryptionKeyEventContent
}

func (call *rtcCall) setLeave(delayID id.DelayID, delegated bool) {
	call.delayID = delayID
	if delegated {
		call.restartDelayID.Store(nil)
	} else {
		call.restartDelayID.Store(&delayID)
	}
}

func parseRTCEvent[T any](evt *database.Event, evtType event.Type) *T {
	if evt == nil || evt.RedactedBy != "" {
		return nil
	}
	return parseRTCContent[T](evt, evtType)
}

// parseRTCContent parses an event's content even if it was redacted, as gomuks keeps the
// content of events it had before they were redacted.
func parseRTCContent[T any](evt *database.Event, evtType event.Type) *T {
	if evt.GetType().Type != evtType.Type {
		return nil
	}
	var content T
	if json.Unmarshal(evt.GetContent(), &content) != nil {
		return nil
	}
	return &content
}

// isRTCCallInvite returns whether an MSC4075 invite is to the room's call, rather than withdrawing one
// or being for another slot.
func isRTCCallInvite(invite *event.RTCInviteEventContent) bool {
	return invite.SlotID == event.RTCCallSlotID && invite.StickyKey == invite.SlotID && invite.Mentions != nil
}

// ParseRTCInvite parses an MSC4075 invite to the room's call, or a withdrawal of one, by the same
// rules as the room's call state, returning nil if the event is neither. Pushes use it, as they're
// handled without syncing, so they can't check the rest of the call state.
func ParseRTCInvite(evtType event.Type, content json.RawMessage) (invite *event.RTCInviteEventContent, withdrawal bool) {
	if evtType.Type != event.EventUnstableRTCInvite.Type || json.Unmarshal(content, &invite) != nil || invite == nil {
		return nil, false
	} else if invite.SlotID == "" && invite.StickyKey == event.RTCCallSlotID {
		return invite, true
	} else if isRTCCallInvite(invite) {
		return invite, false
	}
	return nil, false
}

// IsRTCWithdrawal returns whether an event withdraws an MSC4075 call invite. They can notify, so
// that pushes stop invites ringing, but are shown as missed calls rather than unread.
func IsRTCWithdrawal(evtType event.Type, content json.RawMessage) bool {
	_, withdrawal := ParseRTCInvite(evtType, content)
	return withdrawal
}

// affectsRTC returns whether an event can change its room's call state.
func affectsRTC(evt *database.Event) bool {
	switch evtType := evt.GetType(); evtType.Type {
	case event.StateRTCSlot.Type, event.StatePowerLevels.Type, event.StateMember.Type, event.StateEncryption.Type:
		return evt.StateKey != nil
	case event.EventUnstableRTCInvite.Type, event.EventUnstableRTCDecline.Type:
		return evt.StickyDuration.Duration > 0
	default:
		return evt.StickyDuration.Duration > 0 && strings.HasPrefix(evtType.Type, "m.rtc.")
	}
}

func rtcExpiry(evt *database.Event) time.Time {
	return evt.Timestamp.Time.Add(min(evt.StickyDuration.Duration, event.MaxStickyDuration))
}

type parsedRTCEvent[T any] struct {
	evt     *database.Event
	content *T
}

// latestPerKey finds the current event of each sender and sticky key in MSC4354's ephemeral map.
// Redacted events are included, as they still replace earlier ones, like a redacted leave ending
// a membership.
func latestPerKey[T any](events []*database.Event, evtType event.Type, key func(*T) string) map[string]parsedRTCEvent[T] {
	latest := make(map[string]parsedRTCEvent[T])
	for _, evt := range events {
		content := parseRTCContent[T](evt, evtType)
		if content == nil {
			continue
		}
		k := evt.Sender.String() + "\x00" + key(content)
		// The one meant to expire last wins, then the highest event ID
		if prev, ok := latest[k]; ok {
			if order := rtcExpiry(evt).Compare(rtcExpiry(prev.evt)); order < 0 || (order == 0 && evt.ID < prev.evt.ID) {
				continue
			}
		}
		latest[k] = parsedRTCEvent[T]{evt, content}
	}
	return latest
}

func latestRTCMembers(events []*database.Event) map[string]parsedRTCEvent[event.RTCMemberEventContent] {
	return latestPerKey(events, event.EventRTCMember, func(content *event.RTCMemberEventContent) string {
		return content.StickyKey
	})
}

// rtcRoomState calculates the state of the default call slot from the active sticky events in a room.
func rtcRoomState(
	ownUserID id.UserID,
	now time.Time,
	slot *event.RTCSlotEventContent,
	encrypted bool,
	sticky []*database.Event,
	membership func(id.UserID) event.Membership,
	canNotifyRoom func(id.UserID) bool,
) *jsoncmd.RoomRTC {
	// MSC4143 requires media encryption in encrypted rooms, and forbids it in others
	var slotEncryption, wantEncryption string
	if slot != nil && slot.Encryption != nil {
		slotEncryption = slot.Encryption.Type
	}
	if encrypted {
		wantEncryption = event.RTCEncryptionPerMember
	}
	state := &jsoncmd.RoomRTC{
		SlotOpen:  slot.IsOpenFor(event.RTCCallSlotID) && slotEncryption == wantEncryption,
		Encrypted: encrypted,
		Members:   []*jsoncmd.RTCMember{},
	}
	if !state.SlotOpen {
		return state
	}
	for _, latest := range latestRTCMembers(sticky) {
		evt, content := latest.evt, latest.content
		expiresAt := rtcExpiry(evt)
		// Unencrypted memberships in encrypted rooms count as left
		if evt.RedactedBy != "" || content.Member.Membership != event.RTCMembershipJoin || content.Member.ID == "" ||
			content.SlotID != event.RTCCallSlotID || (encrypted && evt.MegolmSessionID == "") ||
			content.Application == nil || content.Application.Type != event.RTCApplicationCall ||
			!expiresAt.After(now) {
			continue
		}
		// Member lists may not be loaded, so unknown users are assumed to be joined
		if m := membership(evt.Sender); m != "" && m != event.MembershipJoin {
			continue
		}
		member := &jsoncmd.RTCMember{
			UserID:    evt.Sender,
			MemberID:  content.Member.ID,
			EventID:   evt.ID,
			SessionID: evt.MegolmSessionID,
			Identity:  event.LivekitParticipantIdentity(evt.Sender, content.Member.ID),
			JoinedAt:  rtcJoinedAt(evt),
			ExpiresAt: jsontime.UM(expiresAt),
		}
		if content.Transports != nil {
			for _, transport := range content.Transports.Published {
				if transport.Type == event.RTCTransportLivekit && transport.URL != "" {
					// MSC4195 leaves out the server of SFUs on the member's own
					transport.ServerName = cmp.Or(transport.ServerName, evt.Sender.Homeserver())
					member.Transport = &transport
					break
				}
			}
		}
		state.Members = append(state.Members, member)
	}
	slices.SortFunc(state.Members, func(a, b *jsoncmd.RTCMember) int {
		return cmp.Or(
			a.JoinedAt.Compare(b.JoinedAt.Time),
			cmp.Compare(a.UserID, b.UserID),
			cmp.Compare(a.MemberID, b.MemberID),
		)
	})

	// Invites are answered by joining or leaving the call after them, or declining them
	inCall := slices.ContainsFunc(state.Members, func(member *jsoncmd.RTCMember) bool {
		return member.UserID == ownUserID
	})
	var lastOwnMembership time.Time
	declined := make(map[id.EventID]map[id.UserID]bool)
	for _, evt := range sticky {
		if member := parseRTCEvent[event.RTCMemberEventContent](evt, event.EventRTCMember); member != nil {
			if evt.Sender == ownUserID && member.SlotID == event.RTCCallSlotID && evt.Timestamp.After(lastOwnMembership) {
				lastOwnMembership = evt.Timestamp.Time
			}
		} else if decline := parseRTCEvent[event.RTCDeclineEventContent](evt, event.EventUnstableRTCDecline); decline != nil {
			inviteID := decline.RelatesTo.EventID
			if declined[inviteID] == nil {
				declined[inviteID] = make(map[id.UserID]bool)
			}
			declined[inviteID][evt.Sender] = true
		}
	}
	var newest *database.Event
	for _, latest := range latestPerKey(sticky, event.EventUnstableRTCInvite, func(content *event.RTCInviteEventContent) string {
		return content.StickyKey
	}) {
		evt, invite := latest.evt, latest.content
		// Don't let senders extend invites by claiming a later send time
		expiresAt := invite.ExpiresAt(evt.Timestamp.Time)
		if evt.RedactedBy != "" || !isRTCCallInvite(invite) || !expiresAt.After(now) {
			continue
		} else if evt.Sender == ownUserID {
			// MSC4310 suggests ending 1:1 calls once they're declined
			state.Declined = len(invite.Mentions.UserIDs) > 0 && !slices.ContainsFunc(invite.Mentions.UserIDs, func(userID id.UserID) bool {
				return !declined[evt.ID][userID]
			})
			continue
		} else if inCall || lastOwnMembership.After(evt.Timestamp.Time) || declined[evt.ID][ownUserID] ||
			!(slices.Contains(invite.Mentions.UserIDs, ownUserID) || (invite.Mentions.Room && canNotifyRoom(evt.Sender))) {
			continue
		}
		// MSC4075 suggests coalescing invites from different members
		if newest != nil && (evt.Timestamp.Before(newest.Timestamp.Time) || (evt.Timestamp.Equal(newest.Timestamp.Time) && evt.ID < newest.ID)) {
			continue
		}
		newest = evt
		state.Invite = &jsoncmd.RTCInvite{
			EventID:   evt.ID,
			Sender:    evt.Sender,
			ExpiresAt: jsontime.UM(expiresAt),
		}
	}
	return state
}

func (rs *rtcState) untilStop(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	unregister := context.AfterFunc(rs.stopCtx, cancel)
	return ctx, func() {
		unregister()
		cancel()
	}
}

func (h *HiClient) getRoomsWithRTC(ctx context.Context) []id.RoomID {
	rooms, err := h.DB.Event.GetRoomsWithRTC(ctx)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to get rooms with calls")
	}
	return rooms
}

// GetRoomRTC works out the call in a room, or nil if it has never had one.
func (h *HiClient) GetRoomRTC(ctx context.Context, roomID id.RoomID) (*jsoncmd.RoomRTC, error) {
	room, err := h.DB.Room.Get(ctx, roomID)
	if err != nil || room == nil {
		return nil, err
	}
	slotEvt, err := h.DB.CurrentState.Get(ctx, roomID, event.StateRTCSlot, event.RTCCallSlotID)
	if err != nil {
		return nil, fmt.Errorf("failed to get call slot: %w", err)
	}
	sticky, err := h.DB.Event.GetActiveSticky(ctx, roomID)
	if err != nil {
		return nil, fmt.Errorf("failed to get sticky events: %w", err)
	}
	if slotEvt == nil && !slices.ContainsFunc(sticky, func(evt *database.Event) bool {
		return strings.HasPrefix(evt.GetType().Type, "m.rtc.")
	}) {
		return nil, nil
	}
	pl, err := h.ClientStore.GetPowerLevels(ctx, roomID)
	if err != nil {
		return nil, fmt.Errorf("failed to get power levels: %w", err)
	}
	slot := parseRTCEvent[event.RTCSlotEventContent](slotEvt, event.StateRTCSlot)
	state := rtcRoomState(
		h.Account.UserID,
		time.Now(),
		slot,
		room.EncryptionEvent != nil,
		sticky,
		func(userID id.UserID) event.Membership {
			memberEvt, err := h.DB.CurrentState.Get(ctx, roomID, event.StateMember, userID.String())
			if err != nil || memberEvt == nil {
				return ""
			}
			var content event.MemberEventContent
			_ = json.Unmarshal(memberEvt.Content, &content)
			return content.Membership
		},
		func(userID id.UserID) bool {
			return pl != nil && pl.GetUserLevel(userID) >= pl.Notifications.Room()
		},
	)
	if state.Invite != nil {
		// MSC4075 suggests ringing in direct chats, and only notifying elsewhere
		dmUserID, err := h.GetDMUserID(ctx, roomID)
		if err != nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to get direct chats")
		}
		state.Invite.RoomID = roomID
		state.Invite.Rings = dmUserID != ""
	}
	return state, nil
}

// updateRoomRTC recalculates the call state in a room and returns it if it changed (or if force is true).
func (h *HiClient) updateRoomRTC(ctx context.Context, roomID id.RoomID, force bool) *jsoncmd.RoomRTC {
	h.rtc.stateLock.Lock()
	defer h.rtc.stateLock.Unlock()
	if h.rtc.stopCtx.Err() != nil {
		return nil
	}
	state, err := h.GetRoomRTC(ctx, roomID)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Stringer("room_id", roomID).Msg("Failed to work out call state")
		return nil
	}
	if h.rtc.sent == nil {
		h.rtc.sent = make(map[id.RoomID]*jsoncmd.RoomRTC)
		h.rtc.expiryTimers = make(map[id.RoomID]*time.Timer)
	}
	prev, hadPrev := h.rtc.sent[roomID]
	if state == nil && !hadPrev {
		return nil
	}
	if state == nil {
		state = &jsoncmd.RoomRTC{Members: []*jsoncmd.RTCMember{}}
	}
	if !force {
		h.rtc.sent[roomID] = state
	}

	timer := h.rtc.expiryTimers[roomID]
	if timer != nil && !force {
		timer.Stop()
		delete(h.rtc.expiryTimers, roomID)
		timer = nil
	}
	var nextExpiry time.Time
	for _, member := range state.Members {
		if nextExpiry.IsZero() || member.ExpiresAt.Before(nextExpiry) {
			nextExpiry = member.ExpiresAt.Time
		}
	}
	if invite := state.Invite; invite != nil && (nextExpiry.IsZero() || invite.ExpiresAt.Before(nextExpiry)) {
		nextExpiry = invite.ExpiresAt.Time
	}
	if !nextExpiry.IsZero() && timer == nil {
		bgCtx := zerolog.Ctx(ctx).WithContext(context.Background())
		h.rtc.expiryTimers[roomID] = time.AfterFunc(time.Until(nextExpiry)+time.Millisecond, func() {
			h.emitRoomRTC(bgCtx, roomID)
		})
	}

	// Key handling takes the call lock and sends requests, so it happens in the background
	if callRoom := h.rtc.callRoom.Load(); callRoom != nil && *callRoom == roomID {
		go h.rtcMembersChanged(zerolog.Ctx(ctx).WithContext(context.Background()), roomID)
	}
	if !force && hadPrev && reflect.DeepEqual(prev, state) {
		return nil
	}
	return state
}

// rtcEventsDecrypted updates a room's call state once events in it that couldn't be decrypted when
// they arrived are, as calls only count members whose member events could be decrypted.
func (h *HiClient) rtcEventsDecrypted(ctx context.Context, roomID id.RoomID, decrypted []*database.Event) (*jsoncmd.RoomRTC, []*database.Event) {
	if !slices.ContainsFunc(decrypted, affectsRTC) {
		return nil, nil
	}
	extraUpdates := h.rtcMembersDecrypted(ctx, roomID, decrypted)
	newState := h.updateRoomRTC(ctx, roomID, false)
	return newState, extraUpdates
}

func (h *HiClient) emitRoomRTC(ctx context.Context, roomID id.RoomID) {
	if updated := h.updateRoomRTC(ctx, roomID, false); updated != nil {
		h.EventHandler(&jsoncmd.SyncComplete{Rooms: map[id.RoomID]*jsoncmd.SyncRoom{roomID: {RTC: updated}}})
	}
}

func (h *HiClient) sendRTCEvent(ctx context.Context, roomID id.RoomID, evtType event.Type, content any, sticky, delay time.Duration) (eventOrDelayID string, sessionID id.SessionID, err error) {
	room, err := h.DB.Room.Get(ctx, roomID)
	if err != nil {
		return "", "", fmt.Errorf("failed to get room metadata: %w", err)
	} else if room == nil {
		return "", "", fmt.Errorf("unknown room")
	}
	if room.EncryptionEvent != nil {
		encrypted, err := h.Encrypt(ctx, room, evtType, content)
		if err != nil {
			return "", "", err
		}
		content = encrypted
		sessionID = encrypted.SessionID
		evtType = event.EventEncrypted
	}
	resp, err := h.Client.SendMessageEvent(ctx, roomID, evtType, content, mautrix.ReqSendEvent{
		UnstableDelay:          delay,
		UnstableStickyDuration: sticky,
	})
	if err != nil {
		return "", "", err
	} else if delay > 0 {
		return string(resp.UnstableDelayID), sessionID, nil
	}
	return string(resp.EventID), sessionID, nil
}

func rtcLeave(call *rtcCall, code string) *event.RTCMemberEventContent {
	return &event.RTCMemberEventContent{
		SlotID:      event.RTCCallSlotID,
		Member:      event.RTCMember{ID: call.memberID, Membership: event.RTCMembershipLeave},
		LeaveReason: &event.RTCLeaveReason{Code: code},
		StickyKey:   call.memberID,
	}
}

func (h *HiClient) scheduleRTCLeave(ctx context.Context, call *rtcCall, delay time.Duration) (id.DelayID, error) {
	delayID, _, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, rtcLeave(call, event.RTCLeaveCodeDelayedLeave), event.MaxStickyDuration, delay)
	return id.DelayID(delayID), err
}

// delegateRTCLeave schedules a leave that the SFU sends when it notices that the member is gone.
func (h *HiClient) delegateRTCLeave(ctx context.Context, call *rtcCall) (id.DelayID, error) {
	delayID, err := h.scheduleRTCLeave(ctx, call, rtcDelegatedLeaveDelay)
	if err != nil {
		return "", err
	}
	_, err = h.Client.RTCLivekitDelegateDelayedLeave(ctx, &mautrix.ReqRTCLivekitDelegateDelayedLeave{
		URL:      call.membership.Transports.Published[0].URL,
		RoomID:   call.roomID,
		SlotID:   event.RTCCallSlotID,
		MemberID: call.memberID,
		DelayID:  delayID,
	})
	if err != nil {
		h.cancelRTCLeave(ctx, delayID)
		return "", err
	}
	return delayID, nil
}

func (h *HiClient) cancelRTCLeave(ctx context.Context, delayID id.DelayID) {
	_, err := h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: delayID, Action: event.DelayActionCancel})
	if err != nil {
		zerolog.Ctx(ctx).Warn().Err(err).Msg("Failed to cancel a scheduled leave that isn't needed anymore")
	}
}

// replaceRTCLeave replaces the scheduled leave with one encrypted with the current Megolm session.
func (h *HiClient) replaceRTCLeave(ctx context.Context, call *rtcCall) error {
	prevDelayID := call.delayID
	delegated := call.restartDelayID.Load() == nil
	var delayID id.DelayID
	var err error
	if delegated {
		delayID, err = h.delegateRTCLeave(ctx, call)
	} else {
		delayID, err = h.scheduleRTCLeave(ctx, call, rtcLeaveDelay)
	}
	if err != nil {
		// The SFU may have dropped the previous delegation even if the request failed, so restart it here
		call.setLeave(prevDelayID, false)
		return err
	}
	call.setLeave(delayID, delegated)
	h.cancelRTCLeave(ctx, prevDelayID)
	return nil
}

// isRTCSessionOutdated returns whether the Megolm session of the membership was replaced or discarded, which
// happens when there are new members or devices in the room, who can't decrypt events sent with the old one.
func (h *HiClient) isRTCSessionOutdated(ctx context.Context, call *rtcCall) bool {
	if !call.encrypted {
		return false
	}
	session, err := h.CryptoStore.GetOutboundGroupSession(ctx, call.roomID)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to get megolm session to check if call membership needs to be resent")
		return false
	}
	return session == nil || session.ID() != call.memberSessionID
}

func (h *HiClient) sendRTCMembership(ctx context.Context, call *rtcCall) error {
	if call.memberEventID != "" && h.isRTCSessionOutdated(ctx, call) {
		if err := h.replaceRTCLeave(ctx, call); err != nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to replace scheduled leave after megolm session changed")
		}
	}
	eventID, sessionID, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, call.membership, event.MaxStickyDuration, 0)
	if err == nil {
		call.memberEventID = id.EventID(eventID)
		call.memberSessionID = sessionID
	}
	return err
}

func rtcIntent(video bool) string {
	if video {
		return event.RTCIntentVideo
	}
	return event.RTCIntentAudio
}

func (h *HiClient) sendRTCInvite(ctx context.Context, roomID id.RoomID, invite *event.RTCInviteEventContent) error {
	invite.StickyKey = event.RTCCallSlotID
	_, _, err := h.sendRTCEvent(ctx, roomID, event.EventUnstableRTCInvite, invite, event.RTCInviteMaxLifetime, 0)
	return err
}

// JoinRTC joins the call in a room, starting one if there isn't one, and leaving any other call.
func (h *HiClient) JoinRTC(ctx context.Context, roomID id.RoomID, video bool) (*jsoncmd.RTCJoinResponse, error) {
	ctx, cancel := h.rtc.untilStop(ctx)
	defer cancel()
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	if h.rtc.call != nil {
		h.leaveRTC(ctx)
	}
	log := zerolog.Ctx(ctx).With().Stringer("room_id", roomID).Logger()
	ctx = log.WithContext(ctx)

	state, err := h.GetRoomRTC(ctx, roomID)
	if err != nil {
		return nil, err
	} else if state == nil {
		room, err := h.DB.Room.Get(ctx, roomID)
		if err != nil || room == nil {
			return nil, fmt.Errorf("unknown room")
		}
		state = &jsoncmd.RoomRTC{Encrypted: room.EncryptionEvent != nil}
	}
	others := h.rtc.others(state.Members)

	if !state.SlotOpen {
		openSlot := &event.RTCSlotEventContent{
			Status:      event.RTCSlotOpen,
			Application: &event.RTCApplication{Type: event.RTCApplicationCall},
		}
		if state.Encrypted {
			openSlot.Encryption = &event.RTCEncryption{Type: event.RTCEncryptionPerMember}
		}
		_, err = h.Client.SendStateEvent(ctx, roomID, event.StateRTCSlot, event.RTCCallSlotID, openSlot)
		if err != nil {
			return nil, fmt.Errorf("you can't start calls here: %w", err)
		}
	}

	var transport *event.RTCTransport
	if transports, err := h.Client.RTCTransports(ctx); err == nil {
		for _, own := range transports.Transports {
			if own.Type == mautrix.RTCTransportTypeMLivekit && own.URL != "" {
				transport = &event.RTCTransport{Type: event.RTCTransportLivekit, URL: own.URL}
				break
			}
		}
	}
	for _, member := range others {
		if transport != nil {
			break
		} else if member.Transport != nil {
			transport = &event.RTCTransport{
				Type:       event.RTCTransportLivekit,
				URL:        member.Transport.URL,
				ServerName: h.rtcTokenServer(member.Transport),
			}
		}
	}
	if transport == nil {
		return nil, fmt.Errorf("your homeserver doesn't support calls, and nobody in this call is using a server you could join through")
	}

	memberID := base64.RawURLEncoding.EncodeToString(random.Bytes(16))
	call := &rtcCall{
		roomID:    roomID,
		memberID:  memberID,
		identity:  event.LivekitParticipantIdentity(h.Account.UserID, memberID),
		encrypted: state.Encrypted,
		keyIndex:  -1,
	}
	if err = h.frontends.claimCall(getFrontendID(ctx)); err != nil {
		return nil, err
	}
	loopCtx, stop := h.rtc.untilStop(log.WithContext(context.Background()))
	call.stop = stop
	h.rtc.call = call
	h.rtc.callRoom.Store(&roomID)
	fail := func(err error) (*jsoncmd.RTCJoinResponse, error) {
		h.leaveRTC(ctx)
		return nil, err
	}

	// Schedule the leave first to ensure there's never a membership without one, and a short one,
	// kept from being sent until the SFU takes over, so that if gomuks dies at any point, even
	// while joining, the membership ends within seconds rather than when a delegated one would
	shortDelayID, err := h.scheduleRTCLeave(ctx, call, rtcLeaveDelay)
	if err != nil {
		return fail(fmt.Errorf("failed to schedule leaving the call: %w", err))
	}
	call.setLeave(shortDelayID, false)
	go repeat(loopCtx, rtcRestartLeaveEvery, func(ctx context.Context) {
		h.restartRTCLeave(ctx, call)
	})
	call.membership = &event.RTCMemberEventContent{
		SlotID: event.RTCCallSlotID,
		Member: event.RTCMember{ID: memberID, Membership: event.RTCMembershipJoin},
		Application: &event.RTCApplication{
			Type:         event.RTCApplicationCall,
			Intent:       rtcIntent(video),
			Capabilities: []string{"m.render_audio", "m.render_video"},
		},
		Transports: &event.RTCMemberTransports{
			Published:    []event.RTCTransport{*transport},
			CanSubscribe: []string{event.RTCTransportLivekit},
		},
		StickyKey: memberID,
	}
	if err = h.sendRTCMembership(ctx, call); err != nil {
		return fail(fmt.Errorf("failed to join the call: %w", err))
	}
	if call.encrypted {
		go h.repeatInRTC(loopCtx, call, rtcCheckSessionEvery, func(ctx context.Context) time.Duration {
			if h.isRTCSessionOutdated(ctx, call) {
				if err := h.sendRTCMembership(ctx, call); err != nil {
					zerolog.Ctx(ctx).Err(err).Msg("Failed to resend call membership after megolm session changed")
				}
			}
			return rtcCheckSessionEvery
		})
	}
	go h.repeatInRTC(loopCtx, call, rtcRenewEvery, func(ctx context.Context) time.Duration {
		if err := h.sendRTCMembership(ctx, call); err != nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to renew call membership")
			return rtcRenewRetryEvery
		}
		return rtcRenewEvery
	})

	token, err := h.Client.RTCLivekitGetToken(ctx, &mautrix.ReqRTCLivekitGetToken{
		ServerName: transport.ServerName,
		URL:        transport.URL,
		RoomID:     roomID,
		SlotID:     event.RTCCallSlotID,
		MemberID:   memberID,
	})
	if err != nil {
		return fail(fmt.Errorf("failed to get a token for the call: %w", err))
	}

	if transport.ServerName == "" {
		// The short leave is only replaced once the SFU has the delegated one, so a crash in between
		// at worst leaves both scheduled, the later of which is for a member that's already left
		delegatedID, err := h.delegateRTCLeave(ctx, call)
		if err != nil {
			// Only the user's own homeserver can delegate, other SFUs keep restarting the short one here
			log.Debug().Err(err).Msg("Couldn't delegate leaving the call, restarting it here")
		} else {
			call.setLeave(delegatedID, true)
			h.cancelRTCLeave(ctx, shortDelayID)
		}
	}

	if len(others) == 0 {
		mentions := &event.Mentions{Room: true}
		if dmUserID, _ := h.GetDMUserID(ctx, roomID); dmUserID != "" {
			mentions = &event.Mentions{UserIDs: []id.UserID{dmUserID}}
		}
		err = h.sendRTCInvite(ctx, roomID, &event.RTCInviteEventContent{
			SlotID:   event.RTCCallSlotID,
			SenderTS: time.Now().UnixMilli(),
			Lifetime: rtcInviteLifetime.Milliseconds(),
			Mentions: mentions,
		})
		if err != nil {
			log.Err(err).Msg("Failed to invite the room to the call")
		} else {
			call.inviteExpires = time.Now().Add(rtcInviteLifetime)
		}
	}

	call.others = others
	if call.encrypted {
		h.rotateRTCKey(ctx, call, false)
		go h.repeatInRTC(loopCtx, call, rtcRotateKeyEvery, func(ctx context.Context) time.Duration {
			h.rotateRTCKey(ctx, call, true)
			return rtcRotateKeyEvery
		})
	}
	return &jsoncmd.RTCJoinResponse{
		MemberID:  memberID,
		URL:       transport.URL,
		Token:     token.JWT,
		Encrypted: call.encrypted,
	}, nil
}

// LeaveRTC leaves the current call if it's the one with the given member ID, so that a late leave
// doesn't end a call joined since.
func (h *HiClient) LeaveRTC(ctx context.Context, memberID string) {
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	if h.rtc.call != nil && h.rtc.call.memberID == memberID {
		h.leaveRTC(ctx)
	}
}

// restartRTCLeave restarts the scheduled leave if the SFU isn't handling it, or leaves the call if
// the frontend in it has disappeared, which the SFU would notice otherwise.
func (h *HiClient) restartRTCLeave(ctx context.Context, call *rtcCall) {
	delayID := call.restartDelayID.Load()
	if delayID == nil {
		return
	} else if h.frontends.callOwnerGone() {
		h.leaveAbandonedRTC(ctx, call)
		return
	}
	_, err := h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: *delayID, Action: event.DelayActionRestart})
	// It may have been replaced during the request
	if err != nil && ctx.Err() == nil && call.restartDelayID.Load() == delayID {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to restart leaving the call")
	}
}

// leaveAbandonedRTC leaves a call whose frontend has disappeared, unless the call was left or the
// SFU took over noticing that while waiting for the lock.
func (h *HiClient) leaveAbandonedRTC(ctx context.Context, call *rtcCall) {
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	if h.rtc.call != call || call.restartDelayID.Load() == nil || !h.frontends.callOwnerGone() {
		return
	}
	zerolog.Ctx(ctx).Warn().Msg("Leaving call as the frontend that was in it is gone")
	h.leaveRTC(ctx)
}

// ResumeRTC makes the calling frontend the one that's in the current call and returns the media keys,
// or fails if the call has ended.
func (h *HiClient) ResumeRTC(ctx context.Context, memberID string) (*jsoncmd.RTCResumeResponse, error) {
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || call.memberID != memberID {
		return nil, fmt.Errorf("the call has ended")
	} else if err := h.frontends.claimCall(getFrontendID(ctx)); err != nil {
		return nil, err
	}
	resp := &jsoncmd.RTCResumeResponse{Keys: []jsoncmd.RTCKey{}}
	for _, keys := range call.keys {
		resp.Keys = append(resp.Keys, keys...)
	}
	return resp, nil
}

// rtcTokenServer returns the server to get tokens for an SFU from, which is left out for the
// user's own homeserver, as MSC4195 does in member events.
func (h *HiClient) rtcTokenServer(transport *event.RTCTransport) string {
	if transport.ServerName == h.Account.UserID.Homeserver() {
		return ""
	}
	return transport.ServerName
}

// SubscribeRTC gets a token for the SFU that other members of the call in a room publish on, to
// subscribe to their media, as MSC4195 has members publish on their own homeservers' SFUs.
func (h *HiClient) SubscribeRTC(ctx context.Context, roomID id.RoomID, transport *event.RTCTransport) (*mautrix.RespRTCLivekitGetToken, error) {
	if transport == nil || transport.URL == "" {
		return nil, fmt.Errorf("missing transport")
	}
	h.rtc.lock.Lock()
	call := h.rtc.call
	h.rtc.lock.Unlock()
	if call == nil || call.roomID != roomID {
		return nil, fmt.Errorf("not in this room's call")
	}
	return h.Client.RTCLivekitGetToken(ctx, &mautrix.ReqRTCLivekitGetToken{
		ServerName: h.rtcTokenServer(transport),
		URL:        transport.URL,
		RoomID:     roomID,
		SlotID:     event.RTCCallSlotID,
		MemberID:   call.memberID,
	})
}

// SetRTCVideo updates whether the user is sending video in the call with the given member ID,
// which MSC4196 suggests disclosing as the membership's intent.
func (h *HiClient) SetRTCVideo(ctx context.Context, memberID string, video bool) error {
	ctx, cancel := h.rtc.untilStop(ctx)
	defer cancel()
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || call.memberID != memberID || call.membership.Application.Intent == rtcIntent(video) {
		return nil
	}
	prevIntent := call.membership.Application.Intent
	call.membership.Application.Intent = rtcIntent(video)
	err := h.sendRTCMembership(ctx, call)
	if err != nil {
		call.membership.Application.Intent = prevIntent
	}
	return err
}

func (h *HiClient) leaveRTC(ctx context.Context) {
	call := h.rtc.call
	if call == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	defer context.AfterFunc(h.rtc.stopCtx, func() {
		time.AfterFunc(rtcStopTimeout, cancel)
	})()
	h.rtc.call = nil
	if h.rtc.leftIdentities == nil {
		h.rtc.leftIdentities = make(map[string]bool)
	}
	h.rtc.leftIdentities[call.identity] = true
	h.rtc.callRoom.Store(nil)
	h.frontends.releaseCall()
	call.stop()
	if call.useKey != nil {
		call.useKey.Stop()
	}
	if call.retryKeySend != nil {
		call.retryKeySend.Stop()
	}
	log := zerolog.Ctx(ctx)
	h.rtc.stateLock.Lock()
	state := h.rtc.sent[call.roomID]
	h.rtc.stateLock.Unlock()

	// Only while it still rings, as withdrawing tells those who didn't answer that they missed the call,
	// which they didn't if they answered or declined it, and ones that rang out already said so
	if time.Now().Before(call.inviteExpires) && len(call.others) == 0 && (state == nil || !state.Declined) {
		err := h.sendRTCInvite(ctx, call.roomID, &event.RTCInviteEventContent{})
		if err != nil {
			log.Err(err).Msg("Failed to withdraw the call invite")
		}
	}
	if call.delayID != "" {
		action := event.DelayActionCancel
		if call.memberEventID != "" {
			// With a reason of its own rather than the scheduled leave's, falling back to that
			code := event.RTCLeaveCodeLeave
			if state != nil && !state.SlotOpen {
				code = event.RTCLeaveCodeSlotClosed
			}
			_, _, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, rtcLeave(call, code), event.MaxStickyDuration, 0)
			if err != nil {
				log.Err(err).Msg("Failed to leave the call, sending the scheduled leave instead")
				action = event.DelayActionSend
			}
		} else {
			action = event.DelayActionSend
		}
		_, err := h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: call.delayID, Action: action})
		if err != nil {
			log.Err(err).Msg("Failed to leave the call")
		}
	}
}

// stopRTC leaves the call and stops tracking calls, for when the client stops.
func (h *HiClient) stopRTC() {
	h.rtc.stop()
	h.rtc.lock.Lock()
	h.leaveRTC(h.Log.WithContext(context.Background()))
	h.rtc.lock.Unlock()
	h.rtc.stateLock.Lock()
	defer h.rtc.stateLock.Unlock()
	for _, timer := range h.rtc.expiryTimers {
		timer.Stop()
	}
	h.rtc.sent = nil
	h.rtc.expiryTimers = nil
}

func (h *HiClient) DeclineRTC(ctx context.Context, roomID id.RoomID, inviteID id.EventID) error {
	_, _, err := h.sendRTCEvent(ctx, roomID, event.EventUnstableRTCDecline, &event.RTCDeclineEventContent{
		RelatesTo: event.RelatesTo{Type: event.RelReference, EventID: inviteID},
		StickyKey: inviteID.String(),
	}, event.RTCInviteMaxLifetime, 0)
	return err
}

func repeat(ctx context.Context, every time.Duration, fn func(context.Context)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fn(ctx)
		}
	}
}

// repeatInRTC repeats fn with the lock held, until the call is left. fn returns how long to wait before the next time.
func (h *HiClient) repeatInRTC(ctx context.Context, call *rtcCall, wait time.Duration, fn func(context.Context) time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		h.rtc.lock.Lock()
		// It may have been left while waiting for the lock
		if h.rtc.call == call {
			wait = fn(ctx)
		}
		h.rtc.lock.Unlock()
	}
}

func (rs *rtcState) others(members []*jsoncmd.RTCMember) []*jsoncmd.RTCMember {
	return slices.DeleteFunc(slices.Clone(members), func(member *jsoncmd.RTCMember) bool {
		return rs.leftIdentities[member.Identity] || (rs.call != nil && member.Identity == rs.call.identity)
	})
}

// rtcMembersChanged rotates the media key when members leave or join, and leaves the call if the user's own
// membership ended, e.g. because the SFU noticed that the frontend is gone or the slot was closed. It reads the latest
// state instead of taking members as a parameter, because calls to it may run out of order.
func (h *HiClient) rtcMembersChanged(ctx context.Context, roomID id.RoomID) {
	ctx, cancel := h.rtc.untilStop(ctx)
	defer cancel()
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || call.roomID != roomID {
		return
	}
	h.rtc.stateLock.Lock()
	state := h.rtc.sent[roomID]
	h.rtc.stateLock.Unlock()
	if state == nil {
		return
	}
	if slices.ContainsFunc(state.Members, func(member *jsoncmd.RTCMember) bool { return member.Identity == call.identity }) {
		call.seenOwnMembership = true
	} else if call.seenOwnMembership {
		zerolog.Ctx(ctx).Info().Bool("slot_open", state.SlotOpen).Msg("Leaving call as the user's membership has ended")
		h.leaveRTC(ctx)
		return
	}
	others := h.rtc.others(state.Members)
	hasIdentity := func(list []*jsoncmd.RTCMember) func(*jsoncmd.RTCMember) bool {
		return func(member *jsoncmd.RTCMember) bool {
			return slices.ContainsFunc(list, func(other *jsoncmd.RTCMember) bool { return other.Identity == member.Identity })
		}
	}
	joined := slices.DeleteFunc(slices.Clone(others), hasIdentity(call.others))
	anyLeft := slices.ContainsFunc(call.others, func(member *jsoncmd.RTCMember) bool { return !hasIdentity(others)(member) })
	call.others = others
	if len(joined) > 0 {
		call.inviteExpires = time.Time{}
	}
	if !call.encrypted {
		return
	}

	pending := call.pending
	call.pending = nil
	for _, key := range pending {
		h.useRTCKey(ctx, call, key)
	}
	if !anyLeft && len(joined) == 0 {
		return
	} else if !anyLeft && time.Since(call.keyCreated) < rtcRotationGracePeriod {
		h.sendRTCKey(ctx, call)
	} else {
		h.rotateRTCKey(ctx, call, true)
	}
}

// emitRTCKey sends a media key to the frontend and stores it in case the frontend misses it.
func (h *HiClient) emitRTCKey(call *rtcCall, key jsoncmd.RTCKey) {
	keys := slices.DeleteFunc(call.keys[key.Identity], func(other jsoncmd.RTCKey) bool { return other.Index == key.Index })
	if key.Use {
		for i := range keys {
			keys[i].Use = false
		}
	}
	keys = append(keys, key)
	if call.keys == nil {
		call.keys = make(map[string][]jsoncmd.RTCKey)
	}
	call.keys[key.Identity] = keys[max(0, len(keys)-rtcMaxStoredKeys):]
	h.EventHandler(&key)
}

func (h *HiClient) rotateRTCKey(ctx context.Context, call *rtcCall, delayUse bool) {
	call.key = random.Bytes(32)
	call.keyIndex = (call.keyIndex + 1) % 256
	call.keyCreated = time.Now()
	call.keySentTo = make(map[string]bool)
	ownKey := jsoncmd.RTCKey{RoomID: call.roomID, Identity: call.identity, Index: call.keyIndex, Key: call.key, Use: !delayUse}
	h.emitRTCKey(call, ownKey)
	h.sendRTCKey(ctx, call)

	if call.useKey != nil {
		call.useKey.Stop()
	}
	if delayUse {
		call.useKey = time.AfterFunc(rtcUseKeyDelay, func() {
			h.rtc.lock.Lock()
			defer h.rtc.lock.Unlock()
			if h.rtc.call == call && call.keyIndex == ownKey.Index {
				ownKey.Use = true
				h.emitRTCKey(call, ownKey)
			}
		})
	}
}

// rtcMemberSenderKey returns the identity key of the device that sent a member event,
// which is the only device keys are exchanged with.
func (h *HiClient) rtcMemberSenderKey(ctx context.Context, roomID id.RoomID, member *jsoncmd.RTCMember) (id.SenderKey, error) {
	session, err := h.CryptoStore.GetGroupSession(ctx, roomID, member.SessionID)
	if err != nil {
		return "", fmt.Errorf("failed to get megolm session of member event: %w", err)
	} else if session == nil {
		return "", fmt.Errorf("megolm session of member event not found")
	}
	return session.SenderKey, nil
}

func (h *HiClient) calculateRTCMemberLocalContent(ctx context.Context, dbEvt *database.Event, evt *event.Event) *database.LocalContent {
	_ = evt.Content.ParseRaw(evt.Type)
	content, ok := evt.Content.Parsed.(*event.RTCMemberEventContent)
	if !ok || content.Member.Membership != event.RTCMembershipJoin {
		return dbEvt.LocalContent
	}
	previous, err := h.DB.Event.GetStickyBetween(
		ctx, dbEvt.RoomID, event.EventRTCMember,
		dbEvt.Timestamp.Add(-event.MaxStickyDuration), dbEvt.Timestamp.Time,
	)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Stringer("event_id", dbEvt.ID).Msg("Failed to get earlier call memberships")
		return dbEvt.LocalContent
	}
	return rtcMemberLocalContent(dbEvt, content, previous)
}

func rtcMemberLocalContent(evt *database.Event, content *event.RTCMemberEventContent, previous []*database.Event) *database.LocalContent {
	renewed, start := rtcJoinKind(evt, content, previous)
	pushRuleID := evt.LocalContent.GetPushRuleID()
	if renewed == nil && !start && pushRuleID == "" {
		return nil
	}
	local := &database.LocalContent{
		PushRuleID: pushRuleID,
		RTCRenewal: renewed != nil,
		RTCStart:   start,
	}
	if renewed != nil {
		local.RTCJoinedAt = rtcJoinedAt(renewed)
	}
	return local
}

func rtcJoinedAt(evt *database.Event) jsontime.UnixMilli {
	if evt.LocalContent != nil && !evt.LocalContent.RTCJoinedAt.IsZero() {
		return evt.LocalContent.RTCJoinedAt
	}
	return evt.Timestamp
}

// rtcJoinKind returns the event whose membership a join renews, if any, and whether the join starts the call,
// given the memberships before it.
func rtcJoinKind(evt *database.Event, content *event.RTCMemberEventContent, previous []*database.Event) (renewed *database.Event, start bool) {
	start = true
	for _, latest := range latestRTCMembers(previous) {
		prev, prevContent := latest.evt, latest.content
		if prev.RedactedBy != "" || prevContent.SlotID != content.SlotID ||
			prevContent.Member.Membership != event.RTCMembershipJoin || !rtcExpiry(prev).After(evt.Timestamp.Time) {
			continue
		}
		if prev.Sender == evt.Sender && prevContent.Member.ID == content.Member.ID {
			return prev, false
		}
		start = false
	}
	return nil, start
}

func recalculateRTCMembers(events []*database.Event, firstDecrypted, lastDecrypted time.Time) (changed []*database.Event) {
	affectedUntil := lastDecrypted.Add(event.MaxStickyDuration)
	for _, evt := range events {
		if evt.Timestamp.Before(firstDecrypted) {
			continue
		} else if evt.Timestamp.After(affectedUntil) {
			break
		}
		content := parseRTCContent[event.RTCMemberEventContent](evt, event.EventRTCMember)
		if content == nil || content.Member.Membership != event.RTCMembershipJoin {
			continue
		}
		var previous []*database.Event
		for _, prev := range events {
			if !prev.Timestamp.Before(evt.Timestamp.Time) {
				break
			} else if prev.Timestamp.After(evt.Timestamp.Add(-event.MaxStickyDuration)) {
				previous = append(previous, prev)
			}
		}
		local := rtcMemberLocalContent(evt, content, previous)
		oldLocal, newLocal := ptr.Val(evt.LocalContent), ptr.Val(local)
		if oldLocal.RTCRenewal == newLocal.RTCRenewal && oldLocal.RTCStart == newLocal.RTCStart &&
			oldLocal.RTCJoinedAt.Equal(newLocal.RTCJoinedAt.Time) {
			continue
		}
		evt.LocalContent = local
		changed = append(changed, evt)
		// Renewals inherit the join time, so changes can affect events beyond the decrypted ones
		if until := evt.Timestamp.Add(event.MaxStickyDuration); until.After(affectedUntil) {
			affectedUntil = until
		}
	}
	return changed
}

// rtcMembersDecrypted corrects the local content of member events that was calculated without the
// newly decrypted events, and returns the events that changed.
func (h *HiClient) rtcMembersDecrypted(ctx context.Context, roomID id.RoomID, decrypted []*database.Event) []*database.Event {
	var first, last time.Time
	for _, evt := range decrypted {
		if evt.GetType().Type != event.EventRTCMember.Type || evt.StickyDuration.Duration <= 0 {
			continue
		}
		if first.IsZero() || evt.Timestamp.Before(first) {
			first = evt.Timestamp.Time
		}
		if evt.Timestamp.After(last) {
			last = evt.Timestamp.Time
		}
	}
	if first.IsZero() {
		return nil
	}
	var changed []*database.Event
	err := h.DB.DoTxn(ctx, nil, func(ctx context.Context) error {
		events, err := h.DB.Event.GetStickyBetween(
			ctx, roomID, event.EventRTCMember, first.Add(-event.MaxStickyDuration), time.UnixMilli(math.MaxInt64),
		)
		if err != nil {
			return fmt.Errorf("failed to get call memberships: %w", err)
		}
		changed = recalculateRTCMembers(events, first, last)
		for _, evt := range changed {
			if err = h.DB.Event.UpdateLocalContent(ctx, evt); err != nil {
				return fmt.Errorf("failed to update local content of %s: %w", evt.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Stringer("room_id", roomID).Msg("Failed to recalculate call memberships after decryption")
		return nil
	}
	return changed
}

func isRTCDeviceTrusted(trust id.TrustState) bool {
	return trust >= id.TrustStateCrossSignedTOFU
}

// syncDeviceLists makes sure that the stored device lists of the given users are up to date,
// and returns the users whose devices couldn't be fetched.
func (h *HiClient) syncDeviceLists(ctx context.Context, userIDs []id.UserID) ([]id.UserID, error) {
	tracked, err := h.CryptoStore.FilterTrackedUsers(ctx, userIDs)
	if err != nil {
		return userIDs, fmt.Errorf("failed to check which users are tracked: %w", err)
	}
	outdated, err := h.CryptoStore.GetOutdatedTrackedUsers(ctx)
	if err != nil {
		return userIDs, fmt.Errorf("failed to get outdated users: %w", err)
	}
	toFetch := slices.DeleteFunc(slices.Clone(userIDs), func(userID id.UserID) bool {
		return slices.Contains(tracked, userID) && !slices.Contains(outdated, userID)
	})
	if len(toFetch) == 0 {
		return nil, nil
	}
	fetched, err := h.Crypto.FetchKeys(ctx, toFetch, true)
	if err != nil {
		return toFetch, err
	}
	return slices.DeleteFunc(toFetch, func(userID id.UserID) bool {
		_, ok := fetched[userID]
		return ok
	}), nil
}

// sendRTCKey sends the current media key to the members who don't have it yet, and retries later if it fails.
func (h *HiClient) sendRTCKey(ctx context.Context, call *rtcCall) {
	if call.retryKeySend != nil {
		call.retryKeySend.Stop()
	}
	err := h.trySendRTCKey(ctx, call)
	if err == nil {
		call.keySendFailures = 0
		return
	}
	delay := min(rtcKeyRetryMinDelay<<min(call.keySendFailures, 10), rtcKeyRetryMaxDelay)
	call.keySendFailures++
	zerolog.Ctx(ctx).Err(err).Stringer("retry_in", delay).Msg("Failed to send call key to all members")
	ctx = context.WithoutCancel(ctx)
	call.retryKeySend = time.AfterFunc(delay, func() {
		ctx, cancel := h.rtc.untilStop(ctx)
		defer cancel()
		h.rtc.lock.Lock()
		defer h.rtc.lock.Unlock()
		if h.rtc.call == call {
			h.sendRTCKey(ctx, call)
		}
	})
}

func (h *HiClient) trySendRTCKey(ctx context.Context, call *rtcCall) error {
	recipients := slices.DeleteFunc(slices.Clone(call.others), func(member *jsoncmd.RTCMember) bool {
		return call.keySentTo[member.Identity]
	})
	if len(recipients) == 0 {
		return nil
	}
	userIDs := make([]id.UserID, 0, len(recipients))
	for _, member := range recipients {
		if !slices.Contains(userIDs, member.UserID) {
			userIDs = append(userIDs, member.UserID)
		}
	}
	// Olm messages can be sent to devices that no longer exist, so the ones in the store can only be used
	// if the list is known to be up to date
	unsynced, syncErr := h.syncDeviceLists(ctx, userIDs)
	var errs []error
	if len(unsynced) > 0 {
		errs = append(errs, fmt.Errorf("failed to sync device lists of %v: %w", unsynced, cmp.Or(syncErr, errNoDeviceList)))
	}

	content := &event.Content{Parsed: &event.RTCEncryptionKeyEventContent{
		RoomID:   call.roomID,
		MemberID: call.memberID,
		MediaKey: event.RTCMediaKey{Index: call.keyIndex, Key: base64.RawStdEncoding.EncodeToString(call.key)},
	}}
	messages := make(map[id.UserID]map[id.DeviceID]*event.Content)
	recipientDevices := make(map[string]*id.Device)
	for _, member := range recipients {
		if slices.Contains(unsynced, member.UserID) {
			continue
		}
		device, err := h.getRTCRecipientDevice(ctx, call.roomID, member)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to get device of %s: %w", member.UserID, err))
			continue
		} else if device == nil {
			zerolog.Ctx(ctx).Debug().
				Stringer("user_id", member.UserID).
				Str("member_id", member.MemberID).
				Msg("Not sending call key to member whose device was deleted or isn't cross-signed")
			continue
		}
		if messages[member.UserID] == nil {
			messages[member.UserID] = make(map[id.DeviceID]*event.Content)
		}
		messages[member.UserID][device.DeviceID] = content
		recipientDevices[member.Identity] = device
	}
	if len(messages) == 0 {
		return errors.Join(errs...)
	}
	encrypted, err := h.Crypto.EncryptToDevices(ctx, event.ToDeviceRTCEncryptionKey, &mautrix.ReqSendToDevice{Messages: messages})
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("failed to encrypt: %w", err))...)
	}
	_, err = h.Client.SendToDevice(ctx, event.ToDeviceEncrypted, encrypted)
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("failed to send: %w", err))...)
	}
	for identity, device := range recipientDevices {
		// Devices that an olm session couldn't be created with are left out
		if encrypted.Messages[device.UserID][device.DeviceID] == nil {
			errs = append(errs, fmt.Errorf("no olm session with %s/%s", device.UserID, device.DeviceID))
		} else {
			call.keySentTo[identity] = true
		}
	}
	return errors.Join(errs...)
}

// getRTCRecipientDevice returns the device to send media keys to for a member, or nil if
// it no longer exists or isn't trusted. The user's device list must be up to date.
func (h *HiClient) getRTCRecipientDevice(ctx context.Context, roomID id.RoomID, member *jsoncmd.RTCMember) (*id.Device, error) {
	senderKey, err := h.rtcMemberSenderKey(ctx, roomID, member)
	if err != nil {
		return nil, err
	}
	// Unlike finding the device by key, this doesn't include deleted ones
	devices, err := h.CryptoStore.GetDevices(ctx, member.UserID)
	if err != nil {
		return nil, err
	}
	for _, device := range devices {
		if device.IdentityKey != senderKey {
			continue
		}
		trust, err := h.Crypto.ResolveTrustContext(ctx, device)
		if err != nil {
			return nil, err
		} else if !isRTCDeviceTrusted(trust) {
			return nil, nil
		}
		return device, nil
	}
	return nil, nil
}

func (h *HiClient) handleRTCKey(ctx context.Context, evt *crypto.DecryptedOlmEvent, content *event.RTCEncryptionKeyEventContent) {
	log := zerolog.Ctx(ctx).With().Stringer("sender", evt.Sender).Stringer("room_id", content.RoomID).Logger()
	ctx = log.WithContext(ctx)
	if callRoom := h.rtc.callRoom.Load(); callRoom == nil || *callRoom != content.RoomID {
		log.Debug().Msg("Ignoring call key for a call that wasn't joined with rtc_join")
		return
	}
	trusted, err := h.isRTCKeyTrusted(ctx, evt)
	if err != nil {
		log.Err(err).Msg("Failed to check if call key is from a trusted device")
		return
	} else if !trusted {
		log.Warn().Msg("Dropping call key from device that's unknown or isn't cross-signed")
		return
	}
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || !call.encrypted || content.RoomID != call.roomID {
		log.Debug().Msg("Dropping call key for another call")
		return
	}
	h.useRTCKey(ctx, call, &rtcKey{sender: evt.Sender, senderKey: evt.SenderKey, content: content})
}

// isRTCKeyTrusted checks the device that sent a media key. Device keys bundled in the
// event are enough if the user's cross-signing keys are known.
func (h *HiClient) isRTCKeyTrusted(ctx context.Context, evt *crypto.DecryptedOlmEvent) (bool, error) {
	device := evt.SenderDevice
	if device != nil {
		trust, err := h.Crypto.ResolveTrustContextWithKeys(ctx, device, evt.SenderDeviceKeys)
		if err != nil || isRTCDeviceTrusted(trust) {
			return err == nil, err
		}
	}
	unsynced, err := h.syncDeviceLists(ctx, []id.UserID{evt.Sender})
	if err != nil {
		return false, err
	} else if len(unsynced) > 0 {
		return false, errNoDeviceList
	}
	if device == nil {
		device, err = h.CryptoStore.FindDeviceByKey(ctx, evt.Sender, evt.SenderKey)
		if err != nil || device == nil || device.Deleted || device.SigningKey != evt.Keys.Ed25519 {
			return false, err
		}
	}
	trust, err := h.Crypto.ResolveTrustContextWithKeys(ctx, device, evt.SenderDeviceKeys)
	return err == nil && isRTCDeviceTrusted(trust), err
}

func (h *HiClient) useRTCKey(ctx context.Context, call *rtcCall, key *rtcKey) {
	index := key.content.MediaKey.Index
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(key.content.MediaKey.Key, "="))
	log := zerolog.Ctx(ctx).With().Stringer("sender", key.sender).Str("member_id", key.content.MemberID).Int("index", index).Logger()
	if err != nil || len(data) == 0 || index < 0 || index > 255 {
		log.Warn().Err(err).Msg("Dropping malformed call key")
		return
	}
	i := slices.IndexFunc(call.others, func(member *jsoncmd.RTCMember) bool {
		return member.UserID == key.sender && member.MemberID == key.content.MemberID
	})
	if i < 0 {
		log.Debug().Msg("Holding call key until the sender's member event arrives")
		call.pending = append(call.pending, key)
		if len(call.pending) > 64 {
			call.pending = call.pending[len(call.pending)-64:]
		}
		return
	}
	member := call.others[i]
	memberKey, err := h.rtcMemberSenderKey(ctx, call.roomID, member)
	if err != nil {
		log.Err(err).Msg("Dropping call key as the device of the member event couldn't be checked")
		return
	} else if memberKey != key.senderKey {
		log.Warn().
			Stringer("key_sender_key", key.senderKey).
			Stringer("member_sender_key", memberKey).
			Msg("Dropping call key from a different device than the member event")
		return
	}
	log.Debug().Str("identity", member.Identity).Msg("Using call key")
	h.emitRTCKey(call, jsoncmd.RTCKey{RoomID: call.roomID, Identity: member.Identity, Index: index, Key: data})
}
