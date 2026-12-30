// Copyright (c) 2024 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"go.mau.fi/util/dbutil"
	"go.mau.fi/util/exerrors"
	"go.mau.fi/util/exgjson"
	"go.mau.fi/util/jsontime"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/cmdspec"
)

const (
	// N.B. timeline.go and state.go also have event column queries
	getEventBaseQuery = `
		SELECT rowid, -1,
		       room_id, event_id, sender, type, state_key, timestamp, content, decrypted, decrypted_type,
		       unsigned, local_content, transaction_id, redacted_by, relates_to, relation_type,
		       megolm_session_id, decryption_error, send_error, reactions, own_reactions, last_edit_rowid,
		       thread_count, thread_latest_rowid,
		       unread_type, sticky_duration, unknown_top_level
		FROM event
	`
	getEventByRowID                  = getEventBaseQuery + `WHERE rowid = $1`
	getManyEventsByRowID             = getEventBaseQuery + `WHERE rowid IN (%s)`
	getEventByID                     = getEventBaseQuery + `WHERE room_id = $1 AND event_id = $2`
	getEventByTransactionID          = getEventBaseQuery + `WHERE transaction_id = $1`
	getFailedEventsByMegolmSessionID = getEventBaseQuery + `
		WHERE room_id = $1 AND megolm_session_id = $2 AND decryption_error IS NOT NULL
	`
	getActiveStickyEvents = getEventBaseQuery + `
		WHERE room_id = $1 AND timestamp > $2 AND sticky_duration IS NOT NULL AND timestamp + sticky_duration > $3
	`
	getStickyBetweenQuery = getEventBaseQuery + `
		WHERE room_id = $1 AND sticky_duration IS NOT NULL AND timestamp > $2 AND timestamp < $3
			AND (type = $4 OR decrypted_type = $4)
		ORDER BY timestamp ASC
	`
	getRelatedEventsQuery = getEventBaseQuery + `
		WHERE room_id = $1 AND relates_to = $2 AND ($3 = '' OR relation_type = $3) AND ($4 = '' OR type = $4)
		ORDER BY timestamp ASC
	`
	getMentionEventsQuery = getEventBaseQuery + `
		WHERE timestamp <= $1 AND unread_type > 0 AND (unread_type & $2) != 0
		ORDER BY timestamp DESC
		LIMIT $3
	`
	getMentionEventsInRoomQuery = getEventBaseQuery + `
		WHERE timestamp <= $1 AND unread_type > 0 AND (unread_type & $2) != 0 AND room_id = $4
		ORDER BY timestamp DESC
		LIMIT $3
	`
	insertEventBaseQuery = `
		INSERT INTO event (
			room_id, event_id, sender, type, state_key, timestamp, content, decrypted, decrypted_type,
			unsigned, local_content, transaction_id, redacted_by, relates_to, relation_type,
			megolm_session_id, decryption_error, send_error, reactions, own_reactions, last_edit_rowid,
			unread_type, sticky_duration, unknown_top_level
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
	`
	insertEventQuery = insertEventBaseQuery + `RETURNING rowid`
	upsertEventQuery = insertEventBaseQuery + `
		ON CONFLICT (event_id) DO UPDATE
			SET decrypted=COALESCE(event.decrypted, excluded.decrypted),
			    decrypted_type=COALESCE(event.decrypted_type, excluded.decrypted_type),
			    redacted_by=COALESCE(event.redacted_by, excluded.redacted_by),
			    decryption_error=CASE WHEN COALESCE(event.decrypted, excluded.decrypted) IS NULL THEN COALESCE(excluded.decryption_error, event.decryption_error) END,
			    send_error=excluded.send_error,
				timestamp=excluded.timestamp,
				unsigned=COALESCE(excluded.unsigned, event.unsigned),
				local_content=COALESCE(excluded.local_content, event.local_content),
				unknown_top_level=COALESCE(excluded.unknown_top_level, event.unknown_top_level)
		ON CONFLICT (transaction_id) DO UPDATE
			SET event_id=excluded.event_id,
				timestamp=excluded.timestamp,
				unsigned=excluded.unsigned,
				unknown_top_level=COALESCE(excluded.unknown_top_level, event.unknown_top_level)
		RETURNING rowid
	`
	updateEventSendErrorQuery        = `UPDATE event SET send_error = $2 WHERE rowid = $1`
	updateEventIDQuery               = `UPDATE event SET event_id = $2, send_error = NULL WHERE rowid=$1`
	updateEventDecryptedQuery        = `UPDATE event SET decrypted = $2, decrypted_type = $3, decryption_error = NULL, unread_type = $4, local_content = $5 WHERE rowid = $1`
	updateEventLocalContentQuery     = `UPDATE event SET local_content = $2 WHERE rowid = $1`
	updateEventEncryptedContentQuery = `UPDATE event SET content = $2, megolm_session_id = $3 WHERE rowid = $1`
	getEventReactionsQuery           = `
		SELECT
			relates_to,
			content->>'$."m.relates_to".key' AS reaction,
			COUNT(*),
			json_group_array(event_id) FILTER (WHERE sender IN (SELECT user_id FROM account))
		FROM event INDEXED BY event_relates_to_idx
		WHERE room_id = ?
		  AND type = 'm.reaction'
		  AND relation_type = 'm.annotation'
		  AND redacted_by IS NULL
		  AND relates_to IN (%s)
		  AND event_id NOT LIKE '~%%'
		GROUP BY 1, 2
	`
	setLastEditRowIDQuery = `
		UPDATE event
		SET last_edit_rowid = $7
		WHERE rowid = $1 AND room_id = $2 AND event_id = $3 AND type = $4 AND sender = $5
		  AND (relation_type IS NULL OR relation_type NOT IN ('m.replace', 'm.annotation'))
		  AND (last_edit_rowid IS NULL OR (
		    $6 > COALESCE((SELECT prev_edit.timestamp FROM event prev_edit WHERE prev_edit.rowid = event.last_edit_rowid), 0)
		    AND last_edit_rowid <> $7
		  ))
	`
	updateReactionCountsQuery = `UPDATE event SET reactions = $3, own_reactions = $4 WHERE room_id = $1 AND event_id = $2`
	updateThreadQuery         = `
		UPDATE event
		SET thread_count = NULLIF($2, 0),
		    thread_latest_rowid = COALESCE($3, thread_latest_rowid)
		WHERE rowid = $1
		RETURNING thread_count, thread_latest_rowid
	`
	incrementThreadCountQuery = `
		UPDATE event
		SET thread_count = COALESCE(thread_count, 0) + 1
		WHERE room_id = $1 AND event_id = $2 AND relation_type IS NULL
		  AND NOT EXISTS (SELECT 1 FROM event reply WHERE reply.event_id = $3 OR reply.transaction_id = $4)
	`
	getThreadAggregatesQuery = `SELECT rowid, thread_count, thread_latest_rowid FROM event WHERE thread_count IS NOT NULL AND rowid IN (%s)`
)

type EventQuery struct {
	*dbutil.QueryHelper[*Event]
}

func (eq *EventQuery) GetFailedByMegolmSessionID(ctx context.Context, roomID id.RoomID, sessionID id.SessionID) ([]*Event, error) {
	return eq.QueryMany(ctx, getFailedEventsByMegolmSessionID, roomID, sessionID)
}

const getRoomsWithRTCQuery = `
	SELECT room_id FROM current_state WHERE event_type = 'm.rtc.slot'
	UNION
	SELECT room_id FROM event
	WHERE sticky_duration IS NOT NULL AND timestamp > $1 AND timestamp + sticky_duration > $2
		AND (COALESCE(decrypted_type, type) LIKE 'm.rtc.%' OR COALESCE(decrypted_type, type) = 'org.matrix.msc4075.rtc.notification')
`

// GetRoomsWithRTC returns the rooms that have a MatrixRTC slot or active MatrixRTC sticky events.
func (eq *EventQuery) GetRoomsWithRTC(ctx context.Context) ([]id.RoomID, error) {
	rows, err := eq.GetDB().Query(
		ctx, getRoomsWithRTCQuery,
		time.Now().Add(-event.MaxStickyDuration).UnixMilli(),
		time.Now().UnixMilli(),
	)
	return dbutil.NewRowIterWithError(rows, dbutil.ScanSingleColumn[id.RoomID], err).AsList()
}

func (eq *EventQuery) GetActiveSticky(ctx context.Context, roomID id.RoomID) ([]*Event, error) {
	return eq.QueryMany(ctx, getActiveStickyEvents, roomID, time.Now().Add(-event.MaxStickyDuration).UnixMilli(), time.Now().UnixMilli())
}

// GetStickyBetween returns the sticky events of a type in a room between two times, earliest first.
func (eq *EventQuery) GetStickyBetween(
	ctx context.Context, roomID id.RoomID, evtType event.Type, after, before time.Time,
) ([]*Event, error) {
	return eq.QueryMany(ctx, getStickyBetweenQuery, roomID, after.UnixMilli(), before.UnixMilli(), evtType.Type)
}

func (eq *EventQuery) GetByID(ctx context.Context, roomID id.RoomID, eventID id.EventID) (*Event, error) {
	return eq.QueryOne(ctx, getEventByID, roomID, eventID)
}

func (eq *EventQuery) GetByTransactionID(ctx context.Context, txnID string) (*Event, error) {
	return eq.QueryOne(ctx, getEventByTransactionID, txnID)
}

func (eq *EventQuery) GetByRowID(ctx context.Context, rowID EventRowID) (*Event, error) {
	return eq.QueryOne(ctx, getEventByRowID, rowID)
}

func (eq *EventQuery) GetRelatedEvents(ctx context.Context, roomID id.RoomID, eventID id.EventID, relationType event.RelationType, eventType string) ([]*Event, error) {
	return eq.QueryMany(ctx, getRelatedEventsQuery, roomID, eventID, relationType, eventType)
}

func (eq *EventQuery) GetMentions(ctx context.Context, ts time.Time, unreadType UnreadType, limit int, roomID id.RoomID) ([]*Event, error) {
	if roomID != "" {
		return eq.QueryMany(ctx, getMentionEventsInRoomQuery, ts.UnixMilli(), unreadType, limit, roomID)
	}
	return eq.QueryMany(ctx, getMentionEventsQuery, ts.UnixMilli(), unreadType, limit)
}

func (eq *EventQuery) Search(
	ctx context.Context,
	matches, like string,
	rooms []id.RoomID,
	senders []id.UserID,
	minTime, maxTime time.Time,
	includeRedacted bool,
	orderByTimeOnly bool,
	limit, offset int,
) ([]*Event, error) {
	args := make([]any, 0, len(rooms)+len(senders)+6)

	query := getEventBaseQuery
	wheres := make([]string, 0, 6)
	if matches != "" {
		query += " JOIN event_search ON event.rowid=event_search.rowid"
		wheres = append(wheres, "event_search MATCH ?")
		args = append(args, matches)
	}
	if like != "" {
		wheres = append(wheres, "COALESCE(decrypted, content) LIKE ('%' || ? || '%') COLLATE NOCASE ESCAPE '\\'")
		args = append(args, like)
	}
	if len(rooms) > 0 {
		wheres = append(wheres, fmt.Sprintf("room_id IN (%s)", strings.TrimSuffix(strings.Repeat("?,", len(rooms)), ",")))
		for _, room := range rooms {
			args = append(args, room)
		}
	}
	if len(senders) > 0 {
		wheres = append(wheres, fmt.Sprintf("sender IN (%s)", strings.TrimSuffix(strings.Repeat("?,", len(senders)), ",")))
		for _, sender := range senders {
			args = append(args, sender)
		}
	}
	if !minTime.IsZero() {
		wheres = append(wheres, "timestamp >= ?")
		args = append(args, minTime.UnixMilli())
	}
	if !maxTime.IsZero() {
		wheres = append(wheres, "timestamp <= ?")
		args = append(args, maxTime.UnixMilli())
	}
	if !includeRedacted {
		wheres = append(wheres, "redacted_by IS NULL AND unsigned->>'io.element.synapse.soft_failed' IS NULL")
	}
	if len(wheres) == 0 {
		return nil, fmt.Errorf("at least one filter must be provided")
	}
	query += " WHERE " + strings.Join(wheres, " AND ")

	if matches != "" && !orderByTimeOnly {
		query += " ORDER BY rank ASC, timestamp DESC"
	} else {
		query += " ORDER BY timestamp DESC"
	}

	if limit <= 0 {
		limit = 100
	} else if limit > 10000 {
		limit = 10000
	}
	query += " LIMIT ?"
	args = append(args, limit)
	if offset > 0 {
		query += " OFFSET ?"
		args = append(args, offset)
	}
	return eq.QueryMany(ctx, query, args...)
}

func (eq *EventQuery) GetByRowIDs(ctx context.Context, rowIDs ...EventRowID) ([]*Event, error) {
	query, params := buildMultiEventGetFunction(nil, rowIDs, getManyEventsByRowID)
	return eq.QueryMany(ctx, query, params...)
}

func (eq *EventQuery) Upsert(ctx context.Context, evt *Event) (rowID EventRowID, err error) {
	err = eq.GetDB().QueryRow(ctx, upsertEventQuery, evt.sqlVariables()...).Scan(&rowID)
	if err == nil {
		evt.RowID = rowID
	}
	return
}

func (eq *EventQuery) Insert(ctx context.Context, evt *Event) (rowID EventRowID, err error) {
	err = eq.GetDB().QueryRow(ctx, insertEventQuery, evt.sqlVariables()...).Scan(&rowID)
	if err == nil {
		evt.RowID = rowID
	}
	return
}

var stateEventMassInserter = dbutil.NewMassInsertBuilder[*Event, [1]any](
	strings.ReplaceAll(upsertEventQuery, "($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)", "($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)"),
	"($1, $%d, $%d, $%d, $%d, $%d, $%d, NULL, NULL, $%d, NULL, $%d, $%d, NULL, NULL, NULL, NULL, NULL, '{}', NULL, 0, 0, NULL, $%d)",
)

var massInsertConverter = dbutil.ConvertRowFn[EventRowID](dbutil.ScanSingleColumn[EventRowID])

func (e *Event) GetMassInsertValues() [10]any {
	return [10]any{
		e.ID, e.Sender, e.Type, e.StateKey, e.Timestamp.UnixMilli(),
		unsafeJSONString(e.Content), unsafeJSONString(e.Unsigned),
		dbutil.StrPtr(e.TransactionID), dbutil.StrPtr(e.RedactedBy),
		unsafeJSONString(e.UnknownTopLevel),
	}
}

func (eq *EventQuery) MassUpsertState(ctx context.Context, evts []*Event) error {
	for chunk := range slices.Chunk(evts, 500) {
		query, params := stateEventMassInserter.Build([1]any{chunk[0].RoomID}, chunk)
		i := 0
		err := massInsertConverter.
			NewRowIter(eq.GetDB().Query(ctx, query, params...)).
			Iter(func(t EventRowID) (bool, error) {
				chunk[i].RowID = t
				i++
				return true, nil
			})
		if err != nil {
			return err
		}
	}
	return nil
}

func (eq *EventQuery) UpdateID(ctx context.Context, rowID EventRowID, newID id.EventID) error {
	return eq.Exec(ctx, updateEventIDQuery, rowID, newID)
}

func (eq *EventQuery) UpdateSendError(ctx context.Context, rowID EventRowID, sendError string) error {
	return eq.Exec(ctx, updateEventSendErrorQuery, rowID, sendError)
}

func (eq *EventQuery) UpdateDecrypted(ctx context.Context, evt *Event) error {
	return eq.Exec(
		ctx,
		updateEventDecryptedQuery,
		evt.RowID,
		unsafeJSONString(evt.Decrypted),
		evt.DecryptedType,
		evt.UnreadType,
		dbutil.JSONPtr(evt.LocalContent),
	)
}

func (eq *EventQuery) UpdateLocalContent(ctx context.Context, evt *Event) error {
	return eq.Exec(ctx, updateEventLocalContentQuery, evt.RowID, dbutil.JSONPtr(evt.LocalContent))
}

func (eq *EventQuery) UpdateEncryptedContent(ctx context.Context, evt *Event) error {
	return eq.Exec(ctx, updateEventEncryptedContentQuery, evt.RowID, unsafeJSONString(evt.Content), evt.MegolmSessionID)
}

func (eq *EventQuery) FillReactionCounts(ctx context.Context, roomID id.RoomID, events []*Event) error {
	eventIDs := make([]id.EventID, 0, len(events))
	eventMap := make(map[id.EventID]*Event)
	for _, evt := range events {
		eventIDs = append(eventIDs, evt.ID)
		eventMap[evt.ID] = evt
	}
	if len(eventIDs) == 0 {
		return nil
	}
	result, err := eq.getReactionCounts(ctx, roomID, eventIDs...)
	if err != nil {
		return err
	}
	for evtID, res := range result {
		eventMap[evtID].Reactions = res.counts
		eventMap[evtID].OwnReactions = res.ownIDs
	}
	return nil
}

func (eq *EventQuery) UpdateLastEdit(ctx context.Context, target, edit *Event) error {
	return eq.Exec(
		ctx, setLastEditRowIDQuery,
		target.RowID, edit.RoomID, edit.RelatesTo, edit.Type, edit.Sender, edit.Timestamp, edit.RowID,
	)
}

func (eq *EventQuery) UpdateThread(ctx context.Context, root *Event, count int, latest *Event) error {
	var latestRowID any
	if latest != nil {
		latestRowID = latest.RowID
	}
	var threadCount, threadLatestRowID sql.NullInt64
	err := eq.GetDB().QueryRow(ctx, updateThreadQuery, root.RowID, count, latestRowID).
		Scan(&threadCount, &threadLatestRowID)
	if err != nil {
		return err
	}
	root.ThreadCount = int(threadCount.Int64)
	root.ThreadLatestRowID = EventRowID(threadLatestRowID.Int64)
	return nil
}

func (eq *EventQuery) IncrementThreadCount(ctx context.Context, roomID id.RoomID, rootID, replyID id.EventID, replyTxnID string) error {
	return eq.Exec(ctx, incrementThreadCountQuery, roomID, rootID, replyID, dbutil.StrPtr(replyTxnID))
}

type threadAggregateTuple struct {
	rowID       EventRowID
	count       int
	latestRowID sql.NullInt64
}

var scanThreadAggregateTuple = dbutil.ConvertRowFn[threadAggregateTuple](func(row dbutil.Scannable) (threadAggregateTuple, error) {
	var t threadAggregateTuple
	err := row.Scan(&t.rowID, &t.count, &t.latestRowID)
	return t, err
})

func (eq *EventQuery) FillThreadAggregates(ctx context.Context, events []*Event) error {
	if len(events) == 0 {
		return nil
	}
	rowIDs := make([]EventRowID, len(events))
	eventMap := make(map[EventRowID]*Event, len(events))
	for i, evt := range events {
		rowIDs[i] = evt.RowID
		eventMap[evt.RowID] = evt
	}
	query, params := buildMultiEventGetFunction(nil, rowIDs, getThreadAggregatesQuery)
	return scanThreadAggregateTuple.NewRowIter(eq.GetDB().Query(ctx, query, params...)).
		Iter(func(t threadAggregateTuple) (bool, error) {
			evt := eventMap[t.rowID]
			evt.ThreadCount = t.count
			evt.ThreadLatestRowID = EventRowID(t.latestRowID.Int64)
			return true, nil
		})
}

type GetReactionsResult struct {
	Events []*Event
	Counts map[string]int
}

func buildMultiEventGetFunction[T any](preParams []any, eventIDs []T, query string) (string, []any) {
	params := make([]any, len(preParams)+len(eventIDs))
	copy(params, preParams)
	for i, evtID := range eventIDs {
		params[i+len(preParams)] = evtID
	}
	placeholders := strings.Repeat("?,", len(eventIDs))
	placeholders = placeholders[:len(placeholders)-1]
	return fmt.Sprintf(query, placeholders), params
}

type reactionRowTuple struct {
	relatesTo id.EventID
	key       string
	count     int
	ownIDs    []id.EventID
}

var scanReactionRowTuple = dbutil.ConvertRowFn[reactionRowTuple](func(row dbutil.Scannable) (reactionRowTuple, error) {
	var t reactionRowTuple
	err := row.Scan(&t.relatesTo, &t.key, &t.count, dbutil.JSON{Data: &t.ownIDs})
	return t, err
})

type reactionCountsItem struct {
	counts map[string]int
	ownIDs map[string][]id.EventID
}

func (eq *EventQuery) getReactionCounts(ctx context.Context, roomID id.RoomID, eventIDs ...id.EventID) (map[id.EventID]reactionCountsItem, error) {
	result := make(map[id.EventID]reactionCountsItem, len(eventIDs))
	for _, evtID := range eventIDs {
		result[evtID] = reactionCountsItem{
			counts: make(map[string]int),
			ownIDs: make(map[string][]id.EventID),
		}
	}
	return result, eq.GetDB().DoTxn(ctx, nil, func(ctx context.Context) error {
		query, params := buildMultiEventGetFunction([]any{roomID}, eventIDs, getEventReactionsQuery)
		err := scanReactionRowTuple.NewRowIter(eq.GetDB().Query(ctx, query, params...)).Iter(func(tuple reactionRowTuple) (bool, error) {
			result[tuple.relatesTo].counts[tuple.key] = tuple.count
			if len(tuple.ownIDs) > 0 {
				result[tuple.relatesTo].ownIDs[tuple.key] = tuple.ownIDs
			}
			return true, nil
		})
		if err != nil {
			return err
		}
		for evtID, counts := range result {
			if len(counts.counts) > 0 {
				err = eq.Exec(
					ctx,
					updateReactionCountsQuery,
					roomID,
					evtID,
					dbutil.JSON{Data: &counts.counts},
					dbutil.JSON{Data: &counts.ownIDs},
				)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// An EventRowID uniquely identifies a single Matrix room event in the gomuks database.
//
// Event row IDs are always positive integers. They are not ordered in any useful way, the counter
// is simply incremented whenever a new event is persisted. Paginating up in history will cause old
// events to be added after new ones for example.
type EventRowID int64

func (m EventRowID) GetMassInsertValues() [1]any {
	return [1]any{m}
}

type LocalContent struct {
	// Sanitized HTML that is safe to render directly. This is optimized for web browsers,
	// non-web frontends may want to parse the original HTML from `formatted_body` locally.
	SanitizedHTML string `json:"sanitized_html,omitempty"`
	// Plaintext preview that can be used for notifications, room list previews, etc.
	PreviewText string `json:"preview_text,omitempty"`
	// A version identifier for the sanitized HTML. This is only used to reparse the source
	// in case there are changes to the sanitizer. Not relevant for frontends.
	HTMLVersion int `json:"html_version,omitempty"`
	// Whether the event was plaintext, i.e. did not have a `formatted_body` field.
	// `sanitized_html` may be present anyway in case `body` contained characters that need HTML escaping.
	WasPlaintext bool `json:"was_plaintext,omitempty"`
	// Whether the event contains emoji only and should be rendered with a big font size.
	BigEmoji bool `json:"big_emoji,omitempty"`
	// Whether the event contains LaTeX math.
	HasMath bool `json:"has_math,omitempty"`
	// The message content that should be used as the initial composer state when editing this message.
	// For messages sent from this gomuks instance, this will be the raw user input. For messages sent
	// from other clients, this is parsed from the HTML and therefore may have slight changes to the
	// original markdown (but the resulting HTML is the same anyway).
	EditSource string `json:"edit_source,omitempty"`
	// The push rule ID that caused this event to notify or highlight.
	PushRuleID string `json:"push_rule_id,omitempty"`
	// Whether this MatrixRTC member event renews a membership its sender already had,
	// rather than joining.
	RTCRenewal bool `json:"rtc_renewal,omitzero"`
	// Whether this MatrixRTC member event joins a call nobody else was in.
	RTCStart bool `json:"rtc_start,omitzero"`
	// When the membership that this MatrixRTC member event renews was joined, as far as is known.
	// Only set for renewals.
	RTCJoinedAt jsontime.UnixMilli `json:"rtc_joined_at,omitzero"`
}

func (c *LocalContent) GetPushRuleID() string {
	if c == nil {
		return ""
	}
	return c.PushRuleID
}

// Event represents a single Matrix room event.
type Event struct {
	RowID EventRowID `json:"rowid"`
	// The timeline row ID is only filled when paginating messages.
	// In normal syncs, timeline row IDs can be found in the separate `timeline` field rather than inside events.
	TimelineRowID TimelineRowID `json:"timeline_rowid"`

	RoomID    id.RoomID          `json:"room_id"`
	ID        id.EventID         `json:"event_id"`
	Sender    id.UserID          `json:"sender"`
	Type      string             `json:"type"`
	StateKey  *string            `json:"state_key,omitempty"`
	Timestamp jsontime.UnixMilli `json:"timestamp"`

	Content         json.RawMessage `json:"content"`
	Decrypted       json.RawMessage `json:"decrypted,omitempty"`
	DecryptedType   string          `json:"decrypted_type,omitempty"`
	Unsigned        json.RawMessage `json:"unsigned,omitempty"`
	LocalContent    *LocalContent   `json:"local_content,omitempty"`
	UnknownTopLevel json.RawMessage `json:"unknown_top_level,omitempty"`

	TransactionID string `json:"transaction_id,omitempty"`

	RedactedBy   id.EventID         `json:"redacted_by,omitempty"`
	RelatesTo    id.EventID         `json:"relates_to,omitempty"`
	RelationType event.RelationType `json:"relation_type,omitempty"`

	MegolmSessionID id.SessionID `json:"-"`
	DecryptionError string       `json:"decryption_error,omitempty"`
	SendError       string       `json:"send_error,omitempty"`

	Reactions         map[string]int          `json:"reactions,omitempty"`
	OwnReactions      map[string][]id.EventID `json:"own_reactions,omitempty"`
	LastEditRowID     EventRowID              `json:"last_edit_rowid,omitempty"`
	ThreadCount       int                     `json:"thread_count,omitempty"`
	ThreadLatestRowID EventRowID              `json:"thread_latest_rowid,omitempty"`
	UnreadType        UnreadType              `json:"unread_type,omitempty"`

	StickyDuration jsontime.Milliseconds `json:"sticky_duration_ms,omitzero"`

	parsedContent *event.Content
	LastEditRef   *Event `json:"-"`
	Pending       bool   `json:"-"`
	RenderMeta    any    `json:"-"`
}

func MautrixToEvent(evt *event.Event) *Event {
	dbEvt := &Event{
		RoomID:          evt.RoomID,
		ID:              evt.ID,
		Sender:          evt.Sender,
		Type:            evt.Type.Type,
		StateKey:        evt.StateKey,
		Timestamp:       jsontime.UM(time.UnixMilli(evt.Timestamp)),
		Content:         evt.Content.VeryRaw,
		MegolmSessionID: getMegolmSessionID(evt),
		TransactionID:   evt.Unsigned.TransactionID,
		Reactions:       make(map[string]int),
		StickyDuration:  jsontime.MS(evt.Sticky.GetDuration()),
	}
	if !strings.HasPrefix(dbEvt.TransactionID, "hicli-mautrix-go_") {
		dbEvt.TransactionID = ""
	}
	dbEvt.RelatesTo, dbEvt.RelationType = getRelatesToFromEvent(evt)
	dbEvt.Unsigned, _ = json.Marshal(&evt.Unsigned)
	dbEvt.UnknownTopLevel = evt.Unknown
	// We support MSC4293 redact on ban in the frontend, so don't save member events in redacted_because
	if evt.Unsigned.RedactedBecause != nil && evt.Unsigned.RedactedBecause.Type != event.StateMember {
		dbEvt.RedactedBy = evt.Unsigned.RedactedBecause.ID
	}
	return dbEvt
}

func (e *Event) GetType() (evtType event.Type) {
	evtType.Class = event.MessageEventType
	if e.StateKey != nil {
		evtType.Class = event.StateEventType
	}
	evtType.Type = e.Type
	if e.Decrypted != nil {
		evtType.Type = e.DecryptedType
	}
	return
}

var newContentPath = exgjson.Path("m.new_content")

func (e *Event) getNewContent() json.RawMessage {
	content := e.Content
	if e.Decrypted != nil {
		content = e.Decrypted
	}
	newContentRes := gjson.GetBytes(content, newContentPath)
	if !newContentRes.IsObject() {
		return content
	}
	if newContentRes.Index > 0 {
		return content[newContentRes.Index : newContentRes.Index+len(newContentRes.Raw)]
	} else {
		return json.RawMessage(newContentRes.Raw)
	}
}

func (e *Event) GetContent() json.RawMessage {
	if e.LastEditRef != nil {
		return e.LastEditRef.getNewContent()
	}
	if e.Decrypted != nil {
		return e.Decrypted
	}
	return e.Content
}

func (e *Event) GetLocalContent() *LocalContent {
	if e.LastEditRef != nil {
		return e.LastEditRef.LocalContent
	}
	return e.LocalContent
}

func (e *Event) AsRawMautrix() *event.Event {
	if e == nil {
		return nil
	}
	evt := &event.Event{
		RoomID:    e.RoomID,
		ID:        e.ID,
		Sender:    e.Sender,
		Type:      e.GetType(),
		StateKey:  e.StateKey,
		Timestamp: e.Timestamp.UnixMilli(),
		Content:   event.Content{VeryRaw: e.GetContent()},
		Mautrix:   event.MautrixInfo{WasEncrypted: e.Decrypted != nil},
		Unknown:   e.UnknownTopLevel,
	}
	if e.StickyDuration.Duration > 0 {
		evt.Sticky = &event.Sticky{Duration: e.StickyDuration}
	}
	_ = json.Unmarshal(e.Unsigned, &evt.Unsigned)
	return evt
}

func (e *Event) AsMautrix() *event.Event {
	evt := e.AsRawMautrix()
	evt.Content = *e.GetMautrixContent()
	return evt
}

func (e *Event) GetMautrixContent() *event.Content {
	if e.parsedContent == nil {
		e.parsedContent = &event.Content{VeryRaw: e.GetContent()}
		_ = json.Unmarshal(e.parsedContent.VeryRaw, &e.parsedContent.Raw)
		_ = e.parsedContent.ParseRaw(e.GetType())
	}
	return e.parsedContent
}

type SyncNotification struct {
	RowID     EventRowID `json:"event_rowid"`
	Sound     bool       `json:"sound"`
	Highlight bool       `json:"highlight"`
	Event     *Event     `json:"-"`
	Room      *Room      `json:"-"`
}

func (e *Event) ToSyncNotification(room *Room) *SyncNotification {
	if e == nil {
		return nil
	}
	return &SyncNotification{
		RowID:     e.RowID,
		Sound:     e.UnreadType.Is(UnreadTypeSound),
		Highlight: e.UnreadType.Is(UnreadTypeHighlight),
		Event:     e,
		Room:      room,
	}
}

func (e *Event) Scan(row dbutil.Scannable) (*Event, error) {
	var timestamp int64
	var transactionID, redactedBy, relatesTo, relationType, megolmSessionID, decryptionError, sendError, decryptedType sql.NullString
	var stickyDuration, lastEditRowID, threadCount, threadLatestRowID sql.NullInt64
	err := row.Scan(
		&e.RowID,
		&e.TimelineRowID,
		&e.RoomID,
		&e.ID,
		&e.Sender,
		&e.Type,
		&e.StateKey,
		&timestamp,
		(*[]byte)(&e.Content),
		(*[]byte)(&e.Decrypted),
		&decryptedType,
		(*[]byte)(&e.Unsigned),
		dbutil.JSON{Data: &e.LocalContent},
		&transactionID,
		&redactedBy,
		&relatesTo,
		&relationType,
		&megolmSessionID,
		&decryptionError,
		&sendError,
		dbutil.JSON{Data: &e.Reactions},
		dbutil.JSON{Data: &e.OwnReactions},
		&lastEditRowID,
		&threadCount,
		&threadLatestRowID,
		&e.UnreadType,
		&stickyDuration,
		(*[]byte)(&e.UnknownTopLevel),
	)
	if err != nil {
		return nil, err
	}
	e.Timestamp = jsontime.UM(time.UnixMilli(timestamp))
	e.TransactionID = transactionID.String
	e.RedactedBy = id.EventID(redactedBy.String)
	e.RelatesTo = id.EventID(relatesTo.String)
	e.RelationType = event.RelationType(relationType.String)
	e.MegolmSessionID = id.SessionID(megolmSessionID.String)
	e.DecryptedType = decryptedType.String
	e.DecryptionError = decryptionError.String
	e.SendError = sendError.String
	e.StickyDuration = jsontime.MS(time.Duration(stickyDuration.Int64) * time.Millisecond)
	e.LastEditRowID = EventRowID(lastEditRowID.Int64)
	e.ThreadCount = int(threadCount.Int64)
	e.ThreadLatestRowID = EventRowID(threadLatestRowID.Int64)
	return e, nil
}

var relatesToPath = exgjson.Path("m.relates_to", "event_id")
var relationTypePath = exgjson.Path("m.relates_to", "rel_type")
var replyToPath = exgjson.Path("m.relates_to", "m.in_reply_to", "event_id")

func getRelatesToFromEvent(evt *event.Event) (id.EventID, event.RelationType) {
	if evt.StateKey != nil {
		return "", ""
	}
	return GetRelatesToFromBytes(evt.Content.VeryRaw)
}

func GetRelatesToFromBytes(content []byte) (id.EventID, event.RelationType) {
	results := gjson.GetManyBytes(content, relatesToPath, relationTypePath)
	if len(results) == 2 && results[0].Exists() && results[1].Exists() && results[0].Type == gjson.String && results[1].Type == gjson.String {
		return id.EventID(results[0].Str), event.RelationType(results[1].Str)
	}
	return "", ""
}

func getMegolmSessionID(evt *event.Event) id.SessionID {
	if evt.Type != event.EventEncrypted {
		return ""
	}
	res := gjson.GetBytes(evt.Content.VeryRaw, "session_id")
	if res.Exists() && res.Type == gjson.String {
		return id.SessionID(res.Str)
	}
	return ""
}

func (e *Event) GetReplyTo() id.EventID {
	content := e.Content
	if e.Decrypted != nil {
		content = e.Decrypted
	}
	result := gjson.GetBytes(content, replyToPath)
	if result.Type == gjson.String {
		return id.EventID(result.Str)
	}
	return ""
}

func (e *Event) sqlVariables() []any {
	var reactions, ownReactions any
	if e.Reactions != nil {
		reactions = e.Reactions
	}
	if len(e.OwnReactions) > 0 {
		ownReactions = e.OwnReactions
	}
	return []any{
		e.RoomID,
		e.ID,
		e.Sender,
		e.Type,
		e.StateKey,
		e.Timestamp.UnixMilli(),
		unsafeJSONString(e.Content),
		unsafeJSONString(e.Decrypted),
		dbutil.StrPtr(e.DecryptedType),
		unsafeJSONString(e.Unsigned),
		dbutil.JSONPtr(e.LocalContent),
		dbutil.StrPtr(e.TransactionID),
		dbutil.StrPtr(e.RedactedBy),
		dbutil.StrPtr(e.RelatesTo),
		dbutil.StrPtr(e.RelationType),
		dbutil.StrPtr(e.MegolmSessionID),
		dbutil.StrPtr(e.DecryptionError),
		dbutil.StrPtr(e.SendError),
		dbutil.JSON{Data: reactions},
		dbutil.JSON{Data: ownReactions},
		dbutil.NumPtr(e.LastEditRowID),
		e.UnreadType,
		dbutil.NumPtr(e.StickyDuration.Milliseconds()),
		unsafeJSONString(e.UnknownTopLevel),
	}
}

func (e *Event) GetNonPushUnreadType() UnreadType {
	if e.RelationType == event.RelReplace || e.RedactedBy != "" {
		return UnreadTypeNone
	}
	switch e.GetType() {
	case event.EventMessage, event.EventSticker, event.EventUnstablePollStart:
		return UnreadTypeNormal
	}
	return UnreadTypeNone
}

func (e *Event) CanUseForPreview() bool {
	switch e.GetType() {
	case event.EventMessage, event.EventSticker, event.EventUnstablePollStart:
		return e.RelationType != event.RelReplace && e.RedactedBy == ""
	default:
		return false
	}
}

func MakeFakeEvent(roomID id.RoomID, html string) *Event {
	return &Event{
		RowID:         -EventRowID(time.Now().UnixMilli()),
		TimelineRowID: 0,
		RoomID:        roomID,
		ID:            id.EventID("$gomuks-internal-" + random.String(10)),
		Sender:        cmdspec.FakeGomuksSender,
		Type:          event.EventMessage.Type,
		Timestamp:     jsontime.UnixMilliNow(),
		Content: exerrors.Must(json.Marshal(&event.MessageEventContent{
			MsgType:       event.MsgText,
			Format:        event.FormatHTML,
			FormattedBody: html,
		})),
		Unsigned: json.RawMessage("{}"),
		LocalContent: &LocalContent{
			SanitizedHTML: html,
		},
	}
}
