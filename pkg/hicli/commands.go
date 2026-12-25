// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.mau.fi/util/exgjson"
	"go.mau.fi/util/exstrings"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/format"
	"maunium.net/go/mautrix/id"

	"go.mau.fi/gomuks/pkg/hicli/cmdspec"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/version"
)

func (h *HiClient) ProcessCommand(
	ctx context.Context,
	roomID id.RoomID,
	cmd *event.MSC4391BotCommandInput,
	content *event.MessageEventContent,
	relatesTo *event.RelatesTo,
) (*database.Event, error) {
	ctx = mautrix.WithMaxRetries(ctx, 0)
	var responseHTML, responseText string
	var retErr error
	switch cmd.Command {
	case cmdspec.DiscardSession:
		responseText = h.handleCmdDiscardSession(ctx, roomID)
	case cmdspec.Meow:
		responseText = "Meow " + gjson.GetBytes(cmd.Arguments, "meow").Str
	case cmdspec.Version:
		responseHTML = format.RenderMarkdown(version.Gomuks.MarkdownDescription(), true, false).FormattedBody
	case cmdspec.Invite:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdInvite)
	case cmdspec.Kick:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdKick)
	case cmdspec.Ban:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdBan)
	case cmdspec.Join:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdJoin)
	case cmdspec.Leave:
		responseText = h.handleCmdLeave(ctx, roomID)
	case cmdspec.MyRoomNick:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdMyRoomNick)
	case cmdspec.MyRoomAvatar:
		responseText = h.handleCmdMyRoomAvatar(ctx, roomID, content)
	case cmdspec.GlobalNick:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdGlobalNick)
	case cmdspec.GlobalAvatar:
		responseText = h.handleCmdGlobalAvatar(ctx, content)
	case cmdspec.RoomName:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdRoomName)
	case cmdspec.RoomAvatar:
		responseText = h.handleCmdRoomAvatar(ctx, roomID, content)
	case cmdspec.Redact:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdRedact)
	case cmdspec.Raw:
		return callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdRaw)
	case cmdspec.UnencryptedRaw:
		return callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdUnencryptedRaw)
	case cmdspec.RawState:
		return callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdRaw)
	case cmdspec.AddAlias:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdAddAlias)
	case cmdspec.DelAlias:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdDelAlias)
	case cmdspec.ConvertToDM:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdConvertToDM)
	case cmdspec.ConvertToRoom:
		responseText = h.handleCmdConvertToRoom(ctx, roomID)
	case cmdspec.PowerLevel:
		responseText, retErr = callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdPowerLevel)
	case cmdspec.Poll:
		return callWithParsedArgs(ctx, roomID, cmd.Arguments, relatesTo, h.handleCmdPoll)
	default:
		responseHTML = fmt.Sprintf("Unknown command <code>%s</code>", html.EscapeString(cmd.Command))
	}
	if responseText != "" {
		responseHTML = html.EscapeString(responseText)
	}
	if retErr != nil {
		return nil, retErr
	} else if responseHTML == "" {
		return nil, nil
	}
	return database.MakeFakeEvent(roomID, responseHTML), nil
}

func callWithParsedArgs[T, R any](
	ctx context.Context,
	roomID id.RoomID,
	args json.RawMessage,
	relatesTo *event.RelatesTo,
	fn func(context.Context, id.RoomID, T, *event.RelatesTo) R,
) (R, error) {
	var parsedArgs T
	err := json.Unmarshal(args, &parsedArgs)
	if err != nil {
		var zero R
		return zero, err
	}
	return fn(ctx, roomID, parsedArgs, relatesTo), nil
}

func (h *HiClient) handleCmdDiscardSession(ctx context.Context, roomID id.RoomID) string {
	err := h.CryptoStore.RemoveOutboundGroupSession(ctx, roomID)
	if err != nil {
		return fmt.Sprintf("Failed to remove outbound megolm session: %s", err)
	}
	return "Successfully discarded the outbound megolm session for this room"
}

type inviteArgs struct {
	UserID id.UserID `json:"user_id"`
	Reason string    `json:"reason"`
}

func (h *HiClient) handleCmdInvite(ctx context.Context, roomID id.RoomID, args inviteArgs, _ *event.RelatesTo) string {
	_, err := h.Client.InviteUser(ctx, roomID, &mautrix.ReqInviteUser{
		Reason: args.Reason,
		UserID: args.UserID,
	})
	if err != nil {
		return fmt.Sprintf("Failed to send invite: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdKick(ctx context.Context, roomID id.RoomID, args inviteArgs, _ *event.RelatesTo) string {
	_, err := h.Client.KickUser(ctx, roomID, &mautrix.ReqKickUser{
		Reason: args.Reason,
		UserID: args.UserID,
	})
	if err != nil {
		return fmt.Sprintf("Failed to kick user: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdBan(ctx context.Context, roomID id.RoomID, args inviteArgs, _ *event.RelatesTo) string {
	_, err := h.Client.BanUser(ctx, roomID, &mautrix.ReqBanUser{
		Reason: args.Reason,
		UserID: args.UserID,
	})
	if err != nil {
		return fmt.Sprintf("Failed to ban user: %v", err)
	}
	return ""
}

type joinArgs struct {
	RoomReference string   `json:"room_reference"`
	Reason        string   `json:"reason"`
	Via           []string `json:"via"`
}

func (h *HiClient) handleCmdJoin(ctx context.Context, _ id.RoomID, args joinArgs, _ *event.RelatesTo) string {
	roomRef := args.RoomReference
	req := &mautrix.ReqJoinRoom{
		Reason: args.Reason,
		Via:    args.Via,
	}
	if url, _ := id.ParseMatrixURIOrMatrixToURL(roomRef); url != nil {
		roomRef = url.PrimaryIdentifier()
		if len(url.Via) > 0 {
			req.Via = url.Via
		}
	}
	if len(roomRef) == 0 || (roomRef[0] != '!' && roomRef[0] != '#') {
		return "Input is not a room ID or alias"
	}
	_, err := h.Client.JoinRoom(ctx, args.RoomReference, req)
	if err != nil {
		return fmt.Sprintf("Failed to join room: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdLeave(ctx context.Context, roomID id.RoomID) string {
	_, err := h.Client.LeaveRoom(ctx, roomID)
	if err != nil {
		return fmt.Sprintf("Failed to leave room: %v", err)
	}
	return ""
}

type myRoomNickParams struct {
	Name string `json:"name"`
}

func (h *HiClient) handleCmdMyRoomNick(ctx context.Context, roomID id.RoomID, params myRoomNickParams, _ *event.RelatesTo) string {
	if evt, err := h.DB.CurrentState.Get(ctx, roomID, event.StateMember, h.Account.UserID.String()); err != nil {
		return fmt.Sprintf("Failed to get current member event: %v", err)
	} else if evt == nil {
		return "No member event found for self in this room"
	} else if content, err := sjson.SetBytes(evt.Content, "displayname", params.Name); err != nil {
		return fmt.Sprintf("Failed to mutate member event content: %v", err)
	} else if content, err = sjson.DeleteBytes(content, "join_authorised_via_users_server"); err != nil {
		return fmt.Sprintf("Failed to mutate member event content: %v", err)
	} else if _, err = h.Client.SendStateEvent(ctx, roomID, event.StateMember, h.Account.UserID.String(), json.RawMessage(content)); err != nil {
		return fmt.Sprintf("Failed to update member event: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdGlobalNick(ctx context.Context, _ id.RoomID, params myRoomNickParams, _ *event.RelatesTo) string {
	if err := h.Client.SetDisplayName(ctx, params.Name); err != nil {
		return fmt.Sprintf("Failed to set display name: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdRoomName(ctx context.Context, roomID id.RoomID, params myRoomNickParams, _ *event.RelatesTo) string {
	_, err := h.Client.SendStateEvent(ctx, roomID, event.StateRoomName, "", &event.RoomNameEventContent{Name: params.Name})
	if err != nil {
		return fmt.Sprintf("Failed to set room name: %v", err)
	}
	return ""
}

func getAvatarURLFromContent(content *event.MessageEventContent) (id.ContentURI, string) {
	if content.File != nil {
		return id.ContentURI{}, "The attached image must be unencrypted"
	} else if content.URL == "" || content.MsgType != event.MsgImage {
		return id.ContentURI{}, "An image must be attached"
	} else if avatarURL, err := content.URL.Parse(); err != nil {
		return id.ContentURI{}, fmt.Sprintf("Failed to parse content URL: %v", err)
	} else {
		return avatarURL, ""
	}
}

func (h *HiClient) handleCmdMyRoomAvatar(ctx context.Context, roomID id.RoomID, content *event.MessageEventContent) string {
	if avatarURL, errStr := getAvatarURLFromContent(content); errStr != "" {
		return errStr
	} else if evt, err := h.DB.CurrentState.Get(ctx, roomID, event.StateMember, h.Account.UserID.String()); err != nil {
		return fmt.Sprintf("Failed to get current member event: %v", err)
	} else if evt == nil {
		return "No member event found for self in this room"
	} else if content, err := sjson.SetBytes(evt.Content, "avatar_url", avatarURL.String()); err != nil {
		return fmt.Sprintf("Failed to mutate member event content: %v", err)
	} else if content, err = sjson.DeleteBytes(content, "join_authorised_via_users_server"); err != nil {
		return fmt.Sprintf("Failed to mutate member event content: %v", err)
	} else if _, err = h.Client.SendStateEvent(ctx, roomID, event.StateMember, h.Account.UserID.String(), json.RawMessage(content)); err != nil {
		return fmt.Sprintf("Failed to update member event: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdGlobalAvatar(ctx context.Context, content *event.MessageEventContent) string {
	if avatarURL, errStr := getAvatarURLFromContent(content); errStr != "" {
		return errStr
	} else if err := h.Client.SetAvatarURL(ctx, avatarURL); err != nil {
		return fmt.Sprintf("Failed to set avatar URL: %v", err)
	}
	return ""
}

func (h *HiClient) handleCmdRoomAvatar(ctx context.Context, roomID id.RoomID, content *event.MessageEventContent) string {
	if avatarURL, errStr := getAvatarURLFromContent(content); errStr != "" {
		return errStr
	} else if _, err := h.Client.SendStateEvent(ctx, roomID, event.StateRoomAvatar, "", &event.RoomAvatarEventContent{URL: avatarURL.CUString()}); err != nil {
		return fmt.Sprintf("Failed to set room avatar: %v", err)
	}
	return ""
}

type redactParams struct {
	EventID id.EventID `json:"event_id"`
	Reason  string     `json:"reason"`
}

func (h *HiClient) handleCmdRedact(ctx context.Context, roomID id.RoomID, params redactParams, _ *event.RelatesTo) string {
	if !strings.HasPrefix(string(params.EventID), "$") {
		url, err := id.ParseMatrixURIOrMatrixToURL(string(params.EventID))
		if err != nil {
			return "Input is not a valid event ID or URL"
		}
		roomID = url.RoomID()
		params.EventID = url.EventID()
		if params.EventID == "" {
			return "Input is not a valid event ID or event URL"
		}
	}
	_, err := h.Client.RedactEvent(ctx, roomID, params.EventID, mautrix.ReqRedact{
		Reason: params.Reason,
	})
	if err != nil {
		return fmt.Sprintf("Failed to redact event: %v", err)
	}
	return ""
}

type rawArguments struct {
	EventType string  `json:"event_type"`
	StateKey  *string `json:"state_key"`
	JSON      string  `json:"json"`
}

func (h *HiClient) handleCmdRaw(ctx context.Context, roomID id.RoomID, args rawArguments, rel *event.RelatesTo) *database.Event {
	return h.handleCmdRawInternal(ctx, roomID, args, defaultEncryption, rel)
}

func (h *HiClient) handleCmdUnencryptedRaw(ctx context.Context, roomID id.RoomID, args rawArguments, rel *event.RelatesTo) *database.Event {
	return h.handleCmdRawInternal(ctx, roomID, args, forceUnencrypted, rel)
}

func (h *HiClient) handleCmdRawInternal(ctx context.Context, roomID id.RoomID, args rawArguments, encryptionOverride forceEncryptionType, rel *event.RelatesTo) *database.Event {
	jsonData := json.RawMessage(exstrings.UnsafeBytes(args.JSON))
	if !json.Valid(jsonData) {
		return database.MakeFakeEvent(roomID, "Invalid JSON entered")
	}
	if rel != nil {
		var err error
		jsonData, err = sjson.SetBytes(jsonData, exgjson.Path("m.relates_to"), rel)
		if err != nil {
			return database.MakeFakeEvent(roomID, fmt.Sprintf("Failed to add relates_to: %s", html.EscapeString(err.Error())))
		}
	}
	if args.StateKey != nil {
		_, err := h.SetState(ctx, roomID, event.Type{Type: args.EventType, Class: event.StateEventType}, *args.StateKey, jsonData)
		if err != nil {
			return database.MakeFakeEvent(roomID, fmt.Sprintf("Failed to send state event: %s", html.EscapeString(err.Error())))
		}
		return nil
	} else {
		evt, err := h.send(ctx, roomID, event.Type{Type: args.EventType}, jsonData, "", encryptionOverride, false, 0)
		if err != nil {
			return database.MakeFakeEvent(roomID, fmt.Sprintf("Failed to send event: %s", html.EscapeString(err.Error())))
		}
		return evt
	}
}

func (h *HiClient) handleCmdAddAlias(ctx context.Context, roomID id.RoomID, args myRoomNickParams, _ *event.RelatesTo) string {
	fullAlias := id.NewRoomAlias(args.Name, h.Account.UserID.Homeserver())
	_, err := h.Client.CreateAlias(ctx, fullAlias, roomID)
	if err != nil {
		return fmt.Sprintf("Failed to create alias: %v", err)
	}
	return fmt.Sprintf("Created alias %s", fullAlias)
}

func (h *HiClient) handleCmdDelAlias(ctx context.Context, _ id.RoomID, args myRoomNickParams, _ *event.RelatesTo) string {
	fullAlias := id.NewRoomAlias(args.Name, h.Account.UserID.Homeserver())
	_, err := h.Client.DeleteAlias(ctx, fullAlias)
	if err != nil {
		return fmt.Sprintf("Failed to delete alias: %v", err)
	}
	return fmt.Sprintf("Deleted alias %s", fullAlias)
}

type convertToDMParams struct {
	OtherUserID id.UserID `json:"other_user"`
}

func (h *HiClient) handleCmdConvertToDM(ctx context.Context, roomID id.RoomID, args convertToDMParams, _ *event.RelatesTo) string {
	if args.OtherUserID == "" {
		roomInfo, err := h.DB.Room.Get(ctx, roomID)
		if err != nil {
			return fmt.Sprintf("Failed to get room info: %v", err)
		} else if roomInfo == nil || roomInfo.LazyLoadSummary == nil || len(roomInfo.LazyLoadSummary.Heroes) == 0 {
			return "Lazy load summary not available, cannot determine other user ID. Please specify it explicitly."
		}
		var functionalMembers []id.UserID
		functionalMembersEvt, _ := h.DB.CurrentState.Get(ctx, roomID, event.StateElementFunctionalMembers, "")
		if functionalMembersEvt != nil {
			mautrixEvt := functionalMembersEvt.AsRawMautrix()
			_ = mautrixEvt.Content.ParseRaw(mautrixEvt.Type)
			content, ok := mautrixEvt.Content.Parsed.(*event.ElementFunctionalMembersContent)
			if ok {
				functionalMembers = content.ServiceMembers
			}
		}
		for _, hero := range roomInfo.LazyLoadSummary.Heroes {
			if slices.Contains(functionalMembers, hero) || hero == h.Account.UserID {
				continue
			} else if args.OtherUserID == "" {
				args.OtherUserID = hero
			} else {
				return "Multiple other users found, please specify user to mark as DM with explicitly"
			}
		}
	}
	err := h.ConvertToDM(ctx, roomID, args.OtherUserID)
	if errors.Is(err, ErrMDirectNoOp) {
		return fmt.Sprintf("Room is already marked as a DM with %s", args.OtherUserID)
	} else if err != nil {
		return fmt.Sprintf("Failed to mark room as a DM: %v", err)
	}
	return fmt.Sprintf("Marked room as a DM with %s", args.OtherUserID)
}

func (h *HiClient) handleCmdConvertToRoom(ctx context.Context, roomID id.RoomID) string {
	err := h.ConvertToDM(ctx, roomID, "")
	if errors.Is(err, ErrMDirectNoOp) {
		return "Room is already not marked as a DM"
	} else if err != nil {
		return fmt.Sprintf("Failed to unmark room as a DM: %v", err)
	}
	return "Unmarked room as a DM"
}

type powerLevelParams struct {
	Thing string `json:"thing"`
	Value int    `json:"value"`
}

func (h *HiClient) handleCmdPowerLevel(ctx context.Context, roomID id.RoomID, args powerLevelParams, _ *event.RelatesTo) string {
	pls, err := h.DB.CurrentState.Get(ctx, roomID, event.StatePowerLevels, "")
	if err != nil {
		return fmt.Sprintf("Failed to get current power level event: %v", err)
	}
	var plContent event.PowerLevelsEventContent
	err = json.Unmarshal(pls.Content, &plContent)
	if err != nil {
		return fmt.Sprintf("Failed to parse current power level event content: %v", err)
	}
	switch args.Thing {
	case "users_default":
		plContent.UsersDefault = args.Value
	case "events_default":
		plContent.EventsDefault = args.Value
	case "state_default":
		plContent.StateDefaultPtr = &args.Value
	case "invite":
		plContent.InvitePtr = &args.Value
	case "kick":
		plContent.KickPtr = &args.Value
	case "ban":
		plContent.BanPtr = &args.Value
	case "redact":
		plContent.RedactPtr = &args.Value
	case "room", "notifications.room":
		if plContent.Notifications == nil {
			plContent.Notifications = &event.NotificationPowerLevels{}
		}
		plContent.Notifications.RoomPtr = &args.Value
	default:
		var forceUser, forceEvent bool
		args.Thing, forceUser = strings.CutPrefix(args.Thing, "users.")
		args.Thing, forceEvent = strings.CutPrefix(args.Thing, "events.")
		if strings.HasPrefix(args.Thing, "@") && !forceEvent {
			plContent.SetUserLevel(id.UserID(args.Thing), args.Value)
		} else {
			if forceUser {
				return "Invalid user power level key"
			}
			if plContent.Events == nil {
				plContent.Events = make(map[string]int)
			}
			plContent.Events[args.Thing] = args.Value
		}
	}
	_, err = h.SetState(ctx, roomID, event.StatePowerLevels, "", &plContent)
	if err != nil {
		return fmt.Sprintf("Failed to update power level event: %v", err)
	}
	return ""
}

type pollParams struct {
	Question      string   `json:"question"`
	Options       []string `json:"options"`
	MaxSelections int      `json:"max_selections"`
}

func (h *HiClient) handleCmdPoll(ctx context.Context, roomID id.RoomID, args pollParams, rel *event.RelatesTo) *database.Event {
	if len(args.Options) == 0 {
		return database.MakeFakeEvent(roomID, "Poll must have at least one option")
	}
	if args.MaxSelections <= 0 || args.MaxSelections > len(args.Options) {
		args.MaxSelections = len(args.Options)
	}
	content := &event.PollStartEventContent{
		RelatesTo: rel,
		PollStart: event.PollStart{
			Kind:          "org.matrix.msc3381.disclosed",
			MaxSelections: args.MaxSelections,
			Question: event.MSC1767Message{
				Text: args.Question,
			},
			Answers: make([]event.PollOption, len(args.Options)),
		},
	}
	for i, option := range args.Options {
		content.PollStart.Answers[i] = event.PollOption{
			ID: random.String(8),
			MSC1767Message: event.MSC1767Message{
				Text: option,
			},
		}
	}
	evt, err := h.send(ctx, roomID, event.EventUnstablePollStart, content, "", defaultEncryption, false, 0)
	if err != nil {
		return database.MakeFakeEvent(roomID, fmt.Sprintf("Failed to send event: %s", html.EscapeString(err.Error())))
	}
	return evt
}
