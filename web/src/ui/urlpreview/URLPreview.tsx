// gomuks - A Matrix client written in Go.
// Copyright (C) 2024 Sumner Evans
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
import React, { use, useState } from "react"
import { Blurhash } from "react-blurhash"
import { ScaleLoader } from "react-spinners"
import { getEncryptedMediaURL, getMediaURL } from "@/api/media"
import { RoomStateStore, usePreference } from "@/api/statestore"
import { URLPreview as URLPreviewType } from "@/api/types"
import { ImageContainerSize, calculateMediaSize } from "@/util/mediasize"
import { ensureNumber, ensureString } from "@/util/validation.ts"
import ClientContext from "../ClientContext.ts"
import { LightboxContext } from "../modal"
import DeleteIcon from "@/icons/delete.svg?react"
import RefreshIcon from "@/icons/refresh.svg?react"
import "./URLPreview.css"

const URLPreview = ({ url, preview, startLoadingPreview, clearPreview, room }: {
	url?: string,
	preview: URLPreviewType | "awaiting_user" | "loading",
	startLoadingPreview?: () => void,
	clearPreview?: () => void,
	room?: RoomStateStore | null,
}) => {
	const client = use(ClientContext)!
	const renderPreviews = usePreference(client.store, room ?? null, "render_url_previews")
	const [forceShowImage, setForceShowImage] = useState(false)
	const showPreviewImages = usePreference(client.store, room ?? null, "show_media_previews")
		// If the url parameter is set, it means we're in the composer and should always render the media
		|| Boolean(url) || forceShowImage
	if (!renderPreviews) {
		return null
	}

	if (preview === "awaiting_user" || preview === "loading") {
		return <div className="url-preview inline"
			title={preview ==="awaiting_user"
				? `Load preview for ${url}?`
				: `Loading preview for ${url}`}
		>
			<div className="title">
				<a href={url} target="_blank" rel="noreferrer noopener">{url}</a>
			</div>
			{preview === "awaiting_user"
				? <div className="load-preview-button">
					<button onClick={startLoadingPreview}><RefreshIcon/> Load Preview</button>
				</div>
				: <div className="loading-preview-indicator">
					<ScaleLoader color="var(--primary-color)"/>
				</div>}
		</div>
	} else if (!preview || typeof preview !== "object") {
		return null
	}

	const imageEncryption = preview["beeper:image:encryption"] ?? preview["matrix:image:encryption"]

	if (!preview["og:title"] && !preview["og:image"] && !imageEncryption) {
		return null
	}

	const mediaURL = imageEncryption
		? getEncryptedMediaURL(imageEncryption.url)
		: getMediaURL(preview["og:image"])
	const width = ensureNumber(preview["og:image:width"] ?? 1)
	const height = ensureNumber(preview["og:image:height"] ?? 1)
	const aspectRatio = width / height
	let containerSize: ImageContainerSize | undefined
	let inline = false
	if ((aspectRatio < 1.2 && aspectRatio > 0.8) && (height <= 512 || width <= 512)) {
		containerSize = { width: 80, height: 80 }
		inline = true
	}
	const style = calculateMediaSize(preview["og:image:width"], preview["og:image:height"], containerSize)
	const narrowMedia = Number.parseFloat(`${style.container.width}`) < 224

	const previewingURL = ensureString(preview["og:url"] ?? preview["matrix:matched_url"] ?? preview.matched_url ?? url)
	const title = ensureString(preview["og:title"] ?? preview["og:url"] ?? previewingURL)
	const onClickContainer = (evt: React.MouseEvent<HTMLDivElement>) => {
		if (!forceShowImage) {
			setForceShowImage(true)
			evt.preventDefault()
			evt.stopPropagation()
		}
	}
	const mediaContainer = <div
		className="media-container"
		style={style.container}
		onClick={onClickContainer}
	>
		{showPreviewImages ? <img
			loading="lazy"
			style={style.media}
			src={mediaURL}
			onClick={use(LightboxContext)!}
			alt=""
		/> : preview["matrix:image:blurhash"] ? <Blurhash
			hash={preview["matrix:image:blurhash"]}
			width={style.container.width}
			height={style.container.height}
			resolutionX={48}
			resolutionY={48}
		/> : null}
	</div>
	return <div
		className={inline ? "url-preview inline" : `url-preview${narrowMedia ? " narrow-media" : ""}`}
		style={inline ? {} : { width: style.container.width }}
	>
		<div className="title">
			<a href={previewingURL} title={title} target="_blank" rel="noreferrer noopener">{title}</a>
		</div>
		{clearPreview && <div className="actions">
			<button onClick={clearPreview}><DeleteIcon/></button>
		</div>}
		<div className="description">{ensureString(preview["og:description"])}</div>
		{mediaURL && (inline
			? <div className="inline-media-wrapper">{mediaContainer}</div>
			: mediaContainer)}
	</div>
}

export default React.memo(URLPreview)
