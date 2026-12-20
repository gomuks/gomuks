// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cmdspec

import (
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/event/extev"
	"maunium.net/go/mautrix/id"
)

const FakeGomuksSender id.UserID = "@gomuks"

const (
	Join           = "join"
	Leave          = "leave"
	Invite         = "invite"
	Kick           = "kick"
	Ban            = "ban"
	MyRoomNick     = "myroomnick"
	MyRoomAvatar   = "myroomavatar"
	GlobalNick     = "globalnick"
	GlobalAvatar   = "globalavatar"
	RoomName       = "roomname"
	RoomAvatar     = "roomavatar"
	Redact         = "redact"
	Raw            = "raw"
	UnencryptedRaw = "unencryptedraw"
	RawState       = "rawstate"
	DiscardSession = "discardsession"
	Devtools       = "devtools"
	Meow           = "meow"
	Version        = "version"
	AddAlias       = "alias add"
	DelAlias       = "alias del"
	ConvertToDM    = "converttodm"
	ConvertToRoom  = "converttoroom"
	PowerLevel     = "powerlevel"
	Poll           = "poll"
	UpgradeRoom    = "upgraderoom"
)

var CommandDefinitions = []*cmdschema.EventContent{{
	Command:     Meow,
	Description: extev.MakeText("Meow"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "meow",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Meow"),
	}},
}, {
	Command:     Version,
	Description: extev.MakeText("Get the running version of the gomuks backend"),
}, {
	Command:     Join,
	Aliases:     []string{"open", "jump"},
	Description: extev.MakeText("Jump to the join room view by ID, alias or link"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "room_reference",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Room identifier"),
	}, {
		Key:         "reason",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Reason for joining"),
		Optional:    true,
	}, {
		Key:         "via",
		Schema:      cmdschema.Array(cmdschema.PrimitiveTypeServerName.Schema()),
		Description: extev.MakeText("Via server"),
		Optional:    true,
	}},
	TailParam: "reason",
}, {
	Command:     Leave,
	Aliases:     []string{"part"},
	Description: extev.MakeText("Leave the current room"),
}, {
	Command:     Invite,
	Description: extev.MakeText("Invite a user to the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "user_id",
		Schema:      cmdschema.PrimitiveTypeUserID.Schema(),
		Description: extev.MakeText("User ID"),
	}, {
		Key:         "reason",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Reason for invite"),
		Optional:    true,
	}},
	TailParam: "reason",
}, {
	Command:     Kick,
	Description: extev.MakeText("Kick a user from the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "user_id",
		Schema:      cmdschema.PrimitiveTypeUserID.Schema(),
		Description: extev.MakeText("User ID"),
	}, {
		Key:         "reason",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Reason for kick"),
		Optional:    true,
	}},
	TailParam: "reason",
}, {
	Command:     Ban,
	Description: extev.MakeText("Ban a user from the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "user_id",
		Schema:      cmdschema.PrimitiveTypeUserID.Schema(),
		Description: extev.MakeText("User ID"),
	}, {
		Key:         "reason",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Reason for ban"),
		Optional:    true,
	}},
	TailParam: "reason",
}, {
	Command:     MyRoomNick,
	Aliases:     []string{"roomnick"},
	Description: extev.MakeText("Set your display name in the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "name",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("New display name"),
	}},
}, {
	Command:     MyRoomAvatar,
	Description: extev.MakeText("Set your avatar in the current room"),
}, {
	Command:     GlobalNick,
	Aliases:     []string{"globalname"},
	Description: extev.MakeText("Set your global display name"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "name",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("New display name"),
	}},
}, {
	Command:     GlobalAvatar,
	Description: extev.MakeText("Set your global avatar"),
}, {
	Command:     RoomName,
	Description: extev.MakeText("Set the current room name"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "name",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("New display name"),
	}},
}, {
	Command:     RoomAvatar,
	Description: extev.MakeText("Set the current room avatar"),
}, {
	Command:     Redact,
	Description: extev.MakeText("Redact an event"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "event_id",
		Schema:      cmdschema.PrimitiveTypeEventID.Schema(),
		Description: extev.MakeText("Event ID or link"),
	}, {
		Key:         "reason",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Reason for redaction"),
		Optional:    true,
	}},
	TailParam: "reason",
}, {
	Command:     Raw,
	Description: extev.MakeText("Send a raw timeline event to the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "event_type",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Event type"),
	}, {
		Key:          "json",
		Schema:       cmdschema.PrimitiveTypeString.Schema(),
		Description:  extev.MakeText("Event content as JSON"),
		DefaultValue: "{}",
	}},
}, {
	Command:     UnencryptedRaw,
	Description: extev.MakeText("Send an unencrypted raw timeline event to the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "event_type",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Event type"),
	}, {
		Key:          "json",
		Schema:       cmdschema.PrimitiveTypeString.Schema(),
		Description:  extev.MakeText("Event content as JSON"),
		DefaultValue: "{}",
	}},
}, {
	Command:     RawState,
	Description: extev.MakeText("Send a raw state event to the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "event_type",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Event type"),
	}, {
		Key:         "state_key",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("State key"),
	}, {
		Key:          "json",
		Schema:       cmdschema.PrimitiveTypeString.Schema(),
		Description:  extev.MakeText("Event content as JSON"),
		DefaultValue: "{}",
	}},
}, {
	Command:     DiscardSession,
	Description: extev.MakeText("Discard the outbound Megolm session in the current room"),
}, {
	Command:     Devtools,
	Description: extev.MakeText("Open the room state explorer"),
}, {
	Command:     AddAlias,
	Description: extev.MakeText("Add a room alias to the current room. Does not update the canonical alias event."),
	Parameters: []*cmdschema.Parameter{{
		Key:         "name",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Room alias name to add (without the # and domain)"),
	}},
	Aliases: []string{"alias create"},
}, {
	Command:     DelAlias,
	Description: extev.MakeText("Remove a room alias from the current room. Does not update the canonical alias event."),
	Parameters: []*cmdschema.Parameter{{
		Key:         "name",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("Room alias name to remove (without the # and domain)"),
	}},
	Aliases: []string{"alias remove", "alias rm", "alias delete"},
}, {
	Command:     ConvertToDM,
	Description: extev.MakeText("Mark the current room as a DM"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "other_user",
		Schema:      cmdschema.PrimitiveTypeUserID.Schema(),
		Description: extev.MakeText("The other user in the DM"),
		Optional:    true,
	}},
	TailParam: "other_user",
}, {
	Command:     ConvertToRoom,
	Description: extev.MakeText("Remove marking the current room as a DM"),
}, {
	Command:     UpgradeRoom,
	Description: extev.MakeText("Open a room creation dialog to upgrade the current room"),
}, {
	Command:     PowerLevel,
	Description: extev.MakeText("Change a power level in the current room"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "thing",
		Schema:      cmdschema.Union(cmdschema.PrimitiveTypeString.Schema(), cmdschema.PrimitiveTypeUserID.Schema()),
		Description: extev.MakeText("The user ID, event type or top-level key of the power level to change."),
	}, {
		Key:         "value",
		Schema:      cmdschema.PrimitiveTypeInteger.Schema(),
		Description: extev.MakeText("The new power level for the thing"),
	}},
}, {
	Command:     Poll,
	Description: extev.MakeText("Create a new poll"),
	Parameters: []*cmdschema.Parameter{{
		Key:         "question",
		Schema:      cmdschema.PrimitiveTypeString.Schema(),
		Description: extev.MakeText("The question to ask in the poll"),
	}, {
		Key:          "max_selections",
		Schema:       cmdschema.PrimitiveTypeInteger.Schema(),
		Description:  extev.MakeText("The maximum number of answers a user can select. Defaults to 1."),
		DefaultValue: 1,
	}, {
		Key:         "options",
		Schema:      cmdschema.Array(cmdschema.PrimitiveTypeString.Schema()),
		Description: extev.MakeText("The possible answers to the poll"),
	}},
}}
