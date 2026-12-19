package rtc_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
)

const (
	mkConnID     = "conn_media_keys_1"
	mkRoomID     = "room_media_keys_1"
	mkGeneration = 3
	mkIssuedAt   = "2026-12-14T08:00:05Z"
)

var (
	mkSender = strings.Repeat("a", 32)
	mkRecvA  = strings.Repeat("b", 32)
	mkRecvB  = strings.Repeat("c", 32)
)

func mkMaterial(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

func mkEncoded(fill byte) string { return base64.StdEncoding.EncodeToString(mkMaterial(fill)) }

func mkCurrent(generation int64, fill byte) *control.RTCMediaKeyGeneration {
	return &control.RTCMediaKeyGeneration{KeyGeneration: generation, KeyIndex: int(generation % 16), Key: mkEncoded(fill)}
}

func mkGenerationResource(sender *control.RTCMediaKeySender, receivers ...control.RTCMediaKeyReceiver) control.RTCMediaKeysResource {
	model := "generation"
	if receivers == nil {
		receivers = []control.RTCMediaKeyReceiver{}
	}
	return control.RTCMediaKeysResource{
		ConnectionID:         mkConnID,
		ConnectionGeneration: mkGeneration,
		MediaEncryption:      "e2ee",
		KeyModel:             &model,
		RootVersion:          "v2",
		IssuedAt:             mkIssuedAt,
		Sender:               sender,
		Receivers:            receivers,
	}
}

// mkStandardResource: sender generation 2, receivers at generations 0 and 5.
func mkStandardResource(recvBGeneration int64) control.RTCMediaKeysResource {
	return mkGenerationResource(
		&control.RTCMediaKeySender{PublisherIdentity: mkSender, CurrentKey: mkCurrent(2, 0x51)},
		control.RTCMediaKeyReceiver{PublisherIdentity: mkRecvA, CurrentKey: mkCurrent(0, 0x61)},
		control.RTCMediaKeyReceiver{PublisherIdentity: mkRecvB, CurrentKey: mkCurrent(recvBGeneration, 0x62)},
	)
}

type mkCall struct {
	kind     string
	identity string
	index    int
	material []byte
}

type mkSink struct {
	mu     sync.Mutex
	calls  []mkCall
	passed [][]byte
}

func (s *mkSink) InstallMediaKey(_ context.Context, keyData []byte, participantIdentity string, keyIndex int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, mkCall{kind: "install", identity: participantIdentity, index: keyIndex, material: append([]byte(nil), keyData...)})
	s.passed = append(s.passed, keyData)
	return nil
}

func (s *mkSink) ActivateSenderKeyIndex(_ context.Context, keyIndex int, participantIdentity string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, mkCall{kind: "activate", identity: participantIdentity, index: keyIndex})
	return nil
}

func (s *mkSink) take() []mkCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.calls
	s.calls = nil
	return out
}

// mkReader serves a replaceable response and signals every read on reads.
type mkReader struct {
	mu    sync.Mutex
	value control.RTCMediaKeysResource
	err   error
	count atomic.Int32
	reads chan struct{}
}

func newMKReader(value control.RTCMediaKeysResource) *mkReader {
	return &mkReader{value: value, reads: make(chan struct{}, 64)}
}

func (r *mkReader) set(value control.RTCMediaKeysResource, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.value, r.err = value, err
}

func (r *mkReader) read(context.Context) (control.RTCMediaKeysResource, error) {
	r.count.Add(1)
	r.mu.Lock()
	value, err := r.value, r.err
	r.mu.Unlock()
	r.reads <- struct{}{}
	return value, err
}

// mkScheduler is the injected one-shot delay: it records each delay and fires only on request.
type mkScheduler struct {
	mu         sync.Mutex
	entries    []*mkTimer
	registered chan time.Duration
}

type mkTimer struct {
	delay   time.Duration
	f       func()
	stopped bool
	fired   bool
}

func newMKScheduler() *mkScheduler { return &mkScheduler{registered: make(chan time.Duration, 64)} }

func (s *mkScheduler) AfterFunc(d time.Duration, f func()) func() bool {
	entry := &mkTimer{delay: d, f: f}
	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.mu.Unlock()
	s.registered <- d
	return func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if entry.stopped || entry.fired {
			return false
		}
		entry.stopped = true
		return true
	}
}

func (s *mkScheduler) fire(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	var next *mkTimer
	for _, entry := range s.entries {
		if !entry.stopped && !entry.fired {
			next = entry
			break
		}
	}
	if next != nil {
		next.fired = true
	}
	s.mu.Unlock()
	if next == nil {
		t.Fatal("no pending one-shot delay to fire")
	}
	next.f()
}

func mkWait[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
	var zero T
	return zero
}

// mkSettle waits until no media-key read is in flight and the last flight's done channel has closed
// (which happens only after its installs, follow-up scheduling and failure report have completed).
func mkSettle(t *testing.T, ctrl *rtc.MediaKeyController) {
	t.Helper()
	for settled := 0; ; settled++ {
		done := rtc.MediaKeyFlightDone(ctrl)
		mkWait(t, done, "the read in flight to settle")
		if !rtc.MediaKeyReadInFlight(ctrl) && rtc.MediaKeyFlightDone(ctrl) == done {
			return
		}
		if settled > 2*rtc.E2EEMediaKeyMaxRetries {
			t.Fatal("media-key reads keep starting")
		}
	}
}

// mkExpectNone asserts that nothing is queued on ch. Call it once the controller has settled
// (mkSettle, a returned Refresh, or a call that must not start a read): reads, one-shot delays and
// failure reports all complete before the flight's done channel closes, so no wall-clock window is needed.
func mkExpectNone[T any](t *testing.T, ch <-chan T, what string) {
	t.Helper()
	select {
	case <-ch:
		t.Fatalf("unexpected %s", what)
	default:
	}
}

// mkAttachCtx signals once Refresh waits on it. Refresh joins (or starts) the single flight under the
// controller's lock and only then selects on ctx.Done(), so the signal proves the caller has joined.
type mkAttachCtx struct {
	context.Context
	once     sync.Once
	attached chan<- struct{}
}

func (c *mkAttachCtx) Done() <-chan struct{} {
	c.once.Do(func() { c.attached <- struct{}{} })
	return c.Context.Done()
}

func newMKController(t *testing.T, reader *mkReader, sink *mkSink, sched *mkScheduler, mutate func(*rtc.MediaKeyControllerConfig)) *rtc.MediaKeyController {
	t.Helper()
	cfg := rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Read:                 reader.read,
		Sink:                 sink,
		AfterFunc:            sched.AfterFunc,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	ctrl, err := rtc.NewMediaKeyController(cfg)
	if err != nil {
		t.Fatalf("NewMediaKeyController: %v", err)
	}
	t.Cleanup(ctrl.Dispose)
	return ctrl
}

func mkAssertCalls(t *testing.T, got []mkCall, want []mkCall) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("sink calls = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].kind != want[i].kind || got[i].identity != want[i].identity || got[i].index != want[i].index {
			t.Fatalf("sink call %d = %s(%s, %d), want %s(%s, %d)", i, got[i].kind, got[i].identity, got[i].index, want[i].kind, want[i].identity, want[i].index)
		}
		if want[i].material != nil && !bytes.Equal(got[i].material, want[i].material) {
			t.Fatalf("sink call %d installed unexpected material", i)
		}
		if want[i].kind == "install" && len(got[i].material) != 32 {
			t.Fatalf("sink call %d installed %d bytes, want 32", i, len(got[i].material))
		}
	}
}

func mkNotice(t *testing.T, fields map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal notice: %v", err)
	}
	return raw
}

func TestMediaKeyControllerGenerationInstallsReceiversThenSenderThenActivates(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := &mkSink{}
	sched := newMKScheduler()
	ctrl := newMKController(t, reader, sink, sched, nil)

	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkAssertCalls(t, sink.take(), []mkCall{
		{kind: "install", identity: mkRecvA, index: 0, material: mkMaterial(0x61)},
		{kind: "install", identity: mkRecvB, index: 5, material: mkMaterial(0x62)},
		{kind: "install", identity: mkSender, index: 2, material: mkMaterial(0x51)},
		{kind: "activate", identity: mkSender, index: 2},
	})
	sink.mu.Lock()
	for i, passed := range sink.passed {
		if !bytes.Equal(passed, make([]byte, len(passed))) {
			t.Fatalf("decoded key buffer %d was not zeroed after install", i)
		}
	}
	sink.mu.Unlock()
	if idx, ok := ctrl.ActiveSenderKeyIndex(); !ok || idx != 2 {
		t.Fatalf("ActiveSenderKeyIndex = %d, %v; want 2, true", idx, ok)
	}
	if got := reader.count.Load(); got != 1 {
		t.Fatalf("reads = %d, want 1", got)
	}
	// No polling: nothing is scheduled and nothing is read after a successful refresh.
	if rtc.MediaKeyReadInFlight(ctrl) {
		t.Fatal("a read is in flight after a successful refresh")
	}
	mkExpectNone(t, sched.registered, "one-shot delay after a successful refresh")
	if got := reader.count.Load(); got != 1 {
		t.Fatalf("reads after idle = %d, want 1", got)
	}
}

func TestMediaKeyControllerFailsClosedOnInvalidResponses(t *testing.T) {
	legacyEntries := []control.RTCMediaKeyEntry{{Epoch: 1, KeyIndex: 1, StartsAt: "1970-01-01T00:00:30Z", EndsAt: "1970-01-01T00:01:00Z", Key: mkEncoded(0x71)}}
	cases := map[string]func(*control.RTCMediaKeysResource){
		"generation entries with only keys": func(r *control.RTCMediaKeysResource) {
			r.Sender.CurrentKey, r.Sender.Keys = nil, legacyEntries
			for i := range r.Receivers {
				r.Receivers[i].CurrentKey, r.Receivers[i].Keys = nil, legacyEntries
			}
		},
		"generation receiver without any key": func(r *control.RTCMediaKeysResource) { r.Receivers[1].CurrentKey = nil },
		"generation sender without any key":   func(r *control.RTCMediaKeysResource) { r.Sender.CurrentKey = nil },
		"key_index is not generation % 16":    func(r *control.RTCMediaKeysResource) { r.Receivers[1].CurrentKey.KeyIndex = 4 },
		"unknown key_model": func(r *control.RTCMediaKeysResource) {
			model := "epoch"
			r.KeyModel = &model
		},
		"duplicate receiver": func(r *control.RTCMediaKeysResource) { r.Receivers[1].PublisherIdentity = mkRecvA },
		"sender collides with receiver": func(r *control.RTCMediaKeysResource) {
			r.Sender.PublisherIdentity = mkRecvB
		},
		"other connection":       func(r *control.RTCMediaKeysResource) { r.ConnectionID = "conn_other" },
		"other generation":       func(r *control.RTCMediaKeysResource) { r.ConnectionGeneration = mkGeneration + 1 },
		"not e2ee":               func(r *control.RTCMediaKeysResource) { r.MediaEncryption = "none" },
		"issued_at not RFC 3339": func(r *control.RTCMediaKeysResource) { r.IssuedAt = "yesterday" },
		"receivers missing":      func(r *control.RTCMediaKeysResource) { r.Receivers = nil },
		"key not 32 bytes": func(r *control.RTCMediaKeysResource) {
			r.Receivers[0].CurrentKey.Key = base64.StdEncoding.EncodeToString(mkMaterial(1)[:31])
		},
		"key not standard base64": func(r *control.RTCMediaKeysResource) { r.Receivers[0].CurrentKey.Key = strings.Repeat("-", 43) + "=" },
		"identity not 32 hex":     func(r *control.RTCMediaKeysResource) { r.Receivers[0].PublisherIdentity = strings.Repeat("B", 32) },
		"negative generation":     func(r *control.RTCMediaKeysResource) { r.Receivers[0].CurrentKey.KeyGeneration = -16 },
		"generation above 2^53-1": func(r *control.RTCMediaKeysResource) { r.Receivers[0].CurrentKey.KeyGeneration = 1 << 53 },
		"more than 64 receivers": func(r *control.RTCMediaKeysResource) {
			// 63 distinct extra identities: 65 receivers, so only the bound (not a duplicate) refuses it.
			for i := 0; i < 63; i++ {
				r.Receivers = append(r.Receivers, control.RTCMediaKeyReceiver{PublisherIdentity: fmt.Sprintf("d%031x", i), CurrentKey: mkCurrent(0, 0x70)})
			}
		},
		"legacy window over 60 s": func(r *control.RTCMediaKeysResource) {
			expires := "2026-12-14T08:01:06Z"
			r.KeyModel, r.ExpiresAt = nil, &expires
		},
		"legacy without expires_at": func(r *control.RTCMediaKeysResource) { r.KeyModel = nil },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			resource := mkStandardResource(5)
			mutate(&resource)
			reader := newMKReader(resource)
			sink := &mkSink{}
			var failedCalls atomic.Int32
			ctrl := newMKController(t, reader, sink, newMKScheduler(), func(cfg *rtc.MediaKeyControllerConfig) {
				cfg.Failed = func(*onesay.APIError) { failedCalls.Add(1) }
			})
			err := ctrl.Refresh(context.Background())
			var apiErr *onesay.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("Refresh error = %v, want *onesay.APIError", err)
			}
			if apiErr.Type != "sdk.rtc_encryption" || apiErr.Code != control.ErrorCodeResourceStateInvalid || apiErr.Retryable {
				t.Fatalf("unexpected error %+v", apiErr)
			}
			if strings.Contains(apiErr.Error(), mkEncoded(0x61)) || strings.Contains(apiErr.Error(), mkEncoded(0x62)) {
				t.Fatal("error text must never contain key material")
			}
			if calls := sink.take(); len(calls) != 0 {
				t.Fatalf("fail-closed response installed keys: %+v", calls)
			}
			if failedCalls.Load() != 0 {
				t.Fatal("Refresh errors are returned to the caller, not reported through Failed")
			}
		})
	}
}

func TestMediaKeyControllerAcceptsExactly64Receivers(t *testing.T) {
	resource := mkStandardResource(5)
	extra := rtc.E2EEMediaKeyMaxReceivers - len(resource.Receivers)
	for i := 0; i < extra; i++ {
		resource.Receivers = append(resource.Receivers, control.RTCMediaKeyReceiver{PublisherIdentity: fmt.Sprintf("d%031x", i), CurrentKey: mkCurrent(0, 0x70)})
	}
	sink := &mkSink{}
	ctrl := newMKController(t, newMKReader(resource), sink, newMKScheduler(), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh with %d receivers: %v", len(resource.Receivers), err)
	}
	if calls := sink.take(); len(calls) != rtc.E2EEMediaKeyMaxReceivers+2 {
		t.Fatalf("installed %d keys, want %d receivers, the sender and its activation", len(calls), rtc.E2EEMediaKeyMaxReceivers+2)
	}
}

func TestMediaKeyControllerIdempotentRefreshAndReceiverBump(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := &mkSink{}
	ctrl := newMKController(t, reader, sink, newMKScheduler(), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	sink.take()

	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("second Refresh: %v", err)
	}
	if calls := sink.take(); len(calls) != 0 {
		t.Fatalf("same generations must install nothing, got %+v", calls)
	}

	reader.set(mkStandardResource(6), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("third Refresh: %v", err)
	}
	mkAssertCalls(t, sink.take(), []mkCall{
		{kind: "install", identity: mkRecvB, index: 6, material: mkMaterial(0x62)},
		{kind: "install", identity: mkSender, index: 2, material: mkMaterial(0x51)},
		{kind: "activate", identity: mkSender, index: 2},
	})
}

func TestMediaKeyControllerRotationNotices(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := &mkSink{}
	ctrl := newMKController(t, reader, sink, newMKScheduler(), func(cfg *rtc.MediaKeyControllerConfig) {
		// A publishing connection never needs its own identity.
		cfg.LocalIdentity = func() string {
			t.Error("LocalIdentity must not be called on a publishing connection")
			return ""
		}
	})
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkWait(t, reader.reads, "join read")
	sink.take()
	reader.set(mkStandardResource(6), nil)

	valid := func() map[string]any {
		return map[string]any{"v": 1, "room_id": mkRoomID, "publisher_identity": mkRecvB, "key_generation": 6, "reason": "member_revoked"}
	}
	with := func(key string, value any) []byte {
		fields := valid()
		fields[key] = value
		return mkNotice(t, fields)
	}
	without := func(key string) []byte {
		fields := valid()
		delete(fields, key)
		return mkNotice(t, fields)
	}
	validBytes := mkNotice(t, valid())
	ignored := map[string][]byte{
		"stale generation":     with("key_generation", 5),
		"older generation":     with("key_generation", 4),
		"wrong room":           with("room_id", "room_other"),
		"bad JSON":             []byte("{not-json"),
		"extra key":            with("extra", true),
		"missing key":          without("reason"),
		"bool generation":      with("key_generation", true),
		"float generation":     []byte(strings.Replace(string(validBytes), `"key_generation":6`, `"key_generation":6.0`, 1)),
		"exponent generation":  []byte(strings.Replace(string(validBytes), `"key_generation":6`, `"key_generation":6e0`, 1)),
		"string generation":    with("key_generation", "6"),
		"negative generation":  with("key_generation", -1),
		"unsafe generation":    with("key_generation", json.Number("9007199254740992")),
		"version 2":            with("v", 2),
		"string version":       with("v", "1"),
		"bad reason":           with("reason", "rotated"),
		"uppercase identity":   with("publisher_identity", strings.ToUpper(mkRecvB)),
		"nested value":         with("reason", map[string]any{"a": 1}),
		"duplicate key":        []byte(strings.Replace(string(validBytes), `{`, `{"v":1,`, 1)),
		"trailing content":     append(append([]byte(nil), validBytes...), []byte(" x")...),
		"second object":        append(append([]byte(nil), validBytes...), []byte("{}")...),
		"array root":           []byte("[" + string(validBytes) + "]"),
		"empty payload":        {},
		"oversized payload":    append(append([]byte(nil), validBytes...), bytes.Repeat([]byte(" "), 513)...),
		"invalid UTF-8":        []byte(strings.Replace(string(validBytes), "member_revoked", "member_revoked\xff", 1)),
		"known receiver gen 0": mkNotice(t, map[string]any{"v": 1, "room_id": mkRoomID, "publisher_identity": mkRecvA, "key_generation": 0, "reason": "publisher_joined"}),
	}
	for _, payload := range ignored {
		ctrl.OnRotationNotice(payload)
	}
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "read for an ignored rotation notice")
	if got := reader.count.Load(); got != 1 {
		t.Fatalf("ignored notices caused %d reads", got-1)
	}

	ctrl.OnRotationNotice(validBytes)
	mkWait(t, reader.reads, "notice read")
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "second read for one notice")
	if got := reader.count.Load(); got != 2 {
		t.Fatalf("reads = %d, want 2", got)
	}
	mkAssertCalls(t, sink.take(), []mkCall{
		{kind: "install", identity: mkRecvB, index: 6, material: mkMaterial(0x62)},
		{kind: "install", identity: mkSender, index: 2, material: mkMaterial(0x51)},
		{kind: "activate", identity: mkSender, index: 2},
	})

	// The same notice again is satisfied by the installed generation.
	ctrl.OnRotationNotice(validBytes)
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "read for a satisfied notice")
}

func TestMediaKeyControllerIgnoresLocalNoticeOnSubscribeOnlyConnection(t *testing.T) {
	reader := newMKReader(mkGenerationResource(nil, control.RTCMediaKeyReceiver{PublisherIdentity: mkRecvA, CurrentKey: mkCurrent(0, 0x61)}))
	sink := &mkSink{}
	ctrl := newMKController(t, reader, sink, newMKScheduler(), func(cfg *rtc.MediaKeyControllerConfig) {
		cfg.LocalIdentity = func() string { return mkSender }
	})
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkWait(t, reader.reads, "join read")
	mkAssertCalls(t, sink.take(), []mkCall{{kind: "install", identity: mkRecvA, index: 0, material: mkMaterial(0x61)}})
	if _, ok := ctrl.ActiveSenderKeyIndex(); ok {
		t.Fatal("subscribe-only connection must not activate a sender index")
	}
	ctrl.OnRotationNotice(mkNotice(t, map[string]any{"v": 1, "room_id": mkRoomID, "publisher_identity": mkSender, "key_generation": 1, "reason": "permission_downgraded"}))
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "read for the local publisher on a subscribe-only connection")
}

func TestMediaKeyControllerLegacyEpochResource(t *testing.T) {
	issued, err := time.Parse(time.RFC3339, mkIssuedAt)
	if err != nil {
		t.Fatal(err)
	}
	current := issued.UnixMilli() / 30_000
	epochs := func(fill byte) []control.RTCMediaKeyEntry {
		out := make([]control.RTCMediaKeyEntry, 0, 2)
		for i := int64(0); i < 2; i++ {
			epoch := current + i
			starts := time.UnixMilli(epoch * 30_000).UTC()
			out = append(out, control.RTCMediaKeyEntry{
				Epoch:    epoch,
				KeyIndex: int(epoch % 16),
				StartsAt: starts.Format(time.RFC3339),
				EndsAt:   starts.Add(30 * time.Second).Format(time.RFC3339),
				Key:      mkEncoded(fill + byte(i)),
			})
		}
		return out
	}
	expires := issued.Add(60 * time.Second).Format(time.RFC3339)
	resource := control.RTCMediaKeysResource{
		ConnectionID:         mkConnID,
		ConnectionGeneration: mkGeneration,
		MediaEncryption:      "e2ee",
		RootVersion:          "v1",
		IssuedAt:             mkIssuedAt,
		ExpiresAt:            &expires,
		Sender:               &control.RTCMediaKeySender{PublisherIdentity: mkSender, Keys: epochs(0x51)},
		Receivers:            []control.RTCMediaKeyReceiver{{PublisherIdentity: mkRecvA, Keys: epochs(0x61)}},
	}
	reader := newMKReader(resource)
	sink := &mkSink{}
	ctrl := newMKController(t, reader, sink, newMKScheduler(), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	cur := int(current % 16)
	next := int((current + 1) % 16)
	mkAssertCalls(t, sink.take(), []mkCall{
		{kind: "install", identity: mkRecvA, index: cur, material: mkMaterial(0x61)},
		{kind: "install", identity: mkRecvA, index: next, material: mkMaterial(0x62)},
		{kind: "install", identity: mkSender, index: next, material: mkMaterial(0x52)},
		{kind: "install", identity: mkSender, index: cur, material: mkMaterial(0x51)},
		{kind: "activate", identity: mkSender, index: cur},
	})

	// A legacy entry whose starts_at is not epoch * 30 s fails closed.
	bad := resource
	badKeys := epochs(0x61)
	badKeys[0].StartsAt = issued.Format(time.RFC3339)
	bad.Receivers = []control.RTCMediaKeyReceiver{{PublisherIdentity: mkRecvA, Keys: badKeys}}
	reader.set(bad, nil)
	if err := ctrl.Refresh(context.Background()); err == nil {
		t.Fatal("misaligned legacy epoch must fail closed")
	}
	if calls := sink.take(); len(calls) != 0 {
		t.Fatalf("misaligned legacy epoch installed keys: %+v", calls)
	}
}

func TestMediaKeyControllerRetryableFailureBacksOffThenReportsOnce(t *testing.T) {
	reader := newMKReader(control.RTCMediaKeysResource{})
	reader.set(control.RTCMediaKeysResource{}, &onesay.APIError{Code: control.ErrorCodeRateLimited, Type: "sdk.http_rate_limited", Message: "rate limited", Retryable: true})
	sink := &mkSink{}
	sched := newMKScheduler()
	failed := make(chan *onesay.APIError, 4)
	ctrl := newMKController(t, reader, sink, sched, func(cfg *rtc.MediaKeyControllerConfig) {
		cfg.Failed = func(err *onesay.APIError) { failed <- err }
	})

	ctrl.OnReconnected()
	var delays []time.Duration
	for attempt := 0; attempt < 5; attempt++ {
		mkWait(t, reader.reads, "retry read")
		delays = append(delays, mkWait(t, sched.registered, "backoff delay"))
		sched.fire(t)
	}
	mkWait(t, reader.reads, "last read")
	got := mkWait(t, failed, "failure report")
	mkSettle(t, ctrl)
	if got.Code != control.ErrorCodeRateLimited {
		t.Fatalf("Failed got %+v, want the read error", got)
	}
	want := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	if len(delays) != len(want) {
		t.Fatalf("delays = %v, want %v", delays, want)
	}
	for i := range want {
		if delays[i] != want[i] {
			t.Fatalf("delays = %v, want %v", delays, want)
		}
	}
	mkExpectNone(t, sched.registered, "delay after backoff exhaustion")
	mkExpectNone(t, failed, "second failure report")
	if got := reader.count.Load(); got != 6 {
		t.Fatalf("reads = %d, want 6", got)
	}
	if backoff := rtc.E2EEMediaKeyBackoff(); len(backoff) != 6 || backoff[5] != 30*time.Second {
		t.Fatalf("E2EEMediaKeyBackoff = %v", backoff)
	}
}

func TestMediaKeyControllerNonRetryableFailureReportsOnceWithoutRetry(t *testing.T) {
	reader := newMKReader(control.RTCMediaKeysResource{})
	reader.set(control.RTCMediaKeysResource{}, &onesay.APIError{Code: control.ErrorCodeTokenInvalid, Type: "api_error", Message: "denied", Retryable: false})
	sched := newMKScheduler()
	failed := make(chan *onesay.APIError, 4)
	ctrl := newMKController(t, reader, &mkSink{}, sched, func(cfg *rtc.MediaKeyControllerConfig) {
		cfg.Failed = func(err *onesay.APIError) { failed <- err }
	})
	ctrl.OnReconnected()
	mkWait(t, reader.reads, "read")
	if got := mkWait(t, failed, "failure report"); got.Code != control.ErrorCodeTokenInvalid {
		t.Fatalf("Failed got %+v", got)
	}
	mkSettle(t, ctrl)
	mkExpectNone(t, sched.registered, "retry after a non-retryable failure")
	mkExpectNone(t, reader.reads, "second read after a non-retryable failure")
}

func TestMediaKeyControllerSelfHealIsBounded(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := &mkSink{}
	sched := newMKScheduler()
	ctrl := newMKController(t, reader, sink, sched, nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkWait(t, reader.reads, "join read")
	sink.take()

	// Known peers and invalid identities never read.
	ctrl.OnTrackSubscribed(mkRecvA)
	ctrl.OnTrackSubscribed("not-an-identity")
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "read for a known peer")

	// An unknown publisher reads at once; later encryption errors without progress back off. Each
	// read settles before the next error, so the error schedules a delay instead of joining the read.
	ctrl.OnTrackSubscribed(strings.Repeat("e", 32))
	mkWait(t, reader.reads, "self-heal read")
	mkSettle(t, ctrl)
	var delays []time.Duration
	for i := 0; i < 4; i++ {
		ctrl.OnEncryptionError(mkRecvB)
		delays = append(delays, mkWait(t, sched.registered, "self-heal delay"))
		sched.fire(t)
		mkWait(t, reader.reads, "self-heal retry read")
		mkSettle(t, ctrl)
	}
	want := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	for i := range want {
		if delays[i] != want[i] {
			t.Fatalf("self-heal delays = %v, want %v", delays, want)
		}
	}
	// Five reads without progress: further encryption errors do nothing.
	ctrl.OnEncryptionError("")
	mkSettle(t, ctrl)
	mkExpectNone(t, sched.registered, "self-heal delay after the bound")
	mkExpectNone(t, reader.reads, "self-heal read after the bound")
	if calls := sink.take(); len(calls) != 0 {
		t.Fatalf("self-heal without new keys must install nothing, got %+v", calls)
	}

	// A reconnect resets the bound.
	ctrl.OnReconnected()
	mkWait(t, reader.reads, "reconnect read")
}

func TestMediaKeyControllerSingleFlightAndDispose(t *testing.T) {
	release := make(chan struct{})
	var count atomic.Int32
	entered := make(chan struct{}, 8)
	sink := &mkSink{}
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Sink:                 sink,
		AfterFunc:            newMKScheduler().AfterFunc,
		Read: func(ctx context.Context) (control.RTCMediaKeysResource, error) {
			count.Add(1)
			entered <- struct{}{}
			select {
			case <-release:
				return mkStandardResource(5), nil
			case <-ctx.Done():
				return control.RTCMediaKeysResource{}, ctx.Err()
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	attached := make(chan struct{}, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- ctrl.Refresh(&mkAttachCtx{Context: context.Background(), attached: attached})
		}()
	}
	// Every caller has joined the one read, which stays blocked until release.
	for i := 0; i < 5; i++ {
		mkWait(t, attached, "a Refresh caller to join the read")
	}
	mkWait(t, entered, "shared read")
	mkExpectNone(t, entered, "second read while the shared read is in flight")
	ctrl.OnReconnected()
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Refresh: %v", err)
		}
	}
	// The reconnect during the shared read leaves one trailing read.
	mkWait(t, entered, "trailing read")
	mkSettle(t, ctrl)
	mkExpectNone(t, entered, "third read")
	if got := count.Load(); got != 2 {
		t.Fatalf("reads = %d, want 2", got)
	}

	ctrl.Dispose()
	if err := ctrl.Refresh(context.Background()); err == nil {
		t.Fatal("Refresh after Dispose must fail")
	}
	ctrl.OnReconnected()
	ctrl.OnEncryptionError("")
	if rtc.MediaKeyReadInFlight(ctrl) {
		t.Fatal("a read started after Dispose")
	}
	mkExpectNone(t, entered, "read after Dispose")
	if _, ok := ctrl.ActiveSenderKeyIndex(); ok {
		t.Fatal("Dispose clears the active sender index")
	}
}

func TestMediaKeyControllerRefreshContextBoundsOnlyTheWait(t *testing.T) {
	release := make(chan struct{})
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Sink:                 &mkSink{},
		Read: func(ctx context.Context) (control.RTCMediaKeysResource, error) {
			select {
			case <-release:
				return mkStandardResource(5), nil
			case <-ctx.Done():
				return control.RTCMediaKeysResource{}, ctx.Err()
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = ctrl.Refresh(ctx)
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.request_cancelled" {
		t.Fatalf("Refresh with a cancelled ctx = %v", err)
	}
	close(release)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
}

func TestMediaKeyControllerReadsThroughControlClient(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/rtc/connections/"+mkConnID+"/media-keys" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": mkStandardResource(5)})
	}))
	defer srv.Close()
	client, err := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(srv.Client()),
		onesay.WithBearerToken("short_lived_user_token"),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	sink := &mkSink{}
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Control:              client,
		Sink:                 sink,
	})
	if err != nil {
		t.Fatalf("NewMediaKeyController: %v", err)
	}
	defer ctrl.Dispose()
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if hits.Load() != 1 || len(sink.take()) != 4 {
		t.Fatal("Control-backed read must install the generation keys once")
	}

	if _, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{ConnectionID: mkConnID, RoomID: mkRoomID, Sink: sink}); err == nil {
		t.Fatal("a controller without Control or Read must be refused")
	}
	if _, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{ConnectionID: mkConnID, RoomID: mkRoomID, Control: client}); err == nil {
		t.Fatal("a controller without a sink must be refused")
	}
}

func TestIsServerMediaKeyRotationNotice(t *testing.T) {
	payload := []byte(`{"v":1}`)
	if !rtc.IsServerMediaKeyRotationNotice("", true, rtc.E2EEMediaKeyRotationTopic, payload) {
		t.Fatal("server-origin reliable notice must pass")
	}
	if !rtc.IsServerMediaKeyRotationNotice("", true, "onesay.e2ee.rotate", bytes.Repeat([]byte{' '}, 512)) {
		t.Fatal("a 512-byte payload must pass")
	}
	rejected := map[string]bool{
		"participant present": rtc.IsServerMediaKeyRotationNotice(mkRecvA, true, rtc.E2EEMediaKeyRotationTopic, payload),
		"lossy":               rtc.IsServerMediaKeyRotationNotice("", false, rtc.E2EEMediaKeyRotationTopic, payload),
		"other topic":         rtc.IsServerMediaKeyRotationNotice("", true, "chat", payload),
		"no topic":            rtc.IsServerMediaKeyRotationNotice("", true, "", payload),
		"empty payload":       rtc.IsServerMediaKeyRotationNotice("", true, rtc.E2EEMediaKeyRotationTopic, nil),
		"513 bytes":           rtc.IsServerMediaKeyRotationNotice("", true, rtc.E2EEMediaKeyRotationTopic, bytes.Repeat([]byte{' '}, 513)),
	}
	for name, accepted := range rejected {
		if accepted {
			t.Fatalf("%s must be rejected", name)
		}
	}
	if rtc.E2EEKeyringSize != 16 || rtc.E2EEMediaKeyMaxRetries != 5 || rtc.E2EEMediaKeyMaxReceivers != 64 || rtc.E2EEMediaKeyMaxNoticeBytes != 512 {
		t.Fatal("unexpected media key constants")
	}
}

type mkFlakyActivateSink struct {
	mkSink
	mu         sync.Mutex
	failCount  int
	activateFn func() error
}

func (s *mkFlakyActivateSink) ActivateSenderKeyIndex(ctx context.Context, keyIndex int, participantIdentity string) error {
	_ = s.mkSink.ActivateSenderKeyIndex(ctx, keyIndex, participantIdentity)
	s.mu.Lock()
	shouldFail := s.failCount > 0
	if shouldFail {
		s.failCount--
	}
	fn := s.activateFn
	s.mu.Unlock()
	if shouldFail && fn != nil {
		return fn()
	}
	return nil
}

func TestMediaKeyControllerRetriesSenderInstallAfterActivationFailure(t *testing.T) {
	res := mkGenerationResource(
		&control.RTCMediaKeySender{PublisherIdentity: mkSender, CurrentKey: mkCurrent(2, 0x22)},
		control.RTCMediaKeyReceiver{PublisherIdentity: mkRecvA, CurrentKey: mkCurrent(0, 0x0A)},
	)
	reader := newMKReader(res)
	sink := &mkFlakyActivateSink{
		failCount: 1,
		activateFn: func() error {
			return errors.New("upstream cryptor refused")
		},
	}
	sched := newMKScheduler()
	failures := make(chan *onesay.APIError, 4)
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Read:                 reader.read,
		Sink:                 sink,
		AfterFunc:            sched.AfterFunc,
		Failed:               func(err *onesay.APIError) { failures <- err },
	})
	if err != nil {
		t.Fatalf("NewMediaKeyController: %v", err)
	}
	defer ctrl.Dispose()

	// Join-time activation failure maps to non-retryable sdk.rtc_encryption and leaves sender unrecorded.
	err = ctrl.Refresh(context.Background())
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.rtc_encryption" || apiErr.Retryable {
		t.Fatalf("expected non-retryable sdk.rtc_encryption error, got %v", err)
	}
	if _, ok := ctrl.ActiveSenderKeyIndex(); ok {
		t.Fatal("active sender key index must stay unset after failed activation")
	}
	calls := sink.take()
	if len(calls) != 3 || calls[0].kind != "install" || calls[1].kind != "install" || calls[2].kind != "activate" {
		t.Fatalf("unexpected first refresh calls: %+v", calls)
	}

	// Next Refresh: receiver stays recorded, sender is installed and activated again.
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("second Refresh failed: %v", err)
	}
	mkWait(t, reader.reads, "first join read")
	mkWait(t, reader.reads, "second join read")
	calls = sink.take()
	if len(calls) != 2 || calls[0].kind != "install" || calls[0].identity != mkSender || calls[1].kind != "activate" || calls[1].index != 2 {
		t.Fatalf("expected sender re-install and re-activate, got %+v", calls)
	}
	if idx, ok := ctrl.ActiveSenderKeyIndex(); !ok || idx != 2 {
		t.Fatalf("expected active sender index 2, got %d (%v)", idx, ok)
	}

	// Background refresh with a retryable activation error backs off and retries sender install+activate.
	sink.mu.Lock()
	sink.failCount = 1
	sink.activateFn = func() error {
		return &onesay.APIError{
			Code:      control.ErrorCodeServiceUnavailable,
			RawCode:   string(control.ErrorCodeServiceUnavailable),
			Type:      "sdk.rtc_encryption",
			Message:   "temporary activation failure",
			Retryable: true,
		}
	}
	sink.mu.Unlock()
	reader.set(mkGenerationResource(
		&control.RTCMediaKeySender{PublisherIdentity: mkSender, CurrentKey: mkCurrent(3, 0x33)},
		control.RTCMediaKeyReceiver{PublisherIdentity: mkRecvA, CurrentKey: mkCurrent(0, 0x0A)},
	), nil)
	ctrl.OnRotationNotice(mkNotice(t, map[string]any{
		"v":                  1,
		"room_id":            mkRoomID,
		"publisher_identity": mkSender,
		"key_generation":     3,
		"reason":             "member_revoked",
	}))
	mkWait(t, reader.reads, "background rotation read")
	mkSettle(t, ctrl)
	mkExpectNone(t, failures, "retryable activation failure must back off before reporting")
	if idx, ok := ctrl.ActiveSenderKeyIndex(); !ok || idx != 2 {
		t.Fatalf("active index must remain 2 until activation succeeds, got %d (%v)", idx, ok)
	}
	_ = sink.take()

	sched.fire(t)
	mkWait(t, reader.reads, "retried rotation read")
	mkSettle(t, ctrl)
	calls = sink.take()
	if len(calls) != 2 || calls[0].kind != "install" || calls[0].identity != mkSender || calls[0].index != 3 || calls[1].kind != "activate" || calls[1].index != 3 {
		t.Fatalf("expected retried sender install+activate at slot 3, got %+v", calls)
	}
	if idx, ok := ctrl.ActiveSenderKeyIndex(); !ok || idx != 3 {
		t.Fatalf("expected active sender index 3 after retry, got %d (%v)", idx, ok)
	}
	mkExpectNone(t, failures, "recovered activation must not report failure")
}
