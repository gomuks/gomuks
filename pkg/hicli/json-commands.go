// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/ssss"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/event/extev"
	"maunium.net/go/mautrix/id"
	"maunium.net/go/mautrix/oauth"
	"maunium.net/go/mautrix/pushrules"

	"go.mau.fi/gomuks/pkg/hicli/cmdspec"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
)

func (h *HiClient) handleJSONCommand(ctx context.Context, req *JSONCommand) (any, error) {
	switch req.Command {
	case jsoncmd.ReqGetState:
		return jsoncmd.GetState.RunCtx(ctx, req.Data, h.API.GetState)
	case jsoncmd.ReqCancel:
		return jsoncmd.Cancel.Run(req.Data, func(params *jsoncmd.CancelRequestParams) (bool, error) {
			h.jsonRequestsLock.Lock()
			cancelTarget, ok := h.jsonRequests[params.RequestID]
			h.jsonRequestsLock.Unlock()
			if !ok {
				return false, nil
			}
			if params.Reason == "" {
				cancelTarget(nil)
			} else {
				cancelTarget(errors.New(params.Reason))
			}
			return true, nil
		})
	case jsoncmd.ReqSendMessage:
		return jsoncmd.SendMessage.RunCtx(ctx, req.Data, h.API.SendMessage)
	case jsoncmd.ReqSendEvent:
		return jsoncmd.SendEvent.RunCtx(ctx, req.Data, h.API.SendEvent)
	case jsoncmd.ReqSendStickyEvent:
		return jsoncmd.SendStickyEvent.RunCtx(ctx, req.Data, h.API.SendStickyEvent)
	case jsoncmd.ReqResendEvent:
		return jsoncmd.ResendEvent.RunCtx(ctx, req.Data, h.API.ResendEvent)
	case jsoncmd.ReqReportEvent:
		return jsoncmd.ReportEvent.RunCtx(ctx, req.Data, h.API.ReportEvent)
	case jsoncmd.ReqRedactEvent:
		return jsoncmd.RedactEvent.RunCtx(ctx, req.Data, h.API.RedactEvent)
	case jsoncmd.ReqSetState:
		return jsoncmd.SetState.RunCtx(ctx, req.Data, h.API.SetState)
	case jsoncmd.ReqUpdateDelayedEvent:
		return jsoncmd.UpdateDelayedEvent.RunCtx(ctx, req.Data, h.API.UpdateDelayedEvent)
	case jsoncmd.ReqSetMembership:
		return jsoncmd.SetMembership.RunCtx(ctx, req.Data, h.API.SetMembership)
	case jsoncmd.ReqSetAccountData:
		return jsoncmd.SetAccountData.RunCtx(ctx, req.Data, h.API.SetAccountData)
	case jsoncmd.ReqMarkRead:
		return jsoncmd.MarkRead.RunCtx(ctx, req.Data, h.API.MarkRead)
	case jsoncmd.ReqSetTyping:
		return jsoncmd.SetTyping.RunCtx(ctx, req.Data, h.API.SetTyping)
	case jsoncmd.ReqGetProfile:
		return jsoncmd.GetProfile.RunCtx(ctx, req.Data, h.API.GetProfile)
	case jsoncmd.ReqSetProfileField:
		return jsoncmd.SetProfileField.RunCtx(ctx, req.Data, h.API.SetProfileField)
	case jsoncmd.ReqSetProfileAnnotation:
		return jsoncmd.SetProfileAnnotation.RunCtx(ctx, req.Data, h.API.SetProfileAnnotation)
	case jsoncmd.ReqGetMutualRooms:
		return jsoncmd.GetMutualRooms.RunCtx(ctx, req.Data, h.API.GetMutualRooms)
	case jsoncmd.ReqTrackUserDevices:
		return jsoncmd.TrackUserDevices.RunCtx(ctx, req.Data, h.API.TrackUserDevices)
	case jsoncmd.ReqResetMasterKeyTOFU:
		return jsoncmd.ResetMasterKeyTOFU.RunCtx(ctx, req.Data, h.API.ResetMasterKeyTOFU)
	case jsoncmd.ReqGetProfileEncryptionInfo:
		return jsoncmd.GetProfileEncryptionInfo.RunCtx(ctx, req.Data, h.API.GetProfileEncryptionInfo)
	case jsoncmd.ReqGetOwnDevices:
		return jsoncmd.GetOwnDevices.RunCtx(ctx, req.Data, h.API.GetOwnDevices)
	case jsoncmd.ReqGetEvent:
		return jsoncmd.GetEvent.RunCtx(ctx, req.Data, h.API.GetEvent)
	case jsoncmd.ReqGetEventByRowID:
		return jsoncmd.GetEventByRowID.RunCtx(ctx, req.Data, h.API.GetEventByRowID)
	case jsoncmd.ReqGetRelatedEvents:
		return jsoncmd.GetRelatedEvents.RunCtx(ctx, req.Data, h.API.GetRelatedEvents)
	case jsoncmd.ReqGetStickyEvents:
		return jsoncmd.GetStickyEvents.RunCtx(ctx, req.Data, h.API.GetStickyEvents)
	case jsoncmd.ReqGetEventContext:
		return jsoncmd.GetEventContext.RunCtx(ctx, req.Data, h.API.GetEventContext)
	case jsoncmd.ReqPaginateManual:
		return jsoncmd.PaginateManual.RunCtx(ctx, req.Data, h.API.PaginateManual)
	case jsoncmd.ReqGetThreads:
		return jsoncmd.GetThreads.RunCtx(ctx, req.Data, h.API.GetThreads)
	case jsoncmd.ReqSearchLocal:
		return jsoncmd.SearchLocal.RunCtx(ctx, req.Data, h.API.SearchLocal)
	case jsoncmd.ReqSearchServer:
		return jsoncmd.SearchServer.RunCtx(ctx, req.Data, h.API.SearchServer)
	case jsoncmd.ReqGetMentions:
		return jsoncmd.GetMentions.RunCtx(ctx, req.Data, h.API.GetMentions)
	case jsoncmd.ReqGetRoomState:
		return jsoncmd.GetRoomState.RunCtx(ctx, req.Data, h.API.GetRoomState)
	case jsoncmd.ReqGetSpecificRoomState:
		return jsoncmd.GetSpecificRoomState.RunCtx(ctx, req.Data, h.API.GetSpecificRoomState)
	case jsoncmd.ReqGetReceipts:
		return jsoncmd.GetReceipts.RunCtx(ctx, req.Data, h.API.GetReceipts)
	case jsoncmd.ReqPaginate:
		return jsoncmd.Paginate.RunCtx(ctx, req.Data, h.API.Paginate)
	case jsoncmd.ReqGetRoomSummary:
		return jsoncmd.GetRoomSummary.RunCtx(ctx, req.Data, h.API.GetRoomSummary)
	case jsoncmd.ReqGetSpaceHierarchy:
		return jsoncmd.GetSpaceHierarchy.RunCtx(ctx, req.Data, h.API.GetSpaceHierarchy)
	case jsoncmd.ReqJoinRoom:
		return jsoncmd.JoinRoom.RunCtx(ctx, req.Data, h.API.JoinRoom)
	case jsoncmd.ReqKnockRoom:
		return jsoncmd.KnockRoom.RunCtx(ctx, req.Data, h.API.KnockRoom)
	case jsoncmd.ReqLeaveRoom:
		return jsoncmd.LeaveRoom.RunCtx(ctx, req.Data, h.API.LeaveRoom)
	case jsoncmd.ReqCreateRoom:
		return jsoncmd.CreateRoom.RunCtx(ctx, req.Data, h.API.CreateRoom)
	case jsoncmd.ReqMuteRoom:
		return jsoncmd.MuteRoom.RunCtx(ctx, req.Data, h.API.MuteRoom)
	case jsoncmd.ReqUpdatePushRule:
		return jsoncmd.UpdatePushRule.RunCtx(ctx, req.Data, h.API.UpdatePushRule)
	case jsoncmd.ReqEnsureGroupSessionShared:
		return jsoncmd.EnsureGroupSessionShared.RunCtx(ctx, req.Data, h.API.EnsureGroupSessionShared)
	case jsoncmd.ReqSendToDevice:
		return jsoncmd.SendToDevice.RunCtx(ctx, req.Data, h.API.SendToDevice)
	case jsoncmd.ReqResolveAlias:
		return jsoncmd.ResolveAlias.RunCtx(ctx, req.Data, h.API.ResolveAlias)
	case jsoncmd.ReqGetLocalAliases:
		return jsoncmd.GetLocalAliases.RunCtx(ctx, req.Data, h.API.GetLocalAliases)
	case jsoncmd.ReqCreateAlias:
		return jsoncmd.CreateAlias.RunCtx(ctx, req.Data, h.API.CreateAlias)
	case jsoncmd.ReqDeleteAlias:
		return jsoncmd.DeleteAlias.RunCtx(ctx, req.Data, h.API.DeleteAlias)
	case jsoncmd.ReqGetRoomDirectory:
		return jsoncmd.GetRoomDirectory.RunCtx(ctx, req.Data, h.API.GetRoomDirectory)
	case jsoncmd.ReqPublishRoom:
		return jsoncmd.PublishRoom.RunCtx(ctx, req.Data, h.API.PublishRoom)
	case jsoncmd.ReqGetRoomVisibility:
		return jsoncmd.GetRoomVisibility.RunCtx(ctx, req.Data, h.API.GetRoomVisibility)
	case jsoncmd.ReqUpgradeRoom:
		return jsoncmd.UpgradeRoom.RunCtx(ctx, req.Data, h.API.UpgradeRoom)
	case jsoncmd.ReqRequestOpenIDToken:
		return jsoncmd.RequestOpenIDToken.RunCtx(ctx, req.Data, h.API.RequestOpenIDToken)
	case jsoncmd.ReqLogout:
		return jsoncmd.Logout.RunCtx(ctx, req.Data, h.API.Logout)
	case jsoncmd.ReqLogin:
		return jsoncmd.Login.RunCtx(ctx, req.Data, h.API.Login)
	case jsoncmd.ReqOAuthRegisterClient:
		return jsoncmd.OAuthRegisterClient.RunCtx(ctx, req.Data, h.API.OAuthRegisterClient)
	case jsoncmd.ReqOAuthGetAuthorizationURL:
		return jsoncmd.OAuthGetAuthorizationURL.RunCtx(ctx, req.Data, h.API.OAuthGetAuthorizationURL)
	case jsoncmd.ReqOAuthExchangeToken:
		return jsoncmd.OAuthExchangeToken.RunCtx(ctx, req.Data, h.API.OAuthExchangeToken)
	case jsoncmd.ReqOAuthGenerateDeviceCode:
		return jsoncmd.OAuthGenerateDeviceCode.RunCtx(ctx, req.Data, h.API.OAuthGenerateDeviceCode)
	case jsoncmd.ReqOAuthSimpleDeviceCode:
		return jsoncmd.OAuthSimpleDeviceCode.RunCtx(ctx, req.Data, h.API.OAuthSimpleDeviceCode)
	case jsoncmd.ReqOAuthPollDeviceCode:
		return jsoncmd.OAuthPollDeviceCode.RunCtx(ctx, req.Data, h.API.OAuthPollDeviceCode)
	case jsoncmd.ReqLoginCustom:
		return jsoncmd.LoginCustom.RunCtx(ctx, req.Data, h.API.LoginCustom)
	case jsoncmd.ReqVerify:
		return jsoncmd.Verify.RunCtx(ctx, req.Data, h.API.Verify)
	case jsoncmd.ReqGenerateRecoveryKey:
		return jsoncmd.GenerateRecoveryKey.Run(req.Data, h.API.GenerateRecoveryKey)
	case jsoncmd.ReqResetEncryption:
		return jsoncmd.ResetEncryption.RunCtx(ctx, req.Data, h.API.ResetEncryption)
	case jsoncmd.ReqDiscoverHomeserver:
		return jsoncmd.DiscoverHomeserver.RunCtx(ctx, req.Data, h.API.DiscoverHomeserver)
	case jsoncmd.ReqGetLoginFlows:
		return jsoncmd.GetLoginFlows.RunCtx(ctx, req.Data, h.API.GetLoginFlows)
	case jsoncmd.ReqGetVersions:
		return jsoncmd.GetVersions.RunCtx(ctx, req.Data, h.API.GetVersions)
	case jsoncmd.ReqGetCapabilities:
		return jsoncmd.GetCapabilities.RunCtx(ctx, req.Data, h.API.GetCapabilities)
	case jsoncmd.ReqRegisterPush:
		return jsoncmd.RegisterPush.RunCtx(ctx, req.Data, h.API.RegisterPush)
	case jsoncmd.ReqRegisterHomeserverPush:
		return jsoncmd.RegisterHomeserverPush.RunCtx(ctx, req.Data, h.API.RegisterHomeserverPush)
	case jsoncmd.ReqListenToDevice:
		return jsoncmd.ListenToDevice.RunCtx(ctx, req.Data, h.API.ListenToDevice)
	case jsoncmd.ReqGetTurnServers:
		return jsoncmd.GetTurnServers.RunCtx(ctx, req.Data, h.API.GetTurnServers)
	case jsoncmd.ReqGetRTCTransports:
		return jsoncmd.GetRTCTransports.RunCtx(ctx, req.Data, h.API.GetRTCTransports)
	case jsoncmd.ReqRTCLivekitGetToken:
		return jsoncmd.RTCLivekitGetToken.RunCtx(ctx, req.Data, h.API.RTCLivekitGetToken)
	case jsoncmd.ReqRTCLivekitDelegateDelayedLeave:
		return jsoncmd.RTCLivekitDelegateDelayedLeave.RunCtx(ctx, req.Data, h.API.RTCLivekitDelegateDelayedLeave)
	case jsoncmd.ReqRTCJoin:
		return jsoncmd.RTCJoin.RunCtx(ctx, req.Data, h.API.RTCJoin)
	case jsoncmd.ReqRTCResume:
		return jsoncmd.RTCResume.RunCtx(ctx, req.Data, h.API.RTCResume)
	case jsoncmd.ReqRTCLeave:
		return jsoncmd.RTCLeave.RunCtx(ctx, req.Data, h.API.RTCLeave)
	case jsoncmd.ReqRTCSetVideo:
		return jsoncmd.RTCSetVideo.RunCtx(ctx, req.Data, h.API.RTCSetVideo)
	case jsoncmd.ReqRTCSubscribe:
		return jsoncmd.RTCSubscribe.RunCtx(ctx, req.Data, h.API.RTCSubscribe)
	case jsoncmd.ReqRTCDecline:
		return jsoncmd.RTCDecline.RunCtx(ctx, req.Data, h.API.RTCDecline)
	case jsoncmd.ReqGetMediaConfig:
		return jsoncmd.GetMediaConfig.RunCtx(ctx, req.Data, h.API.GetMediaConfig)
	case jsoncmd.ReqCalculateRoomID:
		return jsoncmd.CalculateRoomID.RunCtx(ctx, req.Data, h.API.CalculateRoomID)
	case jsoncmd.ReqRerequestSession:
		return jsoncmd.RerequestSession.RunCtx(ctx, req.Data, h.API.RerequestSession)
	case jsoncmd.ReqGetCommandDefinitions:
		return jsoncmd.GetCommandDefinitions.RunCtx(ctx, req.Data, h.API.GetCommandDefinitions)
	default:
		return nil, fmt.Errorf("unknown command %q", req.Command)
	}
}

type JSONAPI struct {
	*HiClient
}

var _ jsoncmd.GomuksAPI = (*JSONAPI)(nil)

func (h *JSONAPI) GetState(ctx context.Context) (*jsoncmd.ClientState, error) {
	return h.State(), nil
}

func (h *JSONAPI) SendMessage(ctx context.Context, params *jsoncmd.SendMessageParams) (*database.Event, error) {
	return h.HiClient.SendMessage(ctx, params.RoomID, params.BaseContent, params.Extra, params.Text, params.RelatesTo, params.Mentions, params.URLPreviews)
}

func (h *JSONAPI) SendEvent(ctx context.Context, params *jsoncmd.SendEventParams) (*database.Event, error) {
	return h.Send(ctx, params.RoomID, params.EventType, params.Content, params.DisableEncryption, params.Synchronous)
}

func (h *JSONAPI) SendStickyEvent(ctx context.Context, params *jsoncmd.SendStickyEventParams) (id.EventID, error) {
	resp, err := h.HiClient.Client.SendMessageEvent(ctx, params.RoomID, params.EventType, params.Content, mautrix.ReqSendEvent{
		UnstableDelay:          params.Delay.Duration,
		UnstableStickyDuration: params.StickyDuration.Duration,
	})
	if err != nil {
		return "", err
	} else if resp.UnstableDelayID != "" {
		return id.EventID(resp.UnstableDelayID), nil
	}
	return resp.EventID, nil
}

func (h *JSONAPI) ResendEvent(ctx context.Context, params *jsoncmd.ResendEventParams) (*database.Event, error) {
	return h.Resend(ctx, params.TransactionID)
}

func (h *JSONAPI) ReportEvent(ctx context.Context, params *jsoncmd.ReportEventParams) error {
	return h.Client.ReportEvent(ctx, params.RoomID, params.EventID, params.Reason)
}

func (h *JSONAPI) RedactEvent(ctx context.Context, params *jsoncmd.RedactEventParams) (*mautrix.RespSendEvent, error) {
	return h.Client.RedactEvent(ctx, params.RoomID, params.EventID, mautrix.ReqRedact{
		Reason: params.Reason,
	})
}

func (h *JSONAPI) SetState(ctx context.Context, params *jsoncmd.SendStateEventParams) (id.EventID, error) {
	return h.HiClient.SetState(ctx, params.RoomID, params.EventType, params.StateKey, params.Content, mautrix.ReqSendEvent{
		UnstableDelay: params.DelayMS.Duration,
	})
}

func (h *JSONAPI) UpdateDelayedEvent(ctx context.Context, params *jsoncmd.UpdateDelayedEventParams) (*mautrix.RespUpdateDelayedEvent, error) {
	return h.Client.UpdateDelayedEvent(ctx, &mautrix.ReqUpdateDelayedEvent{
		DelayID: params.DelayID,
		Action:  params.Action,
	})
}

func (h *JSONAPI) SetMembership(ctx context.Context, params *jsoncmd.SetMembershipParams) (err error) {
	switch params.Action {
	case "invite":
		_, err = h.Client.InviteUser(ctx, params.RoomID, &mautrix.ReqInviteUser{UserID: params.UserID, Reason: params.Reason})
	case "kick":
		_, err = h.Client.KickUser(ctx, params.RoomID, &mautrix.ReqKickUser{UserID: params.UserID, Reason: params.Reason})
	case "ban":
		_, err = h.Client.BanUser(ctx, params.RoomID, &mautrix.ReqBanUser{UserID: params.UserID, Reason: params.Reason, MSC4293RedactEvents: params.MSC4293RedactEvents})
	case "unban":
		_, err = h.Client.UnbanUser(ctx, params.RoomID, &mautrix.ReqUnbanUser{UserID: params.UserID, Reason: params.Reason})
	default:
		err = fmt.Errorf("unknown action %q", params.Action)
	}
	return
}

func (h *JSONAPI) SetAccountData(ctx context.Context, params *jsoncmd.SetAccountDataParams) error {
	if params.RoomID != "" {
		return h.Client.SetRoomAccountData(ctx, params.RoomID, params.Type, params.Content)
	}
	return h.Client.SetAccountData(ctx, params.Type, params.Content)
}

func (h *JSONAPI) MarkRead(ctx context.Context, params *jsoncmd.MarkReadParams) error {
	return h.HiClient.MarkRead(ctx, params.RoomID, params.EventID, params.ReceiptType, params.ThreadID)
}

func (h *JSONAPI) SetTyping(ctx context.Context, params *jsoncmd.SetTypingParams) error {
	return h.HiClient.SetTyping(ctx, params.RoomID, time.Duration(params.Timeout)*time.Millisecond)
}

func (h *JSONAPI) GetProfile(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.GetProfileResponse, error) {
	resp, err := h.Client.GetProfile(mautrix.WithMaxRetries(ctx, 0), params.UserID)
	if err != nil {
		return nil, err
	}
	var bio *jsoncmd.ProfileBio
	if bioData, ok := resp.Extra["gay.fomx.biography"]; ok {
		var text extev.TextContainer
		d, _ := json.Marshal(bioData)
		_ = json.Unmarshal(d, &text)
		bioHTML, bioEditSource := h.SanitizeExtensibleText(params.UserID, text)
		bio = &jsoncmd.ProfileBio{
			HTML:       bioHTML,
			EditSource: bioEditSource,
		}
	}

	response := &jsoncmd.GetProfileResponse{
		Profile: resp,
		Bio:     bio,
	}

	var annotations *event.ProfileAnnotationsEventContent
	annotationsPtr := h.HiClient.profileAnnotations.Load()
	if annotationsPtr != nil {
		annotations = *annotationsPtr
	} else {
		accountDataJSON, err := h.DB.AccountData.GetGlobal(ctx, h.Account.UserID, event.AccountDataProfileAnnotations)
		if err != nil {
			return nil, err
		}
		if accountDataJSON == nil {
			return response, nil
		}
		var gotAnnotations *event.ProfileAnnotationsEventContent
		if err := json.Unmarshal(accountDataJSON.Content, &gotAnnotations); err != nil {
			return nil, err
		}

		h.HiClient.profileAnnotations.Store(&gotAnnotations)
		annotations = gotAnnotations
	}

	userAnnotation, ok := (*annotations)[params.UserID]
	if !ok {
		return response, nil
	}

	html, editSource := h.SanitizeExtensibleText(params.UserID, userAnnotation)

	response.Note = &jsoncmd.ProfileNote{
		HTML:       html,
		EditSource: editSource,
	}
	return response, nil
}

func (h *JSONAPI) SetProfileField(ctx context.Context, params *jsoncmd.SetProfileFieldParams) error {
	// Value is a raw JSON field, so nil means it was omitted
	if params.Value == nil {
		return h.Client.DeleteProfileField(ctx, params.Field)
	}
	if params.Field == "_gomuks_bio" {
		var inputText string
		err := json.Unmarshal(params.Value, &inputText)
		if err != nil {
			return err
		}
		return h.Client.SetProfileField(ctx, "gay.fomx.biography", inputTextToExtensible(inputText))
	}
	return h.Client.SetProfileField(ctx, params.Field, params.Value)
}

func (h *JSONAPI) GetMutualRooms(ctx context.Context, params *jsoncmd.GetMutualRoomsParams) (*mautrix.RespMutualRooms, error) {
	return h.HiClient.GetMutualRooms(mautrix.WithMaxRetries(ctx, 0), params.UserID, params.NextBatch)
}

func (h *JSONAPI) TrackUserDevices(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	_, err := h.Crypto.FetchKeys(ctx, []id.UserID{params.UserID}, true)
	if err != nil {
		return nil, err
	}
	return h.HiClient.GetProfileEncryptionInfo(ctx, params.UserID)
}

func (h *JSONAPI) ResetMasterKeyTOFU(ctx context.Context, params *jsoncmd.ResetMasterKeyTOFUParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	masterKey := id.Ed25519(strings.ReplaceAll(params.MasterKey, " ", ""))
	err := h.CryptoStore.ResetMasterKeyTOFU(ctx, params.UserID, masterKey)
	if err != nil {
		return nil, err
	}
	return h.HiClient.GetProfileEncryptionInfo(ctx, params.UserID)
}

func (h *JSONAPI) GetProfileEncryptionInfo(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	return h.HiClient.GetProfileEncryptionInfo(ctx, params.UserID)
}

func (h *JSONAPI) GetOwnDevices(ctx context.Context) (*jsoncmd.GetOwnDevicesResponse, error) {
	return h.HiClient.GetOwnDevices(ctx)
}

func (h *JSONAPI) SetProfileAnnotation(ctx context.Context, params *jsoncmd.SetProfileAnnotationParams) error {
	accountDataJSON, err := h.DB.AccountData.GetGlobal(ctx, h.Account.UserID, event.AccountDataProfileAnnotations)
	if err != nil {
		return err
	}

	allAnnotations := make(map[string]extev.TextContainer)
	if accountDataJSON != nil {
		err = json.Unmarshal(accountDataJSON.Content, &allAnnotations)
		if err != nil {
			return err
		}
	}

	extensible := inputTextToExtensible(params.Note)

	allAnnotations[string(params.UserID)] = *extensible

	err = h.Client.SetAccountData(ctx, event.AccountDataProfileAnnotations.Type, allAnnotations)
	if err != nil {
		return err
	}

	return nil
}

func (h *JSONAPI) GetEvent(ctx context.Context, params *jsoncmd.GetEventParams) (*database.Event, error) {
	if params.Unredact {
		return h.GetUnredactedEvent(mautrix.WithMaxRetries(ctx, 2), params.RoomID, params.EventID)
	}
	return h.HiClient.GetEvent(mautrix.WithMaxRetries(ctx, 2), params.RoomID, params.EventID)
}

func (h *JSONAPI) GetEventByRowID(ctx context.Context, params *jsoncmd.GetEventByRowIDParams) (*database.Event, error) {
	evt, err := h.DB.Event.GetByRowID(ctx, params.RowID)
	if err != nil {
		return nil, err
	} else if evt == nil {
		return nil, mautrix.MNotFound.WithMessage("event %d not found", params.RowID)
	}
	h.ReprocessExistingEvent(ctx, evt)
	return evt, nil
}

func (h *JSONAPI) GetRelatedEvents(ctx context.Context, params *jsoncmd.GetRelatedEventsParams) ([]*database.Event, error) {
	return nonNilArray(h.DB.Event.GetRelatedEvents(ctx, params.RoomID, params.EventID, params.RelationType, params.EventType))
}

func (h *JSONAPI) GetStickyEvents(ctx context.Context, params *jsoncmd.GetStickyEventsParams) ([]*database.Event, error) {
	return nonNilArray(h.DB.Event.GetActiveSticky(ctx, params.RoomID))
}

func (h *JSONAPI) GetEventContext(ctx context.Context, params *jsoncmd.GetEventContextParams) (*jsoncmd.EventContextResponse, error) {
	return h.HiClient.GetEventContext(mautrix.WithMaxRetries(ctx, 0), params.RoomID, params.EventID, params.Limit)
}

func (h *JSONAPI) GetRoomState(ctx context.Context, params *jsoncmd.GetRoomStateParams) ([]*database.Event, error) {
	return h.HiClient.GetRoomState(ctx, params.RoomID, params.IncludeMembers, params.FetchMembers, params.Refetch)
}

func (h *JSONAPI) GetSpecificRoomState(ctx context.Context, params *jsoncmd.GetSpecificRoomStateParams) ([]*database.Event, error) {
	return nonNilArray(h.DB.CurrentState.GetMany(ctx, params.Keys))
}

func (h *JSONAPI) GetReceipts(ctx context.Context, params *jsoncmd.GetReceiptsParams) (map[id.EventID][]*database.Receipt, error) {
	return h.HiClient.GetReceipts(ctx, params.RoomID, params.EventIDs)
}

func (h *JSONAPI) Paginate(ctx context.Context, params *jsoncmd.PaginateParams) (*jsoncmd.PaginationResponse, error) {
	return h.HiClient.Paginate(ctx, params.RoomID, params.MaxTimelineID, params.Limit, params.Reset)
}

func (h *JSONAPI) PaginateManual(ctx context.Context, params *jsoncmd.PaginateManualParams) (*jsoncmd.ManualPaginationResponse, error) {
	return h.HiClient.PaginateManual(mautrix.WithMaxRetries(ctx, 0), params.RoomID, params.ThreadRoot, params.Since, params.Direction, params.Limit)
}

func (h *JSONAPI) GetThreads(ctx context.Context, params *jsoncmd.GetThreadsParams) (*jsoncmd.ManualPaginationResponse, error) {
	return h.HiClient.GetThreads(mautrix.WithMaxRetries(ctx, 0), params)
}

func (h *JSONAPI) SearchLocal(ctx context.Context, params *jsoncmd.SearchParams) (*jsoncmd.ManualPaginationResponse, error) {
	return h.HiClient.SearchLocal(ctx, params)
}

func (h *JSONAPI) SearchServer(ctx context.Context, params *jsoncmd.SearchServerParams) (*jsoncmd.ManualPaginationResponse, error) {
	return h.HiClient.SearchServer(mautrix.WithMaxRetries(ctx, 0), params)
}

func (h *JSONAPI) GetMentions(ctx context.Context, params *jsoncmd.GetMentionsParams) (*jsoncmd.GetMentionsResponse, error) {
	return h.HiClient.GetMentions(ctx, params.MaxTimestamp.Time, params.Type, params.Limit, params.RoomID)
}

func (h *JSONAPI) GetRoomSummary(ctx context.Context, params *jsoncmd.GetRoomSummaryParams) (*mautrix.RespRoomSummary, error) {
	return h.Client.GetRoomSummary(mautrix.WithMaxRetries(ctx, 2), params.RoomIDOrAlias, params.Via...)
}

func (h *JSONAPI) GetSpaceHierarchy(ctx context.Context, params *jsoncmd.GetHierarchyParams) (*mautrix.RespHierarchy, error) {
	return h.Client.Hierarchy(mautrix.WithMaxRetries(ctx, 0), params.RoomID, &mautrix.ReqHierarchy{
		From:          params.From,
		Limit:         params.Limit,
		MaxDepth:      params.MaxDepth,
		SuggestedOnly: params.SuggestedOnly,
	})
}

func (h *JSONAPI) JoinRoom(ctx context.Context, params *jsoncmd.JoinRoomParams) (*mautrix.RespJoinRoom, error) {
	if params.FromInvite {
		invite, err := h.DB.InvitedRoom.Get(ctx, id.RoomID(params.RoomIDOrAlias))
		if err != nil {
			return nil, fmt.Errorf("failed to get invite room state: %w", err)
		} else if invite == nil {
			zerolog.Ctx(ctx).Warn().Msg("Invited room metadata not found for from_invite join request")
		} else if dmUserID := invite.GetDMUserID(h.Account.UserID); dmUserID != "" {
			err = h.ConvertToDM(ctx, invite.ID, dmUserID)
			if err != nil && !errors.Is(err, ErrMDirectNoOp) {
				return nil, fmt.Errorf("failed to mark room as DM: %w", err)
			}
		}
	}
	return h.Client.JoinRoom(mautrix.WithMaxRetries(ctx, 2), params.RoomIDOrAlias, &mautrix.ReqJoinRoom{
		Via:    params.Via,
		Reason: params.Reason,
	})
}

func (h *JSONAPI) KnockRoom(ctx context.Context, params *jsoncmd.JoinRoomParams) (*mautrix.RespKnockRoom, error) {
	return h.Client.KnockRoom(mautrix.WithMaxRetries(ctx, 2), params.RoomIDOrAlias, &mautrix.ReqKnockRoom{
		Via:    params.Via,
		Reason: params.Reason,
	})
}

func (h *JSONAPI) LeaveRoom(ctx context.Context, params *jsoncmd.LeaveRoomParams) (*mautrix.RespLeaveRoom, error) {
	resp, err := h.Client.LeaveRoom(mautrix.WithMaxRetries(ctx, 2), params.RoomID, &mautrix.ReqLeave{Reason: params.Reason})
	if err == nil ||
		errors.Is(err, mautrix.MNotFound) ||
		errors.Is(err, mautrix.MForbidden) ||
		// Synapse-specific hack: the server incorrectly returns M_UNKNOWN in some cases
		// instead of a sensible code like M_NOT_FOUND.
		strings.Contains(err.Error(), "Not a known room") {
		deleteInviteErr := h.DB.InvitedRoom.Delete(ctx, params.RoomID)
		if deleteInviteErr != nil {
			zerolog.Ctx(ctx).Err(deleteInviteErr).
				Stringer("room_id", params.RoomID).
				Msg("Failed to delete invite from database after leaving room")
		} else {
			zerolog.Ctx(ctx).Debug().
				Stringer("room_id", params.RoomID).
				Msg("Deleted invite from database after leaving room")
		}
	}
	return resp, err
}

func (h *JSONAPI) CreateRoom(ctx context.Context, params *mautrix.ReqCreateRoom) (*mautrix.RespCreateRoom, error) {
	resp, err := h.Client.CreateRoom(mautrix.WithMaxRetries(ctx, 0), params)
	if err != nil {
		return nil, err
	}
	if params.IsDirect && len(params.Invite) == 1 {
		err = h.ConvertToDM(ctx, resp.RoomID, params.Invite[0])
		if err != nil {
			return nil, fmt.Errorf("failed to mark new room as DM: %w", err)
		}
	}
	return resp, nil
}

func (h *JSONAPI) MuteRoom(ctx context.Context, params *jsoncmd.MuteRoomParams) (bool, error) {
	if params.Muted {
		return true, h.Client.PutPushRule(ctx, "global", pushrules.RoomRule, string(params.RoomID), &mautrix.ReqPutPushRule{
			Actions: []*pushrules.PushAction{},
		})
	}
	return false, h.Client.DeletePushRule(ctx, "global", pushrules.RoomRule, string(params.RoomID))
}

func (h *JSONAPI) UpdatePushRule(ctx context.Context, params *jsoncmd.UpdatePushRuleParams) error {
	switch params.Action {
	case jsoncmd.UpdatePushRuleActionEnable:
		return h.Client.SetPushRuleEnabled(ctx, "global", params.Kind, params.RuleID, true)
	case jsoncmd.UpdatePushRuleActionDisable:
		return h.Client.SetPushRuleEnabled(ctx, "global", params.Kind, params.RuleID, false)
	case jsoncmd.UpdatePushRuleActionDelete:
		return h.Client.DeletePushRule(ctx, "global", params.Kind, params.RuleID)
	case jsoncmd.UpdatePushRuleActionPut:
		return h.Client.PutPushRule(ctx, "global", params.Kind, params.RuleID, params.NewContent)
	case jsoncmd.UpdatePushRuleActionPutActions:
		return h.Client.PutPushRuleActions(ctx, "global", params.Kind, params.RuleID, params.Actions)
	default:
		return fmt.Errorf("unknown action %q", params.Action)
	}
}

func (h *JSONAPI) EnsureGroupSessionShared(ctx context.Context, params *jsoncmd.EnsureGroupSessionSharedParams) error {
	return h.HiClient.EnsureGroupSessionShared(ctx, params.RoomID)
}

func (h *JSONAPI) SendToDevice(ctx context.Context, params *jsoncmd.SendToDeviceParams) (*mautrix.RespSendToDevice, error) {
	params.EventType.Class = event.ToDeviceEventType
	return h.HiClient.SendToDevice(ctx, params.EventType, params.ReqSendToDevice, params.Encrypted)
}

func (h *JSONAPI) ResolveAlias(ctx context.Context, params *jsoncmd.ResolveAliasParams) (*mautrix.RespAliasResolve, error) {
	return h.Client.ResolveAlias(mautrix.WithMaxRetries(ctx, 0), params.Alias)
}

func (h *JSONAPI) GetLocalAliases(ctx context.Context, params *jsoncmd.GetLocalAliasesParams) (*mautrix.RespAliasList, error) {
	return h.Client.GetAliases(mautrix.WithMaxRetries(ctx, 0), params.RoomID)
}

func (h *JSONAPI) CreateAlias(ctx context.Context, params *jsoncmd.CreateAliasParams) error {
	if params.DeleteFirst {
		_, err := h.Client.DeleteAlias(ctx, params.Alias)
		if err != nil && !errors.Is(err, mautrix.MNotFound) {
			return err
		}
	}
	_, err := h.Client.CreateAlias(ctx, params.Alias, params.RoomID)
	return err
}

func (h *JSONAPI) GetRoomDirectory(ctx context.Context, req *mautrix.ReqPublicRooms) (*mautrix.RespPublicRooms, error) {
	return h.Client.PublicRooms(ctx, req)
}

func (h *JSONAPI) PublishRoom(ctx context.Context, params *jsoncmd.PublishRoomParams) error {
	return h.Client.PublishRoomToDirectory(ctx, params.RoomID, params.Visibility)
}

func (h *JSONAPI) GetRoomVisibility(ctx context.Context, params *jsoncmd.GetRoomVisibilityInDirectoryParams) (*jsoncmd.RoomVisibilityResponse, error) {
	vis, err := h.Client.GetRoomDirectoryVisibility(ctx, params.RoomID)
	return &jsoncmd.RoomVisibilityResponse{Visibility: vis}, err
}

func (h *JSONAPI) UpgradeRoom(ctx context.Context, params *jsoncmd.UpgradeRoomParams) (*mautrix.RespUpgradeRoom, error) {
	return h.Client.UpgradeRoom(ctx, params.RoomID, params.ReqUpgradeRoom)
}

func (h *JSONAPI) DeleteAlias(ctx context.Context, params *jsoncmd.DeleteAliasParams) error {
	_, err := h.Client.DeleteAlias(ctx, params.Alias)
	return err
}

func (h *JSONAPI) RequestOpenIDToken(ctx context.Context) (*mautrix.RespOpenIDToken, error) {
	return h.Client.RequestOpenIDToken(ctx)
}

func (h *JSONAPI) Logout(ctx context.Context) error {
	if h.LogoutFunc == nil {
		return errors.New("logout not supported")
	}
	return h.LogoutFunc(ctx)
}

func (h *JSONAPI) Login(ctx context.Context, params *jsoncmd.LoginParams) error {
	err := h.LoginPassword(ctx, params.HomeserverURL, params.Username, params.Password)
	if err != nil {
		h.Log.Err(err).Msg("Failed to login")
	}
	return err
}

func (h *JSONAPI) LoginCustom(ctx context.Context, params *jsoncmd.LoginCustomParams) error {
	var err error
	h.Client.HomeserverURL, err = url.Parse(params.HomeserverURL)
	if err != nil {
		return err
	}
	err = h.HiClient.Login(ctx, params.Request)
	if err != nil {
		h.Log.Err(err).Msg("Failed to login")
	}
	return err
}

func (h *JSONAPI) Verify(ctx context.Context, params *jsoncmd.VerifyParams) error {
	return h.HiClient.Verify(ctx, params.RecoveryKey)
}

func (h *JSONAPI) GenerateRecoveryKey(params *jsoncmd.GenerateRecoveryKeyParams) (*jsoncmd.RecoveryKeyResponse, error) {
	key, err := ssss.NewKey(params.Passphrase)
	if err != nil {
		return nil, err
	}
	keys, err := h.Crypto.GenerateCrossSigningKeys()
	if err != nil {
		return nil, err
	}
	return &jsoncmd.RecoveryKeyResponse{
		RecoveryKey:      key.RecoveryKey(),
		PassphraseMeta:   key.Metadata.Passphrase,
		CrossSigningKeys: *keys.Seeds(),
	}, nil
}

func (h *JSONAPI) ResetEncryption(ctx context.Context, params *jsoncmd.ResetEncryptionParams) error {
	return h.HiClient.ResetEncryption(ctx, params.RecoveryKey, params.PassphraseMeta, params.CrossSigningKeys, params.AccountPassword)
}

func (h *JSONAPI) DiscoverHomeserver(ctx context.Context, params *jsoncmd.DiscoverHomeserverParams) (*mautrix.ClientWellKnown, error) {
	_, homeserver, err := params.UserID.Parse()
	if err != nil {
		return nil, err
	}
	return mautrix.DiscoverClientAPI(ctx, homeserver)
}

func (h *JSONAPI) GetLoginFlows(ctx context.Context, params *jsoncmd.GetLoginFlowsParams) (*jsoncmd.LoginFlowsResponse, error) {
	cli, err := h.tempClient(params.HomeserverURL)
	if err != nil {
		return nil, err
	}
	err = h.checkServerVersions(ctx, cli)
	if err != nil {
		return nil, err
	}
	serverMeta, _ := cli.OAuthGetServerMetadata(ctx)
	flows, err := cli.GetLoginFlows(ctx)
	if err != nil && (!errors.Is(err, mautrix.MUnrecognized) || serverMeta == nil) {
		return nil, err
	}
	if serverMeta != nil {
		if flows == nil {
			flows = &mautrix.RespLoginFlows{}
		}
		if !flows.HasFlow(mautrix.AuthTypeOAuth) {
			flows.Flows = append(flows.Flows, mautrix.LoginFlow{Type: mautrix.AuthTypeOAuth})
		}
		err = nil
	}
	return &jsoncmd.LoginFlowsResponse{
		RespLoginFlows: flows,
		OAuth:          serverMeta,
	}, err
}

func (h *JSONAPI) GetVersions(_ context.Context) (*mautrix.RespVersions, error) {
	return h.Client.SpecVersions, nil
}

func (h *JSONAPI) GetCapabilities(ctx context.Context) (*mautrix.RespCapabilities, error) {
	return h.Client.Capabilities(ctx)
}

func (h *JSONAPI) OAuthRegisterClient(ctx context.Context, params *jsoncmd.OAuthRegisterClientParams) (*oauth.ClientMetadata, error) {
	return loginOAuthPrepare(h.HiClient, params.HomeserverURL, false, func() (*oauth.ClientMetadata, error) {
		return h.Client.OAuthRegisterClient(ctx, &params.ClientMetadata)
	})
}

func (h *JSONAPI) OAuthSimpleDeviceCode(ctx context.Context, params *jsoncmd.OAuthSimpleDeviceCodeParams) (*oauth.DeviceCodeResponse, error) {
	return loginOAuthPrepare(h.HiClient, params.HomeserverURL, false, func() (*oauth.DeviceCodeResponse, error) {
		clientMeta, err := h.Client.OAuthRegisterClient(ctx, &oauth.ClientMetadata{
			ApplicationType:         oauth.ApplicationTypeNative,
			ClientName:              "gomuks web",
			ClientURI:               "https://gomuks.app/",
			LogoURI:                 "https://gomuks.app/favicon.png",
			GrantTypes:              []oauth.GrantType{oauth.GrantTypeRefreshToken, oauth.GrantTypeDeviceCode},
			TokenEndpointAuthMethod: oauth.AuthMethodNone,
		})
		if err != nil {
			return nil, err
		}
		deviceID := id.DeviceID(random.StringCharset(10, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"))
		resp, err := h.Client.OAuthGenerateDeviceCode(ctx, oauth.GenerateDeviceCodeParams{
			Scopes:     []oauth.Scope{oauth.ScopeClientAPI, oauth.ScopeDevice(deviceID)},
			UserIDHint: params.UserIDHint,
			ClientID:   clientMeta.ClientID,
		})
		if err != nil {
			return nil, err
		}
		h.pendingOAuthAutoDeviceCode.Store(&jsoncmd.OAuthPollDeviceCodeParams{
			HomeserverURL: params.HomeserverURL,
			PollDeviceCodeParams: oauth.PollDeviceCodeParams{
				DeviceCode:       resp.DeviceCode,
				ClientID:         clientMeta.ClientID,
				StoreCredentials: true,
			},
		})
		return resp, nil
	})
}

func (h *JSONAPI) OAuthGetAuthorizationURL(ctx context.Context, params *jsoncmd.OAuthGetAuthorizationURLParams) (*oauth.AuthorizationCodeResponse, error) {
	return loginOAuthPrepare(h.HiClient, params.HomeserverURL, params.StepUpAuth, func() (*oauth.AuthorizationCodeResponse, error) {
		return h.Client.OAuthGetAuthorizationURL(ctx, params.GetAuthorizationURLParams)
	})
}

func (h *JSONAPI) OAuthExchangeToken(ctx context.Context, params *jsoncmd.OAuthExchangeTokenParams) error {
	return h.loginOAuth(ctx, params.HomeserverURL, params.ClientID, params.StepUpAuth, func() (*oauth.TokenResponse, error) {
		params.StoreCredentials = true
		return h.Client.OAuthExchangeToken(ctx, params.ExchangeTokenParams)
	})
}

func (h *JSONAPI) OAuthGenerateDeviceCode(ctx context.Context, params *jsoncmd.OAuthGenerateDeviceCodeParams) (*oauth.DeviceCodeResponse, error) {
	return loginOAuthPrepare(h.HiClient, params.HomeserverURL, params.StepUpAuth, func() (*oauth.DeviceCodeResponse, error) {
		return h.Client.OAuthGenerateDeviceCode(ctx, params.GenerateDeviceCodeParams)
	})
}

func (h *JSONAPI) OAuthPollDeviceCode(ctx context.Context, params *jsoncmd.OAuthPollDeviceCodeParams) error {
	if params.HomeserverURL == "" && params.ClientID == "" && params.DeviceCode == "" {
		params = h.pendingOAuthAutoDeviceCode.Load()
		if params == nil {
			return fmt.Errorf("no pending auto device code login data found")
		}
	}
	return h.loginOAuth(ctx, params.HomeserverURL, params.ClientID, params.StepUpAuth, func() (*oauth.TokenResponse, error) {
		params.StoreCredentials = true
		resp, err := h.Client.OAuthPollDeviceCode(ctx, params.PollDeviceCodeParams)
		if err != nil {
			return nil, err
		}
		h.pendingOAuthAutoDeviceCode.Store(nil)
		return resp, nil
	})
}

func (h *JSONAPI) RegisterPush(ctx context.Context, params *database.PushRegistration) error {
	return h.DB.PushRegistration.Put(ctx, params)
}

func (h *JSONAPI) RegisterHomeserverPush(ctx context.Context, params *mautrix.Pusher) error {
	return h.Client.SetPusher(ctx, params)
}

func (h *JSONAPI) ListenToDevice(ctx context.Context, listen bool) (bool, error) {
	// TODO make this per-frontend
	return h.ToDeviceInSync.Swap(listen), nil
}

func (h *JSONAPI) GetTurnServers(ctx context.Context) (*mautrix.RespTurnServer, error) {
	return h.Client.TurnServer(ctx)
}

func (h *JSONAPI) GetRTCTransports(ctx context.Context) (*mautrix.RespRTCTransports, error) {
	return h.Client.RTCTransports(ctx)
}

func (h *JSONAPI) RTCLivekitGetToken(ctx context.Context, req *mautrix.ReqRTCLivekitGetToken) (*mautrix.RespRTCLivekitGetToken, error) {
	return h.Client.RTCLivekitGetToken(ctx, req)
}

func (h *JSONAPI) RTCLivekitDelegateDelayedLeave(ctx context.Context, req *mautrix.ReqRTCLivekitDelegateDelayedLeave) (*mautrix.RespRTCLivekitDelegateDelayedLeave, error) {
	return h.Client.RTCLivekitDelegateDelayedLeave(ctx, req)
}

func (h *JSONAPI) RTCJoin(ctx context.Context, params *jsoncmd.RTCJoinParams) (*jsoncmd.RTCJoinResponse, error) {
	return h.JoinRTC(ctx, params.RoomID, params.Video)
}

func (h *JSONAPI) RTCResume(ctx context.Context, params *jsoncmd.RTCResumeParams) (*jsoncmd.RTCResumeResponse, error) {
	return h.ResumeRTC(ctx, params.MemberID)
}

func (h *JSONAPI) RTCLeave(ctx context.Context, params *jsoncmd.RTCLeaveParams) error {
	h.LeaveRTC(ctx, params.MemberID)
	return nil
}

func (h *JSONAPI) RTCSetVideo(ctx context.Context, params *jsoncmd.RTCSetVideoParams) error {
	return h.SetRTCVideo(ctx, params.MemberID, params.Video)
}

func (h *JSONAPI) RTCSubscribe(ctx context.Context, params *jsoncmd.RTCSubscribeParams) (*mautrix.RespRTCLivekitGetToken, error) {
	return h.SubscribeRTC(ctx, params.RoomID, params.Transport)
}

func (h *JSONAPI) RTCDecline(ctx context.Context, params *jsoncmd.RTCDeclineParams) error {
	return h.DeclineRTC(ctx, params.RoomID, params.EventID)
}

func (h *JSONAPI) GetMediaConfig(ctx context.Context) (*mautrix.RespMediaConfig, error) {
	return h.Client.GetMediaConfig(ctx)
}

func (h *JSONAPI) CalculateRoomID(ctx context.Context, params *jsoncmd.CalculateRoomIDParams) (id.RoomID, error) {
	return h.HiClient.CalculateRoomID(params.Timestamp, params.CreationContent)
}

func (h *JSONAPI) GetCommandDefinitions(ctx context.Context) ([]*cmdschema.EventContent, error) {
	return cmdspec.CommandDefinitions, nil
}

func (h *JSONAPI) RerequestSession(ctx context.Context, params *jsoncmd.RerequestSessionParams) error {
	decoded, _ := base64.RawStdEncoding.DecodeString(string(params.SessionID))
	if len(decoded) != 32 {
		return fmt.Errorf("invalid session ID")
	}
	err := h.DB.SessionRequest.Overwrite(ctx, &database.SessionRequest{
		RoomID:        params.RoomID,
		SessionID:     params.SessionID,
		Sender:        params.Sender,
		MinIndex:      10000,
		BackupChecked: false,
		RequestSent:   false,
	})
	if err != nil {
		return err
	}
	h.WakeupRequestQueue()
	return nil
}

func nonNilArray[T any](arr []T, err error) ([]T, error) {
	if arr == nil && err == nil {
		return []T{}, nil
	}
	return arr, err
}
