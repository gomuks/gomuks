// Copyright (c) 2025 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package database

import (
	"context"
	"encoding/json"
	"time"

	"go.mau.fi/util/dbutil"
	"go.mau.fi/util/jsontime"
)

const (
	getNonExpiredPushTargets = `
		SELECT device_id, type, data, encryption, expiration
		FROM push_registration
		WHERE expiration > $1
	`
	putPushRegistration = `
		INSERT INTO push_registration (device_id, type, data, encryption, expiration)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (device_id) DO UPDATE SET
			type = EXCLUDED.type,
			data = EXCLUDED.data,
			encryption = EXCLUDED.encryption,
			expiration = EXCLUDED.expiration
	`
	removeVoIPTokenQuery = `
		UPDATE push_registration SET data = json_remove(data, '$.voip_token')
		WHERE device_id = $1 AND type = 'apns' AND data->>'$.voip_token' = $2
	`
)

type PushRegistrationQuery struct {
	*dbutil.QueryHelper[*PushRegistration]
}

func (prq *PushRegistrationQuery) Put(ctx context.Context, reg *PushRegistration) error {
	return prq.Exec(ctx, putPushRegistration, reg.sqlVariables()...)
}

func (seq *PushRegistrationQuery) GetAll(ctx context.Context) ([]*PushRegistration, error) {
	return seq.QueryMany(ctx, getNonExpiredPushTargets, time.Now().Unix())
}

func (prq *PushRegistrationQuery) RemoveVoIPToken(ctx context.Context, deviceID, voipToken string) error {
	return prq.Exec(ctx, removeVoIPTokenQuery, deviceID, voipToken)
}

type PushType string

const (
	PushTypeFCM  PushType = "fcm"
	PushTypeWeb  PushType = "web"
	PushTypeAPNs PushType = "apns"
)

type EncryptionKey struct {
	// 32 random bytes used as the static AES-GCM key.
	Key []byte `json:"key,omitempty"`
}

type PushRegistration struct {
	// An arbitrary (but stable) device identifier. Only one push registration can be active per device ID.
	DeviceID string `json:"device_id"`
	// The type of pusher.
	Type PushType `json:"type"`
	// The type-specific data.
	//
	// For FCM, this is the FCM token as a string, or a JSON object
	// containing the token and optionally app_id and gateway.
	// For web push, this is the subscription info as a JSON object
	// (`endpoint` string and `keys` object with `p256dh` and `auth` strings).
	// For APNs, this is a JSON object containing the hex-encoded device token as `token`, the bundle ID
	// as `app_id`, and optionally `gateway` and `sandbox` (true if the token is for the sandbox environment).
	// It may also contain a hex-encoded PushKit token as `voip_token`, which is used instead of `token` for ringing
	// calls. The app must report a call to CallKit for each push sent to it. The end of a call is not sent as a push.
	Data json.RawMessage `json:"data"`
	// An optional gomuks-specific encryption configuration. Required for FCM and APNs,
	// not necessary for web push, as it has built-in encryption.
	Encryption EncryptionKey `json:"encryption"`
	// Unix timestamp (seconds) when the registration should be considered stale.
	// The frontend should re-register well before this time.
	Expiration jsontime.Unix `json:"expiration"`
}

func (pe *PushRegistration) Scan(row dbutil.Scannable) (*PushRegistration, error) {
	err := row.Scan(&pe.DeviceID, &pe.Type, (*[]byte)(&pe.Data), dbutil.JSON{Data: &pe.Encryption}, &pe.Expiration)
	if err != nil {
		return nil, err
	}
	return pe, nil
}

func (pe *PushRegistration) sqlVariables() []any {
	if pe.Expiration.IsZero() {
		pe.Expiration = jsontime.U(time.Now().Add(7 * 24 * time.Hour))
	}
	return []any{pe.DeviceID, pe.Type, unsafeJSONString(pe.Data), dbutil.JSON{Data: &pe.Encryption}, pe.Expiration}
}
