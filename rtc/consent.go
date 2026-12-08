package rtc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"strconv"
	"sync"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// ConsentAttrContentDelivery is the canonical LiveKit participant attribute key for visitor consent state.
	ConsentAttrContentDelivery = "onesay.consent.content_delivery"
	// ConsentAttrEpoch is the canonical LiveKit participant attribute key for monotonic visitor consent epoch.
	ConsentAttrEpoch = "onesay.consent.epoch"
)

// ConsentSnapshot is an immutable (state, epoch) snapshot for visitor conversation content delivery consent.
type ConsentSnapshot struct {
	State control.VisitorContentConsentState
	Epoch int64
}

// ParseConsentSnapshot validates a typed optional state and epoch pair (rejecting epoch < 1).
func ParseConsentSnapshot(state *control.VisitorContentConsentState, epoch *int64) (ConsentSnapshot, bool) {
	if state == nil || epoch == nil || *epoch < 1 {
		return ConsentSnapshot{}, false
	}
	if !isKnownConsentState(*state) {
		return ConsentSnapshot{}, false
	}
	return ConsentSnapshot{State: *state, Epoch: *epoch}, true
}

// ParseConsentFromAttributes parses a valid (state, epoch) pair from LiveKit participant attributes.
func ParseConsentFromAttributes(attrs map[string]string) (ConsentSnapshot, bool) {
	if len(attrs) == 0 {
		return ConsentSnapshot{}, false
	}
	rawState, ok := attrs[ConsentAttrContentDelivery]
	if !ok {
		return ConsentSnapshot{}, false
	}
	state := control.VisitorContentConsentState(rawState)
	if !isKnownConsentState(state) {
		return ConsentSnapshot{}, false
	}
	rawEpoch, ok := attrs[ConsentAttrEpoch]
	if !ok {
		return ConsentSnapshot{}, false
	}
	epoch, ok := parsePositiveConsentEpoch(rawEpoch)
	if !ok {
		return ConsentSnapshot{}, false
	}
	return ConsentSnapshot{State: state, Epoch: epoch}, true
}

// ParseConsentFromJWTClaims extracts initial consent attributes from a participant JWT's
// "attributes" claim WITHOUT inspecting or validating any wall-clock expiry claim.
func ParseConsentFromJWTClaims(token string) (ConsentSnapshot, bool) {
	firstDot := -1
	secondDot := -1
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			if firstDot < 0 {
				firstDot = i
			} else if secondDot < 0 {
				secondDot = i
			} else {
				return ConsentSnapshot{}, false
			}
		}
	}
	if firstDot <= 0 || secondDot <= firstDot+1 || secondDot >= len(token)-1 {
		return ConsentSnapshot{}, false
	}
	payloadSeg := token[firstDot+1 : secondDot]
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadSeg)
	if err != nil {
		payloadBytes, err = base64.URLEncoding.DecodeString(payloadSeg)
		if err != nil {
			return ConsentSnapshot{}, false
		}
	}
	var claims struct {
		Attributes map[string]string `json:"attributes"`
	}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return ConsentSnapshot{}, false
	}
	return ParseConsentFromAttributes(claims.Attributes)
}

func isKnownConsentState(s control.VisitorContentConsentState) bool {
	switch s {
	case control.VisitorContentConsentStateGranted,
		control.VisitorContentConsentStateDenied,
		control.VisitorContentConsentStateWithdrawn:
		return true
	default:
		return false
	}
}

func parsePositiveConsentEpoch(raw string) (int64, bool) {
	if len(raw) == 0 || len(raw) > 18 {
		return 0, false
	}
	if raw[0] < '1' || raw[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		return 0, false
	}
	return v, true
}

// ConsentReducer is a pure deterministic monotonic (state, epoch) consent reducer.
// It never regresses to a lower epoch and allows same-epoch transitions strictly toward withdrawn.
type ConsentReducer struct {
	current *ConsentSnapshot
}

// NewConsentReducer constructs a ConsentReducer with an optional authoritative initial snapshot.
func NewConsentReducer(initial *ConsentSnapshot) ConsentReducer {
	if initial != nil && initial.Epoch >= 1 && isKnownConsentState(initial.State) {
		cp := *initial
		return ConsentReducer{current: &cp}
	}
	return ConsentReducer{}
}

// Current returns the current authoritative snapshot, or nil if none has arrived yet.
func (r ConsentReducer) Current() *ConsentSnapshot {
	if r.current == nil {
		return nil
	}
	cp := *r.current
	return &cp
}

// EffectiveState returns the effective consent state (denied before any authoritative server snapshot).
func (r ConsentReducer) EffectiveState() control.VisitorContentConsentState {
	if r.current == nil {
		return control.VisitorContentConsentStateDenied
	}
	return r.current.State
}

// EffectiveEpoch returns the effective epoch (0 before any authoritative server snapshot).
func (r ConsentReducer) EffectiveEpoch() int64 {
	if r.current == nil {
		return 0
	}
	return r.current.Epoch
}

// Apply attempts to advance the reducer with incoming. Returns true if state or epoch advanced.
func (r *ConsentReducer) Apply(incoming ConsentSnapshot) bool {
	if incoming.Epoch < 1 || !isKnownConsentState(incoming.State) {
		return false
	}
	if r.current == nil {
		cp := incoming
		r.current = &cp
		return true
	}
	if incoming.Epoch > r.current.Epoch {
		cp := incoming
		r.current = &cp
		return true
	}
	if incoming.Epoch < r.current.Epoch {
		return false
	}
	// Same epoch: transition only toward withdrawn from a non-withdrawn state.
	if incoming.State == control.VisitorContentConsentStateWithdrawn &&
		r.current.State != control.VisitorContentConsentStateWithdrawn {
		cp := incoming
		r.current = &cp
		return true
	}
	return false
}

// Reset clears the reducer state.
func (r *ConsentReducer) Reset() {
	r.current = nil
}

// ConsentStateMachine wraps ConsentReducer with sync.RWMutex concurrency safety and
// monotonic subscriber notifications across HTTP admission, JWT claims, and LiveKit room attributes.
type ConsentStateMachine struct {
	mu          sync.RWMutex
	reducer     ConsentReducer
	nextSubID   uint64
	subscribers map[uint64]func(ConsentSnapshot)
}

// NewConsentStateMachine constructs a concurrency-safe ConsentStateMachine.
func NewConsentStateMachine(initial ...ConsentSnapshot) *ConsentStateMachine {
	var initPtr *ConsentSnapshot
	if len(initial) > 0 {
		cp := initial[0]
		initPtr = &cp
	}
	return &ConsentStateMachine{
		reducer:     NewConsentReducer(initPtr),
		subscribers: make(map[uint64]func(ConsentSnapshot)),
	}
}

// Current returns a copy of the latest authoritative ConsentSnapshot, or nil if unset.
func (m *ConsentStateMachine) Current() *ConsentSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.reducer.Current()
}

// EffectiveState returns the effective consent state (denied when unset).
func (m *ConsentStateMachine) EffectiveState() control.VisitorContentConsentState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.reducer.EffectiveState()
}

// EffectiveEpoch returns the effective epoch (0 when unset).
func (m *ConsentStateMachine) EffectiveEpoch() int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.reducer.EffectiveEpoch()
}

// Apply advances the state machine with incoming and notifies subscribers if changed.
func (m *ConsentStateMachine) Apply(incoming ConsentSnapshot) bool {
	m.mu.Lock()
	changed := m.reducer.Apply(incoming)
	if !changed {
		m.mu.Unlock()
		return false
	}
	latest := *m.reducer.current
	callbacks := make([]func(ConsentSnapshot), 0, len(m.subscribers))
	for _, cb := range m.subscribers {
		callbacks = append(callbacks, cb)
	}
	m.mu.Unlock()

	for _, cb := range callbacks {
		cb(latest)
	}
	return true
}

// ApplyAttributes parses and applies LiveKit participant attributes.
func (m *ConsentStateMachine) ApplyAttributes(attrs map[string]string) bool {
	snap, ok := ParseConsentFromAttributes(attrs)
	if !ok {
		return false
	}
	return m.Apply(snap)
}

// ApplyResource applies a VisitorContentConsentResource returned by Control grant/withdraw endpoints.
func (m *ConsentStateMachine) ApplyResource(res control.VisitorContentConsentResource) bool {
	state := res.State
	epoch := res.ConsentEpoch
	snap, ok := ParseConsentSnapshot(&state, &epoch)
	if !ok {
		return false
	}
	return m.Apply(snap)
}

// ApplyJWT parses and applies consent attributes from a participant JWT's attributes claim.
func (m *ConsentStateMachine) ApplyJWT(token string) bool {
	snap, ok := ParseConsentFromJWTClaims(token)
	if !ok {
		return false
	}
	return m.Apply(snap)
}

// Subscribe registers cb to receive monotonic consent updates. If emitCurrent is true and an
// authoritative snapshot already exists, cb is invoked immediately with that snapshot.
// Returns an idempotent unsubscribe function.
func (m *ConsentStateMachine) Subscribe(emitCurrent bool, cb func(ConsentSnapshot)) func() {
	if cb == nil {
		return func() {}
	}
	m.mu.Lock()
	m.nextSubID++
	id := m.nextSubID
	m.subscribers[id] = cb
	var initial *ConsentSnapshot
	if emitCurrent {
		initial = m.reducer.Current()
	}
	m.mu.Unlock()

	if initial != nil {
		cb(*initial)
	}
	return func() {
		m.mu.Lock()
		delete(m.subscribers, id)
		m.mu.Unlock()
	}
}

// Reset clears the stored consent snapshot.
func (m *ConsentStateMachine) Reset() {
	m.mu.Lock()
	m.reducer.Reset()
	m.mu.Unlock()
}

// ConsentObserver is a non-intrusive LiveKit Room callback observer that keeps a
// ConsentStateMachine synchronized with local participant attributes without wrapping Room.
type ConsentObserver struct {
	stateMachine *ConsentStateMachine
	tokenSource  *TokenSource
}

// NewConsentObserver constructs a non-intrusive ConsentObserver bound to stateMachine
// and an optional guest TokenSource for GrantVisitorConsent / WithdrawVisitorConsent.
func NewConsentObserver(stateMachine *ConsentStateMachine, tokenSource *TokenSource) *ConsentObserver {
	if stateMachine == nil {
		stateMachine = NewConsentStateMachine()
	}
	return &ConsentObserver{
		stateMachine: stateMachine,
		tokenSource:  tokenSource,
	}
}

// StateMachine returns the underlying ConsentStateMachine.
func (o *ConsentObserver) StateMachine() *ConsentStateMachine {
	return o.stateMachine
}

// OnConnected synchronizes initial consent attributes upon Room connection.
func (o *ConsentObserver) OnConnected(localAttributes map[string]string) bool {
	return o.stateMachine.ApplyAttributes(localAttributes)
}

// OnReconnected re-synchronizes consent attributes after a full or quick LiveKit reconnect.
func (o *ConsentObserver) OnReconnected(localAttributes map[string]string) bool {
	return o.stateMachine.ApplyAttributes(localAttributes)
}

// OnParticipantAttributesChanged handles LiveKit participant attribute updates for the local participant.
// Rejects empty participant or local identities to avoid accidental "" == "" matches, and merges
// participantAttributes with changedAttributes so partial diff updates are handled accurately.
func (o *ConsentObserver) OnParticipantAttributesChanged(
	participantIdentity string,
	localIdentity string,
	participantAttributes map[string]string,
	changedAttributes map[string]string,
) bool {
	if participantIdentity == "" || localIdentity == "" || participantIdentity != localIdentity {
		return false
	}
	merged := make(map[string]string, len(participantAttributes)+len(changedAttributes))
	maps.Copy(merged, participantAttributes)
	maps.Copy(merged, changedAttributes)
	return o.stateMachine.ApplyAttributes(merged)
}

// GrantVisitorConsent grants visitor content consent via the attached guest TokenSource
// and advances the local ConsentStateMachine monotonically.
func (o *ConsentObserver) GrantVisitorConsent(ctx context.Context, noticeVersion string, idempotencyKey ...string) (control.VisitorContentConsentResource, error) {
	if o.tokenSource == nil {
		return control.VisitorContentConsentResource{}, newRTCInvalidInput("consent observer has no attached guest TokenSource")
	}
	res, err := o.tokenSource.GrantVisitorConsent(ctx, noticeVersion, idempotencyKey...)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}
	o.stateMachine.ApplyResource(res)
	return res, nil
}

// WithdrawVisitorConsent withdraws visitor content consent via the attached guest TokenSource
// and advances the local ConsentStateMachine monotonically.
func (o *ConsentObserver) WithdrawVisitorConsent(ctx context.Context, idempotencyKey ...string) (control.VisitorContentConsentResource, error) {
	if o.tokenSource == nil {
		return control.VisitorContentConsentResource{}, newRTCInvalidInput("consent observer has no attached guest TokenSource")
	}
	res, err := o.tokenSource.WithdrawVisitorConsent(ctx, idempotencyKey...)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}
	o.stateMachine.ApplyResource(res)
	return res, nil
}
