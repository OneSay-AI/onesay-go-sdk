//go:build livekit

package rtc

import (
	"bytes"
	"context"
	"sync"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/livekit/server-sdk-go/v2/e2ee"
	"github.com/pion/webrtc/v4"
)

// LiveKitMediaKeySink is a MediaKeySink backed by upstream server-sdk-go key providers: one
// e2ee.ExternalKeyProvider per participant identity, as LiveKit keeps per-participant keys.
//
// Pass KeyProvider(localIdentity) to lksdk.NewFrameEncryptor for local tracks and
// KeyProvider(remoteIdentity) to lksdk.NewFrameDecryptor for subscribed tracks. Each issued 32-byte key
// is derived with lksdk.DeriveKeyFromBytes (the same HKDF import LiveKit's client SDKs apply to raw
// key material) and stored with ExternalKeyProvider.SetRawKey at its ring slot.
//
// The local sender's provider index: server-sdk-go's frame encryptor caches its cipher per key index
// and rebuilds it only when CurrentKeyIndex changes (it never compares key bytes), and the encryptor
// writes only the low byte of that index into each frame as the key id. So once the local sender is
// activated, each new sender key is stored at a provider index never used before whose low byte is
// the ring slot (slot + 256*n, n increasing), which is LiveKit's documented rotation ("picks up key
// rotations when the provider's CurrentKeyIndex advances"). Receivers see the ring slot as before,
// and a re-key to the same slot (generation G and G+16, for example after rotations while muted)
// reaches every encryptor at its next frame. Receiver keys stay at their ring slots. Because
// ExternalKeyProvider has no delete API and wiping superseded keys in place could race an encryptor
// that just read an earlier index, each sender rotation retains ~50 bytes in the provider map
// (uint32 map key + slice header + 16-byte key, readable via GetKey(old)) for the call; growth is
// bounded by membership/permission changes, never by time.
type LiveKitMediaKeySink struct {
	mu        sync.Mutex
	providers map[string]*e2ee.ExternalKeyProvider
	senders   map[string]*liveKitSenderKeys
}

// liveKitSenderKeys is the local sender's state after its first activation: the derived key last
// installed at each ring slot (kept here, not in the provider, so an install never moves the
// provider's current index before the activation), the slot of the last install, and the lap n of
// the provider's current index (slot + 256*n).
type liveKitSenderKeys struct {
	slots    [E2EEKeyringSize][]byte
	lastSlot int
	lap      uint32
}

// liveKitMaxSenderLap keeps slot + 256*lap within uint32.
const liveKitMaxSenderLap = 1<<24 - 1

// NewLiveKitMediaKeySink returns an empty LiveKitMediaKeySink.
func NewLiveKitMediaKeySink() *LiveKitMediaKeySink {
	return &LiveKitMediaKeySink{
		providers: make(map[string]*e2ee.ExternalKeyProvider),
		senders:   make(map[string]*liveKitSenderKeys),
	}
}

// KeyProvider returns the upstream key provider of participantIdentity, creating an empty one on
// first use. A frame cryptor built on it reads keys installed later through the same provider.
func (s *LiveKitMediaKeySink) KeyProvider(participantIdentity string) *e2ee.ExternalKeyProvider {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.providerLocked(participantIdentity)
}

func (s *LiveKitMediaKeySink) providerLocked(participantIdentity string) *e2ee.ExternalKeyProvider {
	provider := s.providers[participantIdentity]
	if provider == nil {
		provider = e2ee.NewExternalKeyProvider()
		s.providers[participantIdentity] = provider
	}
	return provider
}

// InstallMediaKey derives the LiveKit frame key from keyData and stores it at keyIndex.
func (s *LiveKitMediaKeySink) InstallMediaKey(_ context.Context, keyData []byte, participantIdentity string, keyIndex int) error {
	if participantIdentity == "" || keyIndex < 0 || keyIndex >= E2EEKeyringSize || len(keyData) != E2EEMediaKeyByteLength {
		return onesay.NewInvalidInputError("RTC media key installation input is invalid")
	}
	derived, err := lksdk.DeriveKeyFromBytes(keyData)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sender := s.senders[participantIdentity]; sender != nil {
		// The activated local sender: keep the key until ActivateSenderKeyIndex moves it to a fresh index.
		clear(sender.slots[keyIndex])
		sender.slots[keyIndex] = derived
		sender.lastSlot = keyIndex
		return nil
	}
	return s.providerLocked(participantIdentity).SetRawKey(derived, uint32(keyIndex))
}

// ActivateSenderKeyIndex makes the sender key last installed at keyIndex the provider's current key.
// MediaKeyController installs that key right before this call. A key that differs from the current
// one is stored at a provider index never used before (slot + 256*n, see LiveKitMediaKeySink), so
// every lksdk.NewFrameEncryptor built on KeyProvider(identity), including one built before and one for
// a track published later, encrypts its next frame with it under the key id keyIndex.
func (s *LiveKitMediaKeySink) ActivateSenderKeyIndex(_ context.Context, keyIndex int, participantIdentity string) error {
	if keyIndex < 0 || keyIndex >= E2EEKeyringSize {
		return liveKitSenderIndexNotInstalled()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	provider := s.providerLocked(participantIdentity)
	sender := s.senders[participantIdentity]
	if sender == nil {
		// First activation: this identity's keys were installed at their ring slots, the active one last.
		if provider.CurrentKeyIndex() != uint32(keyIndex) {
			return liveKitSenderIndexNotInstalled()
		}
		sender = &liveKitSenderKeys{lastSlot: keyIndex}
		for slot := range sender.slots {
			if key, err := provider.GetKey(uint32(slot)); err == nil {
				sender.slots[slot] = bytes.Clone(key)
			}
		}
		s.senders[participantIdentity] = sender
	}
	key := sender.slots[keyIndex]
	if sender.lastSlot != keyIndex || key == nil {
		return liveKitSenderIndexNotInstalled()
	}
	sender.lastSlot = -1
	if current := provider.CurrentKeyIndex(); sender.lap > 0 && current%256 == uint32(keyIndex) {
		if active, err := provider.GetKey(current); err == nil && bytes.Equal(active, key) {
			return nil
		}
	}
	if sender.lap >= liveKitMaxSenderLap {
		return onesay.NewInvalidInputError("RTC media key sender index space is exhausted; reconnect")
	}
	if err := provider.SetRawKey(bytes.Clone(key), uint32(keyIndex)+(sender.lap+1)<<8); err != nil {
		return err
	}
	sender.lap++
	return nil
}

func liveKitSenderIndexNotInstalled() error {
	return onesay.NewInvalidInputError("RTC media key sender index is not installed")
}

// IsLiveKitMediaKeyRotationNotice reports whether an lksdk OnDataPacket delivery is a server-origin
// rotation notice. LiveKit delivers RoomService.SendData packets with no sender participant; a packet
// published by a participant always carries its identity. server-sdk-go v2.18.1 does not expose the
// data packet kind in DataReceiveParams, so the reliable check is not available at this layer.
func IsLiveKitMediaKeyRotationNotice(data lksdk.DataPacket, params lksdk.DataReceiveParams) bool {
	packet, ok := data.(*lksdk.UserDataPacket)
	if !ok || packet == nil || params.Sender != nil {
		return false
	}
	return IsServerMediaKeyRotationNotice(params.SenderIdentity, true, packet.Topic, packet.Payload)
}

// WrapMediaKeyRoomCallback returns an *lksdk.RoomCallback that keeps every caller hook and feeds
// controller from the upstream Room events: server-origin rotation notices (OnDataPacket), subscribed
// tracks (OnTrackSubscribed), OnReconnected, and OnDisconnected (Dispose). Call controller.Dispose
// after room.Disconnect(), and controller.OnEncryptionError(identity) when an upstream
// FrameDecryptor.DecryptFrame or TrackDecryptor.ReadSample returns a decryption error.
func WrapMediaKeyRoomCallback(base *lksdk.RoomCallback, controller *MediaKeyController) *lksdk.RoomCallback {
	cb := &lksdk.RoomCallback{}
	if base != nil {
		*cb = *base
	}
	if controller == nil {
		return cb
	}

	origDataPacket := cb.ParticipantCallback.OnDataPacket
	cb.ParticipantCallback.OnDataPacket = func(data lksdk.DataPacket, params lksdk.DataReceiveParams) {
		if IsLiveKitMediaKeyRotationNotice(data, params) {
			controller.OnRotationNotice(data.(*lksdk.UserDataPacket).Payload)
		}
		if origDataPacket != nil {
			origDataPacket(data, params)
		}
	}

	origTrackSubscribed := cb.ParticipantCallback.OnTrackSubscribed
	cb.ParticipantCallback.OnTrackSubscribed = func(track *webrtc.TrackRemote, publication *lksdk.RemoteTrackPublication, rp *lksdk.RemoteParticipant) {
		if rp != nil {
			controller.OnTrackSubscribed(rp.Identity())
		}
		if origTrackSubscribed != nil {
			origTrackSubscribed(track, publication, rp)
		}
	}

	origReconnected := cb.OnReconnected
	cb.OnReconnected = func() {
		controller.OnReconnected()
		if origReconnected != nil {
			origReconnected()
		}
	}

	origDisconnected := cb.OnDisconnected
	cb.OnDisconnected = func() {
		controller.Dispose()
		if origDisconnected != nil {
			origDisconnected()
		}
	}

	return cb
}
