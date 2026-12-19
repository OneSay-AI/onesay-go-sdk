//go:build livekit

package rtc_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/OneSay-AI/onesay-go-sdk/control"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/livekit/server-sdk-go/v2/e2ee"
)

// mkOpusFrame is a TOC byte and a payload; the Opus encryptor keeps the first byte in clear.
var mkOpusFrame = []byte{0xfc, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}

func mkSenderOnly(generation int64, fill byte) control.RTCMediaKeysResource {
	return mkGenerationResource(&control.RTCMediaKeySender{PublisherIdentity: mkSender, CurrentKey: mkCurrent(generation, fill)})
}

func mkLiveKitController(t *testing.T, reader *mkReader, sink rtc.MediaKeySink) *rtc.MediaKeyController {
	t.Helper()
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Read:                 reader.read,
		Sink:                 sink,
		AfterFunc:            newMKScheduler().AfterFunc,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ctrl.Dispose)
	return ctrl
}

// mkPeerDecrypt decrypts frame with a receiver that holds only material at slot, as a peer that
// joined after the rotation (it receives only current_key) does.
func mkPeerDecrypt(t *testing.T, material []byte, slot int, frame []byte) ([]byte, error) {
	t.Helper()
	peer := rtc.NewLiveKitMediaKeySink()
	if err := peer.InstallMediaKey(context.Background(), material, mkSender, slot); err != nil {
		t.Fatal(err)
	}
	decryptor, err := lksdk.NewFrameDecryptor(peer.KeyProvider(mkSender), lksdk.CodecOpus, nil)
	if err != nil {
		t.Fatal(err)
	}
	return decryptor.DecryptFrame(frame)
}

func mkEncrypt(t *testing.T, encryptor interface{ EncryptFrame([]byte) ([]byte, error) }) []byte {
	t.Helper()
	encrypted, err := encryptor.EncryptFrame(mkOpusFrame)
	if err != nil {
		t.Fatalf("EncryptFrame: %v", err)
	}
	return encrypted
}

// TestUpstreamFrameEncryptorKeepsCachedCipherOnSameIndexRekey records the stock server-sdk-go v2.18.1
// behaviour that LiveKitMediaKeySink works around: GCMFrameEncryptor caches the cipher per key index and
// rebuilds it only when CurrentKeyIndex changes, so a new key stored at the same index is not used. If an
// upstream release compares key bytes (as its GCMFrameDecryptor already does), this test fails: then
// the fresh provider index in LiveKitMediaKeySink.ActivateSenderKeyIndex can be retired (LKD entry).
func TestUpstreamFrameEncryptorKeepsCachedCipherOnSameIndexRekey(t *testing.T) {
	oldKey, err := lksdk.DeriveKeyFromBytes(mkMaterial(0x51))
	if err != nil {
		t.Fatal(err)
	}
	newKey, err := lksdk.DeriveKeyFromBytes(mkMaterial(0x5a))
	if err != nil {
		t.Fatal(err)
	}
	provider := e2ee.NewExternalKeyProvider()
	if err := provider.SetRawKey(oldKey, 2); err != nil {
		t.Fatal(err)
	}
	encryptor, err := lksdk.NewFrameEncryptor(provider, lksdk.CodecOpus)
	if err != nil {
		t.Fatal(err)
	}
	mkEncrypt(t, encryptor)
	if err := provider.SetRawKey(newKey, 2); err != nil {
		t.Fatal(err)
	}
	frame := mkEncrypt(t, encryptor)
	if _, err := mkPeerDecrypt(t, mkMaterial(0x5a), 2, frame); err == nil {
		t.Fatal("stock GCMFrameEncryptor now uses a same-index re-key: retire the fresh-index workaround")
	}
	if plain, err := mkPeerDecrypt(t, mkMaterial(0x51), 2, frame); err != nil || !bytes.Equal(plain, mkOpusFrame) {
		t.Fatalf("stock encryptor did not keep the cached old cipher: %x, %v", plain, err)
	}
}

// A same-slot sender re-key (generation G to G+16 merged into one read) must reach a frame encryptor
// that was built and used before it: the frame then decrypts with the new key only.
func TestLiveKitMediaKeySinkSameSlotRekeyEncryptsWithTheNewKey(t *testing.T) {
	reader := newMKReader(mkSenderOnly(2, 0x51))
	sink := rtc.NewLiveKitMediaKeySink()
	ctrl := mkLiveKitController(t, reader, sink)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	encryptor, err := lksdk.NewFrameEncryptor(sink.KeyProvider(mkSender), lksdk.CodecOpus)
	if err != nil {
		t.Fatal(err)
	}
	before := mkEncrypt(t, encryptor)
	if plain, err := mkPeerDecrypt(t, mkMaterial(0x51), 2, before); err != nil || !bytes.Equal(plain, mkOpusFrame) {
		t.Fatalf("frame before the re-key: %x, %v", plain, err)
	}

	reader.set(mkSenderOnly(18, 0x5a), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if idx, ok := ctrl.ActiveSenderKeyIndex(); !ok || idx != 2 {
		t.Fatalf("ActiveSenderKeyIndex = %d, %v; want 2", idx, ok)
	}
	after := mkEncrypt(t, encryptor)
	if after[len(after)-1] != 2 {
		t.Fatalf("frame key index = %d, want ring slot 2", after[len(after)-1])
	}
	if plain, err := mkPeerDecrypt(t, mkMaterial(0x5a), 2, after); err != nil || !bytes.Equal(plain, mkOpusFrame) {
		t.Fatalf("a peer with only the new key cannot decrypt the re-keyed frame: %x, %v", plain, err)
	}
	if _, err := mkPeerDecrypt(t, mkMaterial(0x51), 2, after); err == nil {
		t.Fatal("the old key still decrypts the frame after the re-key")
	}
}

// Sixteen sender rotations with no frame encrypted in between (a muted track) end on the slot the
// encryptor cached first; the next frame must still use the newest key.
func TestLiveKitMediaKeySinkRotationsWhileMutedEndOnTheNewestKey(t *testing.T) {
	reader := newMKReader(mkSenderOnly(2, 0x40))
	sink := rtc.NewLiveKitMediaKeySink()
	ctrl := mkLiveKitController(t, reader, sink)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	encryptor, err := lksdk.NewFrameEncryptor(sink.KeyProvider(mkSender), lksdk.CodecOpus)
	if err != nil {
		t.Fatal(err)
	}
	mkEncrypt(t, encryptor)
	for generation := int64(3); generation <= 18; generation++ {
		reader.set(mkSenderOnly(generation, byte(0x40+generation)), nil)
		if err := ctrl.Refresh(context.Background()); err != nil {
			t.Fatalf("Refresh generation %d: %v", generation, err)
		}
	}
	frame := mkEncrypt(t, encryptor)
	newest := mkMaterial(0x40 + 18)
	if plain, err := mkPeerDecrypt(t, newest, 2, frame); err != nil || !bytes.Equal(plain, mkOpusFrame) {
		t.Fatalf("frame after the muted rotations does not decrypt with generation 18: %x, %v", plain, err)
	}
	for _, generation := range []int64{2, 17} {
		if _, err := mkPeerDecrypt(t, mkMaterial(byte(0x40+generation)), int(generation%16), frame); err == nil {
			t.Fatalf("generation %d still decrypts the frame", generation)
		}
	}
}

// Re-installing the same sender key (a receiver bump re-installs the sender last) keeps the provider's
// current index, so frame encryptors keep their cached cipher.
func TestLiveKitMediaKeySinkSameKeyKeepsTheProviderIndex(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := rtc.NewLiveKitMediaKeySink()
	ctrl := mkLiveKitController(t, reader, sink)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	first := sink.KeyProvider(mkSender).CurrentKeyIndex()
	reader.set(mkStandardResource(6), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if got := sink.KeyProvider(mkSender).CurrentKeyIndex(); got != first {
		t.Fatalf("provider index moved from %d to %d for an unchanged sender key", first, got)
	}
	if first%256 != 2 {
		t.Fatalf("provider index %d does not carry ring slot 2 in its low byte", first)
	}
}

func TestLiveKitMediaKeySinkWithUpstreamFrameCryptors(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := rtc.NewLiveKitMediaKeySink()
	ctrl, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
		ConnectionID:         mkConnID,
		RoomID:               mkRoomID,
		ConnectionGeneration: mkGeneration,
		Read:                 reader.read,
		Sink:                 sink,
		AfterFunc:            newMKScheduler().AfterFunc,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkWait(t, reader.reads, "join read")

	// The keys are the LiveKit HKDF derivation of the issued material, at the issued ring slots.
	want, err := lksdk.DeriveKeyFromBytes(mkMaterial(0x62))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sink.KeyProvider(mkRecvB).GetKey(5); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("receiver key at slot 5 = %x, %v", got, err)
	}
	// The active sender key sits at a fresh provider index whose low byte is the ring slot.
	if idx := sink.KeyProvider(mkSender).CurrentKeyIndex(); idx%256 != 2 || idx < 256 {
		t.Fatalf("sender CurrentKeyIndex = %d, want ring slot 2 at a fresh index", idx)
	}

	// A local track published after the install picks the active index from the upstream provider.
	encryptor, err := lksdk.NewFrameEncryptor(sink.KeyProvider(mkSender), lksdk.CodecOpus)
	if err != nil {
		t.Fatalf("NewFrameEncryptor: %v", err)
	}
	frame := []byte{0xfc, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}
	encrypted, err := encryptor.EncryptFrame(frame)
	if err != nil {
		t.Fatalf("EncryptFrame: %v", err)
	}
	if encrypted[len(encrypted)-1] != 2 {
		t.Fatalf("frame key index = %d, want 2", encrypted[len(encrypted)-1])
	}

	// A peer that received the same issued key decrypts with an upstream frame decryptor.
	peer := rtc.NewLiveKitMediaKeySink()
	if err := peer.InstallMediaKey(context.Background(), mkMaterial(0x51), mkSender, 2); err != nil {
		t.Fatal(err)
	}
	decryptor, err := lksdk.NewFrameDecryptor(peer.KeyProvider(mkSender), lksdk.CodecOpus, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := decryptor.DecryptFrame(encrypted)
	if err != nil || !bytes.Equal(plain, frame) {
		t.Fatalf("DecryptFrame = %x, %v", plain, err)
	}

	// A receiver bump re-installs the sender last; the active index stays on the sender slot.
	reader.set(mkStandardResource(6), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if idx := sink.KeyProvider(mkSender).CurrentKeyIndex(); idx%256 != 2 {
		t.Fatalf("sender CurrentKeyIndex after receiver bump = %d, want ring slot 2", idx)
	}
	if err := sink.ActivateSenderKeyIndex(context.Background(), 3, mkSender); err == nil {
		t.Fatal("activating an index that is not the installed sender slot must fail")
	}
}

func TestWrapMediaKeyRoomCallbackFeedsController(t *testing.T) {
	reader := newMKReader(mkStandardResource(5))
	sink := &mkSink{}
	ctrl := newMKController(t, reader, sink, newMKScheduler(), nil)
	if err := ctrl.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	mkWait(t, reader.reads, "join read")
	reader.set(mkStandardResource(6), nil)

	var baseData, baseReconnected, baseDisconnected int
	cb := rtc.WrapMediaKeyRoomCallback(&lksdk.RoomCallback{
		ParticipantCallback: lksdk.ParticipantCallback{
			OnDataPacket: func(lksdk.DataPacket, lksdk.DataReceiveParams) { baseData++ },
		},
		OnReconnected:  func() { baseReconnected++ },
		OnDisconnected: func() { baseDisconnected++ },
	}, ctrl)

	notice := mkNotice(t, map[string]any{"v": 1, "room_id": mkRoomID, "publisher_identity": mkRecvB, "key_generation": 6, "reason": "member_revoked"})
	// A participant-published packet with the reserved topic is never a notice.
	cb.OnDataPacket(&lksdk.UserDataPacket{Payload: notice, Topic: rtc.E2EEMediaKeyRotationTopic}, lksdk.DataReceiveParams{SenderIdentity: mkRecvA})
	cb.OnDataPacket(&lksdk.UserDataPacket{Payload: notice, Topic: "chat"}, lksdk.DataReceiveParams{})
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "read for a peer or off-topic packet")

	cb.OnDataPacket(&lksdk.UserDataPacket{Payload: notice, Topic: rtc.E2EEMediaKeyRotationTopic}, lksdk.DataReceiveParams{})
	mkWait(t, reader.reads, "notice read")
	mkSettle(t, ctrl)
	mkExpectNone(t, reader.reads, "second notice read")

	cb.OnReconnected()
	mkWait(t, reader.reads, "reconnect read")

	cb.OnDisconnected()
	if err := ctrl.Refresh(context.Background()); err == nil {
		t.Fatal("OnDisconnected must dispose the controller")
	}
	if baseData != 3 || baseReconnected != 1 || baseDisconnected != 1 {
		t.Fatalf("caller hooks: data=%d reconnected=%d disconnected=%d", baseData, baseReconnected, baseDisconnected)
	}
}
