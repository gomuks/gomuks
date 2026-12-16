// gomuks - A Matrix client written in Go.
// Copyright (C) 2026 Tulir Asokan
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
import { useEffect, useMemo, useReducer, useState, useSyncExternalStore } from "react"
import Client from "@/api/client.ts"
import type { CustomEmojiPack } from "@/util/emoji"
import { useEventAsState } from "@/util/eventdispatcher.ts"
import type {
	BeeperPerMessageProfile,
	DBSpaceEdge,
	EventID,
	EventType,
	MemDBEvent,
	MemReceipt,
	MemberEventContent,
	RoomStateGUID,
	UnknownEventContent,
	UserID,
	WrappedBotCommand,
} from "../types"
import { Preferences, preferences } from "../types/preferences"
import type { StateStore } from "./main.ts"
import type { AutocompleteMemberEntry, RoomStateStore } from "./room.ts"
import type { SpaceEdgeStore } from "./space.ts"

export function useRoomTimeline(room: RoomStateStore | undefined): (MemDBEvent | null)[] {
	return useSyncExternalStore(
		room ? room.timelineSub.subscribe : noopSubscribe,
		() => room?.timelineCache ?? emptyArray,
	)
}

export function useRoomTyping(room: RoomStateStore): string[] {
	return useSyncExternalStore(room.typingSub.subscribe, () => room.typing)
}

export function useCapabilities(client: Client) {
	client.fetchCapabilities()
	return useEventAsState(client.capabilities)
}

function getAllReceipts(
	room: RoomStateStore, evtID: EventID, extraEvents?: EventID[],
): MemReceipt[] {
	const base = room.receiptsByEventID.get(evtID) ?? emptyArray
	if (!extraEvents) {
		return base
	}
	return base.concat(extraEvents.flatMap(id => room.receiptsByEventID.get(id) ?? emptyArray))
}

export function useReadReceipts(room: RoomStateStore, evtID: EventID, extraEvents?: EventID[]): MemReceipt[] {
	const [receipts, setReceipts] = useState<MemReceipt[]>(() => getAllReceipts(room, evtID, extraEvents))
	useEffect(() => {
		const callback = () => setReceipts(getAllReceipts(room, evtID, extraEvents))
		const unsubMain = room.receiptSubs.getSubscriber(evtID)(callback)
		const unsubs = extraEvents?.map(id => room.eventSubs.getSubscriber(id)(callback)) ?? []
		return () => {
			unsubMain()
			for (const unsub of unsubs) {
				unsub()
			}
		}
	}, [room, evtID, extraEvents])
	return receipts
}

export function useRoomState(
	room?: RoomStateStore, type?: EventType, stateKey: string | undefined = "",
): MemDBEvent | null {
	const isNoop = !room || !type || stateKey === undefined
	return useSyncExternalStore(
		isNoop ? noopSubscribe : room.stateSubs.getSubscriber(room.stateSubKey(type, stateKey)),
		isNoop ? returnNull : (() => room.getStateEvent(type, stateKey) ?? null),
	)
}

export function useRoomMember(
	client: Client | undefined | null, room: RoomStateStore | undefined, userID: UserID | undefined,
): MemDBEvent | null {
	const evt = useRoomState(room, "m.room.member", userID)
	if (!evt && client && room && userID) {
		client.requestMemberEvent(room, userID)
	}
	return evt
}

export function maybeRedactMemberEvent(memberEvt: MemDBEvent | null): MemberEventContent | undefined {
	let memberEvtContent = memberEvt?.content as MemberEventContent | undefined
	if (memberEvt?.redacted_by && !memberEvt?.viewing_redacted) {
		memberEvtContent = {
			membership: memberEvtContent!.membership,
		}
	} else if (
		memberEvtContent?.displayname === undefined
		&& memberEvtContent?.avatar_url === undefined
		&& memberEvt?.content.membership === "leave"
		&& memberEvt.unsigned.prev_content
	) {
		memberEvtContent = memberEvt.unsigned.prev_content as MemberEventContent | undefined
	}
	return memberEvtContent
}

export function applyPerMessageSender(
	memberEvtContent: MemberEventContent | undefined,
	perMessageSender: BeeperPerMessageProfile | undefined,
): MemberEventContent | undefined {
	let renderMemberEvtContent = memberEvtContent
	if (perMessageSender) {
		renderMemberEvtContent = {
			membership: "join",
			displayname: perMessageSender.displayname ?? memberEvtContent?.displayname,
			avatar_url: perMessageSender.avatar_url ?? memberEvtContent?.avatar_url,
			avatar_file: perMessageSender.avatar_file ?? memberEvtContent?.avatar_file,
		}
	}
	return renderMemberEvtContent
}

export function useMultipleRoomMembers(
	client: Client, room: RoomStateStore, userIDs: UserID[],
): [UserID, MemberEventContent | null][] {
	const [, forceUpdate] = useReducer(x => x + 1, 0)
	let promiseAwaited = false
	return userIDs.map(userID => {
		const evt = room.getStateEvent("m.room.member", userID)
		if (!evt) {
			const promise = client.requestMemberEvent(room, userID)
			if (promise && !promiseAwaited) {
				promiseAwaited = true
				promise.then(forceUpdate)
			}
		}
		const member = (evt?.content ?? null) as MemberEventContent | null
		return [userID, member]
	})
}

export function useRoomMembers(room?: RoomStateStore): AutocompleteMemberEntry[] {
	return useSyncExternalStore(
		room ? room.stateSubs.getSubscriber("m.room.member") : noopSubscribe,
		room ? room.getMembers : returnEmptyArray,
	)
}

const noopSubscribe = () => () => {}
const returnNull = () => null
const emptyArray: never[] = []
const returnEmptyArray = () => emptyArray

export function useRoomEvent(room: RoomStateStore, eventID: EventID | null): MemDBEvent | null {
	return useSyncExternalStore(
		eventID ? room.eventSubs.getSubscriber(eventID) : noopSubscribe,
		eventID ? (() => room.eventsByID.get(eventID) ?? null) : returnNull,
	)
}

export function useAccountData(ss: StateStore, type?: EventType): UnknownEventContent | null {
	return useSyncExternalStore(
		type !== undefined ? ss.accountDataSubs.getSubscriber(type) : noopSubscribe,
		() => type !== undefined ? ss.accountData.get(type) ?? null : null,
	)
}

export function useRoomAccountData(room: RoomStateStore | null, type?: EventType): UnknownEventContent | null {
	return useSyncExternalStore(
		room && type !== undefined ? room.accountDataSubs.getSubscriber(type) : noopSubscribe,
		() => type !== undefined ? room?.accountData.get(type) ?? null : null,
	)
}

export function useSpaceEdges(edgeStore: SpaceEdgeStore | undefined): DBSpaceEdge[] | null {
	return useSyncExternalStore(
		edgeStore ? edgeStore.sub.subscribe : noopSubscribe,
		() => edgeStore ? edgeStore.children : null,
	)
}

export function usePreferences(ss: StateStore, room: RoomStateStore | null) {
	useSyncExternalStore(ss.preferenceSub.subscribe, ss.preferenceSub.getData)
	useSyncExternalStore(room?.preferenceSub.subscribe ?? noopSubscribe, room?.preferenceSub.getData ?? returnNull)
}

export function usePreference<T extends keyof Preferences>(
	ss: StateStore | null, room: RoomStateStore | null, key: T,
): typeof preferences[T]["defaultValue"] {
	const [val, setVal] = useState(
		(room ? room.preferences[key] : ss?.preferences[key]) ?? preferences[key].defaultValue,
	)
	useEffect(() => {
		const checkChanges = () => {
			setVal((room ? room.preferences[key] : ss?.preferences[key]) ?? preferences[key].defaultValue)
		}
		const unsubMain = ss?.preferenceSub.subscribe(checkChanges)
		const unsubRoom = room?.preferenceSub.subscribe(checkChanges)
		return () => {
			unsubMain?.()
			unsubRoom?.()
		}
	}, [ss, room, key])
	return val
}

const emptyObject = {} as const

export function useCustomEmojis(
	ss: StateStore, room: RoomStateStore, usage: "stickers" | "emojis" = "emojis",
): CustomEmojiPack[] {
	const watchedRoomPacks = useSyncExternalStore(
		ss.emojiRoomsSub.subscribe,
		() => ss.getRoomEmojiPacks(),
	)
	const specialRoomPacks = useSyncExternalStore<Record<string, CustomEmojiPack>>(
		room.imagePackSub.subscribe,
		() => room.preferences.show_room_emoji_packs ? room.getAllEmojiPacks() : emptyObject,
	)
	return useMemo(() => {
		const allPacksObject = { ...watchedRoomPacks }
		for (const [id, pack] of Object.entries(specialRoomPacks)) {
			if (!allPacksObject[id]) {
				allPacksObject[id] = pack
			}
		}
		return Object.values(allPacksObject).filter(pack => pack[usage].length > 0)
	}, [watchedRoomPacks, specialRoomPacks, usage])
}

export function useSubscribedPacks(ss: StateStore, bothKeys: boolean = true): RoomStateGUID[] {
	return useSyncExternalStore(
		ss.emojiRoomsSub.subscribe,
		() => ss.getEmojiPackKeys(bothKeys),
	)
}

export function useRoomImagePacks(room: RoomStateStore): Record<string, CustomEmojiPack> {
	return useSyncExternalStore<Record<string, CustomEmojiPack>>(
		room.imagePackSub.subscribe,
		() => room.getAllEmojiPacks(),
	)
}

export function useBotCommands(room: RoomStateStore): WrappedBotCommand[] {
	return useSyncExternalStore(
		room.stateSubs.getSubscriber("org.matrix.msc4391.command_description"),
		() => room.getAllBotCommands(),
	)
}
