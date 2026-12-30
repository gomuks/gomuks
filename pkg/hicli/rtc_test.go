// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/database"
)

var (
	rtcNow     = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	rtcOpen    = &event.RTCSlotEventContent{Status: event.RTCSlotOpen, Application: &event.RTCApplication{Type: event.RTCApplicationCall}}
	rtcRowID   = 0
	rtcSelf    = id.UserID("@self:example.com")
	rtcAlice   = id.UserID("@alice:example.com")
	rtcBob     = id.UserID("@bob:example.com")
	rtcJoined  = func(id.UserID) event.Membership { return "" }
	rtcCanPing = func(id.UserID) bool { return true }
)

func rtcEvent(sender id.UserID, evtType event.Type, age time.Duration, content any) *database.Event {
	rtcRowID++
	data, _ := json.Marshal(content)
	return &database.Event{
		ID:             id.EventID(fmt.Sprintf("$event%d", rtcRowID)),
		Sender:         sender,
		Type:           evtType.Type,
		Content:        data,
		Timestamp:      jsontime.UM(rtcNow.Add(-age)),
		StickyDuration: jsontime.MS(time.Hour),
	}
}

func rtcMemberEvent(sender id.UserID, memberID string, membership event.RTCMembership, age time.Duration) *database.Event {
	return rtcEvent(sender, event.EventRTCMember, age, &event.RTCMemberEventContent{
		SlotID:      event.RTCCallSlotID,
		Member:      event.RTCMember{ID: memberID, Membership: membership},
		Application: &event.RTCApplication{Type: event.RTCApplicationCall},
		StickyKey:   memberID,
	})
}

func rtcMembers(state ...*database.Event) (members []string) {
	for _, member := range rtcRoomState(rtcSelf, rtcNow, rtcOpen, false, state, rtcJoined, rtcCanPing).Members {
		members = append(members, member.UserID.String()+"/"+member.MemberID)
	}
	return
}

func TestRTCMembersKeepLatestPerKey(t *testing.T) {
	if got, want := rtcMembers(
		// Left since
		rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 2*time.Minute),
		rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, time.Minute),
		// Rejoined since
		rtcMemberEvent(rtcAlice, "b", event.RTCMembershipLeave, time.Minute),
		rtcMemberEvent(rtcAlice, "b", event.RTCMembershipJoin, time.Second),
		// The same key, from someone else
		rtcMemberEvent(rtcBob, "a", event.RTCMembershipJoin, time.Minute),
	), []string{"@bob:example.com/a", "@alice:example.com/b"}; !slices.Equal(got, want) {
		t.Errorf("members = %v, want %v", got, want)
	}
}

func TestRTCMembersIgnoreInvalid(t *testing.T) {
	otherApp := rtcMemberEvent(rtcBob, "c", event.RTCMembershipJoin, time.Minute)
	otherApp.Content = json.RawMessage(`{"slot_id":"m.call#room","member":{"id":"c","membership":"join"},"application":{"type":"m.game"},"sticky_key":"c"}`)
	if got := rtcMembers(
		rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 2*time.Hour),
		otherApp,
	); len(got) != 0 {
		t.Errorf("members from expired or other-application events = %v, want none", got)
	}
	// Without an open slot, nobody's in the call
	state := rtcRoomState(rtcSelf, rtcNow, nil, false, []*database.Event{
		rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute),
	}, rtcJoined, rtcCanPing)
	if len(state.Members) != 0 {
		t.Errorf("members without an open slot = %v, want none", state.Members)
	}
}

func TestRTCMembersTieBreakOnExpiry(t *testing.T) {
	// A leave sent before a join, but meant to expire later, still wins
	join := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute)
	join.StickyDuration = jsontime.MS(30 * time.Minute)
	if got := rtcMembers(rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, 2*time.Minute), join); len(got) != 0 {
		t.Errorf("members = %v, want none", got)
	}
}

func TestRTCEncryptionRules(t *testing.T) {
	encryptedSlot := &event.RTCSlotEventContent{
		Status:      event.RTCSlotOpen,
		Application: &event.RTCApplication{Type: event.RTCApplicationCall},
		Encryption:  &event.RTCEncryption{Type: event.RTCEncryptionPerMember},
	}
	encryptedMember := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute)
	encryptedMember.MegolmSessionID = "session"
	plainMember := rtcMemberEvent(rtcBob, "b", event.RTCMembershipJoin, time.Minute)
	sticky := []*database.Event{encryptedMember, plainMember}

	// Encrypted rooms need encrypted slots and memberships
	if state := rtcRoomState(rtcSelf, rtcNow, rtcOpen, true, sticky, rtcJoined, rtcCanPing); state.SlotOpen {
		t.Error("unencrypted slot in an encrypted room is open, want closed")
	}
	state := rtcRoomState(rtcSelf, rtcNow, encryptedSlot, true, sticky, rtcJoined, rtcCanPing)
	if !state.SlotOpen || len(state.Members) != 1 || state.Members[0].UserID != rtcAlice {
		t.Errorf("members of encrypted call = %v, want only %s", state.Members, rtcAlice)
	}
	// And unencrypted rooms can't have encrypted slots
	if state := rtcRoomState(rtcSelf, rtcNow, encryptedSlot, false, sticky, rtcJoined, rtcCanPing); state.SlotOpen {
		t.Error("encrypted slot in an unencrypted room is open, want closed")
	}
}

func rtcInvite(sender id.UserID, mentions *event.Mentions, age time.Duration) *database.Event {
	return rtcEvent(sender, event.EventUnstableRTCInvite, age, &event.RTCInviteEventContent{
		SlotID:    event.RTCCallSlotID,
		SenderTS:  rtcNow.Add(-age).UnixMilli(),
		Lifetime:  rtcInviteLifetime.Milliseconds(),
		Mentions:  mentions,
		StickyKey: event.RTCCallSlotID,
	})
}

func rtcDecline(sender id.UserID, invite *database.Event) *database.Event {
	return rtcEvent(sender, event.EventUnstableRTCDecline, time.Second, &event.RTCDeclineEventContent{
		RelatesTo: event.RelatesTo{Type: event.RelReference, EventID: invite.ID},
		StickyKey: invite.ID.String(),
	})
}

func TestRTCInvites(t *testing.T) {
	invite := func(canNotifyRoom bool, events ...*database.Event) id.EventID {
		state := rtcRoomState(rtcSelf, rtcNow, rtcOpen, false, events, rtcJoined, func(id.UserID) bool { return canNotifyRoom })
		if state.Invite == nil {
			return ""
		}
		return state.Invite.EventID
	}
	direct := rtcInvite(rtcAlice, &event.Mentions{UserIDs: []id.UserID{rtcSelf}}, 10*time.Second)
	room := rtcInvite(rtcBob, &event.Mentions{Room: true}, 5*time.Second)
	if got := invite(false, direct, room); got != direct.ID {
		t.Errorf("invite without room notify power = %q, want %s", got, direct.ID)
	}
	// Invites from different members are coalesced into the newest
	if got := invite(true, direct, room); got != room.ID {
		t.Errorf("invite with room notify power = %q, want %s", got, room.ID)
	}

	// Declining or leaving since acts on it
	if got := invite(false, direct, rtcDecline(rtcSelf, direct)); got != "" {
		t.Errorf("declined invite = %q, want none", got)
	}
	if got := invite(false, direct, rtcMemberEvent(rtcSelf, "x", event.RTCMembershipLeave, time.Second)); got != "" {
		t.Errorf("invite after leaving = %q, want none", got)
	}

	// A withdrawal with the same sticky key ends it, but not with another
	withdrawal := rtcEvent(rtcAlice, event.EventUnstableRTCInvite, time.Second, &event.RTCInviteEventContent{StickyKey: event.RTCCallSlotID})
	if got := invite(false, direct, withdrawal); got != "" {
		t.Errorf("withdrawn invite = %q, want none", got)
	}
	otherKey := rtcEvent(rtcAlice, event.EventUnstableRTCInvite, time.Second, &event.RTCInviteEventContent{StickyKey: "other"})
	if got := invite(false, direct, otherKey); got != direct.ID {
		t.Errorf("invite withdrawn under another key = %q, want %s", got, direct.ID)
	}

	// Claiming a later send time doesn't ring for longer
	late := rtcInvite(rtcAlice, &event.Mentions{UserIDs: []id.UserID{rtcSelf}}, 10*time.Second)
	late.Content = json.RawMessage(fmt.Sprintf(`{"slot_id":"m.call#room","sender_ts":%d,"lifetime":90000,"m.mentions":{"user_ids":["%s"]},"sticky_key":"m.call#room"}`,
		rtcNow.Add(time.Hour).UnixMilli(), rtcSelf))
	state := rtcRoomState(rtcSelf, rtcNow, rtcOpen, false, []*database.Event{late}, rtcJoined, rtcCanPing)
	if want := late.Timestamp.Add(rtcInviteLifetime); !state.Invite.ExpiresAt.Equal(want) {
		t.Errorf("late invite expires at %v, want %v", state.Invite.ExpiresAt.Time, want)
	}
}

func TestRTCOwnInviteDeclined(t *testing.T) {
	declined := func(events ...*database.Event) bool {
		return rtcRoomState(rtcSelf, rtcNow, rtcOpen, false, events, rtcJoined, rtcCanPing).Declined
	}
	toBoth := rtcInvite(rtcSelf, &event.Mentions{UserIDs: []id.UserID{rtcAlice, rtcBob}}, 10*time.Second)
	if declined(toBoth, rtcDecline(rtcAlice, toBoth)) {
		t.Error("invite declined by one of two is declined, want not")
	}
	if !declined(toBoth, rtcDecline(rtcAlice, toBoth), rtcDecline(rtcBob, toBoth)) {
		t.Error("invite declined by everyone isn't declined")
	}
	toRoom := rtcInvite(rtcSelf, &event.Mentions{Room: true}, 10*time.Second)
	if declined(toRoom, rtcDecline(rtcAlice, toRoom)) {
		t.Error("room invite is declined, want not")
	}
}

func TestParseRTCInvite(t *testing.T) {
	for _, tc := range []struct {
		name, content     string
		invite, withdrawn bool
	}{
		{"invite", `{"slot_id":"m.call#room","m.mentions":{},"sticky_key":"m.call#room"}`, true, false},
		{"withdrawal", `{"sticky_key":"m.call#room"}`, true, true},
		// Like the room's call state, which keys them by it
		{"invite without sticky key", `{"slot_id":"m.call#room","m.mentions":{}}`, false, false},
		{"invite without mentions", `{"slot_id":"m.call#room","sticky_key":"m.call#room"}`, false, false},
		{"withdrawal of another key", `{"sticky_key":"other"}`, false, false},
	} {
		invite, withdrawn := ParseRTCInvite(event.EventUnstableRTCInvite, json.RawMessage(tc.content))
		if (invite != nil) != tc.invite || withdrawn != tc.withdrawn {
			t.Errorf("%s: parsed = %v, withdrawn = %v, want %v, %v", tc.name, invite != nil, withdrawn, tc.invite, tc.withdrawn)
		}
	}
}

func TestRTCJoinKind(t *testing.T) {
	kind := func(previous ...*database.Event) (renewal, start bool) {
		join := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 0)
		renewed, start := rtcJoinKind(join, parseRTCContent[event.RTCMemberEventContent](join, event.EventRTCMember), previous)
		return renewed != nil, start
	}
	expired := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 2*time.Hour)
	expired.StickyDuration = jsontime.MS(time.Hour)
	for _, tc := range []struct {
		name           string
		previous       []*database.Event
		renewal, start bool
	}{
		{"first", nil, false, true},
		{"still joined", []*database.Event{rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute)}, true, false},
		{"rejoined after leaving", []*database.Event{
			rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 2*time.Minute),
			rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, time.Minute),
		}, false, true},
		{"rejoined after expiring", []*database.Event{expired}, false, true},
		{"others in the call", []*database.Event{rtcMemberEvent(rtcBob, "b", event.RTCMembershipJoin, time.Minute)}, false, false},
		{"rejoined, with others in the call", []*database.Event{
			rtcMemberEvent(rtcBob, "b", event.RTCMembershipJoin, 3*time.Minute),
			rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 2*time.Minute),
			rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, time.Minute),
		}, false, false},
	} {
		if renewal, start := kind(tc.previous...); renewal != tc.renewal || start != tc.start {
			t.Errorf("%s: renewal, start = %v, %v, want %v, %v", tc.name, renewal, start, tc.renewal, tc.start)
		}
	}
}

func TestRTCJoinedAt(t *testing.T) {
	join := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 110*time.Minute)
	renewal1 := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 60*time.Minute)
	renewal2 := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 10*time.Minute)
	bob := rtcMemberEvent(rtcBob, "b", event.RTCMembershipJoin, 30*time.Minute)

	// As if the first join was decrypted last
	renewal1.LocalContent = &database.LocalContent{PushRuleID: "rule", RTCStart: true}
	renewal2.LocalContent = &database.LocalContent{RTCRenewal: true, RTCJoinedAt: renewal1.Timestamp}
	events := []*database.Event{join, renewal1, bob, renewal2}
	changed := recalculateRTCMembers(events, join.Timestamp.Time, join.Timestamp.Time)
	if want := []*database.Event{join, renewal1, renewal2}; !slices.Equal(changed, want) {
		t.Errorf("changed %d events, want the join and both renewals", len(changed))
	}
	if !join.LocalContent.RTCStart {
		t.Error("first join doesn't start the call")
	}
	if local := renewal1.LocalContent; local.PushRuleID != "rule" || local.RTCStart || !local.RTCRenewal {
		t.Errorf("local content of renewal = %+v, want a renewal with the same push rule", local)
	}
	if again := recalculateRTCMembers(events, join.Timestamp.Time, join.Timestamp.Time); len(again) != 0 {
		t.Errorf("recalculating again changed %d events, want none", len(again))
	}

	// The first join has expired, but still decides the join time and order
	state := rtcRoomState(rtcSelf, rtcNow, rtcOpen, false, []*database.Event{bob, renewal2}, rtcJoined, rtcCanPing)
	if len(state.Members) != 2 || state.Members[0].UserID != rtcAlice || !state.Members[0].JoinedAt.Equal(join.Timestamp.Time) {
		t.Errorf("members = %v, want %s first, joined at %v", state.Members, rtcAlice, join.Timestamp)
	}

	// A leave that's decrypted late makes the next join a new one
	leave := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, 20*time.Minute)
	recalculateRTCMembers([]*database.Event{join, renewal1, bob, leave, renewal2}, leave.Timestamp.Time, leave.Timestamp.Time)
	if got := rtcJoinedAt(renewal2); renewal2.LocalContent != nil || !got.Equal(renewal2.Timestamp.Time) {
		t.Errorf("rejoined at %v, want %v", got, renewal2.Timestamp)
	}
}

func TestRTCJoinKindStickyOrder(t *testing.T) {
	leave := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipLeave, 2*time.Minute)
	join := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute)
	join.StickyDuration = jsontime.MS(30 * time.Minute)
	next := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, 0)
	content := parseRTCContent[event.RTCMemberEventContent](next, event.EventRTCMember)
	previous := []*database.Event{leave, join}
	if renewed, start := rtcJoinKind(next, content, previous); renewed != nil || !start {
		t.Error("earlier leave with a later expiry should end the membership")
	}
	leave.Timestamp = join.Timestamp
	leave.StickyDuration = join.StickyDuration
	leave.ID, join.ID = "$b", "$a"
	if renewed, start := rtcJoinKind(next, content, previous); renewed != nil || !start {
		t.Error("leave with a higher event ID should win on equal expiry")
	}
	leave.ID = "$0"
	if renewed, start := rtcJoinKind(next, content, previous); renewed != join || start {
		t.Error("join with a higher event ID should win on equal expiry")
	}
}

func TestRTCMembersOrderedByMemberID(t *testing.T) {
	first := rtcMemberEvent(rtcAlice, "a", event.RTCMembershipJoin, time.Minute)
	second := rtcMemberEvent(rtcAlice, "b", event.RTCMembershipJoin, time.Minute)
	want := []string{"@alice:example.com/a", "@alice:example.com/b"}
	for range 100 {
		if got := rtcMembers(second, first); !slices.Equal(got, want) {
			t.Fatalf("members = %v, want %v", got, want)
		}
	}
}
