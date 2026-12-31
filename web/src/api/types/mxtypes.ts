// gomuks - A Matrix client written in Go.
// Copyright (C) 2024 Tulir Asokan
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

//eslint-disable-next-line @typescript-eslint/no-explicit-any
export type UnknownEventContent = Record<string, any>

export type RoomID = string
export type EventID = string
export type UserID = string
export type DeviceID = string
export type EventType = string
export type ContentURI = string
export type RoomAlias = string
export type ReceiptType = "m.read" | "m.read.private"
export type RoomVersion =
	"1" | "2" | "3" | "4" | "5" | "6" | "7" | "8" | "9" | "10" | "11" | "12"
export type RoomType = "" |
	"m.space" |
	"support.feline.policy.lists.msc.v1" |
	"m.policy" |
	"org.matrix.msc3417.call" |
	"fi.mau.msc2545.image_pack" |
	"de.gematik.tim.roomtype.default.v1" |
	"com.beeper.image_pack"
export type RelationType = "m.annotation" | "m.reference" | "m.replace" | "m.thread"
export type Direction = "b" | "f"

export type JSONValue =
	| string
	| number
	| boolean
	| null
	| JSONValue[]
	| {[key: string]: JSONValue}

export interface RoomPredecessor {
	room_id: RoomID
	event_id: EventID
}

export interface CreateEventContent {
	type?: RoomType
	"m.federate"?: boolean
	room_version?: RoomVersion
	predecessor?: RoomPredecessor
	additional_creators?: UserID[]
}

export interface TombstoneEventContent {
	body: string
	replacement_room: RoomID
}

export interface LazyLoadSummary {
	"m.heroes"?: UserID[]
	"m.joined_member_count"?: number
	"m.invited_member_count"?: number
}

export interface EncryptionEventContent {
	algorithm: string
	rotation_period_ms?: number
	rotation_period_msgs?: number
}

export interface EncryptedEventContent {
	algorithm: "m.megolm.v1.aes-sha2"
	ciphertext: string
	session_id: string
	sender_key?: string
	device_id?: DeviceID
}

export interface UserProfile {
	displayname?: string
	avatar_url?: ContentURI
	avatar_file?: EncryptedFile
	[custom: string]: unknown
}

export interface PronounSet {
	grammatical_gender?: string
	summary: string
	language: string
}

export type Membership = "join" | "leave" | "ban" | "invite" | "knock"

export interface MemberEventContent extends UserProfile {
	membership: Membership
	reason?: string
	"org.matrix.msc4293.redact_events"?: boolean
}

export interface RoomAvatarEventContent {
	url?: ContentURI
}

export interface RoomNameEventContent {
	name?: string
}

export interface RoomCanonicalAliasEventContent {
	alias?: RoomAlias | null
	alt_aliases?: RoomAlias[]
}

export interface RoomTopicEventContent {
	topic?: string
}

export interface ACLEventContent {
	allow?: string[]
	allow_ip_literals?: boolean
	deny?: string[]
}

export interface PolicyRuleContent {
	entity: string
	reason: string
	recommendation: string
	"org.matrix.msc4205.hashes"?: {
		sha256: string
	}
}

export interface PowerLevelEventContent {
	users?: Record<UserID, number>
	users_default?: number
	events?: Record<EventType, number>
	events_default?: number
	state_default?: number
	notifications?: {
		room?: number
	}
	ban?: number
	redact?: number
	invite?: number
	kick?: number
}

export interface PinnedEventsContent {
	pinned?: EventID[]
}

export interface Mentions {
	user_ids: UserID[]
	room?: boolean
}

export interface RelatesTo {
	rel_type?: RelationType
	event_id?: EventID
	key?: string

	is_falling_back?: boolean
	"m.in_reply_to"?: {
		event_id?: EventID
	}
}

export enum ContentWarningType {
	Spoiler = "town.robin.msc3725.spoiler",
	NSFW = "town.robin.msc3725.nsfw",
	Graphic = "town.robin.msc3725.graphic",
	Medical = "town.robin.msc3725.medical",
}

export interface ContentWarning {
	type: ContentWarningType
	description?: string
}

interface BaseURLPreview {
	"matrix:image:blurhash"?: string
	"matrix:image:size": number
	"og:image"?: ContentURI
	"og:url": string
	"og:image:width"?: number
	"og:image:height"?: number
	"og:image:type"?: string
	"og:title"?: string
	"og:description"?: string
}

export interface UnstableURLPreview extends BaseURLPreview {
	matched_url: string
	"beeper:image:encryption"?: EncryptedFile
}

export interface StableURLPreview extends BaseURLPreview {
	"matrix:matched_url": string
	"matrix:image:encryption"?: EncryptedFile
}

export type URLPreview = Partial<UnstableURLPreview> & Partial<StableURLPreview>

export interface BeeperPerMessageProfile extends UserProfile {
	id: string
}

export interface ExtensibleText {
	body: string
	mimetype?: string
}

export interface ExtensibleTextContainer {
	"m.text": ExtensibleText[]
}

export type BotParameterPrimitiveType =
	"string" |
	"integer" |
	"boolean" |
	"server_name" |
	"user_id" |
	"room_id" |
	"room_alias" |
	"event_id"

export type BotParameterSchemaType = "primitive" | "literal" | "union" | "array"

export interface BotParameterSchemaPrimitive {
	schema_type: "primitive"
	type: BotParameterPrimitiveType
}

export interface BotParameterSchemaLiteral {
	schema_type: "literal"
	value: string | number | boolean | BotArgumentRoomIDValue | BotArgumentEventIDValue
}

export interface BotParameterSchemaUnion {
	schema_type: "union"
	variants: (BotParameterSchemaPrimitive | BotParameterSchemaLiteral)[]
}

export interface BotParameterSchemaArray {
	schema_type: "array"
	items: BotParameterSchemaPrimitive | BotParameterSchemaLiteral | BotParameterSchemaUnion
}

export type BotParameterSchema =
	BotParameterSchemaArray | BotParameterSchemaUnion | BotParameterSchemaPrimitive | BotParameterSchemaLiteral

export interface BotParameter {
	key: string
	schema: BotParameterSchema
	optional?: boolean
	description?: ExtensibleTextContainer
	static_default_value?: BotArgumentValue
}

export interface BotCommand {
	command: string
	aliases?: string[]
	parameters?: BotParameter[]
	description?: ExtensibleTextContainer
	hide_invocation?: boolean
	"fi.mau.tail_parameter"?: string
}

export type BotCommandList = BotCommand[]

export interface BotArgumentEventIDValue {
	type: "event_id"
	id: RoomID
	event_id: EventID
	via?: string[]
}

export interface BotArgumentRoomIDValue {
	type: "room_id"
	id: RoomID
	via?: string[]
}

export type SingleBotArgumentValue = null | string | number | boolean | BotArgumentRoomIDValue | BotArgumentEventIDValue
export type BotArgumentValue = SingleBotArgumentValue | SingleBotArgumentValue[]

export interface BotCommandInput {
	command: string
	arguments?: Record<string, BotArgumentValue>
}

export interface BaseMessageEventContent {
	msgtype: string
	body: string
	formatted_body?: string
	format?: "org.matrix.custom.html"
	"m.mentions"?: Mentions
	"m.relates_to"?: RelatesTo
	"town.robin.msc3725.content_warning"?: ContentWarning
	"page.codeberg.everypizza.msc4193.spoiler"?: boolean
	"page.codeberg.everypizza.msc4193.spoiler.reason"?: string
	"m.url_previews"?: StableURLPreview[]
	"com.beeper.linkpreviews"?: URLPreview[]
	"com.beeper.per_message_profile"?: BeeperPerMessageProfile
	"org.matrix.msc4391.command"?: BotCommandInput
	"org.matrix.msc1767.audio"?: MSC1767Audio
	"org.matrix.msc3245.voice"?: Record<string, never>
	"com.beeper.msc4604.buttons"?: MSC4604Button[]
	"com.beeper.msc4604.button_press"?: MSC4604ButtonPress
}

export interface MSC4604Button {
	id: string
	label?: string
	icon?: {
		emoji?: string
		url?: ContentURI
		file?: EncryptedFile
		info?: MediaInfo
	}
	style?: MSC4604ButtonStyle
	row?: number
	action?: MSC4604ButtonAction
	target_users?: UserID[]
}

export interface MSC4604ButtonPress {
	button_id: string
	event_id: EventID
}

export const msc4604ButtonStyles = ["", "primary", "secondary", "success", "warning", "danger"] as const

export type MSC4604ButtonStyle = typeof msc4604ButtonStyles[number]

export interface MSC4604ButtonActionURL {
	type: "link"
	url: string
}

export interface MSC4604ButtonActionCopy {
	type: "copy"
	text: string
}

export interface MSC4604ButtonActionCommand extends BotCommand {
	type: "command"
}

export type MSC4604ButtonAction = MSC4604ButtonActionURL | MSC4604ButtonActionCopy | MSC4604ButtonActionCommand

export interface MSC1767Audio {
	duration: number
	waveform: number[]
}

export interface TextMessageEventContent extends BaseMessageEventContent {
	msgtype: "m.text" | "m.notice" | "m.emote"
}

type MediaMessageType = "m.sticker" | "m.image" | "m.file" | "m.audio" | "m.video"

export interface MediaMessageEventContent extends BaseMessageEventContent {
	msgtype: MediaMessageType
	itemtype?: MediaMessageType
	filename?: string
	url?: ContentURI
	file?: EncryptedFile
	info?: MediaInfo
}

export interface GalleryMessageEventContent extends BaseMessageEventContent {
	msgtype: "m.gallery" | "dm.filament.gallery"
	itemtypes?: MediaMessageEventContent[]
	items?: MediaMessageEventContent[]
}

export interface ReactionEventContent {
	"m.relates_to": {
		rel_type: "m.annotation"
		event_id: EventID
		key: string
	}
	"com.beeper.reaction.shortcode"?: string
}

export interface IgnoredUsersEventContent {
	ignored_users: Record<string, unknown>
}

export interface EncryptedFile {
	url: ContentURI
	k: string
	v: "v2"
	ext: true
	alg: "A256CTR"
	key_ops: string[]
	kty: "oct"
}

export interface MediaInfo {
	mimetype?: string
	size?: number
	w?: number
	h?: number
	is_animated?: boolean
	duration?: number
	thumbnail_url?: ContentURI
	thumbnail_file?: EncryptedFile
	thumbnail_info?: MediaInfo

	"fi.mau.hide_controls"?: boolean
	"fi.mau.loop"?: boolean
	"fi.mau.autoplay"?: boolean
	"fi.mau.no_audio"?: boolean
	"xyz.amorgan.blurhash"?: string
}

export interface LocationMessageEventContent extends BaseMessageEventContent {
	msgtype: "m.location"
	geo_uri: string
	"org.matrix.msc3488.asset"?: {
		type?: "m.pin"
	}
	"org.matrix.msc3488.location"?: {
		uri: string
		description?: string
	}
}

export type MessageEventContent =
	TextMessageEventContent | MediaMessageEventContent | LocationMessageEventContent | GalleryMessageEventContent

export interface LegacyMSC1767Text {
	"org.matrix.msc1767.text"?: string
	"org.matrix.msc1767.message"?: {
		mimetype?: string
		body: string
	}[]
}

export type PollKind = "org.matrix.msc3381.poll.disclosed" | "org.matrix.msc3381.poll.undisclosed"

export interface PollOption extends LegacyMSC1767Text {
	id: string
}

export interface PollStartEventContent extends LegacyMSC1767Text {
	"org.matrix.msc3381.poll.start": {
		answers: PollOption[]
		kind: PollKind
		max_selections: number
		question: LegacyMSC1767Text
	}
}

export interface PollResponseEventContent {
	"m.relates_to": RelatesTo
	"org.matrix.msc3381.poll.response": {
		answers: string[]
	}
}

export type ImagePackUsage = "emoticon" | "sticker"

export interface ImagePackEntry {
	url: ContentURI
	body?: string
	info?: MediaInfo
	usage?: ImagePackUsage[]
	"fi.mau.msc4389.order"?: number
}

export interface ImagePack {
	images: Record<string, ImagePackEntry>
	pack: {
		display_name?: string
		avatar_url?: ContentURI
		usage?: ImagePackUsage[]
	}
}

export interface ImagePackRoomMeta {
	"fi.mau.msc4377.order"?: number
}

export interface ImagePackRooms {
	rooms: Record<RoomID, Record<string, ImagePackRoomMeta>>
}

export interface ElementRecentEmoji {
	recent_emoji: [string, number][]
}

export type JoinRule = "public" | "knock" | "restricted" | "knock_restricted" | "invite" | "private"

export interface PublicRoomInfo {
	room_id: RoomID

	avatar_url?: ContentURI
	canonical_alias?: RoomAlias
	guest_can_join: boolean
	join_rule?: JoinRule
	name?: string
	num_joined_members: number
	room_type: RoomType
	topic?: string
	world_readable: boolean
	room_version?: RoomVersion
	encryption?: "m.megolm.v1.aes-sha2"
	allowed_room_ids?: RoomID[]
}

export interface StrippedStateEvent {
	type: EventType
	sender: UserID
	state_key: string
	content: UnknownEventContent
}

export interface SpaceHierarchyChild extends PublicRoomInfo {
	children_state: StrippedStateEvent[]
}

export interface RoomSummary extends PublicRoomInfo {
	membership?: Membership
	"im.nheko.summary.room_version"?: RoomVersion
	"im.nheko.summary.version"?: RoomVersion
	"im.nheko.summary.encryption"?: "m.megolm.v1.aes-sha2"
}

export interface RespSpaceHierarchy {
	rooms: SpaceHierarchyChild[]
	next_batch?: string
}

export interface RespRoomJoin {
	room_id: RoomID
}

export interface RespSendEvent {
	event_id: EventID
}

export interface RespOpenIDToken {
	access_token: string
	expires_in: number
	matrix_server_name: string
	token_type: "Bearer"
}

export type RoomVisibility = "public" | "private"
export type RoomPreset = "private_chat" | "public_chat" | "trusted_private_chat"

export interface CreateRoomInitialState {
	type: EventType
	state_key?: string
	content: Record<string, unknown>
}

export interface ReqCreateRoom {
	visibility?: RoomVisibility
	room_alias_name?: string
	name?: string
	topic?: string
	invite?: UserID[]
	preset?: RoomPreset
	is_direct?: boolean
	initial_state?: CreateRoomInitialState[]
	room_version?: string
	creation_content?: Record<string, unknown>
	power_level_content_override?: Record<string, unknown>
	"fi.mau.room_id"?: RoomID
	"fi.mau.origin_server_ts"?: number
}

export interface RespCreateRoom {
	room_id: RoomID
}

export interface RespTurnServer {
	username: string
	password: string
	ttl: number
	uris: string[]
}

export interface RespRTCTransports {
	rtc_transports: {
		type: "livekit"
		livekit_service_url?: string
	}[]
}

export interface RespMediaConfig {
	"m.upload.size": number
	[key: string]: unknown
}

export interface BooleanCapability {
	enabled: boolean
}

export interface RoomVersionsCapability {
	default: RoomVersion
	available: {[key in RoomVersion]: "stable" | "unstable"},
}

export interface AccountModerationCapability {
	lock?: boolean
	suspend?: boolean
}

export interface WebPushCapability {
	enabled: boolean
	vapid: string
}

export interface Capabilities {
	"m.room_versions"?: RoomVersionsCapability
	"m.change_password"?: BooleanCapability
	"m.set_displayname"?: BooleanCapability
	"m.set_avatar_url"?: BooleanCapability
	"m.3pid_changes"?: BooleanCapability
	"m.get_login_token"?: BooleanCapability
	"org.matrix.msc4174.webpush"?: WebPushCapability
	"uk.timedout.msc4323"?: AccountModerationCapability
}

export interface RespCapabilities {
	capabilities: Capabilities
}

export type PushRuleKind = "override" | "content" | "sender" | "room" | "underride"

export interface PushRulesEventContent {
	global: {
		override: RidePushRule
		content: ContentPushRule
		sender: SenderPushRule
		room: RoomPushRule
		underride: RidePushRule
	}
}

interface BasePushRule {
	rule_id: string
	default: boolean
	enabled: boolean
	actions: PushRuleAction[]
}

export interface RidePushRule extends BasePushRule {
	conditions: PushRuleCondition[]
}

export interface SenderPushRule extends BasePushRule {
	rule_id: UserID
}

export interface RoomPushRule extends BasePushRule {
	rule_id: RoomID
}

export interface ContentPushRule extends BasePushRule {
	pattern: string
}

export type PushRule = RidePushRule | SenderPushRule | RoomPushRule | ContentPushRule

export type PushRuleCondition = {
	kind: "event_match"
	key: string
	pattern: string
} | {
	kind: "event_property_is" | "event_property_contains"
	key: string
	value: string | number | boolean | null
} | {
	kind: "contains_display_name"
} | {
	kind: "room_member_count"
	is: string
} | {
	kind: "sender_notification_permission"
	key: string
}

export type UnknownPushRuleCondition = PushRuleCondition | {
	kind: string
	[key: string]: unknown
}

export type PushRuleAction = "notify" | {
	set_tweak: "sound"
	value: string
} | {
	set_tweak: "highlight"
	value?: boolean
}

export interface PutPushRuleRequest {
	actions: PushRuleAction[]
	conditions?: UnknownPushRuleCondition[]
	pattern?: string
}

export interface JoinRulesEventContent {
	join_rule: JoinRule
	allow?: {
		type: "m.room_membership"
		room_id: RoomID
	}[]
}
