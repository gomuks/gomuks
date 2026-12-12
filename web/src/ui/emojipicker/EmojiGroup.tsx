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
import React, { use } from "react"
import { stringToRoomStateGUID } from "@/api/types"
import useContentVisibility from "@/util/contentvisibility.ts"
import { CATEGORY_FREQUENTLY_USED, CustomEmojiPack, Emoji, categories } from "@/util/emoji"
import ClientContext from "../ClientContext.ts"
import renderEmoji from "./renderEmoji.tsx"
import MoveDownIcon from "@/icons/move-down.svg?react"
import MoveUpIcon from "@/icons/move-up.svg?react"
import UnsubscribeIcon from "@/icons/visibility-off.svg?react"
import SubscribeIcon from "@/icons/visibility.svg?react"

interface EmojiGroupProps {
	emojis: Emoji[]
	categoryID: number | string
	selected?: string[]
	pack?: CustomEmojiPack
	prevOrder?: number
	watchedOrder?: number
	nextOrder?: number
	onSelect: (emoji?: Emoji) => void
	setPreviewEmoji?: (emoji?: Emoji) => void
	imageType: "emoji" | "sticker"
	listWidth: number
	pendingScrollIntoView: React.RefObject<string | null>
}

export const EmojiGroup = ({
	emojis,
	categoryID,
	selected,
	pack,
	prevOrder,
	watchedOrder,
	nextOrder,
	onSelect,
	setPreviewEmoji,
	imageType,
	listWidth,
	pendingScrollIntoView,
}: EmojiGroupProps) => {
	const client = use(ClientContext)!
	const [isVisible, divRef] = useContentVisibility<HTMLDivElement>(true)

	const getEmojiFromAttrs = (elem: HTMLButtonElement) => {
		const idx = elem.getAttribute("data-emoji-index")
		if (!idx) {
			return
		}
		const emoji = emojis[+idx]
		if (!emoji) {
			return
		}
		return emoji
	}
	const onMouseOverEmoji = setPreviewEmoji && ((evt: React.MouseEvent<HTMLButtonElement>) =>
		setPreviewEmoji(getEmojiFromAttrs(evt.currentTarget)))
	const clearPreviewEmoji = setPreviewEmoji && (() => setPreviewEmoji(undefined))
	const onFocusEmoji = setPreviewEmoji && ((evt: React.FocusEvent<HTMLButtonElement>) =>
		setPreviewEmoji(getEmojiFromAttrs(evt.currentTarget)))
	const onClickEmoji = (evt: React.MouseEvent<HTMLButtonElement>) => {
		onSelect(getEmojiFromAttrs(evt.currentTarget))
		evt.stopPropagation()
		evt.preventDefault()
	}
	const onClickSubscribePack = (evt: React.MouseEvent<HTMLButtonElement>) => {
		const guid = stringToRoomStateGUID(evt.currentTarget.getAttribute("data-pack-id"))
		if (!guid) {
			return
		}
		client.subscribeToEmojiPack(guid, true)
			.catch(err => window.alert(`Failed to subscribe to emoji pack: ${err}`))
	}
	const onClickUnsubscribePack = (evt: React.MouseEvent<HTMLButtonElement>) => {
		const guid = stringToRoomStateGUID(evt.currentTarget.getAttribute("data-pack-id"))
		if (!guid) {
			return
		}
		client.subscribeToEmojiPack(guid, false)
			.catch(err => window.alert(`Failed to unsubscribe from emoji pack: ${err}`))
	}
	const onClickReorderPack = (evt: React.MouseEvent<HTMLButtonElement>) => {
		const targetPackID = evt.currentTarget.getAttribute("data-pack-id")
		const guid = stringToRoomStateGUID(targetPackID)
		if (!guid) {
			return
		}
		const offset = parseInt(evt.currentTarget.getAttribute("data-offset")!)
		const newOrder = offset < 0 ? prevOrder : nextOrder
		pendingScrollIntoView.current = targetPackID
		client.reorderSubscribedEmojiPack(guid, newOrder ?? (watchedOrder!+offset))
			.catch(err => window.alert(`Failed to reorder emoji pack: ${err}`))
	}

	let categoryName: string
	if (typeof categoryID === "number") {
		categoryName = categories[categoryID]
	} else if (categoryID === CATEGORY_FREQUENTLY_USED) {
		categoryName = CATEGORY_FREQUENTLY_USED
	} else if (pack) {
		categoryName = pack.name
	} else {
		categoryName = "Unknown category"
	}
	const itemWidth = imageType === "sticker" ? 80 : 40
	const itemsPerRow = Math.floor(listWidth / itemWidth)
	const rowSize = imageType === "sticker" ? 5 : 2.5
	const isWatched = watchedOrder !== undefined
	return <div
		ref={divRef}
		className="emoji-category"
		id={`emoji-category-${categoryID}`}
		data-category-id={categoryID}
		style={{ containIntrinsicHeight: `${1.5 + Math.ceil(emojis.length / itemsPerRow) * rowSize}rem` }}
	>
		<h4 className="emoji-category-name">
			<span title={categoryName}>{categoryName}</span>
			{prevOrder !== undefined && isWatched ? <button
				className="emoji-category-move"
				onClick={onClickReorderPack}
				data-pack-id={categoryID}
				data-offset="-1"
			><MoveUpIcon /></button> : null}
			{nextOrder !== undefined && isWatched ? <button
				className="emoji-category-move"
				onClick={onClickReorderPack}
				data-pack-id={categoryID}
				data-offset="1"
			><MoveDownIcon /></button> : null}
			{pack && <button
				className="emoji-category-add"
				onClick={isWatched ? onClickUnsubscribePack : onClickSubscribePack}
				data-pack-id={categoryID}
			>{isWatched ? <UnsubscribeIcon /> : <SubscribeIcon />}</button>}
		</h4>
		<div className="emoji-category-list">
			{isVisible ? emojis.map((emoji, idx) => <button
				key={emoji.u}
				className={`${imageType} ${selected?.includes(emoji.u) ? "selected" : ""}`}
				data-emoji-index={idx}
				onMouseOver={onMouseOverEmoji}
				onMouseOut={clearPreviewEmoji}
				onFocus={onFocusEmoji}
				onBlur={clearPreviewEmoji}
				onClick={onClickEmoji}
				title={emoji.t}
			>{renderEmoji(emoji)}</button>) : null}
		</div>
	</div>
}
