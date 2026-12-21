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
import React, { JSX } from "react"
import Client from "@/api/client.ts"
import { getEncryptedMediaURL, getMediaURL } from "@/api/media.ts"
import { RoomStateStore } from "@/api/statestore"
import {
	BaseMessageEventContent,
	MSC4604Button,
	MSC4604ButtonStyle,
	MemDBEvent,
	makeButtonPressEvent,
	msc4604ButtonStyles,
	sanitizeCommand,
} from "@/api/types"
import { ImageContainerSize, calculateMediaSize } from "@/util/mediasize.ts"
import { ensureNumber, ensureString } from "@/util/validation.ts"
import { copyText } from "../modal/opener.tsx"
import ButtonInputModal from "./ButtonInputModal.tsx"
import { onClickMatrixURI } from "./content/matrixuri.ts"
import "./Buttons.css"

const knownActions = ["copy", "command", "link"]

function onClickButton(client: Client, room: RoomStateStore, event: MemDBEvent, btn: MSC4604Button) {
	if (!btn.action) {
		return
	}
	if (btn.action.type === "copy") {
		window.openModal(copyText(ensureString(btn.action.text)))
	} else if (btn.action.type === "command") {
		const wrappedCmd = sanitizeCommand(event.sender, btn.action)
		if (!wrappedCmd) {
			window.alert("Invalid command in button action")
			return
		}
		if (wrappedCmd.hide_invocation && wrappedCmd.parameters.length === 0) {
			const clickContent = makeButtonPressEvent(event, btn, wrappedCmd)
			client.sendEvent(room.roomID, "org.matrix.msc4391.command_invocation", clickContent).catch(err => {
				window.alert(`Failed to send button press event: ${err.message}`)
			})
		} else {
			window.openModal({
				dimmed: true,
				boxed: true,
				innerBoxClass: "button-input-modal",
				content: <ButtonInputModal room={room} event={event} button={btn} command={wrappedCmd} />,
			})
		}
	}
}

const buttonImageContainerSize: ImageContainerSize = { width: 120, height: 32 }

const allowedURLSchemes = ["http:", "https:", "mailto:", "matrix:"]

const getURLScheme = (url: string) => {
	try {
		const parsed = new URL(url)
		return parsed.protocol
	} catch {
		return ""
	}
}

export const renderButtons = (
	client: Client,
	room: RoomStateStore,
	event: MemDBEvent,
	disableAllButtons: boolean = false,
) => {
	const content = event.content as BaseMessageEventContent
	const buttons = content["com.beeper.msc4604.buttons"]
	if (!Array.isArray(buttons)) {
		return null
	}
	const output = []
	const withoutBreaks = []
	let prevLine = 1
	let rowsAreValid = true
	for (const btn of buttons) {
		if (!btn.id || typeof btn.id !== "string") {
			continue
		}
		let icon: JSX.Element | null = null
		const iconEmoji = ensureString(btn.icon?.emoji)
		const iconLabel = ensureString(btn.label)
		const onlyIconClass = iconLabel ? "has-label" : "only-icon"
		if (btn.icon) {
			let mediaURL: string | undefined
			if (btn.icon.file) {
				mediaURL = getEncryptedMediaURL(btn.icon.file.url)
			} else if (btn.icon.url) {
				mediaURL = getMediaURL(btn.icon.url)
			}
			if (mediaURL) {
				const style = !iconLabel
					? calculateMediaSize(btn.icon.info?.w, btn.icon.info?.h, buttonImageContainerSize).media
					: undefined
				icon = <img
					className={`button-icon image ${onlyIconClass}`}
					src={mediaURL}
					alt={iconEmoji}
					style={style}
					loading="lazy"
				/>
			} else if (iconEmoji) {
				icon = <span className="button-icon emoji">{iconEmoji}</span>
			}
		}
		if (!icon && !iconLabel) {
			continue
		}
		const rowNum = ensureNumber(btn.row)
		if (!rowNum || rowNum < 1 || rowNum > 16) {
			rowsAreValid = false
		} else if (rowNum === prevLine + 1 && output.length > 0) {
			output.push(<div className="linebreak" />)
			prevLine = rowNum
		} else if (rowNum !== prevLine) {
			rowsAreValid = false
		}
		let style = ensureString(btn.style)
		if (!msc4604ButtonStyles.includes(style as MSC4604ButtonStyle)) {
			style = ""
		}
		const disabled = disableAllButtons
			|| !btn.action || !knownActions.includes(btn.action.type)
			|| (Array.isArray(btn.target_users) && !btn.target_users.includes(client.userID))
		let elem = <button
			key={btn.id}
			className={`button button-style-${style || "neutral"} ${onlyIconClass}`}
			disabled={disabled}
			onClick={!disabled ? () => onClickButton(client, room, event, btn) : undefined}
		>{icon}{iconLabel}</button>
		if (btn.action?.type === "link" && !disabled) {
			const url = ensureString(btn.action.url)
			const scheme = getURLScheme(url)
			const onClick = scheme === "matrix:" ? (evt: React.MouseEvent) => {
				onClickMatrixURI(url)
				evt.preventDefault()
				evt.stopPropagation()
			} : undefined
			if (allowedURLSchemes.includes(scheme)) {
				elem = <a
					key={btn.id}
					className={`button button-style-${style || "neutral"} ${onlyIconClass}`}
					href={url}
					target="_blank"
					rel="noreferrer noopener"
					onClick={onClick}
				>{icon}{iconLabel}</a>
			}
		}
		if (rowsAreValid) {
			output.push(elem)
		}
		withoutBreaks.push(elem)
	}
	return <div className="buttons">
		{rowsAreValid ? output : withoutBreaks}
	</div>
}
