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
import { useMemo, useRef } from "react"
import {
	ContentURI,
	EventID,
	ImagePack,
	ImagePackRooms,
	MediaInfo,
	ReactionEventContent,
	RoomStateGUID,
} from "@/api/types"
import { ensureNumber } from "@/util/validation.ts"
import data from "./data.json"

export interface EmojiMetadata {
	c: number | string // Category number or custom emoji pack name
	t: string // Emoji title
	n: string // Primary shortcode
	s: string[] // Shortcodes without underscores
	i?: MediaInfo // Media info for stickers only
	o?: number // Order for custom emojis/stickers
}

export interface EmojiText {
	u: string // Unicode codepoint or custom emoji mxc:// URI
}

export type PartialEmoji = EmojiText & Partial<EmojiMetadata>
export type Emoji = EmojiText & EmojiMetadata

export const emojis: Emoji[] = data.e
export const emojiMap = new Map<string, Emoji>()
export const emojisByCategory: Emoji[][] = []
export const categories = data.c

export const CATEGORY_FREQUENTLY_USED = "Frequently Used"

function initEmojiMaps() {
	let building: Emoji[] = []
	let buildingCat: number = -1
	for (const emoji of emojis) {
		emojiMap.set(emoji.u, emoji)
		if (emoji.c === 2) {
			continue
		}
		if (emoji.c !== buildingCat) {
			if (building.length) {
				emojisByCategory.push(building)
			}
			buildingCat = emoji.c as number
			building = []
		}
		building.push(emoji)
	}
	if (building.length) {
		emojisByCategory.push(building)
	}
}

initEmojiMaps()

function filter(emojis: Emoji[], query: string): Emoji[] {
	return emojis.filter(emoji => emoji.s.some(shortcode => shortcode.includes(query)))
}

function filterAndSort(
	emojis: Emoji[],
	query: string,
	frequentlyUsed?: Map<string, number>,
	customEmojis?: CustomEmojiPack[],
	stickers?: true,
): Emoji[] {
	const filteredStandardEmojis = emojis
		.map(emoji => {
			const matchIndex = emoji.s.reduce((minIndex, shortcode) => {
				const index = shortcode.indexOf(query)
				return index !== -1 && (minIndex === -1 || index < minIndex) ? index : minIndex
			}, -1)
			return { emoji, matchIndex }
		})
		.filter(({ matchIndex }) => matchIndex !== -1)
	const filteredCustomEmojis = customEmojis
		?.flatMap(pack => (stickers ? pack.stickers : pack.emojis)
			.map(emoji => {
				const matchIndex = emoji.s.reduce((minIndex, shortcode) => {
					const index = shortcode.indexOf(query)
					return index !== -1 && (minIndex === -1 || index < minIndex) ? index : minIndex
				}, -1)
				return { emoji, matchIndex }
			})
			.filter(({ matchIndex }) => matchIndex !== -1)) ?? []
	const allEmojis =
		filteredStandardEmojis.length
			? filteredCustomEmojis.length
				? filteredStandardEmojis.concat(filteredCustomEmojis)
				: filteredStandardEmojis
			: filteredCustomEmojis
	return allEmojis
		.sort((e1, e2) =>
			e1.matchIndex === e2.matchIndex
				? (frequentlyUsed?.get(e2.emoji.u) ?? 0) - (frequentlyUsed?.get(e1.emoji.u) ?? 0)
				: e1.matchIndex - e2.matchIndex)
		.map(({ emoji }) => emoji)
}

export function emojiToMarkdown(emoji: PartialEmoji): string {
	if (emoji.u.startsWith("mxc://")) {
		const title = emoji.t && emoji.t !== emoji.n ? emoji.t : `:${emoji.n}:`
		const escapedTitle = title.replaceAll(`\\`, `\\\\`).replaceAll(`"`, `\\"`)
		return `![:${emoji.n}:](${emoji.u} "Emoji: ${escapedTitle}")`
		//return `<img data-mx-emoticon height="32" src="${emoji.u}" alt=":${emoji.n}:" title="${title}"/>`
	}
	return emoji.u
}

export function emojiToReactionContent(emoji: PartialEmoji, evtID: EventID): ReactionEventContent {
	const content: ReactionEventContent = {
		"m.relates_to": {
			rel_type: "m.annotation",
			event_id: evtID,
			key: emoji.u,
		},
	}
	if (emoji.u?.startsWith("mxc://") && emoji.n) {
		content["com.beeper.reaction.shortcode"] = `:${emoji.n}:`
	}
	return content
}

export interface CustomEmojiPack {
	id: string
	name: string
	icon?: ContentURI
	emojis: Emoji[]
	stickers: Emoji[]
	emojiMap: Map<string, Emoji>
	source: ImagePack
	order?: number
}

export function subscribedPackCount(subscriptions: ImagePackRooms): number {
	let count = 0
	for (const packs of Object.values(subscriptions?.rooms ?? {})) {
		count += Object.values(packs).length
	}
	return count
}

export function addSubscriptionOrders(subscriptions: ImagePackRooms) {
	const missingOrders = []
	const alreadyOrdered = []
	for (const [roomID, packs] of Object.entries(subscriptions?.rooms ?? {})) {
		for (const [packID, meta] of Object.entries(packs)) {
			if (!meta["fi.mau.msc4377.order"]) {
				missingOrders.push({ roomID, packID })
			} else {
				alreadyOrdered.push({ roomID, packID, order: meta["fi.mau.msc4377.order"] })
			}
		}
	}
	for (let i = 0; i < missingOrders.length; i++) {
		const { roomID, packID } = missingOrders[i]
		subscriptions.rooms[roomID][packID]["fi.mau.msc4377.order"] = i+1
	}
	alreadyOrdered.sort((a, b) => a.order - b.order)
	for (let i = 0; i < alreadyOrdered.length; i++) {
		const { roomID, packID } = alreadyOrdered[i]
		subscriptions.rooms[roomID][packID]["fi.mau.msc4377.order"] = i+1+missingOrders.length
	}
}

export function reorderSubscription(subscriptions: ImagePackRooms, targetPack: RoomStateGUID, newOrder: number) {
	addSubscriptionOrders(subscriptions)
	const currentOrder = subscriptions.rooms[targetPack.room_id][targetPack.state_key]["fi.mau.msc4377.order"] ?? 0
	for (const [roomID, stateKeys] of Object.entries(subscriptions.rooms)) {
		for (const [stateKey, meta] of Object.entries(stateKeys)) {
			const itemOrder = meta["fi.mau.msc4377.order"]!
			if (roomID === targetPack.room_id && stateKey === targetPack.state_key) {
				meta["fi.mau.msc4377.order"] = newOrder
			} else if (itemOrder >= newOrder && itemOrder < currentOrder) {
				meta["fi.mau.msc4377.order"]!++
			} else if (itemOrder <= newOrder && itemOrder > currentOrder) {
				meta["fi.mau.msc4377.order"]!--
			}
		}
	}
}

export function parseCustomEmojiPack(
	pack: ImagePack,
	id: string,
	fallbackName?: string,
): CustomEmojiPack | null {
	try {
		const name = pack.pack.display_name || fallbackName || "Unnamed pack"
		const emojiMap = new Map<string, Emoji>()
		const stickers: Emoji[] = []
		const emojis: Emoji[] = []
		const defaultIsEmoji = !pack.pack.usage || pack.pack.usage.includes("emoticon")
		const defaultIsSticker = !pack.pack.usage || pack.pack.usage.includes("sticker")
		let hasOrders = false
		for (const [shortcode, image] of Object.entries(pack.images)) {
			if (!image.url) {
				continue
			}
			let converted = emojiMap.get(image.url)
			if (converted) {
				converted.s.push(shortcode.toLowerCase().replaceAll("_", "").replaceAll(" ", ""))
			} else {
				converted = {
					c: id,
					u: image.url,
					n: shortcode,
					s: [shortcode.toLowerCase().replaceAll("_", "").replaceAll(" ", "")],
					t: image.body || shortcode,
					i: image.info,
					o: ensureNumber(image["fi.mau.msc4389.order"]),
				}
				hasOrders = hasOrders || !!converted.o
				emojiMap.set(image.url, converted)
				const isSticker = image.usage ? image.usage.includes("sticker") : defaultIsSticker
				const isEmoji = image.usage ? image.usage.includes("emoticon") : defaultIsEmoji
				if (isEmoji) {
					emojis.push(converted)
				}
				if (isSticker) {
					stickers.push(converted)
				}
			}
		}
		if (hasOrders) {
			emojis.sort((a, b) => a.o! - b.o!)
			stickers.sort((a, b) => a.o! - b.o!)
		}
		const icon = pack.pack.avatar_url || (emojis[0] ?? stickers[0])?.u
		return {
			id,
			name,
			icon,
			emojis,
			stickers,
			emojiMap,
			source: pack,
		}
	} catch (err) {
		console.warn("Failed to parse custom emoji pack", pack, err)
		return null
	}
}

interface filteredEmojiCache {
	query: string
	result: Emoji[][]
	orders: (number | undefined)[]
	prevPacks?: CustomEmojiPack[]
}

interface filteredAndSortedEmojiCache {
	query: string
	result: Emoji[] | null
}

interface useEmojisParams {
	frequentlyUsed?: Map<string, number>
	customEmojiPacks?: CustomEmojiPack[]
	stickers?: true
}

export function useFilteredEmojis(query: string, params: useEmojisParams = {}): [Emoji[][], (number | undefined)[]] {
	query = query.toLowerCase().replaceAll("_", "").replaceAll(" ", "")
	const frequentlyUsedCategory: Emoji[] = useMemo(() => {
		if (!params.frequentlyUsed?.size) {
			return []
		}
		return Array.from(params.frequentlyUsed.keys()
			.map(key => {
				let emoji: Emoji | undefined
				if (key.startsWith("mxc://")) {
					for (const pack of params.customEmojiPacks?.values() ?? []) {
						emoji = pack.emojiMap.get(key)
						if (emoji) {
							break
						}
					}
				} else {
					emoji = emojiMap.get(key)
				}
				if (!emoji) {
					return undefined
				}
				return { ...emoji, c: CATEGORY_FREQUENTLY_USED } as Emoji
			})
			.filter(emoji => emoji !== undefined))
			.filter((_emoji, index) => index < 24)
	}, [params.frequentlyUsed, params.customEmojiPacks])
	const prev = useRef<filteredEmojiCache>({
		query: "",
		result: [],
		orders: [],
		prevPacks: undefined,
	})
	const baseEmojis = params.stickers ? [] : emojisByCategory
	const categoriesChanged = params.customEmojiPacks !== prev.current.prevPacks
	if (prev.current.query !== query || categoriesChanged) {
		if (!query.startsWith(prev.current.query) || categoriesChanged) {
			prev.current.result = [
				frequentlyUsedCategory,
				...baseEmojis,
				...(params.customEmojiPacks?.map(pack => params.stickers ? pack.stickers : pack.emojis) ?? []),
			]
			prev.current.orders = [
				undefined,
				...baseEmojis.map(() => undefined),
				...(params.customEmojiPacks?.map(pack => pack.order ?? undefined) ?? []),
			]
		}
		if (query !== "") {
			prev.current.result = prev.current.result.map(pack => filter(pack, query))
		}
		prev.current.query = query
		prev.current.prevPacks = params.customEmojiPacks
	}
	return [prev.current.result, prev.current.orders]
}

export function useSortedAndFilteredEmojis(query: string, params: useEmojisParams = {}): Emoji[] {
	if (!query) {
		throw new Error("useSortedAndFilteredEmojis requires a query")
	}
	query = query.toLowerCase().replaceAll("_", "")

	const prev = useRef<filteredAndSortedEmojiCache>({ query: "", result: null })
	if (prev.current.query !== query) {
		if (prev.current.result != null && query.startsWith(prev.current.query)) {
			prev.current.result = filterAndSort(prev.current.result, query, params.frequentlyUsed)
		} else {
			prev.current.result = filterAndSort(emojis, query, params.frequentlyUsed, params.customEmojiPacks)
		}
		prev.current.query = query
	}
	return prev.current.result ?? []
}
