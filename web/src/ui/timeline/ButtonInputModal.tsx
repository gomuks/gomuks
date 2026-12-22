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
import { use, useState } from "react"
import { RoomStateStore } from "@/api/statestore"
import {
	MSC4604Button,
	MemDBEvent,
	WrappedBotCommand,
	commandArgsToString,
	getDefaultArguments,
	makeButtonPressEvent,
} from "@/api/types"
import ClientContext from "../ClientContext.ts"
import CommandInput, { CommandInputData } from "../composer/CommandInput.tsx"
import { ModalCloseContext } from "../modal"

export interface ButtonInputModalProps {
	event: MemDBEvent
	room: RoomStateStore
	button: MSC4604Button
	command: WrappedBotCommand
}

const ButtonInputModal = ({ event, room, button, command }: ButtonInputModalProps) => {
	const client = use(ClientContext)!
	const closeModal = use(ModalCloseContext)
	const [state, setState] = useState<CommandInputData>(() => {
		const inputArgs = getDefaultArguments(command)
		return {
			text: commandArgsToString(command, inputArgs, button),
			command: {
				spec: command,
				inputArgs,
			},
		}
	})
	const doSend = () => {
		const clickContent = makeButtonPressEvent(event, button, command, state.command.inputArgs)
		const clickType = command.hide_invocation ? "org.matrix.msc4391.command_invocation" : "m.room.message"
		client.sendEvent(room.roomID, clickType, clickContent).then(
			() => closeModal(),
			err => window.alert(`Failed to send button press event: ${err.message}`),
		)
	}
	return <>
		<CommandInput state={state.command} setState={setState} forButton={button} />
		<p>
			Preview: {state.text}
		</p>
		<button onClick={doSend}>Send</button>
	</>
}

export default ButtonInputModal
