package rtc

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// DefaultE2EEPollInterval is the canonical 15-second media-key polling cadence.
	DefaultE2EEPollInterval = 15 * time.Second
	// E2EEMediaKeyByteLength is the canonical 32-byte raw media key size.
	E2EEMediaKeyByteLength = 32
	// E2EEKeyringSize is the canonical 16-slot LiveKit keyring size (key_index = epoch % 16).
	E2EEKeyringSize = 16
	// minE2EEPollInterval prevents busy loops when callers configure custom poll intervals.
	minE2EEPollInterval = 50 * time.Millisecond
)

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

// MediaKeySink receives validated 32-byte E2EE media keys (and optional HKDF-derived subkeys)
// for installation into LiveKit's key provider, plus sender key-index activation notifications.
//
// Important: E2EEKeyPoller zeroizes keyData immediately after InstallMediaKey returns;
// implementations that retain key bytes beyond the call must make their own copy.
type MediaKeySink interface {
	InstallMediaKey(ctx context.Context, keyData []byte, participantIdentity string, keyIndex int) error
	ActivateSenderKeyIndex(ctx context.Context, keyIndex int, participantIdentity string) error
}

// E2EEKeyPollErrorEvent reports a non-fatal polling or key-rotation error while existing
// installed keys remain active so the live RTC call is NEVER dropped.
type E2EEKeyPollErrorEvent struct {
	Err                  *onesay.APIError
	RetainedExistingKeys bool
}

// E2EEPollerStats captures concurrency-safe runtime counters from E2EEKeyPoller.
type E2EEPollerStats struct {
	InstalledKeyCount   int
	SuccessfulPolls     int
	ConsecutiveFailures int
	ActiveSenderEpoch   *int64
	ActiveSenderKeyIdx  *int
}

// E2EEKeyPollerConfig configures opt-in E2EE media-key polling against
// GET /v1/rtc/connections/{connection_id}/media-keys.
type E2EEKeyPollerConfig struct {
	ConnectionID         string
	ConnectionGeneration int64
	Control              ControlAPI
	FetchKeys            func(ctx context.Context) (control.RTCMediaKeysResource, error)
	Sink                 MediaKeySink
	PollInterval         time.Duration
	OnError              func(E2EEKeyPollErrorEvent)
	// DeriveHKDF enables RFC 5869 HKDF-SHA256 subkey derivation prior to passing keys to Sink.
	// When false (default), raw 32-byte keys are passed directly so stock LiveKit HKDF key providers derive them.
	DeriveHKDF     bool
	HKDFSalt       []byte
	HKDFInfoPrefix string
	Sleep          func(ctx context.Context, d time.Duration) error
	Now            func() time.Time
}

type installedKeyID struct {
	identity string
	epoch    int64
}

type validatedKeyEntry struct {
	identity   string
	epoch      int64
	keyIndex   int
	startsAt   time.Time
	encodedKey string
}

// E2EEKeyPoller polls GET /v1/rtc/connections/{id}/media-keys every 15 seconds (by default),
// installs receiver keys before sender keys, stages future sender epochs without premature
// activation, zeroizes temporary decoded key buffers, and retains active keys on transient HTTP/429 errors.
type E2EEKeyPoller struct {
	connectionID         string
	connectionGeneration int64
	fetchKeys            func(ctx context.Context) (control.RTCMediaKeysResource, error)
	sink                 MediaKeySink
	pollInterval         time.Duration
	onError              func(E2EEKeyPollErrorEvent)
	deriveHKDF           bool
	hkdfSalt             []byte
	hkdfInfoPrefix       string
	sleep                func(ctx context.Context, d time.Duration) error
	now                  func() time.Time
	lifeCtx              context.Context
	lifeCancel           context.CancelFunc

	mu                     sync.Mutex
	stopped                bool
	running                bool
	installedKeys          map[installedKeyID]struct{}
	consecutiveFailures    int
	successfulPolls        int
	activeSenderEpoch      *int64
	activeSenderKeyIndex   *int
	pollCancel             context.CancelFunc
	activationCancel       context.CancelFunc
	pendingActivationEpoch *int64
	wg                     sync.WaitGroup
}

// NewE2EEKeyPoller constructs an opt-in E2EEKeyPoller.
func NewE2EEKeyPoller(cfg E2EEKeyPollerConfig) (*E2EEKeyPoller, error) {
	if cfg.ConnectionID == "" {
		return nil, onesay.NewInvalidInputError("connectionID must not be empty")
	}
	if cfg.Sink == nil {
		return nil, onesay.NewInvalidInputError("E2EE media key sink must not be nil")
	}
	fetchFn := cfg.FetchKeys
	if fetchFn == nil {
		if cfg.Control == nil {
			return nil, onesay.NewInvalidInputError("either Control or FetchKeys must be provided")
		}
		ctrl := cfg.Control
		connID := cfg.ConnectionID
		fetchFn = func(ctx context.Context) (control.RTCMediaKeysResource, error) {
			resp, err := ctrl.GetRTCMediaKeys(ctx, connID)
			if err != nil {
				return control.RTCMediaKeysResource{}, err
			}
			return resp.Data, nil
		}
	}

	interval := cfg.PollInterval
	if interval <= 0 {
		interval = DefaultE2EEPollInterval
	}
	if interval < minE2EEPollInterval {
		interval = minE2EEPollInterval
	}
	sleepFn := cfg.Sleep
	if sleepFn == nil {
		sleepFn = defaultContextSleep
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	saltCopy := make([]byte, len(cfg.HKDFSalt))
	copy(saltCopy, cfg.HKDFSalt)
	lifeCtx, lifeCancel := context.WithCancel(context.Background())

	return &E2EEKeyPoller{
		connectionID:         cfg.ConnectionID,
		connectionGeneration: cfg.ConnectionGeneration,
		fetchKeys:            fetchFn,
		sink:                 cfg.Sink,
		pollInterval:         interval,
		onError:              cfg.OnError,
		deriveHKDF:           cfg.DeriveHKDF,
		hkdfSalt:             saltCopy,
		hkdfInfoPrefix:       cfg.HKDFInfoPrefix,
		sleep:                sleepFn,
		now:                  nowFn,
		lifeCtx:              lifeCtx,
		lifeCancel:           lifeCancel,
		installedKeys:        make(map[installedKeyID]struct{}),
	}, nil
}

// Stats returns a concurrency-safe snapshot of poller counters and active sender epoch state.
func (p *E2EEKeyPoller) Stats() E2EEPollerStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	stats := E2EEPollerStats{
		InstalledKeyCount:   len(p.installedKeys),
		SuccessfulPolls:     p.successfulPolls,
		ConsecutiveFailures: p.consecutiveFailures,
	}
	if p.activeSenderEpoch != nil {
		ep := *p.activeSenderEpoch
		stats.ActiveSenderEpoch = &ep
	}
	if p.activeSenderKeyIndex != nil {
		idx := *p.activeSenderKeyIndex
		stats.ActiveSenderKeyIdx = &idx
	}
	return stats
}

// RefreshOnce executes a single media-key fetch and installs any newly issued sender/receiver keys.
// On error, retains all previously installed keys, emits E2EEKeyPollErrorEvent, and returns false.
func (p *E2EEKeyPoller) RefreshOnce(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return false
	}
	p.mu.Unlock()

	res, err := p.fetchKeys(ctx)
	if err != nil {
		p.recordFailure(err)
		return false
	}
	if err := p.applyResource(ctx, res); err != nil {
		p.recordFailure(err)
		return false
	}

	p.mu.Lock()
	if !p.stopped {
		p.consecutiveFailures = 0
		p.successfulPolls++
	}
	p.mu.Unlock()
	return true
}

// Start launches background polling at PollInterval (default 15s).
func (p *E2EEKeyPoller) Start(ctx context.Context, immediateRefresh bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	if p.stopped || p.running {
		p.mu.Unlock()
		return
	}
	pollCtx, cancel := context.WithCancel(ctx)
	p.pollCancel = cancel
	p.running = true
	p.wg.Add(1)
	p.mu.Unlock()

	go func() {
		defer p.wg.Done()
		if immediateRefresh {
			p.RefreshOnce(pollCtx)
		}
		for {
			if err := p.sleep(pollCtx, p.pollInterval); err != nil {
				return
			}
			p.mu.Lock()
			stopped := p.stopped
			p.mu.Unlock()
			if stopped || pollCtx.Err() != nil {
				return
			}
			p.RefreshOnce(pollCtx)
		}
	}()
}

// Stop stops background polling, cancels pending sender epoch activations, and waits for goroutines to exit.
func (p *E2EEKeyPoller) Stop() {
	p.mu.Lock()
	p.stopped = true
	pollCancel := p.pollCancel
	p.pollCancel = nil
	actCancel := p.activationCancel
	p.activationCancel = nil
	p.pendingActivationEpoch = nil
	p.activeSenderEpoch = nil
	p.activeSenderKeyIndex = nil
	clear(p.installedKeys)
	p.mu.Unlock()

	if pollCancel != nil {
		pollCancel()
	}
	if actCancel != nil {
		actCancel()
	}
	if p.lifeCancel != nil {
		p.lifeCancel()
	}
	p.wg.Wait()
}

func (p *E2EEKeyPoller) recordFailure(err error) {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	p.consecutiveFailures++
	cb := p.onError
	p.mu.Unlock()

	if cb != nil {
		var apiErr *onesay.APIError
		if !errors.As(err, &apiErr) {
			apiErr = onesay.NewNetworkError("E2EE media key refresh failed: "+err.Error(), true, err)
		}
		cb(E2EEKeyPollErrorEvent{
			Err:                  apiErr,
			RetainedExistingKeys: true,
		})
	}
}

func (p *E2EEKeyPoller) applyResource(ctx context.Context, res control.RTCMediaKeysResource) error {
	if res.ConnectionID != p.connectionID ||
		res.ConnectionGeneration != p.connectionGeneration ||
		res.MediaEncryption != "e2ee" {
		return onesay.NewResponseInvalidError(
			"RTC media key response does not match the active E2EE connection",
			0, "", "sdk.rtc_encryption",
		)
	}

	// Validate all receiver and sender entries up front before mutating keyring.
	validatedReceivers := make([]validatedKeyEntry, 0)
	for _, recv := range res.Receivers {
		entries, err := validateMediaKeyEntries(recv.Keys, recv.PublisherIdentity)
		if err != nil {
			return err
		}
		validatedReceivers = append(validatedReceivers, entries...)
	}

	var validatedSender []validatedKeyEntry
	if res.Sender != nil {
		entries, err := validateMediaKeyEntries(res.Sender.Keys, res.Sender.PublisherIdentity)
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].epoch < entries[j].epoch })
		validatedSender = entries
	}

	// 1. Install receiver keys first so decryption is ready before any sender rotation.
	for _, entry := range validatedReceivers {
		if err := p.installIfNeeded(ctx, entry); err != nil {
			return err
		}
	}

	if len(validatedSender) == 0 {
		return nil
	}

	// 2. Stage all sender keys in the 16-slot keyring.
	for _, entry := range validatedSender {
		if err := p.installIfNeeded(ctx, entry); err != nil {
			return err
		}
	}

	currentTime := p.now()
	var latestEligible *validatedKeyEntry
	for i := range validatedSender {
		if !validatedSender[i].startsAt.After(currentTime) {
			latestEligible = &validatedSender[i]
		}
	}

	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	var chosenActive *validatedKeyEntry
	if latestEligible != nil {
		chosenActive = latestEligible
	} else if p.activeSenderEpoch == nil {
		// Clock-skew fallback on initial bootstrap: activate earliest staged epoch so local media can send.
		chosenActive = &validatedSender[0]
	}
	shouldActivate := chosenActive != nil && (p.activeSenderEpoch == nil || chosenActive.epoch > *p.activeSenderEpoch)
	p.mu.Unlock()

	if shouldActivate {
		if err := p.sink.ActivateSenderKeyIndex(ctx, chosenActive.keyIndex, chosenActive.identity); err != nil {
			return err
		}
		p.mu.Lock()
		if !p.stopped && (p.activeSenderEpoch == nil || chosenActive.epoch > *p.activeSenderEpoch) {
			ep := chosenActive.epoch
			idx := chosenActive.keyIndex
			p.activeSenderEpoch = &ep
			p.activeSenderKeyIndex = &idx
		}
		p.mu.Unlock()
	}

	p.mu.Lock()
	var currentEpoch int64
	hasActiveEpoch := p.activeSenderEpoch != nil
	if hasActiveEpoch {
		currentEpoch = *p.activeSenderEpoch
	}
	p.mu.Unlock()

	var nextFuture *validatedKeyEntry
	for i := range validatedSender {
		entry := &validatedSender[i]
		if entry.startsAt.After(currentTime) && (!hasActiveEpoch || entry.epoch > currentEpoch) {
			nextFuture = entry
			break
		}
	}

	if nextFuture != nil {
		p.scheduleSenderActivation(*nextFuture, currentTime)
	} else {
		p.cancelPendingActivation()
	}
	return nil
}

func (p *E2EEKeyPoller) scheduleSenderActivation(nextEntry validatedKeyEntry, currentTime time.Time) {
	rotationDelay := nextEntry.startsAt.Sub(currentTime)
	if rotationDelay < 0 {
		rotationDelay = 0
	}
	// If the next epoch starts more than an hour in the future, defer scheduling to subsequent
	// periodic polls rather than clamping the timer and prematurely activating early.
	if rotationDelay > time.Hour {
		p.cancelPendingActivation()
		return
	}

	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	if p.pendingActivationEpoch != nil && *p.pendingActivationEpoch == nextEntry.epoch && p.activationCancel != nil {
		p.mu.Unlock()
		return
	}
	prevCancel := p.activationCancel
	ep := nextEntry.epoch
	p.pendingActivationEpoch = &ep
	// Bind scheduled activation to the poller's lifecycle context (cancelled on Stop()),
	// never to a short-lived RefreshOnce(reqCtx) caller context.
	actCtx, cancel := context.WithCancel(p.lifeCtx)
	p.activationCancel = cancel
	p.wg.Add(1)
	p.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}

	go func() {
		defer p.wg.Done()
		defer cancel()
		if rotationDelay > 0 {
			if err := p.sleep(actCtx, rotationDelay); err != nil {
				return
			}
		}
		p.activateScheduledSenderKey(actCtx, nextEntry)
	}()
}

func (p *E2EEKeyPoller) cancelPendingActivation() {
	p.mu.Lock()
	prev := p.activationCancel
	p.activationCancel = nil
	p.pendingActivationEpoch = nil
	p.mu.Unlock()
	if prev != nil {
		prev()
	}
}

func (p *E2EEKeyPoller) activateScheduledSenderKey(ctx context.Context, entry validatedKeyEntry) {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	if _, ok := p.installedKeys[installedKeyID{identity: entry.identity, epoch: entry.epoch}]; !ok {
		p.mu.Unlock()
		return
	}
	if p.activeSenderEpoch != nil && entry.epoch <= *p.activeSenderEpoch {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	if err := p.sink.ActivateSenderKeyIndex(ctx, entry.keyIndex, entry.identity); err != nil {
		p.recordFailure(onesay.NewResponseInvalidError(
			fmt.Sprintf("failed to activate scheduled E2EE sender key index %d: %v", entry.keyIndex, err),
			0, "", "sdk.rtc_encryption",
		))
		return
	}

	p.mu.Lock()
	if !p.stopped && (p.activeSenderEpoch == nil || entry.epoch > *p.activeSenderEpoch) {
		ep := entry.epoch
		idx := entry.keyIndex
		p.activeSenderEpoch = &ep
		p.activeSenderKeyIndex = &idx
		if p.pendingActivationEpoch != nil && *p.pendingActivationEpoch == entry.epoch {
			p.pendingActivationEpoch = nil
			p.activationCancel = nil
		}
	}
	p.mu.Unlock()
}

func (p *E2EEKeyPoller) installIfNeeded(ctx context.Context, entry validatedKeyEntry) error {
	keyID := installedKeyID{identity: entry.identity, epoch: entry.epoch}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	if _, exists := p.installedKeys[keyID]; exists {
		p.mu.Unlock()
		return nil
	}
	p.mu.Unlock()

	rawKey, err := base64.StdEncoding.DecodeString(entry.encodedKey)
	if err != nil || len(rawKey) != E2EEMediaKeyByteLength {
		clear(rawKey)
		return onesay.NewResponseInvalidError("RTC media key material must decode to 32 bytes", 0, "", "sdk.rtc_encryption")
	}
	defer clear(rawKey)

	keyToInstall := rawKey
	var derivedKey []byte
	if p.deriveHKDF {
		info := fmt.Sprintf("%s%s:%d", p.hkdfInfoPrefix, entry.identity, entry.epoch)
		derivedKey, err = DeriveHKDFSHA256(rawKey, p.hkdfSalt, []byte(info), E2EEMediaKeyByteLength)
		if err != nil {
			return err
		}
		defer clear(derivedKey)
		keyToInstall = derivedKey
	}

	// Pass an isolated defensive copy so the sink cannot alias our zeroized scratch slice.
	sinkCopy := make([]byte, len(keyToInstall))
	copy(sinkCopy, keyToInstall)
	defer clear(sinkCopy)

	if err := p.sink.InstallMediaKey(ctx, sinkCopy, entry.identity, entry.keyIndex); err != nil {
		return err
	}

	p.mu.Lock()
	if !p.stopped {
		p.installedKeys[keyID] = struct{}{}
	}
	p.mu.Unlock()
	return nil
}

func validateMediaKeyEntries(entries []control.RTCMediaKeyEntry, identity string) ([]validatedKeyEntry, error) {
	if identity == "" {
		return nil, onesay.NewResponseInvalidError("RTC media key publisher identity must not be empty", 0, "", "sdk.rtc_encryption")
	}
	out := make([]validatedKeyEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Epoch < 0 {
			return nil, onesay.NewResponseInvalidError("RTC media key epoch must be non-negative", 0, "", "sdk.rtc_encryption")
		}
		if entry.KeyIndex < 0 || entry.KeyIndex >= E2EEKeyringSize {
			return nil, onesay.NewResponseInvalidError("RTC media key index is outside 0..15", 0, "", "sdk.rtc_encryption")
		}
		expectedIdx := int(entry.Epoch % E2EEKeyringSize)
		if entry.KeyIndex != expectedIdx {
			return nil, onesay.NewResponseInvalidError("RTC media key index does not match epoch % 16", 0, "", "sdk.rtc_encryption")
		}
		startsAt, err := parseISO8601(entry.StartsAt)
		if err != nil {
			return nil, onesay.NewResponseInvalidError("RTC media key starts_at is not valid RFC3339", 0, "", "sdk.rtc_encryption")
		}
		endsAt, err := parseISO8601(entry.EndsAt)
		if err != nil || !endsAt.After(startsAt) {
			return nil, onesay.NewResponseInvalidError("RTC media key ends_at must be valid RFC3339 after starts_at", 0, "", "sdk.rtc_encryption")
		}
		decoded, err := base64.StdEncoding.DecodeString(entry.Key)
		n := len(decoded)
		clear(decoded)
		if err != nil || n != E2EEMediaKeyByteLength {
			return nil, onesay.NewResponseInvalidError("RTC media key material must decode to 32 bytes", 0, "", "sdk.rtc_encryption")
		}
		out = append(out, validatedKeyEntry{
			identity:   identity,
			epoch:      entry.Epoch,
			keyIndex:   entry.KeyIndex,
			startsAt:   startsAt,
			encodedKey: entry.Key,
		})
	}
	return out, nil
}

func parseISO8601(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}
