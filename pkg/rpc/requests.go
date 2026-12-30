// Copyright (c) 2025 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rpc

import (
	"context"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/id"
	"maunium.net/go/mautrix/oauth"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
)

var _ jsoncmd.GomuksAPI = (*GomuksRPC)(nil)

func (gr *GomuksRPC) GetState(ctx context.Context) (*jsoncmd.ClientState, error) {
	return executeRequest(gr, ctx, jsoncmd.GetState, nil)
}

func (gr *GomuksRPC) SendMessage(ctx context.Context, params *jsoncmd.SendMessageParams) (*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.SendMessage, params)
}

func (gr *GomuksRPC) SendEvent(ctx context.Context, params *jsoncmd.SendEventParams) (*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.SendEvent, params)
}

func (gr *GomuksRPC) SendStickyEvent(ctx context.Context, params *jsoncmd.SendStickyEventParams) (id.EventID, error) {
	return executeRequest(gr, ctx, jsoncmd.SendStickyEvent, params)
}

func (gr *GomuksRPC) ResendEvent(ctx context.Context, params *jsoncmd.ResendEventParams) (*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.ResendEvent, params)
}

func (gr *GomuksRPC) ReportEvent(ctx context.Context, params *jsoncmd.ReportEventParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.ReportEvent, params)
}

func (gr *GomuksRPC) RedactEvent(ctx context.Context, params *jsoncmd.RedactEventParams) (*mautrix.RespSendEvent, error) {
	return executeRequest(gr, ctx, jsoncmd.RedactEvent, params)
}

func (gr *GomuksRPC) SetState(ctx context.Context, params *jsoncmd.SendStateEventParams) (id.EventID, error) {
	return executeRequest(gr, ctx, jsoncmd.SetState, params)
}

func (gr *GomuksRPC) UpdateDelayedEvent(ctx context.Context, params *jsoncmd.UpdateDelayedEventParams) (*mautrix.RespUpdateDelayedEvent, error) {
	return executeRequest(gr, ctx, jsoncmd.UpdateDelayedEvent, params)
}

func (gr *GomuksRPC) SetMembership(ctx context.Context, params *jsoncmd.SetMembershipParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.SetMembership, params)
}

func (gr *GomuksRPC) SetAccountData(ctx context.Context, params *jsoncmd.SetAccountDataParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.SetAccountData, params)
}

func (gr *GomuksRPC) MarkRead(ctx context.Context, params *jsoncmd.MarkReadParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.MarkRead, params)
}

func (gr *GomuksRPC) SetTyping(ctx context.Context, params *jsoncmd.SetTypingParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.SetTyping, params)
}

func (gr *GomuksRPC) GetProfile(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.GetProfileResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetProfile, params)
}

func (gr *GomuksRPC) SetProfileField(ctx context.Context, params *jsoncmd.SetProfileFieldParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.SetProfileField, params)
}

func (gr *GomuksRPC) GetMutualRooms(ctx context.Context, params *jsoncmd.GetMutualRoomsParams) (*mautrix.RespMutualRooms, error) {
	return executeRequest(gr, ctx, jsoncmd.GetMutualRooms, params)
}

func (gr *GomuksRPC) TrackUserDevices(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	return executeRequest(gr, ctx, jsoncmd.TrackUserDevices, params)
}

func (gr *GomuksRPC) ResetMasterKeyTOFU(ctx context.Context, params *jsoncmd.ResetMasterKeyTOFUParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	return executeRequest(gr, ctx, jsoncmd.ResetMasterKeyTOFU, params)
}

func (gr *GomuksRPC) GetProfileEncryptionInfo(ctx context.Context, params *jsoncmd.GetProfileParams) (*jsoncmd.ProfileEncryptionInfo, error) {
	return executeRequest(gr, ctx, jsoncmd.GetProfileEncryptionInfo, params)
}

func (gr *GomuksRPC) GetOwnDevices(ctx context.Context) (*jsoncmd.GetOwnDevicesResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetOwnDevices, nil)
}

func (gr *GomuksRPC) GetEvent(ctx context.Context, params *jsoncmd.GetEventParams) (*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetEvent, params)
}

func (gr *GomuksRPC) GetEventByRowID(ctx context.Context, params *jsoncmd.GetEventByRowIDParams) (*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetEventByRowID, params)
}

func (gr *GomuksRPC) GetRelatedEvents(ctx context.Context, params *jsoncmd.GetRelatedEventsParams) ([]*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRelatedEvents, params)
}

func (gr *GomuksRPC) GetStickyEvents(ctx context.Context, params *jsoncmd.GetStickyEventsParams) ([]*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetStickyEvents, params)
}

func (gr *GomuksRPC) GetEventContext(ctx context.Context, params *jsoncmd.GetEventContextParams) (*jsoncmd.EventContextResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetEventContext, params)
}

func (gr *GomuksRPC) GetRoomState(ctx context.Context, params *jsoncmd.GetRoomStateParams) ([]*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRoomState, params)
}

func (gr *GomuksRPC) GetSpecificRoomState(ctx context.Context, params *jsoncmd.GetSpecificRoomStateParams) ([]*database.Event, error) {
	return executeRequest(gr, ctx, jsoncmd.GetSpecificRoomState, params)
}

func (gr *GomuksRPC) GetReceipts(ctx context.Context, params *jsoncmd.GetReceiptsParams) (map[id.EventID][]*database.Receipt, error) {
	return executeRequest(gr, ctx, jsoncmd.GetReceipts, params)
}

func (gr *GomuksRPC) Paginate(ctx context.Context, params *jsoncmd.PaginateParams) (*jsoncmd.PaginationResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.Paginate, params)
}

func (gr *GomuksRPC) PaginateManual(ctx context.Context, params *jsoncmd.PaginateManualParams) (*jsoncmd.ManualPaginationResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.PaginateManual, params)
}

func (gr *GomuksRPC) GetThreads(ctx context.Context, params *jsoncmd.GetThreadsParams) (*jsoncmd.ManualPaginationResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetThreads, params)
}

func (gr *GomuksRPC) SearchLocal(ctx context.Context, params *jsoncmd.SearchParams) (*jsoncmd.ManualPaginationResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.SearchLocal, params)
}

func (gr *GomuksRPC) SearchServer(ctx context.Context, params *jsoncmd.SearchServerParams) (*jsoncmd.ManualPaginationResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.SearchServer, params)
}

func (gr *GomuksRPC) GetMentions(ctx context.Context, params *jsoncmd.GetMentionsParams) (*jsoncmd.GetMentionsResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetMentions, params)
}

func (gr *GomuksRPC) GetRoomSummary(ctx context.Context, params *jsoncmd.GetRoomSummaryParams) (*mautrix.RespRoomSummary, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRoomSummary, params)
}

func (gr *GomuksRPC) GetSpaceHierarchy(ctx context.Context, params *jsoncmd.GetHierarchyParams) (*mautrix.RespHierarchy, error) {
	return executeRequest(gr, ctx, jsoncmd.GetSpaceHierarchy, params)
}

func (gr *GomuksRPC) JoinRoom(ctx context.Context, params *jsoncmd.JoinRoomParams) (*mautrix.RespJoinRoom, error) {
	return executeRequest(gr, ctx, jsoncmd.JoinRoom, params)
}

func (gr *GomuksRPC) KnockRoom(ctx context.Context, params *jsoncmd.JoinRoomParams) (*mautrix.RespKnockRoom, error) {
	return executeRequest(gr, ctx, jsoncmd.KnockRoom, params)
}

func (gr *GomuksRPC) LeaveRoom(ctx context.Context, params *jsoncmd.LeaveRoomParams) (*mautrix.RespLeaveRoom, error) {
	return executeRequest(gr, ctx, jsoncmd.LeaveRoom, params)
}

func (gr *GomuksRPC) CreateRoom(ctx context.Context, params *mautrix.ReqCreateRoom) (*mautrix.RespCreateRoom, error) {
	return executeRequest(gr, ctx, jsoncmd.CreateRoom, params)
}

func (gr *GomuksRPC) MuteRoom(ctx context.Context, params *jsoncmd.MuteRoomParams) (bool, error) {
	return executeRequest(gr, ctx, jsoncmd.MuteRoom, params)
}

func (gr *GomuksRPC) UpdatePushRule(ctx context.Context, params *jsoncmd.UpdatePushRuleParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.UpdatePushRule, params)
}

func (gr *GomuksRPC) EnsureGroupSessionShared(ctx context.Context, params *jsoncmd.EnsureGroupSessionSharedParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.EnsureGroupSessionShared, params)
}

func (gr *GomuksRPC) SendToDevice(ctx context.Context, params *jsoncmd.SendToDeviceParams) (*mautrix.RespSendToDevice, error) {
	return executeRequest(gr, ctx, jsoncmd.SendToDevice, params)
}

func (gr *GomuksRPC) ResolveAlias(ctx context.Context, params *jsoncmd.ResolveAliasParams) (*mautrix.RespAliasResolve, error) {
	return executeRequest(gr, ctx, jsoncmd.ResolveAlias, params)
}

func (gr *GomuksRPC) GetLocalAliases(ctx context.Context, params *jsoncmd.GetLocalAliasesParams) (*mautrix.RespAliasList, error) {
	return executeRequest(gr, ctx, jsoncmd.GetLocalAliases, params)
}

func (gr *GomuksRPC) CreateAlias(ctx context.Context, params *jsoncmd.CreateAliasParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.CreateAlias, params)
}

func (gr *GomuksRPC) DeleteAlias(ctx context.Context, params *jsoncmd.DeleteAliasParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.DeleteAlias, params)
}

func (gr *GomuksRPC) GetRoomDirectory(ctx context.Context, req *mautrix.ReqPublicRooms) (*mautrix.RespPublicRooms, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRoomDirectory, req)
}

func (gr *GomuksRPC) PublishRoom(ctx context.Context, params *jsoncmd.PublishRoomParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.PublishRoom, params)
}

func (gr *GomuksRPC) GetRoomVisibility(ctx context.Context, params *jsoncmd.GetRoomVisibilityInDirectoryParams) (*jsoncmd.RoomVisibilityResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRoomVisibility, params)
}

func (gr *GomuksRPC) UpgradeRoom(ctx context.Context, params *jsoncmd.UpgradeRoomParams) (*mautrix.RespUpgradeRoom, error) {
	return executeRequest(gr, ctx, jsoncmd.UpgradeRoom, params)
}

func (gr *GomuksRPC) RequestOpenIDToken(ctx context.Context) (*mautrix.RespOpenIDToken, error) {
	return executeRequest(gr, ctx, jsoncmd.RequestOpenIDToken, nil)
}

func (gr *GomuksRPC) Logout(ctx context.Context) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.Logout, nil)
}

func (gr *GomuksRPC) Login(ctx context.Context, params *jsoncmd.LoginParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.Login, params)
}

func (gr *GomuksRPC) LoginCustom(ctx context.Context, params *jsoncmd.LoginCustomParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.LoginCustom, params)
}

func (gr *GomuksRPC) Verify(ctx context.Context, params *jsoncmd.VerifyParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.Verify, params)
}

func (gr *GomuksRPC) DiscoverHomeserver(ctx context.Context, params *jsoncmd.DiscoverHomeserverParams) (*mautrix.ClientWellKnown, error) {
	return executeRequest(gr, ctx, jsoncmd.DiscoverHomeserver, params)
}

func (gr *GomuksRPC) GetLoginFlows(ctx context.Context, params *jsoncmd.GetLoginFlowsParams) (*jsoncmd.LoginFlowsResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.GetLoginFlows, params)
}

func (gr *GomuksRPC) GetVersions(ctx context.Context) (*mautrix.RespVersions, error) {
	return executeRequest(gr, ctx, jsoncmd.GetVersions, nil)
}

func (gr *GomuksRPC) GetCapabilities(ctx context.Context) (*mautrix.RespCapabilities, error) {
	return executeRequest(gr, ctx, jsoncmd.GetCapabilities, nil)
}

func (gr *GomuksRPC) OAuthRegisterClient(ctx context.Context, params *jsoncmd.OAuthRegisterClientParams) (*oauth.ClientMetadata, error) {
	return executeRequest(gr, ctx, jsoncmd.OAuthRegisterClient, params)
}

func (gr *GomuksRPC) OAuthGetAuthorizationURL(ctx context.Context, params *jsoncmd.OAuthGetAuthorizationURLParams) (*oauth.AuthorizationCodeResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.OAuthGetAuthorizationURL, params)
}

func (gr *GomuksRPC) OAuthExchangeToken(ctx context.Context, params *jsoncmd.OAuthExchangeTokenParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.OAuthExchangeToken, params)
}

func (gr *GomuksRPC) OAuthGenerateDeviceCode(ctx context.Context, params *jsoncmd.OAuthGenerateDeviceCodeParams) (*oauth.DeviceCodeResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.OAuthGenerateDeviceCode, params)
}

func (gr *GomuksRPC) OAuthSimpleDeviceCode(ctx context.Context, params *jsoncmd.OAuthSimpleDeviceCodeParams) (*oauth.DeviceCodeResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.OAuthSimpleDeviceCode, params)
}

func (gr *GomuksRPC) OAuthPollDeviceCode(ctx context.Context, params *jsoncmd.OAuthPollDeviceCodeParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.OAuthPollDeviceCode, params)
}

func (gr *GomuksRPC) RegisterPush(ctx context.Context, params *database.PushRegistration) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.RegisterPush, params)
}

func (gr *GomuksRPC) ListenToDevice(ctx context.Context, listen bool) (bool, error) {
	return executeRequest(gr, ctx, jsoncmd.ListenToDevice, listen)
}

func (gr *GomuksRPC) GetTurnServers(ctx context.Context) (*mautrix.RespTurnServer, error) {
	return executeRequest(gr, ctx, jsoncmd.GetTurnServers, nil)
}

func (gr *GomuksRPC) GetRTCTransports(ctx context.Context) (*mautrix.RespRTCTransports, error) {
	return executeRequest(gr, ctx, jsoncmd.GetRTCTransports, nil)
}

func (gr *GomuksRPC) RTCLivekitGetToken(ctx context.Context, req *mautrix.ReqRTCLivekitGetToken) (*mautrix.RespRTCLivekitGetToken, error) {
	return executeRequest(gr, ctx, jsoncmd.RTCLivekitGetToken, req)
}

func (gr *GomuksRPC) RTCLivekitDelegateDelayedLeave(ctx context.Context, req *mautrix.ReqRTCLivekitDelegateDelayedLeave) (*mautrix.RespRTCLivekitDelegateDelayedLeave, error) {
	return executeRequest(gr, ctx, jsoncmd.RTCLivekitDelegateDelayedLeave, req)
}

func (gr *GomuksRPC) RTCJoin(ctx context.Context, params *jsoncmd.RTCJoinParams) (*jsoncmd.RTCJoinResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.RTCJoin, params)
}

func (gr *GomuksRPC) RTCResume(ctx context.Context, params *jsoncmd.RTCResumeParams) (*jsoncmd.RTCResumeResponse, error) {
	return executeRequest(gr, ctx, jsoncmd.RTCResume, params)
}

func (gr *GomuksRPC) RTCLeave(ctx context.Context, params *jsoncmd.RTCLeaveParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.RTCLeave, params)
}

func (gr *GomuksRPC) RTCSetVideo(ctx context.Context, params *jsoncmd.RTCSetVideoParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.RTCSetVideo, params)
}

func (gr *GomuksRPC) RTCSubscribe(ctx context.Context, params *jsoncmd.RTCSubscribeParams) (*mautrix.RespRTCLivekitGetToken, error) {
	return executeRequest(gr, ctx, jsoncmd.RTCSubscribe, params)
}

func (gr *GomuksRPC) RTCDecline(ctx context.Context, params *jsoncmd.RTCDeclineParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.RTCDecline, params)
}

func (gr *GomuksRPC) GetMediaConfig(ctx context.Context) (*mautrix.RespMediaConfig, error) {
	return executeRequest(gr, ctx, jsoncmd.GetMediaConfig, nil)
}

func (gr *GomuksRPC) CalculateRoomID(ctx context.Context, params *jsoncmd.CalculateRoomIDParams) (id.RoomID, error) {
	return executeRequest(gr, ctx, jsoncmd.CalculateRoomID, params)
}

func (gr *GomuksRPC) RerequestSession(ctx context.Context, params *jsoncmd.RerequestSessionParams) error {
	return executeRequestNoResponse(gr, ctx, jsoncmd.RerequestSession, params)
}

func (gr *GomuksRPC) GetCommandDefinitions(ctx context.Context) ([]*cmdschema.EventContent, error) {
	return executeRequest(gr, ctx, jsoncmd.GetCommandDefinitions, nil)
}
