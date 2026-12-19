package rtc

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
)

// Selected-mode media keys.
//
// Keys are read once at join and read again only on a server-origin reliable rotation notice
// (topic "onesay.e2ee.rotate", no sender participant), on Room reconnect, or for bounded self-healing
// (an encryption error, or a subscribed track from a publisher without an installed key). There is
// no periodic request, no client-clock expiry decision, and no scheduled key activation. Receiver keys
// are always installed before the local sender key, and the sender's active key index is set last.
const (
	// E2EEMediaKeyByteLength is the size of one issued raw media key.
	E2EEMediaKeyByteLength = 32
	// E2EEKeyringSize is the LiveKit key ring size (key_index = key_generation % 16).
	E2EEKeyringSize = 16
	// E2EEMediaKeyRotationTopic is the reserved LiveKit data topic of server rotation notices.
	E2EEMediaKeyRotationTopic = "onesay.e2ee.rotate"
	// E2EEMediaKeyMaxRetries bounds retries and self-heal reads without progress.
	E2EEMediaKeyMaxRetries = 5
	// E2EEMediaKeyMaxReceivers bounds the receivers accepted in one media-key response.
	E2EEMediaKeyMaxReceivers = 64
	// E2EEMediaKeyMaxNoticeBytes bounds the payload of one rotation notice.
	E2EEMediaKeyMaxNoticeBytes = 512

	mediaKeyModelGeneration = "generation"
	mediaKeyLegacyEpochMs   = 30_000
	mediaKeyMaxSafeInteger  = 1<<53 - 1
)

var mediaKeyBackoff = [...]time.Duration{
	1 * time.Second,
	2 * time.Second,
	4 * time.Second,
	8 * time.Second,
	16 * time.Second,
	30 * time.Second,
}

// E2EEMediaKeyBackoff returns a copy of the one-shot retry delays (1, 2, 4, 8, 16 and 30 seconds).
func E2EEMediaKeyBackoff() []time.Duration {
	out := make([]time.Duration, len(mediaKeyBackoff))
	copy(out, mediaKeyBackoff[:])
	return out
}

// defaultMediaKeyAfterFunc is the platform one-shot delay used for retry backoff.
func defaultMediaKeyAfterFunc(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, f).Stop
}

// DeriveHKDFSHA256 derives length bytes of key material using RFC 5869 HKDF-SHA256
// with zero external dependencies (Go stdlib crypto/hmac + crypto/sha256).
func DeriveHKDFSHA256(ikm, salt, info []byte, length int) ([]byte, error) {
	if len(ikm) == 0 {
		return nil, onesay.NewInvalidInputError("HKDF input keying material must not be empty")
	}
	const hashLen = sha256.Size
	if length <= 0 || length > 255*hashLen {
		return nil, onesay.NewInvalidInputError("HKDF output length out of range")
	}
	effectiveSalt := salt
	if len(effectiveSalt) == 0 {
		effectiveSalt = make([]byte, hashLen)
	}

	// HKDF-Extract: PRK = HMAC-SHA256(salt, IKM)
	extractMAC := hmac.New(sha256.New, effectiveSalt)
	extractMAC.Write(ikm)
	prk := extractMAC.Sum(nil)
	defer clear(prk)

	// HKDF-Expand: T(i) = HMAC-SHA256(PRK, T(i-1) || info || byte(i))
	out := make([]byte, 0, length)
	var prev []byte
	blocks := (length + hashLen - 1) / hashLen
	for counter := 1; counter <= blocks; counter++ {
		expandMAC := hmac.New(sha256.New, prk)
		expandMAC.Write(prev)
		expandMAC.Write(info)
		expandMAC.Write([]byte{byte(counter)})
		prev = expandMAC.Sum(nil)
		out = append(out, prev...)
	}
	clear(prev)
	return out[:length], nil
}

// MediaKeySink installs issued 32-byte media keys into LiveKit's key provider and sets the
// local sender's active key index.
//
// MediaKeyController zeroes keyData as soon as InstallMediaKey returns; an implementation that
// keeps key bytes must copy (or derive from) them during the call.
type MediaKeySink interface {
	InstallMediaKey(ctx context.Context, keyData []byte, participantIdentity string, keyIndex int) error
	ActivateSenderKeyIndex(ctx context.Context, keyIndex int, participantIdentity string) error
}

// MediaKeyControllerConfig configures a MediaKeyController for one selected-mode E2EE connection.
type MediaKeyControllerConfig struct {
	ConnectionID         string
	RoomID               string
	ConnectionGeneration int64
	// Control performs the getRTCMediaKeys read when Read is nil.
	Control ControlAPI
	// Read performs exactly one getRTCMediaKeys request and returns its resource.
	Read func(ctx context.Context) (control.RTCMediaKeysResource, error)
	Sink MediaKeySink
	// LocalIdentity optionally returns this connection's LiveKit participant identity, or "" while it is
	// unknown. It is used only to ignore notices about the local publisher on subscribe-only
	// connections, is never called with the controller's lock held, and must not block.
	LocalIdentity func() string
	// Failed is called once per failure episode (a non-retryable error or exhausted backoff).
	// Installed keys stay installed and the Room is never disconnected.
	Failed func(err *onesay.APIError)
	// AfterFunc runs f once after d on another goroutine and returns a function that cancels it,
	// like time.AfterFunc(d, f).Stop. It must never call f synchronously. Defaults to time.AfterFunc.
	AfterFunc func(d time.Duration, f func()) (stop func() bool)
}

type mediaKeyTrigger int

const (
	mediaKeyTriggerRefresh mediaKeyTrigger = iota
	mediaKeyTriggerNotice
	mediaKeyTriggerReconnected
	mediaKeyTriggerSelfHeal
	mediaKeyTriggerRetry
)

type mediaKeyFlight struct {
	done       chan struct{}
	background bool
	trigger    mediaKeyTrigger
	progressed bool
	err        error
}

type plannedMediaKey struct {
	identity      string
	generation    bool
	keyGeneration int64
	epoch         int64
	keyIndex      int
	material      []byte
}

// MediaKeyController installs selected-mode E2EE media keys into LiveKit through a MediaKeySink.
//
// Call Refresh once before connecting to LiveKit (a failure fails the join closed), then feed it the
// LiveKit Room events: OnRotationNotice for server-origin data on E2EEMediaKeyRotationTopic,
// OnEncryptionError, OnTrackSubscribed, OnReconnected, and Dispose when the Room disconnects.
// It never reads the media keys on a timer.
type MediaKeyController struct {
	connectionID  string
	roomID        string
	generation    int64
	read          func(ctx context.Context) (control.RTCMediaKeysResource, error)
	sink          MediaKeySink
	localIdentity func() string
	failed        func(err *onesay.APIError)
	afterFunc     func(d time.Duration, f func()) (stop func() bool)
	lifeCtx       context.Context
	lifeCancel    context.CancelFunc

	mu                   sync.Mutex
	installedGenerations map[string]int64
	installedEpochs      map[string]map[int64]struct{}
	knownPeers           map[string]struct{}
	pendingTargets       map[string]int64
	pendingGeneral       bool
	inflight             *mediaKeyFlight
	lastFlight           *mediaKeyFlight
	observedResponse     bool
	hasLocalSender       bool
	disposed             bool
	reported             bool
	consecutiveFailures  int
	noProgressRetries    int
	retryStop            func() bool
	retrySeq             uint64
	activeSenderKeyIndex int
	hasActiveSenderIndex bool
}

// NewMediaKeyController constructs a MediaKeyController. It performs no request until Refresh.
func NewMediaKeyController(cfg MediaKeyControllerConfig) (*MediaKeyController, error) {
	if cfg.ConnectionID == "" {
		return nil, onesay.NewInvalidInputError("connectionID must not be empty")
	}
	if cfg.RoomID == "" {
		return nil, onesay.NewInvalidInputError("roomID must not be empty")
	}
	if cfg.Sink == nil {
		return nil, onesay.NewInvalidInputError("E2EE media key sink must not be nil")
	}
	readFn := cfg.Read
	if readFn == nil {
		if cfg.Control == nil {
			return nil, onesay.NewInvalidInputError("either Control or Read must be provided")
		}
		ctrl := cfg.Control
		connID := cfg.ConnectionID
		readFn = func(ctx context.Context) (control.RTCMediaKeysResource, error) {
			resp, err := ctrl.GetRTCMediaKeys(ctx, connID)
			if err != nil {
				return control.RTCMediaKeysResource{}, err
			}
			return resp.Data, nil
		}
	}
	after := cfg.AfterFunc
	if after == nil {
		after = defaultMediaKeyAfterFunc
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &MediaKeyController{
		connectionID:         cfg.ConnectionID,
		roomID:               cfg.RoomID,
		generation:           cfg.ConnectionGeneration,
		read:                 readFn,
		sink:                 cfg.Sink,
		localIdentity:        cfg.LocalIdentity,
		failed:               cfg.Failed,
		afterFunc:            after,
		lifeCtx:              lifeCtx,
		lifeCancel:           lifeCancel,
		installedGenerations: make(map[string]int64),
		installedEpochs:      make(map[string]map[int64]struct{}),
		knownPeers:           make(map[string]struct{}),
		pendingTargets:       make(map[string]int64),
	}, nil
}

// Refresh reads the media keys once (sharing a read already in flight) and installs every new key.
// It returns the read or validation error; call it before the LiveKit connect and fail the join on
// error. ctx bounds only the wait: the shared read runs until it finishes or Dispose is called.
func (c *MediaKeyController) Refresh(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	if c.disposed {
		c.mu.Unlock()
		return mediaKeyError("RTC media keys are closed.")
	}
	f := c.inflight
	if f == nil {
		f = c.startFlightLocked(false, mediaKeyTriggerRefresh)
	}
	c.mu.Unlock()
	select {
	case <-f.done:
		return f.err
	case <-ctx.Done():
		return onesay.NewCancelledError(ctx.Err())
	}
}

// OnRotationNotice handles the payload of a server-origin LiveKit data packet on
// E2EEMediaKeyRotationTopic (see IsServerMediaKeyRotationNotice). Invalid or already-satisfied
// notices are ignored without any request.
func (c *MediaKeyController) OnRotationNotice(payload []byte) {
	notice, ok := parseMediaKeyRotationNotice(payload, c.roomID)
	if !ok {
		return
	}
	c.mu.Lock()
	subscribeOnly := c.observedResponse && !c.hasLocalSender
	c.mu.Unlock()
	if subscribeOnly && c.localIdentityValue() == notice.publisherIdentity {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disposed {
		return
	}
	if installed, ok := c.installedGenerations[notice.publisherIdentity]; ok && installed >= notice.keyGeneration {
		return
	}
	c.consecutiveFailures = 0
	c.noProgressRetries = 0
	c.reported = false
	c.clearRetryLocked()
	c.triggerBackgroundLocked(mediaKeyTriggerNotice, notice.publisherIdentity, notice.keyGeneration, true)
}

// OnEncryptionError starts bounded self-healing after a LiveKit frame decryption or encryption
// failure. participantIdentity may be empty when unknown.
func (c *MediaKeyController) OnEncryptionError(participantIdentity string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scheduleSelfHealLocked()
}

// OnTrackSubscribed starts bounded self-healing when a track is subscribed from a publisher whose
// key has not been installed.
func (c *MediaKeyController) OnTrackSubscribed(publisherIdentity string) {
	if !isMediaKeyIdentity(publisherIdentity) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disposed {
		return
	}
	if _, known := c.knownPeers[publisherIdentity]; known {
		return
	}
	c.scheduleSelfHealLocked()
}

// OnReconnected reads the media keys again after LiveKit reports the Room reconnected.
func (c *MediaKeyController) OnReconnected() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disposed {
		return
	}
	c.consecutiveFailures = 0
	c.noProgressRetries = 0
	c.reported = false
	c.clearRetryLocked()
	c.triggerBackgroundLocked(mediaKeyTriggerReconnected, "", 0, false)
}

// Dispose stops the controller: pending work and retries are cancelled and a read in flight is
// abandoned. Installed LiveKit keys are left to the Room's own lifetime.
func (c *MediaKeyController) Dispose() {
	c.mu.Lock()
	c.disposed = true
	c.clearPendingLocked()
	c.clearRetryLocked()
	clear(c.installedGenerations)
	clear(c.installedEpochs)
	clear(c.knownPeers)
	c.hasActiveSenderIndex = false
	c.mu.Unlock()
	c.lifeCancel()
}

// ActiveSenderKeyIndex returns the key index last activated for the local sender.
func (c *MediaKeyController) ActiveSenderKeyIndex() (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeSenderKeyIndex, c.hasActiveSenderIndex
}

// IsServerMediaKeyRotationNotice reports whether a received LiveKit data packet may carry a media-key
// rotation notice: sent by the LiveKit server (no sender participant identity), reliable, on topic
// E2EEMediaKeyRotationTopic, with a 1..512-byte payload. A packet published by any participant
// always carries that participant's identity and is rejected.
func IsServerMediaKeyRotationNotice(senderIdentity string, reliable bool, topic string, payload []byte) bool {
	return senderIdentity == "" &&
		reliable &&
		topic == E2EEMediaKeyRotationTopic &&
		len(payload) >= 1 &&
		len(payload) <= E2EEMediaKeyMaxNoticeBytes
}

func (c *MediaKeyController) localIdentityValue() string {
	if c.localIdentity == nil {
		return ""
	}
	return c.localIdentity()
}

func (c *MediaKeyController) startFlightLocked(background bool, trigger mediaKeyTrigger) *mediaKeyFlight {
	f := &mediaKeyFlight{done: make(chan struct{}), background: background, trigger: trigger}
	c.inflight = f
	c.lastFlight = f
	go c.runFlight(c.lifeCtx, f)
	return f
}

func (c *MediaKeyController) runFlight(ctx context.Context, f *mediaKeyFlight) {
	f.progressed, f.err = c.refreshOnce(ctx)
	c.mu.Lock()
	needLocal := c.observedResponse && !c.hasLocalSender && len(c.pendingTargets) > 0
	c.mu.Unlock()
	local := ""
	if needLocal {
		local = c.localIdentityValue()
	}
	c.mu.Lock()
	if c.inflight == f {
		c.inflight = nil
	}
	report := c.finishFlightLocked(f, local)
	c.mu.Unlock()
	if report != nil {
		report()
	}
	close(f.done)
}

func (c *MediaKeyController) finishFlightLocked(f *mediaKeyFlight, local string) func() {
	if c.disposed {
		return nil
	}
	if f.err != nil {
		if !f.background {
			return nil
		}
		c.clearPendingLocked()
		if isNonRetryableMediaKeyError(f.err) {
			return c.reportFailureLocked(f.err)
		}
		c.consecutiveFailures++
		if c.consecutiveFailures <= E2EEMediaKeyMaxRetries {
			c.scheduleBackoffLocked(mediaKeyTriggerRetry, c.consecutiveFailures-1)
			return nil
		}
		return c.reportFailureLocked(f.err)
	}
	c.consecutiveFailures = 0
	if f.progressed {
		c.noProgressRetries = 0
		c.reported = false
		c.clearRetryLocked()
	} else if f.background && f.trigger == mediaKeyTriggerSelfHeal {
		c.noProgressRetries++
	}
	if c.hasPendingWorkLocked(local) {
		c.clearPendingLocked()
		if !f.background || f.progressed || c.noProgressRetries < E2EEMediaKeyMaxRetries {
			c.triggerBackgroundLocked(mediaKeyTriggerNotice, "", 0, false)
		}
	}
	return nil
}

func (c *MediaKeyController) triggerBackgroundLocked(trigger mediaKeyTrigger, identity string, keyGeneration int64, hasTarget bool) {
	if c.disposed {
		return
	}
	if c.inflight != nil {
		if hasTarget {
			if prev, ok := c.pendingTargets[identity]; !ok || keyGeneration > prev {
				c.pendingTargets[identity] = keyGeneration
			}
		} else {
			c.pendingGeneral = true
		}
		return
	}
	c.startFlightLocked(true, trigger)
}

func (c *MediaKeyController) scheduleBackoffLocked(trigger mediaKeyTrigger, attempt int) {
	if c.disposed || c.retryStop != nil {
		return
	}
	idx := min(max(0, attempt), len(mediaKeyBackoff)-1)
	c.retrySeq++
	seq := c.retrySeq
	c.retryStop = c.afterFunc(mediaKeyBackoff[idx], func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.retrySeq != seq || c.retryStop == nil {
			return
		}
		c.retryStop = nil
		c.triggerBackgroundLocked(trigger, "", 0, false)
	})
}

func (c *MediaKeyController) scheduleSelfHealLocked() {
	if c.disposed {
		return
	}
	if c.inflight != nil {
		if c.noProgressRetries < E2EEMediaKeyMaxRetries && c.consecutiveFailures < E2EEMediaKeyMaxRetries {
			c.pendingGeneral = true
		}
		return
	}
	if c.retryStop != nil {
		return
	}
	if c.noProgressRetries >= E2EEMediaKeyMaxRetries || c.consecutiveFailures >= E2EEMediaKeyMaxRetries {
		return
	}
	if c.noProgressRetries == 0 && c.consecutiveFailures == 0 {
		c.triggerBackgroundLocked(mediaKeyTriggerSelfHeal, "", 0, false)
		return
	}
	c.scheduleBackoffLocked(mediaKeyTriggerSelfHeal, max(c.noProgressRetries, c.consecutiveFailures)-1)
}

func (c *MediaKeyController) clearRetryLocked() {
	if c.retryStop != nil {
		c.retryStop()
		c.retryStop = nil
		c.retrySeq++
	}
}

func (c *MediaKeyController) clearPendingLocked() {
	c.pendingGeneral = false
	clear(c.pendingTargets)
}

func (c *MediaKeyController) hasPendingWorkLocked(local string) bool {
	pruneLocal := c.observedResponse && !c.hasLocalSender && local != ""
	for identity, target := range c.pendingTargets {
		if pruneLocal && identity == local {
			delete(c.pendingTargets, identity)
			continue
		}
		if installed, ok := c.installedGenerations[identity]; ok && installed >= target {
			delete(c.pendingTargets, identity)
		}
	}
	return c.pendingGeneral || len(c.pendingTargets) > 0
}

func (c *MediaKeyController) reportFailureLocked(err error) func() {
	if c.reported || c.disposed {
		return nil
	}
	c.reported = true
	if c.failed == nil {
		return nil
	}
	cb := c.failed
	apiErr := asMediaKeyAPIError(err)
	return func() { cb(apiErr) }
}

func (c *MediaKeyController) isDisposed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.disposed
}

func (c *MediaKeyController) isInstalledLocked(key plannedMediaKey) bool {
	if key.generation {
		installed, ok := c.installedGenerations[key.identity]
		return ok && installed >= key.keyGeneration
	}
	_, ok := c.installedEpochs[key.identity][key.epoch]
	return ok
}

func (c *MediaKeyController) recordInstalledLocked(key plannedMediaKey, receiver bool) {
	if key.generation {
		if prev, ok := c.installedGenerations[key.identity]; !ok || key.keyGeneration > prev {
			c.installedGenerations[key.identity] = key.keyGeneration
		}
	} else {
		epochs := c.installedEpochs[key.identity]
		if epochs == nil {
			epochs = make(map[int64]struct{})
			c.installedEpochs[key.identity] = epochs
		}
		epochs[key.epoch] = struct{}{}
		// Bounded bookkeeping: keep at most the 16 ring slots of epochs per identity.
		for len(epochs) > E2EEKeyringSize {
			first := true
			var smallest int64
			for epoch := range epochs {
				if first || epoch < smallest {
					smallest = epoch
					first = false
				}
			}
			delete(epochs, smallest)
		}
	}
	if receiver {
		c.knownPeers[key.identity] = struct{}{}
	}
}

// refreshOnce performs one read and installs receivers first, then the local sender, then sets the
// sender's active key index. It reports whether a new key was installed.
func (c *MediaKeyController) refreshOnce(ctx context.Context) (bool, error) {
	value, err := c.read(ctx)
	if err != nil {
		return false, err
	}
	if c.isDisposed() {
		return false, nil
	}
	issuedAt, issuedOK := parseMediaKeyTimeMillis(value.IssuedAt)
	if value.ConnectionID != c.connectionID || value.ConnectionGeneration != c.generation ||
		value.MediaEncryption != "e2ee" || !issuedOK ||
		value.Receivers == nil || len(value.Receivers) > E2EEMediaKeyMaxReceivers {
		return false, mediaKeyError("RTC media key response is invalid.")
	}
	generationMode := value.KeyModel != nil && *value.KeyModel == mediaKeyModelGeneration
	if !generationMode && value.KeyModel != nil {
		return false, mediaKeyError("RTC media key response is invalid.")
	}

	receivers, sender, all, err := planMediaKeys(value, generationMode, issuedAt)
	if err != nil {
		return false, err
	}
	defer func() {
		for _, key := range all {
			clear(key.material)
		}
	}()

	progressed := false
	installedReceivers := 0
	for _, key := range receivers {
		c.mu.Lock()
		if c.disposed {
			c.mu.Unlock()
			clear(key.material)
			continue
		}
		if c.isInstalledLocked(key) {
			c.knownPeers[key.identity] = struct{}{}
			c.mu.Unlock()
			clear(key.material)
			continue
		}
		c.mu.Unlock()
		if err := c.sink.InstallMediaKey(ctx, key.material, key.identity, key.keyIndex); err != nil {
			return false, mediaKeySinkError(err)
		}
		c.mu.Lock()
		if !c.disposed {
			c.recordInstalledLocked(key, true)
		}
		c.mu.Unlock()
		installedReceivers++
		progressed = true
	}

	c.mu.Lock()
	c.observedResponse = true
	c.hasLocalSender = len(sender) > 0
	c.mu.Unlock()
	installedAny := installedReceivers > 0
	installedSender := make([]plannedMediaKey, 0, len(sender))
	for _, key := range sender {
		c.mu.Lock()
		if c.disposed {
			c.mu.Unlock()
			clear(key.material)
			continue
		}
		fresh := !c.isInstalledLocked(key)
		c.mu.Unlock()
		if !fresh && !installedAny {
			clear(key.material)
			continue
		}
		if err := c.sink.InstallMediaKey(ctx, key.material, key.identity, key.keyIndex); err != nil {
			return false, mediaKeySinkError(err)
		}
		installedAny = true
		installedSender = append(installedSender, key)
		if fresh {
			progressed = true
		}
	}

	// Native LiveKit SDKs keep the sender's active key index apart from key installation, so the
	// index of the last installed sender key is activated once, after every key is in place. The
	// sender's keys count as installed only after activation returns, so a refresh after a failed
	// activation installs and activates them again.
	if len(installedSender) > 0 && !c.isDisposed() {
		lastSender := installedSender[len(installedSender)-1]
		if err := c.sink.ActivateSenderKeyIndex(ctx, lastSender.keyIndex, lastSender.identity); err != nil {
			return false, mediaKeySinkError(err)
		}
		c.mu.Lock()
		if !c.disposed {
			for _, key := range installedSender {
				c.recordInstalledLocked(key, false)
			}
			c.activeSenderKeyIndex = lastSender.keyIndex
			c.hasActiveSenderIndex = true
		}
		c.mu.Unlock()
	}
	return progressed, nil
}

// planMediaKeys validates the whole response and decodes every key before anything is installed.
// Any validation error zeroes every decoded key.
func planMediaKeys(value control.RTCMediaKeysResource, generationMode bool, issuedAt int64) (receivers, sender, all []plannedMediaKey, err error) {
	defer func() {
		if err != nil {
			for _, key := range all {
				clear(key.material)
			}
			receivers, sender, all = nil, nil, nil
		}
	}()
	seen := make(map[string]struct{}, len(value.Receivers))
	if generationMode {
		for _, receiver := range value.Receivers {
			if _, dup := seen[receiver.PublisherIdentity]; dup {
				return receivers, sender, all, mediaKeyError("RTC media key response contains duplicate receiver identities.")
			}
			seen[receiver.PublisherIdentity] = struct{}{}
			key, planErr := planGenerationMediaKey(receiver.PublisherIdentity, receiver.CurrentKey)
			if planErr != nil {
				return receivers, sender, all, planErr
			}
			all = append(all, key)
			receivers = append(receivers, key)
		}
		if value.Sender != nil {
			if _, dup := seen[value.Sender.PublisherIdentity]; dup {
				return receivers, sender, all, mediaKeyError("RTC media key response sender collides with receiver.")
			}
			key, planErr := planGenerationMediaKey(value.Sender.PublisherIdentity, value.Sender.CurrentKey)
			if planErr != nil {
				return receivers, sender, all, planErr
			}
			all = append(all, key)
			sender = []plannedMediaKey{key}
		}
		return receivers, sender, all, nil
	}

	var until int64
	untilOK := false
	if value.ExpiresAt != nil {
		until, untilOK = parseMediaKeyTimeMillis(*value.ExpiresAt)
	}
	if !untilOK || until <= issuedAt || until-issuedAt > 2*mediaKeyLegacyEpochMs {
		return receivers, sender, all, mediaKeyError("RTC media key response is invalid.")
	}
	for _, receiver := range value.Receivers {
		if _, dup := seen[receiver.PublisherIdentity]; dup {
			return receivers, sender, all, mediaKeyError("RTC media key response contains duplicate receiver identities.")
		}
		seen[receiver.PublisherIdentity] = struct{}{}
		keys, planErr := planLegacyMediaKeys(receiver.PublisherIdentity, receiver.Keys, issuedAt, until)
		if planErr != nil {
			return receivers, sender, all, planErr
		}
		all = append(all, keys...)
		receivers = append(receivers, keys...)
	}
	if value.Sender != nil {
		if _, dup := seen[value.Sender.PublisherIdentity]; dup {
			return receivers, sender, all, mediaKeyError("RTC media key response sender collides with receiver.")
		}
		keys, planErr := planLegacyMediaKeys(value.Sender.PublisherIdentity, value.Sender.Keys, issuedAt, until)
		if planErr != nil {
			return receivers, sender, all, planErr
		}
		all = append(all, keys...)
		// Install the current sender epoch LAST so it ends as the active sender key.
		sender = make([]plannedMediaKey, len(keys))
		for i, key := range keys {
			sender[len(keys)-1-i] = key
		}
	}
	return receivers, sender, all, nil
}

func planGenerationMediaKey(identity string, current *control.RTCMediaKeyGeneration) (plannedMediaKey, error) {
	if !isMediaKeyIdentity(identity) || current == nil {
		return plannedMediaKey{}, mediaKeyError("RTC media key response is invalid.")
	}
	if current.KeyGeneration < 0 || current.KeyGeneration > mediaKeyMaxSafeInteger ||
		int64(current.KeyIndex) != current.KeyGeneration%E2EEKeyringSize {
		return plannedMediaKey{}, mediaKeyError("RTC media key response is invalid.")
	}
	material := decodeMediaKey(current.Key)
	if material == nil {
		return plannedMediaKey{}, mediaKeyError("RTC media key response is invalid.")
	}
	return plannedMediaKey{
		identity:      identity,
		generation:    true,
		keyGeneration: current.KeyGeneration,
		keyIndex:      current.KeyIndex,
		material:      material,
	}, nil
}

func planLegacyMediaKeys(identity string, keys []control.RTCMediaKeyEntry, issuedAt, until int64) ([]plannedMediaKey, error) {
	if !isMediaKeyIdentity(identity) || len(keys) < 1 || len(keys) > 2 {
		return nil, mediaKeyError("RTC media key response is invalid.")
	}
	current := floorDivInt64(issuedAt, mediaKeyLegacyEpochMs)
	out := make([]plannedMediaKey, 0, len(keys))
	for position, key := range keys {
		startsAt, startsOK := parseMediaKeyTimeMillis(key.StartsAt)
		endsAt, endsOK := parseMediaKeyTimeMillis(key.EndsAt)
		material := decodeMediaKey(key.Key)
		if key.Epoch < -mediaKeyMaxSafeInteger || key.Epoch > mediaKeyMaxSafeInteger ||
			key.Epoch != current+int64(position) ||
			int64(key.KeyIndex) != key.Epoch%E2EEKeyringSize ||
			!startsOK || startsAt != key.Epoch*mediaKeyLegacyEpochMs ||
			!endsOK || endsAt != startsAt+mediaKeyLegacyEpochMs ||
			startsAt >= until || material == nil {
			clear(material)
			for _, prev := range out {
				clear(prev.material)
			}
			return nil, mediaKeyError("RTC media key response is invalid.")
		}
		out = append(out, plannedMediaKey{
			identity: identity,
			epoch:    key.Epoch,
			keyIndex: key.KeyIndex,
			material: material,
		})
	}
	return out, nil
}

type mediaKeyRotationNotice struct {
	publisherIdentity string
	keyGeneration     int64
}

// parseMediaKeyRotationNotice accepts exactly
// {"v":1,"room_id":...,"publisher_identity":...,"key_generation":...,"reason":...}
// with no duplicate, missing or extra key and no trailing content.
func parseMediaKeyRotationNotice(payload []byte, roomID string) (mediaKeyRotationNotice, bool) {
	var none mediaKeyRotationNotice
	if len(payload) == 0 || len(payload) > E2EEMediaKeyMaxNoticeBytes || !utf8.Valid(payload) {
		return none, false
	}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return none, false
	}
	seen := make(map[string]struct{}, 5)
	var (
		version   json.Number
		room      string
		identity  string
		keyGenRaw json.Number
		reason    string
	)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return none, false
		}
		key, ok := keyTok.(string)
		if !ok {
			return none, false
		}
		if _, dup := seen[key]; dup {
			return none, false
		}
		seen[key] = struct{}{}
		valueTok, err := dec.Token()
		if err != nil {
			return none, false
		}
		switch key {
		case "v":
			version, ok = valueTok.(json.Number)
		case "room_id":
			room, ok = valueTok.(string)
		case "publisher_identity":
			identity, ok = valueTok.(string)
		case "key_generation":
			keyGenRaw, ok = valueTok.(json.Number)
		case "reason":
			reason, ok = valueTok.(string)
		default:
			ok = false
		}
		if !ok {
			return none, false
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return none, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return none, false
	}
	if len(seen) != 5 || version.String() != "1" || room != roomID || !isMediaKeyIdentity(identity) {
		return none, false
	}
	keyGeneration, ok := parseMediaKeyNoticeInteger(keyGenRaw)
	if !ok {
		return none, false
	}
	switch reason {
	case "member_revoked", "permission_downgraded", "publisher_joined":
	default:
		return none, false
	}
	return mediaKeyRotationNotice{publisherIdentity: identity, keyGeneration: keyGeneration}, true
}

// parseMediaKeyNoticeInteger accepts only a plain non-negative integer literal up to 2^53-1.
func parseMediaKeyNoticeInteger(raw json.Number) (int64, bool) {
	text := raw.String()
	if text == "" || len(text) > 16 || (len(text) > 1 && text[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return 0, false
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value > mediaKeyMaxSafeInteger {
		return 0, false
	}
	return value, true
}

func isMediaKeyIdentity(identity string) bool {
	if len(identity) != 32 {
		return false
	}
	for i := 0; i < len(identity); i++ {
		ch := identity[i]
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func decodeMediaKey(value string) []byte {
	if len(value) != 44 {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) != E2EEMediaKeyByteLength {
		clear(raw)
		return nil
	}
	return raw
}

// parseMediaKeyTimeMillis parses an RFC 3339 server timestamp. It is never compared with a local clock.
func parseMediaKeyTimeMillis(raw string) (int64, bool) {
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return 0, false
	}
	return parsed.UnixMilli(), true
}

func floorDivInt64(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func mediaKeyError(message string) *onesay.APIError {
	return &onesay.APIError{
		Code:      control.ErrorCodeResourceStateInvalid,
		RawCode:   string(control.ErrorCodeResourceStateInvalid),
		Type:      "sdk.rtc_encryption",
		Message:   message,
		Retryable: false,
	}
}

func mediaKeySinkError(err error) error {
	var apiErr *onesay.APIError
	if errors.As(err, &apiErr) {
		return err
	}
	wrapped := mediaKeyError("RTC media keys could not be installed.")
	wrapped.Cause = err
	return wrapped
}

func asMediaKeyAPIError(err error) *onesay.APIError {
	var apiErr *onesay.APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return mediaKeyError("RTC media keys could not be refreshed.")
}

func isNonRetryableMediaKeyError(err error) bool {
	var apiErr *onesay.APIError
	return errors.As(err, &apiErr) && !apiErr.Retryable
}
