// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

/*
#include "gomuksffi.h"
#include <stdlib.h>

static inline void _gomuks_callEventCallback(EventCallback cb, const char *command, int64_t request_id, GomuksOwnedBuffer data) {
	cb(command, request_id, data);
}

static inline void _gomuks_callProgressCallback(ProgressCallback cb, double progress) {
	cb(progress);
}

static inline void _gomuks_callStreamCallback(StreamCallback cb, GomuksBorrowedBuffer data) {
	cb(data);
}

static inline void _gomuks_callResponseCallback(ResponseCallback cb, GomuksResponse response) {
	cb(response);
}
*/
import "C"
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/rs/zerolog"
	"go.mau.fi/util/dbutil"
	"go.mau.fi/util/exbytes"
	"go.mau.fi/util/exerrors"
	"go.mau.fi/util/exzerolog"
	"go.mau.fi/util/ptr"
	"go.mau.fi/zeroconfig"
	"gopkg.in/yaml.v3"
	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/event"

	"go.mau.fi/gomuks/pkg/gomuks"
	"go.mau.fi/gomuks/pkg/hicli"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
	"go.mau.fi/gomuks/version"
)

var commandNames = map[jsoncmd.Name]*C.char{}

var (
	loggersLock sync.Mutex
	loggers     = map[string]*zerolog.Logger{}
)

func init() {
	for _, name := range jsoncmd.AllNames {
		commandNames[name] = C.CString(string(name))
	}
}

func bytesToBorrowedBuffer(b []byte) C.GomuksBorrowedBuffer {
	return C.GomuksBorrowedBuffer{
		base:   (*C.uint8_t)(unsafe.SliceData(b)),
		length: C.size_t(len(b)),
	}
}

func nilBorrowedBuffer() C.GomuksBorrowedBuffer {
	return C.GomuksBorrowedBuffer{
		base:   nil,
		length: 0,
	}
}

func bytesToOwnedBuffer(b []byte) C.GomuksOwnedBuffer {
	if b == nil {
		return C.GomuksOwnedBuffer{
			base:   nil,
			length: 0,
		}
	}
	return C.GomuksOwnedBuffer{
		base:   (*C.uint8_t)(C.CBytes(b)),
		length: C.size_t(len(b)),
	}
}

func borrowBufferBytes(buf C.GomuksBorrowedBuffer) []byte {
	return unsafe.Slice((*byte)(buf.base), buf.length)
}

func doAsync(cb C.ResponseCallback, fn func(buffers [][]byte) C.GomuksResponse, buffers ...C.GomuksOwnedBuffer) {
	claimed := make([][]byte, len(buffers))
	for i, buffer := range buffers {
		claimed[i] = unsafe.Slice((*byte)(buffer.base), buffer.length)
		defer GomuksFreeBuffer(buffer)
	}
	res := fn(claimed)
	C._gomuks_callResponseCallback(cb, res)
}

type gomuksHandle struct {
	*gomuks.Gomuks
	ctx    context.Context
	cancel context.CancelFunc
	events sync.WaitGroup
}

func getStartedHandle(handle C.GomuksHandle, method string) *gomuksHandle {
	gmx := cgo.Handle(handle).Value().(*gomuksHandle)
	if gmx.Client == nil {
		panic(fmt.Errorf("%s called before GomuksStart", method))
	}
	return gmx
}

func sendBufferedEvent[T any](callback C.EventCallback, command *jsoncmd.Container[T]) {
	data := exerrors.Must(json.Marshal(command.Data))
	C._gomuks_callEventCallback(callback, commandNames[command.Command], C.int64_t(command.RequestID), bytesToOwnedBuffer(data))
}

//export GomuksSetEnv
func GomuksSetEnv(key *C.char, value *C.char) {
	os.Setenv(C.GoString(key), C.GoString(value))
}

//export GomuksInit
func GomuksInit(config C.GomuksBorrowedBuffer) C.GomuksHandle {
	gomuks.DisablePush = true
	hicli.DefaultInitialDeviceDisplayName = "gomuks ffi"
	gmx := gomuks.NewGomuks()
	gmx.DisableAuth = true
	gmx.InitDirectories()
	gmx.Config = gomuks.Config{
		Logging: zeroconfig.Config{
			MinLevel: ptr.Ptr(zerolog.DebugLevel),
			Writers: []zeroconfig.WriterConfig{{
				Type:   zeroconfig.WriterTypeStdout,
				Format: zeroconfig.LogFormatPrettyColored,
			}, {
				Type:   zeroconfig.WriterTypeFile,
				Format: "json",
				FileConfig: zeroconfig.FileConfig{
					Filename:   filepath.Join(gmx.LogDir, "gomuks.log"),
					MaxSize:    100,
					MaxBackups: 10,
				},
			}},
		},
	}
	if configData := borrowBufferBytes(config); len(configData) > 0 {
		if err := yaml.Unmarshal(configData, &gmx.Config); err != nil {
			panic(fmt.Errorf("failed to unmarshal config: %w", err))
		}
	}
	gmx.EventBuffer = gomuks.NewEventBuffer(0)
	loggersLock.Lock()
	loggingConfig := string(exerrors.Must(json.Marshal(gmx.Config.Logging)))
	if log, ok := loggers[loggingConfig]; ok {
		gmx.Log = log
		exzerolog.SetupDefaults(log)
	} else {
		gmx.SetupLog()
		loggers[loggingConfig] = gmx.Log
	}
	loggersLock.Unlock()
	cmdCtx, cancelCmdCtx := context.WithCancel(context.Background())
	cmdCtx = gmx.Log.WithContext(cmdCtx)
	gmx.Log.Info().
		Str("version", version.Gomuks.FormattedVersion).
		Str("go_version", runtime.Version()).
		Time("built_at", version.Gomuks.BuildTime).
		Msg("Initialized gomuks FFI")
	return C.GomuksHandle(cgo.NewHandle(&gomuksHandle{
		Gomuks: gmx,
		ctx:    cmdCtx,
		cancel: cancelCmdCtx,
	}))
}

//export GomuksStart
func GomuksStart(handle C.GomuksHandle, callback C.EventCallback) C.int {
	gmx := cgo.Handle(handle).Value().(*gomuksHandle)

	eventChan := make(chan *gomuks.BufferedEvent, 1024)
	gmx.EventBuffer.Subscribe(0, nil, func(event *gomuks.BufferedEvent) {
		eventChan <- event
	})

	gmx.Log.Info().Msg("Starting gomuks")
	exitCode := gmx.StartClientWithoutExit(gmx.ctx)
	if exitCode != 0 {
		return C.int(exitCode)
	}
	gmx.Log.Info().Msg("Initialization complete")

	gmx.Log.Info().Msg("Sending initial state to client")
	sendBufferedEvent(callback, jsoncmd.SpecClientState.Format(gmx.Client.State()))
	sendBufferedEvent(callback, jsoncmd.SpecSyncStatus.Format(gmx.Client.SyncStatus.Load()))
	if gmx.Client.ShouldSendInitPayload() {
		gmx.events.Go(func() {
			var roomCount int
			// TODO allow catchup sync?
			for payload := range gmx.Client.GetInitialSync(gmx.ctx, 100, 0) {
				roomCount += len(payload.Rooms)
				sendBufferedEvent(callback, jsoncmd.SpecSyncComplete.Format(payload))
			}
			if gmx.ctx.Err() != nil {
				return
			}
			sendBufferedEvent(callback, jsoncmd.SpecInitComplete.Format(jsoncmd.InitComplete{}))
			gmx.Log.Info().Int("room_count", roomCount).Msg("Sent initial rooms to client")
			gmx.runEventChan(eventChan, callback)
		})
	} else {
		gmx.events.Go(func() { gmx.runEventChan(eventChan, callback) })
	}
	return 0
}

func (gmx *gomuksHandle) runEventChan(ch chan *gomuks.BufferedEvent, callback C.EventCallback) {
	doneChan := gmx.ctx.Done()
	for {
		select {
		case evt := <-ch:
			sendBufferedEvent(callback, evt)
		case <-doneChan:
			return
		}
	}
}

//export GomuksDestroy
func GomuksDestroy(handle C.GomuksHandle) {
	h := cgo.Handle(handle)
	gmx := h.Value().(*gomuksHandle)
	h.Delete()
	log := gmx.Log
	if log == nil {
		log = ptr.Ptr(zerolog.Nop())
	}
	log.Info().Msg("Shutting down gomuks FFI...")
	gmx.cancel()
	gmx.events.Wait()
	gmx.DirectStop()
	log.Info().Msg("Shutdown complete")
}

//export GomuksSubmitCommand
func GomuksSubmitCommand(handle C.GomuksHandle, command *C.char, data C.GomuksBorrowedBuffer) C.GomuksResponse {
	gmx := getStartedHandle(handle, "GomuksSubmitCommand")
	return gmx.gomuksSubmitCommand(jsoncmd.Name(C.GoString(command)), borrowBufferBytes(data))
}

//export GomuksSubmitCommandAsync
func GomuksSubmitCommandAsync(handle C.GomuksHandle, command *C.char, data C.GomuksOwnedBuffer, cb C.ResponseCallback) {
	gmx := getStartedHandle(handle, "GomuksSubmitCommand")
	cmd := jsoncmd.Name(C.GoString(command))
	go doAsync(cb, func(buffers [][]byte) C.GomuksResponse {
		return gmx.gomuksSubmitCommand(cmd, buffers[0])
	}, data)
}

func (gmx *gomuksHandle) gomuksSubmitCommand(cmd jsoncmd.Name, reqData []byte) C.GomuksResponse {
	var res *hicli.JSONCommand
	switch cmd {
	case jsoncmd.ReqGetAccountInfo, jsoncmd.ReqUploadMedia, jsoncmd.ReqDownloadMedia, jsoncmd.ReqExportKeys,
		jsoncmd.ReqGetURLPreview, jsoncmd.ReqPauseSync, jsoncmd.ReqResumeSync:
		res = gmx.handleFFICommand(cmd, reqData)
	default:
		res = gmx.Client.SubmitJSONCommand(gmx.ctx, &hicli.JSONCommand{
			Command: cmd,
			Data:    reqData,
		})
	}
	return containerToResponse(res)
}

//export GomuksHandlePush
func GomuksHandlePush(handle C.GomuksHandle, data C.GomuksBorrowedBuffer) C.GomuksResponse {
	gmx := cgo.Handle(handle).Value().(*gomuksHandle)
	return gmx.handlePush(borrowBufferBytes(data))
}

//export GomuksHandlePushAsync
func GomuksHandlePushAsync(handle C.GomuksHandle, data C.GomuksOwnedBuffer, cb C.ResponseCallback) {
	gmx := cgo.Handle(handle).Value().(*gomuksHandle)
	go doAsync(cb, func(buffers [][]byte) C.GomuksResponse {
		return gmx.handlePush(buffers[0])
	}, data)
}

func (gmx *gomuksHandle) handlePush(data []byte) C.GomuksResponse {
	var parsed gomuks.PushPayload
	err := json.Unmarshal(data, &parsed)
	if err != nil {
		return containerToResponse(wrapFFIResponse(nil, err))
	}
	return containerToResponse(wrapFFIResponse(gmx.ReceivePushNotification(gmx.ctx, parsed)))
}

//export GomuksUploadMediaBytes
func GomuksUploadMediaBytes(handle C.GomuksHandle, params C.GomuksBorrowedBuffer, mediaBytes C.GomuksBorrowedBuffer, cb C.ProgressCallback) C.GomuksResponse {
	gmx := getStartedHandle(handle, "GomuksUploadMediaBytes")
	return gmx.gomuksUploadMediaAny(borrowBufferBytes(params), borrowBufferBytes(mediaBytes), cb)
}

//export GomuksUploadMediaPath
func GomuksUploadMediaPath(handle C.GomuksHandle, params C.GomuksBorrowedBuffer, cb C.ProgressCallback) C.GomuksResponse {
	gmx := getStartedHandle(handle, "GomuksUploadMediaPath")
	return gmx.gomuksUploadMediaAny(borrowBufferBytes(params), nil, cb)
}

//export GomuksUploadMediaBytesAsync
func GomuksUploadMediaBytesAsync(handle C.GomuksHandle, params C.GomuksOwnedBuffer, mediaBytes C.GomuksOwnedBuffer, pcb C.ProgressCallback, rcb C.ResponseCallback) {
	gmx := getStartedHandle(handle, "GomuksUploadMediaBytesAsync")
	go doAsync(rcb, func(buffers [][]byte) C.GomuksResponse {
		return gmx.gomuksUploadMediaAny(buffers[0], buffers[1], pcb)
	}, params, mediaBytes)
}

//export GomuksUploadMediaPathAsync
func GomuksUploadMediaPathAsync(handle C.GomuksHandle, params C.GomuksOwnedBuffer, pcb C.ProgressCallback, rcb C.ResponseCallback) {
	gmx := getStartedHandle(handle, "GomuksUploadMediaPathAsync")
	go doAsync(rcb, func(buffers [][]byte) C.GomuksResponse {
		return gmx.gomuksUploadMediaAny(buffers[0], nil, pcb)
	}, params)
}

type ffiWriter struct {
	cb C.StreamCallback
}

var _ io.WriteCloser = (*ffiWriter)(nil)

func (w *ffiWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		C._gomuks_callStreamCallback(w.cb, bytesToBorrowedBuffer(p))
	}
	return len(p), nil
}

func (w *ffiWriter) Close() error {
	C._gomuks_callStreamCallback(w.cb, nilBorrowedBuffer())
	return nil
}

//export GomuksDownloadMediaPath
func GomuksDownloadMediaPath(handle C.GomuksHandle, params C.GomuksBorrowedBuffer, cb C.StreamCallback) C.GomuksResponse {
	gmx := getStartedHandle(handle, "GomuksDownloadMediaPath")
	return gmx.downloadMedia(borrowBufferBytes(params), cb)
}

//export GomuksDownloadMediaPathAsync
func GomuksDownloadMediaPathAsync(handle C.GomuksHandle, params C.GomuksOwnedBuffer, scb C.StreamCallback, rcb C.ResponseCallback) {
	gmx := getStartedHandle(handle, "GomuksDownloadMediaPathAsync")
	go doAsync(rcb, func(buffers [][]byte) C.GomuksResponse {
		return gmx.downloadMedia(buffers[0], scb)
	}, params)
}

func (gmx *gomuksHandle) downloadMedia(reqData []byte, cb C.StreamCallback) C.GomuksResponse {
	return containerToResponse(wrapFFIResponse(jsoncmd.DownloadMedia.Run(reqData, func(params *jsoncmd.DownloadMediaParams) (*jsoncmd.DownloadMediaResponse, error) {
		getStreamWriter := func(_ *database.Media) io.Writer {
			if cb == nil {
				return nil
			}
			return &ffiWriter{cb: cb}
		}
		return gmx.downloadMediaFFI(gmx.ctx, params, getStreamWriter)
	})))
}

func (gmx *gomuksHandle) gomuksUploadMediaAny(reqData, direct []byte, cb C.ProgressCallback) C.GomuksResponse {
	return containerToResponse(wrapFFIResponse(jsoncmd.UploadMedia.Run(reqData, func(params *jsoncmd.UploadMediaParams) (*event.MessageEventContent, error) {
		var reader io.Reader
		if direct != nil {
			reader = bytes.NewReader(direct)
		}
		if params.Path != "" && params.Filename == "" {
			params.Filename = filepath.Base(params.Path)
		}
		return gmx.UploadMedia(gmx.ctx, reader, *params, func(progress float64) {
			C._gomuks_callProgressCallback(cb, C.double(progress))
		})
	})))
}

func (gmx *gomuksHandle) handleFFICommand(cmd jsoncmd.Name, reqData []byte) *hicli.JSONCommand {
	switch cmd {
	case jsoncmd.ReqGetAccountInfo:
		return wrapFFIResponse(gmx.Client.Account, nil)
	case jsoncmd.ReqUploadMedia:
		return wrapFFIResponse(jsoncmd.UploadMedia.Run(reqData, func(params *jsoncmd.UploadMediaParams) (*event.MessageEventContent, error) {
			return gmx.UploadMedia(gmx.ctx, nil, *params, nil)
		}))
	case jsoncmd.ReqDownloadMedia:
		return wrapFFIResponse(jsoncmd.DownloadMedia.Run(reqData, func(params *jsoncmd.DownloadMediaParams) (*jsoncmd.DownloadMediaResponse, error) {
			return gmx.downloadMediaFFI(gmx.ctx, params, nil)
		}))
	case jsoncmd.ReqGetURLPreview:
		return wrapFFIResponse(jsoncmd.GetURLPreview.Run(reqData, func(params *jsoncmd.GetURLPreviewParams) (*event.BeeperLinkPreview, error) {
			return gmx.GetURLPreview(gmx.ctx, params.URL, params.Encrypt)
		}))
	case jsoncmd.ReqExportKeys:
		return wrapFFIResponse(jsoncmd.ExportKeys.Run(reqData, func(params *jsoncmd.ExportKeysParams) (string, error) {
			var sessions dbutil.RowIter[*crypto.InboundGroupSession]
			if params.RoomID == "" {
				sessions = gmx.Client.CryptoStore.GetAllGroupSessions(gmx.ctx)
			} else {
				sessions = gmx.Client.CryptoStore.GetGroupSessionsForRoom(gmx.ctx, params.RoomID)
			}
			export, err := crypto.ExportKeysIter(params.Passphrase, sessions)
			if errors.Is(err, crypto.ErrNoSessionsForExport) {
				return "", nil
			} else if err != nil {
				return "", err
			}
			return exbytes.UnsafeString(export), nil
		}))
	case jsoncmd.ReqPauseSync:
		gmx.Client.PauseSync()
		return &hicli.JSONCommand{Command: jsoncmd.RespSuccess}
	case jsoncmd.ReqResumeSync:
		gmx.Client.ResumeSync()
		return &hicli.JSONCommand{Command: jsoncmd.RespSuccess}
	case jsoncmd.ReqResetNetworkConnections:
		gmx.Client.ResetNetworkConnections()
		return &hicli.JSONCommand{Command: jsoncmd.RespSuccess}
	default:
		panic(fmt.Errorf("invalid call to handleFFICommand(%s)", cmd))
	}
}

func (gmx *gomuksHandle) returnCachedMedia(ctx context.Context, entry *database.Media, params *jsoncmd.DownloadMediaParams, force bool) (*jsoncmd.DownloadMediaResponse, error) {
	cacheFile, err := gmx.OpenCacheFile(ctx, entry, *params, force, "")
	if err != nil {
		return nil, err
	} else if cacheFile != nil {
		_ = cacheFile.Close()
		return &jsoncmd.DownloadMediaResponse{
			Media:         entry,
			Path:          gmx.CacheEntryToPath(entry.Hash),
			ThumbnailPath: gmx.CacheEntryToPath(entry.ThumbnailHash),
		}, nil
	} else if force {
		panic(fmt.Errorf("OpenCacheFile returned nil with force flag"))
	}
	return nil, nil
}

func (gmx *gomuksHandle) downloadMediaFFI(
	ctx context.Context,
	params *jsoncmd.DownloadMediaParams,
	sw func(*database.Media) io.Writer,
) (resp *jsoncmd.DownloadMediaResponse, err error) {
	entry, err := gmx.GetMediaCacheEntry(ctx, *params)
	if err != nil {
		return nil, err
	}
	if resp, err = gmx.returnCachedMedia(ctx, entry, params, false); resp != nil || err != nil {
		return resp, err
	}
	entry, err = gmx.DownloadMedia(ctx, entry, sw, *params)
	if err != nil {
		return nil, err
	}
	return gmx.returnCachedMedia(ctx, entry, params, true)
}

func wrapFFIResponse(res any, err error) *hicli.JSONCommand {
	if err != nil {
		return &hicli.JSONCommand{
			Command: jsoncmd.RespError,
			Data:    exerrors.Must(json.Marshal(err.Error())),
		}
	}
	return &hicli.JSONCommand{
		Command: jsoncmd.RespSuccess,
		Data:    exerrors.Must(json.Marshal(res)),
	}
}

func containerToResponse(res *hicli.JSONCommand) C.GomuksResponse {
	return C.GomuksResponse{
		buf:     bytesToOwnedBuffer(res.Data),
		command: commandNames[res.Command],
	}
}

//export GomuksFreeBuffer
func GomuksFreeBuffer(buf C.GomuksOwnedBuffer) {
	if buf.base != nil {
		C.free(unsafe.Pointer(buf.base))
	}
}

//export GomuksAllocBuffer
func GomuksAllocBuffer(length C.size_t) C.GomuksOwnedBuffer {
	return C.GomuksOwnedBuffer{
		base:   (*C.uint8_t)(C.malloc(length)),
		length: length,
	}
}

func main() {
	// Required for some reason, not actually used
}
