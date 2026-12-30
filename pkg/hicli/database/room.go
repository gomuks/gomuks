// Copyright (c) 2024 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/util/dbutil"
	"go.mau.fi/util/exslices"
	"go.mau.fi/util/jsontime"
	"go.mau.fi/util/ptr"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

const (
	getRoomBaseQuery = `
		SELECT room_id, creation_content, tombstone_content, name, name_quality,
		       avatar, explicit_avatar, dm_user_id, topic, canonical_alias,
		       lazy_load_summary, encryption_event, has_member_list, preview_event_rowid, sorting_timestamp,
		       unread_highlights, unread_notifications, unread_messages, marked_unread, prev_batch, bridge_info
		FROM room
	`
	getRoomsBySortingTimestampQuery = getRoomBaseQuery + `WHERE sorting_timestamp < $1 AND sorting_timestamp > 0 AND room_type<>'m.space' ORDER BY sorting_timestamp DESC LIMIT $2`
	getRoomsByModTimestampQuery     = getRoomBaseQuery + `WHERE mod_timestamp > $1`
	getRoomsByTypeQuery             = getRoomBaseQuery + `WHERE room_type = $1`
	getRoomByIDQuery                = getRoomBaseQuery + `WHERE room_id = $1`
	ensureRoomExistsQuery           = `
		INSERT INTO room (room_id) VALUES ($1)
		ON CONFLICT (room_id) DO NOTHING
	`
	updateRoomFromSyncQuery = `
		UPDATE room
		SET room_type = COALESCE(room.room_type, json($2)->>'$.type', ''),
		    creation_content = COALESCE(room.creation_content, $2),
		    tombstone_content = COALESCE(room.tombstone_content, $3),
			name = COALESCE($4, room.name),
			name_quality = CASE WHEN $4 IS NOT NULL THEN $5 ELSE room.name_quality END,
			avatar = COALESCE($6, room.avatar),
			explicit_avatar = CASE WHEN $6 IS NOT NULL THEN $7 ELSE room.explicit_avatar END,
			dm_user_id = CASE WHEN $8='' THEN NULL ELSE COALESCE($8, room.dm_user_id) END,
			topic = COALESCE($9, room.topic),
			canonical_alias = COALESCE($10, room.canonical_alias),
			lazy_load_summary = COALESCE($11, room.lazy_load_summary),
			encryption_event = COALESCE($12, room.encryption_event),
			has_member_list = room.has_member_list OR $13,
			preview_event_rowid = COALESCE($14, room.preview_event_rowid),
			sorting_timestamp = COALESCE($15, room.sorting_timestamp),
			mod_timestamp = unixepoch('subsec')*1000,
			unread_highlights = COALESCE($16, room.unread_highlights),
			unread_notifications = COALESCE($17, room.unread_notifications),
			unread_messages = COALESCE($18, room.unread_messages),
			marked_unread = COALESCE($19, room.marked_unread),
			prev_batch = COALESCE($20, room.prev_batch),
			bridge_info = COALESCE($21, room.bridge_info)
		WHERE room_id = $1
	`
	bumpRoomModTimestampQuery = `
		UPDATE room SET mod_timestamp = unixepoch('subsec')*1000 WHERE room_id IN (%s)
	`
	// TODO this might not need to bump mod timestamp
	setRoomPrevBatchQuery = `
		UPDATE room SET prev_batch = $2, mod_timestamp = unixepoch('subsec')*1000 WHERE room_id = $1
	`
	addLeftRoomRowQuery = `
		INSERT INTO left_room (room_id) VALUES ($1) ON CONFLICT (room_id) DO UPDATE
			SET mod_timestamp = unixepoch('subsec') * 1000
	`
	getTotalUnreadNotificationsQuery = `SELECT COALESCE(SUM(unread_notifications), 0) FROM room`

	getLeftRoomsQuery = `SELECT room_id FROM left_room WHERE mod_timestamp > $1`
	deleteRoomQuery   = `
		DELETE FROM room WHERE room_id = $1
	`
	updateRoomPreviewIfLaterOnTimelineQuery = `
		UPDATE room
		SET preview_event_rowid = $2,
		    sorting_timestamp = CASE WHEN $3 > sorting_timestamp THEN $3 ELSE sorting_timestamp END,
		    mod_timestamp = unixepoch('subsec')*1000
		WHERE room_id = $1
		  AND COALESCE((SELECT rowid FROM timeline WHERE event_rowid = $2), -1)
		          > COALESCE((SELECT rowid FROM timeline WHERE event_rowid = preview_event_rowid), 0)
		RETURNING preview_event_rowid, sorting_timestamp
	`
	recalculateRoomPreviewEventQuery = `
		SELECT rowid
		FROM event
		WHERE
			room_id = $1
			AND (type IN ('m.room.message', 'm.sticker')
				OR (type = 'm.room.encrypted'
					AND decrypted_type IN ('m.room.message', 'm.sticker')))
			AND (relation_type IS NULL OR relation_type <> 'm.replace')
			AND redacted_by IS NULL
			AND timestamp <= $2
		ORDER BY timestamp DESC
		LIMIT 1
	`
)

type RoomQuery struct {
	*dbutil.QueryHelper[*Room]
}

func (rq *RoomQuery) Get(ctx context.Context, roomID id.RoomID) (*Room, error) {
	return rq.QueryOne(ctx, getRoomByIDQuery, roomID)
}

func (rq *RoomQuery) GetBySortTS(ctx context.Context, maxTS time.Time, limit int) ([]*Room, error) {
	return rq.QueryMany(ctx, getRoomsBySortingTimestampQuery, maxTS.UnixMilli(), limit)
}

func (rq *RoomQuery) GetAllChangedSince(ctx context.Context, since int64) ([]*Room, error) {
	return rq.QueryMany(ctx, getRoomsByModTimestampQuery, since)
}

func (rq *RoomQuery) GetAllSpaces(ctx context.Context) ([]*Room, error) {
	return rq.QueryMany(ctx, getRoomsByTypeQuery, event.RoomTypeSpace)
}

func (rq *RoomQuery) GetTotalUnreadNotifications(ctx context.Context) (count int, err error) {
	err = rq.GetDB().QueryRow(ctx, getTotalUnreadNotificationsQuery).Scan(&count)
	return
}

func (rq *RoomQuery) Update(ctx context.Context, room *Room) error {
	return rq.Exec(ctx, updateRoomFromSyncQuery, room.sqlVariables()...)
}

func (rq *RoomQuery) Delete(ctx context.Context, roomID id.RoomID) error {
	err := rq.Exec(ctx, addLeftRoomRowQuery, roomID)
	if err != nil {
		return err
	}
	return rq.Exec(ctx, deleteRoomQuery, roomID)
}

func (rq *RoomQuery) GetLeftRoomsSince(ctx context.Context, since int64) ([]id.RoomID, error) {
	return roomIDScanner.NewRowIter(rq.GetDB().Query(ctx, getLeftRoomsQuery, since)).AsList()
}

func (rq *RoomQuery) CreateRow(ctx context.Context, roomID id.RoomID) error {
	return rq.Exec(ctx, ensureRoomExistsQuery, roomID)
}

func (rq *RoomQuery) SetPrevBatch(ctx context.Context, roomID id.RoomID, prevBatch string) error {
	return rq.Exec(ctx, setRoomPrevBatchQuery, roomID, prevBatch)
}

func (rq *RoomQuery) BumpModTimestamp(ctx context.Context, roomIDs ...id.RoomID) error {
	if len(roomIDs) == 0 {
		return nil
	}
	placeholders := strings.Repeat("?,", len(roomIDs))
	placeholders = placeholders[:len(placeholders)-1]
	query := fmt.Sprintf(bumpRoomModTimestampQuery, placeholders)
	return rq.Exec(ctx, query, exslices.CastToAny(roomIDs)...)
}

func (rq *RoomQuery) UpdatePreviewIfLaterOnTimeline(
	ctx context.Context, roomID id.RoomID, rowID EventRowID, sortingTimestamp jsontime.UnixMilli,
) (newPreviewRowID EventRowID, newSortingTimestamp jsontime.UnixMilli, err error) {
	if sortingTimestamp.After(time.Now()) {
		sortingTimestamp = jsontime.UnixMilliNow()
	}
	err = rq.GetDB().QueryRow(ctx, updateRoomPreviewIfLaterOnTimelineQuery, roomID, rowID, sortingTimestamp).Scan(&newPreviewRowID, &newSortingTimestamp)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

func (rq *RoomQuery) RecalculatePreview(ctx context.Context, roomID id.RoomID) (rowID EventRowID, err error) {
	err = rq.GetDB().QueryRow(ctx, recalculateRoomPreviewEventQuery, roomID, time.Now().UnixMilli()).Scan(&rowID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

type NameQuality int

type BridgeInfoSection struct {
	ID          string              `json:"id,omitempty"`
	DisplayName string              `json:"displayname,omitempty"`
	AvatarURL   id.ContentURIString `json:"avatar_url,omitempty"`
	ExternalURL string              `json:"external_url,omitempty"`
}

type BridgeInfo struct {
	Protocol      BridgeInfoSection  `json:"protocol"`
	Network       *BridgeInfoSection `json:"network,omitempty"`
	SourceEventTS int64              `json:"-"`
}

func (bi *BridgeInfo) Equals(other *BridgeInfo) bool {
	if bi == nil || other == nil {
		return bi == nil && other == nil
	}
	return bi.Protocol == other.Protocol && ptr.Val(bi.Network) == ptr.Val(other.Network)
}

const (
	NameQualityNil NameQuality = iota
	NameQualityParticipants
	NameQualityCanonicalAlias
	NameQualityExplicit
)

const PrevBatchPaginationComplete = "fi.mau.gomuks.pagination_complete"

type Room struct {
	ID              id.RoomID                    `json:"room_id"`
	CreationContent *event.CreateEventContent    `json:"creation_content,omitempty"`
	Tombstone       *event.TombstoneEventContent `json:"tombstone,omitempty"`

	Name           *string        `json:"name,omitempty"`
	NameQuality    NameQuality    `json:"name_quality"`
	Avatar         *id.ContentURI `json:"avatar,omitempty"`
	ExplicitAvatar bool           `json:"explicit_avatar"`
	DMUserID       *id.UserID     `json:"dm_user_id,omitempty"`
	Topic          *string        `json:"topic,omitempty"`
	CanonicalAlias *id.RoomAlias  `json:"canonical_alias,omitempty"`

	LazyLoadSummary *mautrix.LazyLoadSummary `json:"lazy_load_summary,omitempty"`

	EncryptionEvent *event.EncryptionEventContent `json:"encryption_event,omitempty"`
	HasMemberList   bool                          `json:"has_member_list"`

	BridgeInfo *BridgeInfo `json:"bridge_info,omitempty"`

	PreviewEventRowID EventRowID         `json:"preview_event_rowid"`
	SortingTimestamp  jsontime.UnixMilli `json:"sorting_timestamp"`
	UnreadCounts
	MarkedUnread *bool `json:"marked_unread,omitempty"`

	PrevBatch string `json:"-"`
}

func (r *Room) GetType() event.RoomType {
	if r != nil && r.CreationContent != nil {
		return r.CreationContent.Type
	}
	return ""
}

func (r *Room) EnsureNotNil() {
	if r.CreationContent == nil {
		r.CreationContent = &event.CreateEventContent{}
	}
	if r.Name == nil {
		r.Name = new("")
	}
	if r.Avatar == nil {
		r.Avatar = new(id.ContentURI{})
	}
	if r.Topic == nil {
		r.Topic = new("")
	}
	if r.CanonicalAlias == nil {
		r.CanonicalAlias = ptr.Ptr(id.RoomAlias(""))
	}
}

func (r *Room) VisibleMetaIsEqual(other *Room) bool {
	return ptr.Val(r.Name) == ptr.Val(other.Name) &&
		ptr.Val(r.Avatar) == ptr.Val(other.Avatar) &&
		ptr.Val(r.Topic) == ptr.Val(other.Topic) &&
		ptr.Val(r.CanonicalAlias) == ptr.Val(other.CanonicalAlias) &&
		ptr.Val(r.DMUserID) == ptr.Val(other.DMUserID) &&
		r.LazyLoadSummary.Equal(other.LazyLoadSummary) &&
		ptr.Val(r.EncryptionEvent).Algorithm == ptr.Val(other.EncryptionEvent).Algorithm &&
		r.BridgeInfo.Equals(other.BridgeInfo) &&
		r.HasMemberList == other.HasMemberList
}

func (r *Room) CheckChangesAndCopyInto(other *Room) (hasChanges, hasSyncableChanges bool) {
	if r.CreationContent != nil {
		other.CreationContent = r.CreationContent
		hasChanges = true
	}
	if r.Tombstone != nil {
		other.Tombstone = r.Tombstone
		hasChanges = true
	}
	if r.Name != nil && r.NameQuality >= other.NameQuality {
		other.Name = r.Name
		other.NameQuality = r.NameQuality
		hasChanges = true
	}
	if r.Avatar != nil {
		other.Avatar = r.Avatar
		other.ExplicitAvatar = r.ExplicitAvatar
		hasChanges = true
	}
	if r.DMUserID != nil {
		other.DMUserID = r.DMUserID
		hasChanges = true
	}
	if r.Topic != nil {
		other.Topic = r.Topic
		hasChanges = true
	}
	if r.CanonicalAlias != nil {
		other.CanonicalAlias = r.CanonicalAlias
		hasChanges = true
	}
	if r.LazyLoadSummary != nil {
		other.LazyLoadSummary = r.LazyLoadSummary
		hasChanges = true
	}
	if r.BridgeInfo != nil && !r.BridgeInfo.Equals(other.BridgeInfo) {
		other.BridgeInfo = r.BridgeInfo
		hasChanges = true
	}
	if r.EncryptionEvent != nil && other.EncryptionEvent == nil {
		other.EncryptionEvent = r.EncryptionEvent
		hasChanges = true
	}
	if r.HasMemberList && !other.HasMemberList {
		hasChanges = true
		other.HasMemberList = true
	}
	if r.PreviewEventRowID != 0 {
		other.PreviewEventRowID = r.PreviewEventRowID
		hasChanges = true
	}
	if r.SortingTimestamp.After(other.SortingTimestamp.Time) {
		other.SortingTimestamp = r.SortingTimestamp
		hasChanges = true
	}
	if r.UnreadHighlights != other.UnreadHighlights {
		other.UnreadHighlights = r.UnreadHighlights
		hasChanges = true
	}
	if r.UnreadNotifications != other.UnreadNotifications {
		other.UnreadNotifications = r.UnreadNotifications
		hasChanges = true
	}
	if r.UnreadMessages != other.UnreadMessages {
		other.UnreadMessages = r.UnreadMessages
		hasChanges = true
	}
	if r.MarkedUnread != nil && ptr.Val(r.MarkedUnread) != ptr.Val(other.MarkedUnread) {
		other.MarkedUnread = r.MarkedUnread
		hasChanges = true
	}
	hasSyncableChanges = hasChanges
	if r.PrevBatch != "" && r.PrevBatch != other.PrevBatch {
		other.PrevBatch = r.PrevBatch
		hasChanges = true
	}
	return
}

func (r *Room) Scan(row dbutil.Scannable) (*Room, error) {
	var prevBatch sql.NullString
	var previewEventRowID, sortingTimestamp sql.NullInt64
	err := row.Scan(
		&r.ID,
		dbutil.JSON{Data: &r.CreationContent},
		dbutil.JSON{Data: &r.Tombstone},
		&r.Name,
		&r.NameQuality,
		&r.Avatar,
		&r.ExplicitAvatar,
		&r.DMUserID,
		&r.Topic,
		&r.CanonicalAlias,
		dbutil.JSON{Data: &r.LazyLoadSummary},
		dbutil.JSON{Data: &r.EncryptionEvent},
		&r.HasMemberList,
		&previewEventRowID,
		&sortingTimestamp,
		&r.UnreadHighlights,
		&r.UnreadNotifications,
		&r.UnreadMessages,
		&r.MarkedUnread,
		&prevBatch,
		dbutil.JSON{Data: &r.BridgeInfo},
	)
	if err != nil {
		return nil, err
	}
	r.PrevBatch = prevBatch.String
	r.PreviewEventRowID = EventRowID(previewEventRowID.Int64)
	r.SortingTimestamp = jsontime.UMInt(sortingTimestamp.Int64)
	return r, nil
}

func (r *Room) sqlVariables() []any {
	return []any{
		r.ID,
		dbutil.JSONPtr(r.CreationContent),
		dbutil.JSONPtr(r.Tombstone),
		r.Name,
		r.NameQuality,
		r.Avatar,
		r.ExplicitAvatar,
		r.DMUserID,
		r.Topic,
		r.CanonicalAlias,
		dbutil.JSONPtr(r.LazyLoadSummary),
		dbutil.JSONPtr(r.EncryptionEvent),
		r.HasMemberList,
		dbutil.NumPtr(r.PreviewEventRowID),
		dbutil.UnixMilliPtr(r.SortingTimestamp.Time),
		r.UnreadHighlights,
		r.UnreadNotifications,
		r.UnreadMessages,
		r.MarkedUnread,
		dbutil.StrPtr(r.PrevBatch),
		dbutil.JSONPtr(r.BridgeInfo),
	}
}

func (r *Room) BumpSortingTimestamp(evt *Event) bool {
	if !evt.CanUseForPreview() || evt.Timestamp.Before(r.SortingTimestamp.Time) {
		return false
	}
	r.SortingTimestamp = evt.Timestamp
	now := time.Now()
	if r.SortingTimestamp.After(now) {
		r.SortingTimestamp = jsontime.UM(now)
	}
	return true
}
