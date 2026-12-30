// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

const (
	frontendCallTimeout    = 60 * time.Second
	frontendReconnectGrace = 30 * time.Second
)

var ErrFrontendNotConnected = errors.New("this command must be sent by a frontend that's connected to the event stream")

const UnknownFrontendID uint64 = math.MaxUint64

func WithFrontendID(ctx context.Context, frontendID uint64) context.Context {
	return context.WithValue(ctx, frontendIDContextKey, frontendID)
}

func getFrontendID(ctx context.Context) uint64 {
	frontendID, _ := ctx.Value(frontendIDContextKey).(uint64)
	return frontendID
}

type frontendState struct {
	connected bool
	expiry    time.Time
}

type frontendTracker struct {
	lock      sync.Mutex
	frontends map[uint64]*frontendState
	callOwner uint64
}

func (ft *frontendTracker) connect(id, prevID uint64) {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	if ft.frontends == nil {
		ft.frontends = make(map[uint64]*frontendState)
	}
	now := time.Now()
	for otherID, other := range ft.frontends {
		if !other.connected && otherID != ft.callOwner && now.After(other.expiry) {
			delete(ft.frontends, otherID)
		}
	}
	ft.frontends[id] = &frontendState{connected: true, expiry: now.Add(frontendCallTimeout)}
	if prevID != 0 {
		delete(ft.frontends, prevID)
		if ft.callOwner == prevID {
			ft.callOwner = id
		}
	}
}

func (ft *frontendTracker) seen(id uint64) {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	if fe, ok := ft.frontends[id]; ok && fe.connected {
		fe.expiry = time.Now().Add(frontendCallTimeout)
	}
}

func (ft *frontendTracker) disconnect(id uint64) {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	if fe, ok := ft.frontends[id]; ok {
		fe.connected = false
		fe.expiry = time.Now().Add(frontendReconnectGrace)
	}
}

func (ft *frontendTracker) claimCall(id uint64) error {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	if _, ok := ft.frontends[id]; !ok && id != 0 {
		return ErrFrontendNotConnected
	}
	ft.callOwner = id
	return nil
}

func (ft *frontendTracker) releaseCall() {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	ft.callOwner = 0
}

func (ft *frontendTracker) callOwnerGone() bool {
	ft.lock.Lock()
	defer ft.lock.Unlock()
	if ft.callOwner == 0 {
		return false
	}
	owner, ok := ft.frontends[ft.callOwner]
	return !ok || time.Now().After(owner.expiry)
}

func (h *HiClient) FrontendConnected(id, prevID uint64) {
	h.frontends.connect(id, prevID)
}

func (h *HiClient) FrontendSeen(id uint64) {
	h.frontends.seen(id)
}

func (h *HiClient) FrontendDisconnected(id uint64) {
	h.frontends.disconnect(id)
}
