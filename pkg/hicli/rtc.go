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
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"go.mau.fi/util/jsontime"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
)

const (
	rtcRenewEvery = 50 * time.Minute

	// MSC4195 recommends at least an hour for delegated leaves
	rtcDelegatedLeaveDelay = time.Hour
	rtcLeaveDelay          = 15 * time.Second
	rtcRestartLeaveEvery   = 5 * time.Second

	rtcInviteLifetime = 90 * time.Second

	rtcUseKeyDelay = 5 * time.Second
	// MSC4143 suggests rotating keys periodically too, to limit what a leaked key exposes
	rtcRotateKeyEvery = 30 * time.Minute
	// Members who join within this time of a rotation get the current key instead of a new rotation
	rtcRotationGracePeriod = 10 * time.Second
)

type rtcState struct {
	lock    sync.Mutex
	call    *rtcCall
	devices map[id.EventID]*id.Device
	// The room of the call, which can be read without waiting for a join to finish
	callRoom atomic.Pointer[id.RoomID]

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
	// When the invite sent on starting the call expires, until someone answers it
	inviteExpires time.Time

	key        []byte
	keyIndex   int
	keyCreated time.Time
	useKey     *time.Timer
	others     []*jsoncmd.RTCMember
	// Keys received before the sender's member event
	pending []*rtcKey
}

type rtcKey struct {
	sender   id.UserID
	device   id.DeviceID
	memberID string
	content  *event.RTCEncryptionKeyEventContent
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
	for _, latest := range latestPerKey(sticky, event.EventRTCMember, func(content *event.RTCMemberEventContent) string {
		return content.StickyKey
	}) {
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
			JoinedAt:  evt.Timestamp,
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
		return cmp.Or(a.JoinedAt.Compare(b.JoinedAt.Time), strings.Compare(a.UserID.String(), b.UserID.String()))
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

func (h *HiClient) getRoomsWithRTC(ctx context.Context) []id.RoomID {
	rooms, err := h.DB.Event.GetRoomsWithRTC(ctx)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to get rooms with calls")
	}
	return rooms
}

// loadRoomRTC works out the call in a room, or nil if it has never had one.
func (h *HiClient) loadRoomRTC(ctx context.Context, roomID id.RoomID) (*jsoncmd.RoomRTC, error) {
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
	plEvt, err := h.DB.CurrentState.Get(ctx, roomID, event.StatePowerLevels, "")
	if err != nil {
		return nil, fmt.Errorf("failed to get power levels: %w", err)
	}
	slot := parseRTCEvent[event.RTCSlotEventContent](slotEvt, event.StateRTCSlot)
	var pl event.PowerLevelsEventContent
	if plEvt != nil {
		_ = json.Unmarshal(plEvt.Content, &pl)
	}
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
			return pl.GetUserLevel(userID) >= pl.Notifications.Room()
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
	if h.stopping {
		return nil
	}
	state, err := h.loadRoomRTC(ctx, roomID)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Stringer("room_id", roomID).Msg("Failed to work out call state")
		return nil
	}
	h.rtc.stateLock.Lock()
	defer h.rtc.stateLock.Unlock()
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
	h.rtc.sent[roomID] = state

	if timer := h.rtc.expiryTimers[roomID]; timer != nil {
		timer.Stop()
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
	if !nextExpiry.IsZero() {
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
func (h *HiClient) rtcEventsDecrypted(ctx context.Context, roomID id.RoomID, decrypted []*database.Event) {
	if slices.ContainsFunc(decrypted, affectsRTC) {
		h.emitRoomRTC(ctx, roomID)
	}
}

func (h *HiClient) emitRoomRTC(ctx context.Context, roomID id.RoomID) {
	if updated := h.updateRoomRTC(ctx, roomID, false); updated != nil {
		h.EventHandler(&jsoncmd.SyncComplete{Rooms: map[id.RoomID]*jsoncmd.SyncRoom{roomID: {RTC: updated}}})
	}
}

func (h *HiClient) sendRTCEvent(ctx context.Context, roomID id.RoomID, evtType event.Type, content any, sticky, delay time.Duration) (string, error) {
	room, err := h.DB.Room.Get(ctx, roomID)
	if err != nil {
		return "", fmt.Errorf("failed to get room metadata: %w", err)
	} else if room == nil {
		return "", fmt.Errorf("unknown room")
	}
	if room.EncryptionEvent != nil {
		if content, err = h.Encrypt(ctx, room, evtType, content); err != nil {
			return "", err
		}
		evtType = event.EventEncrypted
	}
	resp, err := h.Client.SendMessageEvent(ctx, roomID, evtType, content, mautrix.ReqSendEvent{
		UnstableDelay:          delay,
		UnstableStickyDuration: sticky,
	})
	if err != nil {
		return "", err
	} else if delay > 0 {
		return string(resp.UnstableDelayID), nil
	}
	return string(resp.EventID), nil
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
	delayID, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, rtcLeave(call, event.RTCLeaveCodeDelayedLeave), event.MaxStickyDuration, delay)
	return id.DelayID(delayID), err
}

func (h *HiClient) sendRTCMembership(ctx context.Context, call *rtcCall) error {
	eventID, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, call.membership, event.MaxStickyDuration, 0)
	if err == nil {
		call.memberEventID = id.EventID(eventID)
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
	_, err := h.sendRTCEvent(ctx, roomID, event.EventUnstableRTCInvite, invite, event.RTCInviteMaxLifetime, 0)
	return err
}

// JoinRTC joins the call in a room, starting one if there isn't one, and leaving any other call.
func (h *HiClient) JoinRTC(ctx context.Context, roomID id.RoomID, video bool) (*jsoncmd.RTCJoinResponse, error) {
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	if h.rtc.call != nil {
		h.leaveRTC(ctx)
	}
	log := zerolog.Ctx(ctx).With().Stringer("room_id", roomID).Logger()
	ctx = log.WithContext(ctx)

	state, err := h.loadRoomRTC(ctx, roomID)
	if err != nil {
		return nil, err
	} else if state == nil {
		room, err := h.DB.Room.Get(ctx, roomID)
		if err != nil || room == nil {
			return nil, fmt.Errorf("unknown room")
		}
		state = &jsoncmd.RoomRTC{Encrypted: room.EncryptionEvent != nil}
	}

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
	for _, member := range state.Members {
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
	loopCtx, stop := context.WithCancel(log.WithContext(context.Background()))
	call.stop = stop
	h.rtc.call = call
	h.rtc.callRoom.Store(&roomID)
	fail := func(err error) (*jsoncmd.RTCJoinResponse, error) {
		h.leaveRTC(ctx)
		return nil, err
	}

	// Schedule the leave first to ensure there's never a membership without one, and a short one,
	// kept from being sent until the SFU takes over, so that if Nexus dies at any point, even
	// while joining, the membership ends within seconds rather than when a delegated one would
	if call.delayID, err = h.scheduleRTCLeave(ctx, call, rtcLeaveDelay); err != nil {
		return fail(fmt.Errorf("failed to schedule leaving the call: %w", err))
	}
	restartCtx, stopRestarting := context.WithCancel(loopCtx)
	call.stop = func() {
		stopRestarting()
		stop()
	}
	shortDelayID := call.delayID
	go repeat(restartCtx, rtcRestartLeaveEvery, func(ctx context.Context) {
		_, err := h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: shortDelayID, Action: event.DelayActionRestart})
		if err != nil && ctx.Err() == nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to restart leaving the call")
		}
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
	go h.repeatInRTC(loopCtx, call, rtcRenewEvery, func(ctx context.Context) {
		if err := h.sendRTCMembership(ctx, call); err != nil {
			zerolog.Ctx(ctx).Err(err).Msg("Failed to renew call membership")
		}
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
		delegatedID, err := h.scheduleRTCLeave(ctx, call, rtcDelegatedLeaveDelay)
		if err == nil {
			_, err = h.Client.RTCLivekitDelegateDelayedLeave(ctx, &mautrix.ReqRTCLivekitDelegateDelayedLeave{
				URL:      transport.URL,
				RoomID:   roomID,
				SlotID:   event.RTCCallSlotID,
				MemberID: memberID,
				DelayID:  delegatedID,
			})
			if err != nil {
				_, _ = h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: delegatedID, Action: event.DelayActionCancel})
			}
		}
		if err != nil {
			// Only the user's own homeserver can delegate, other SFUs keep restarting the short one here
			log.Debug().Err(err).Msg("Couldn't delegate leaving the call, restarting it here")
		} else {
			stopRestarting()
			_, _ = h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: shortDelayID, Action: event.DelayActionCancel})
			call.delayID = delegatedID
		}
	}

	if len(state.Members) == 0 {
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

	call.others = rtcOthers(call, state.Members)
	if call.encrypted {
		h.rotateRTCKey(ctx, call, call.others, false)
		go h.repeatInRTC(loopCtx, call, rtcRotateKeyEvery, func(ctx context.Context) {
			h.rotateRTCKey(ctx, call, call.others, true)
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
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || call.memberID != memberID || call.membership.Application.Intent == rtcIntent(video) {
		return nil
	}
	call.membership.Application.Intent = rtcIntent(video)
	return h.sendRTCMembership(ctx, call)
}

func (h *HiClient) leaveRTC(ctx context.Context) {
	call := h.rtc.call
	if call == nil {
		return
	}
	h.rtc.call = nil
	h.rtc.callRoom.Store(nil)
	h.rtc.devices = nil
	call.stop()
	if call.useKey != nil {
		call.useKey.Stop()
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
			_, err := h.sendRTCEvent(ctx, call.roomID, event.EventRTCMember, rtcLeave(call, code), event.MaxStickyDuration, 0)
			if err != nil {
				log.Err(err).Msg("Failed to leave the call, sending the scheduled leave instead")
				action = event.DelayActionSend
			}
		}
		_, err := h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{DelayID: call.delayID, Action: action})
		if err != nil {
			log.Err(err).Msg("Failed to leave the call")
		}
	}
}

// stopRTC leaves the call and stops tracking calls, for when the client stops.
func (h *HiClient) stopRTC() {
	ctx, cancel := context.WithTimeout(h.Log.WithContext(context.Background()), 2*time.Second)
	defer cancel()
	h.rtc.lock.Lock()
	h.leaveRTC(ctx)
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
	_, err := h.sendRTCEvent(ctx, roomID, event.EventUnstableRTCDecline, &event.RTCDeclineEventContent{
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

// repeatInRTC repeats fn with the lock held, until the call is left.
func (h *HiClient) repeatInRTC(ctx context.Context, call *rtcCall, every time.Duration, fn func(context.Context)) {
	repeat(ctx, every, func(ctx context.Context) {
		h.rtc.lock.Lock()
		defer h.rtc.lock.Unlock()
		// It may have been left while waiting for the lock
		if h.rtc.call == call {
			fn(ctx)
		}
	})
}

func rtcOthers(call *rtcCall, members []*jsoncmd.RTCMember) []*jsoncmd.RTCMember {
	return slices.DeleteFunc(slices.Clone(members), func(member *jsoncmd.RTCMember) bool {
		return member.Identity == call.identity
	})
}

// rtcMembersChanged rotates the media key when members leave or join. It reads the latest
// state instead of taking members as a parameter, because calls to it may run out of order.
func (h *HiClient) rtcMembersChanged(ctx context.Context, roomID id.RoomID) {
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
	members := state.Members
	others := rtcOthers(call, members)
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
		h.sendRTCKey(ctx, call, joined)
	} else {
		h.rotateRTCKey(ctx, call, others, true)
	}
}

func (h *HiClient) rotateRTCKey(ctx context.Context, call *rtcCall, recipients []*jsoncmd.RTCMember, delayUse bool) {
	call.key = random.Bytes(32)
	call.keyIndex = (call.keyIndex + 1) % 256
	call.keyCreated = time.Now()
	ownKey := &jsoncmd.RTCKey{RoomID: call.roomID, Identity: call.identity, Index: call.keyIndex, Key: call.key, Use: !delayUse}
	h.EventHandler(ownKey)
	h.sendRTCKey(ctx, call, recipients)

	if call.useKey != nil {
		call.useKey.Stop()
	}
	if delayUse {
		index := call.keyIndex
		call.useKey = time.AfterFunc(rtcUseKeyDelay, func() {
			h.rtc.lock.Lock()
			defer h.rtc.lock.Unlock()
			if h.rtc.call == call && call.keyIndex == index {
				h.EventHandler(&jsoncmd.RTCKey{RoomID: call.roomID, Identity: call.identity, Index: index, Key: call.key, Use: true})
			}
		})
	}
}

// rtcMemberDevice finds the device that sent a member event, which is the only device keys are exchanged with.
func (h *HiClient) rtcMemberDevice(ctx context.Context, roomID id.RoomID, member *jsoncmd.RTCMember) *id.Device {
	if device, ok := h.rtc.devices[member.EventID]; ok {
		return device
	}
	var device *id.Device
	if member.SessionID == "" {
		return nil
	} else if session, err := h.CryptoStore.GetGroupSession(ctx, roomID, member.SessionID); err != nil || session == nil {
		return nil
	} else if device, err = h.Crypto.GetOrFetchDeviceByKey(ctx, member.UserID, session.SenderKey); err != nil {
		return nil
	}
	if h.rtc.devices == nil {
		h.rtc.devices = make(map[id.EventID]*id.Device)
	}
	h.rtc.devices[member.EventID] = device
	return device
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
	renewal, start := rtcJoinKind(dbEvt, content, previous)
	if !renewal && !start {
		return dbEvt.LocalContent
	}
	return &database.LocalContent{
		PushRuleID: dbEvt.LocalContent.GetPushRuleID(),
		RTCRenewal: renewal,
		RTCStart:   start,
	}
}

// rtcJoinKind returns whether a join renews the sender's membership, or starts the call, given the memberships
// before it, oldest first.
func rtcJoinKind(evt *database.Event, content *event.RTCMemberEventContent, previous []*database.Event) (renewal, start bool) {
	type memberKey struct {
		sender id.UserID
		id     string
	}
	own := memberKey{evt.Sender, content.Member.ID}
	joined := make(map[memberKey]bool)
	for _, prev := range previous {
		// Redacted memberships still end earlier ones
		prevContent := parseRTCContent[event.RTCMemberEventContent](prev, event.EventRTCMember)
		if prevContent == nil || prevContent.SlotID != content.SlotID {
			continue
		}
		key := memberKey{prev.Sender, prevContent.Member.ID}
		isJoin := prev.RedactedBy == "" && prevContent.Member.Membership == event.RTCMembershipJoin
		joined[key] = isJoin && rtcExpiry(prev).After(evt.Timestamp.Time)
	}
	// Only while still joined, as rejoining with the same member ID, after leaving or expiring, is a new join
	if joined[own] {
		return true, false
	}
	for _, isJoined := range joined {
		if isJoined {
			return false, false
		}
	}
	return false, true
}

func (h *HiClient) rtcDeviceVerified(ctx context.Context, device *id.Device) bool {
	if device == nil {
		return false
	}
	trust, err := h.Crypto.ResolveTrustContext(ctx, device)
	return err == nil && trust >= id.TrustStateCrossSignedTOFU
}

func (h *HiClient) sendRTCKey(ctx context.Context, call *rtcCall, recipients []*jsoncmd.RTCMember) {
	content := &event.Content{Parsed: &event.RTCEncryptionKeyEventContent{
		RoomID:   call.roomID,
		MemberID: call.memberID,
		MediaKey: event.RTCMediaKey{Index: call.keyIndex, Key: base64.RawStdEncoding.EncodeToString(call.key)},
	}}
	messages := make(map[id.UserID]map[id.DeviceID]*event.Content)
	for _, member := range recipients {
		device := h.rtcMemberDevice(ctx, call.roomID, member)
		if !h.rtcDeviceVerified(ctx, device) {
			zerolog.Ctx(ctx).Debug().
				Stringer("user_id", member.UserID).
				Str("member_id", member.MemberID).
				Msg("Not sending call key to member without a verified device")
			continue
		}
		if messages[member.UserID] == nil {
			messages[member.UserID] = make(map[id.DeviceID]*event.Content)
		}
		messages[member.UserID][device.DeviceID] = content
	}
	if len(messages) == 0 {
		return
	}
	_, err := h.SendToDevice(ctx, event.ToDeviceRTCEncryptionKey, &mautrix.ReqSendToDevice{Messages: messages}, true)
	if err != nil {
		zerolog.Ctx(ctx).Err(err).Msg("Failed to send call key")
	}
}

func (h *HiClient) handleRTCKey(ctx context.Context, evt *event.Event, device *id.Device, senderKey id.SenderKey) {
	log := zerolog.Ctx(ctx).With().Stringer("sender", evt.Sender).Logger()
	ctx = log.WithContext(ctx)
	content, ok := evt.Content.Parsed.(*event.RTCEncryptionKeyEventContent)
	if !ok {
		return
	}
	// Olm decryption doesn't fetch unknown devices, which a new member's often is
	if device == nil {
		var err error
		device, err = h.Crypto.GetOrFetchDeviceByKey(ctx, evt.Sender, senderKey)
		if err != nil || device == nil {
			log.Warn().Err(err).Msg("Dropping call key from unknown device")
			return
		}
	}
	h.rtc.lock.Lock()
	defer h.rtc.lock.Unlock()
	call := h.rtc.call
	if call == nil || !call.encrypted || content.RoomID != call.roomID {
		log.Debug().Stringer("room_id", content.RoomID).Msg("Dropping call key for another call")
		return
	} else if !h.rtcDeviceVerified(ctx, device) {
		log.Warn().Stringer("device_id", device.DeviceID).Msg("Dropping call key from device that isn't cross-signed")
		return
	}
	h.useRTCKey(ctx, call, &rtcKey{sender: evt.Sender, device: device.DeviceID, memberID: content.MemberID, content: content})
}

func (h *HiClient) useRTCKey(ctx context.Context, call *rtcCall, key *rtcKey) {
	index := key.content.MediaKey.Index
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(key.content.MediaKey.Key, "="))
	log := zerolog.Ctx(ctx).With().Stringer("sender", key.sender).Str("member_id", key.memberID).Int("index", index).Logger()
	if err != nil || len(data) == 0 || index < 0 || index > 255 {
		log.Warn().Err(err).Msg("Dropping malformed call key")
		return
	}
	i := slices.IndexFunc(call.others, func(member *jsoncmd.RTCMember) bool {
		return member.UserID == key.sender && member.MemberID == key.memberID
	})
	if i < 0 {
		log.Debug().Msg("Holding call key until the sender's member event arrives")
		if len(call.pending) < 64 {
			call.pending = append(call.pending, key)
		}
		return
	}
	member := call.others[i]
	if device := h.rtcMemberDevice(ctx, call.roomID, member); device == nil || device.DeviceID != key.device {
		log.Warn().
			Stringer("key_device_id", key.device).
			Any("member_device", device).
			Msg("Dropping call key from a different device than the member event")
		return
	}
	log.Debug().Str("identity", member.Identity).Msg("Using call key")
	h.EventHandler(&jsoncmd.RTCKey{RoomID: call.roomID, Identity: member.Identity, Index: index, Key: data})
}
