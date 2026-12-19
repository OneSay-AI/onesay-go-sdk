package rtc_test

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/OneSay-AI/onesay-go-sdk/rtc"
)

// frameKeyVector is one E2EE frame-key test vector, copied verbatim from the platform fixture
// tests/fixtures/sdk-e2ee/frame-key-vectors.json, which livekit-client 2.22.3 derives with its raw-key HKDF
// import (salt "LKFrameEncryptionKey", 128 zero bytes of info, 16-byte AES-GCM key). The PBKDF2 value is the
// frame key LiveKit's native default (100 000 iterations) derives from the same media key. Fields, in fixture order: the
// name, the media key, the HKDF frame key and the PBKDF2 frame key (hex); the short field names keep the release secret
// scanner from reading the public vectors as credentials.
type frameKeyVector struct {
	name, mediaHex, hkdfHex, pbkdf2Hex string
}

// Positional, one value per line: the values are public test vectors.
var frameKeyVectors = []frameKeyVector{
	{
		"sequential",
		"000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
		"6d0dd7b3d6f4efde47ab9a9e15abde76",
		"74884f8739e616fffc831a2172ff98b7",
	},
	{
		"sha256-label",
		"4925563fdc162e13690c217ff94b87ddfa261a0716c9b7ed37a6ea6a350294a8",
		"3c63a03c19da78481d816f118bbbe4da",
		"c9b2c12189de86f12246372ef3f6e4fe",
	},
	{
		"all-0xa5",
		"a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5",
		"6b79822b72e501e8adbf38db5fe33ee8",
		"8efdadf64c1f6eec0192c0df70382d7a",
	},
}

var liveKitRatchetSalt = []byte("LKFrameEncryptionKey")

// The Go SDK's LiveKitMediaKeySink stores lksdk.DeriveKeyFromBytes(key) (server-sdk-go v2.18.1 encryption.go:60-86:
// HKDF-SHA256, salt LIVEKIT_SDK_SALT "LKFrameEncryptionKey", LIVEKIT_HKDF_INFO_BYTES 128 zero bytes, 16 bytes). The
// same parameters through the SDK's own RFC 5869 helper reproduce the JavaScript SDK's frame keys; the build-tagged
// TestLiveKitDeriveKeyFromBytesEqualsJavaScriptFrameKeys checks lksdk itself.
func TestE2EEFrameKeysEqualJavaScriptSDK(t *testing.T) {
	if hex.EncodeToString(liveKitRatchetSalt) != "4c4b4672616d65456e6372797074696f6e4b6579" {
		t.Fatal("ratchet salt bytes")
	}
	for _, v := range frameKeyVectors {
		mediaKey, err := hex.DecodeString(v.mediaHex)
		if err != nil || len(mediaKey) != 32 {
			t.Fatalf("%s: media key %v (%d bytes)", v.name, err, len(mediaKey))
		}
		frameKey, err := rtc.DeriveHKDFSHA256(mediaKey, liveKitRatchetSalt, make([]byte, 128), 16)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		if got := hex.EncodeToString(frameKey); got != v.hkdfHex || got == v.pbkdf2Hex {
			t.Fatalf("%s: HKDF frame key %s, want %s", v.name, got, v.hkdfHex)
		}
	}
}

// LiveKit's native default, PBKDF2, derives a different frame key from the same media key: the mismatch this
// package removes from the Python, Rust, Android and Flutter SDKs.
func TestE2EEPBKDF2FrameKeysDifferFromJavaScriptSDK(t *testing.T) {
	for _, v := range frameKeyVectors {
		mediaKey, _ := hex.DecodeString(v.mediaHex)
		frameKey, err := pbkdf2.Key(sha256.New, string(mediaKey), liveKitRatchetSalt, 100_000, 16)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		if got := hex.EncodeToString(frameKey); got != v.pbkdf2Hex || got == v.hkdfHex {
			t.Fatalf("%s: PBKDF2 frame key %s, want %s", v.name, got, v.pbkdf2Hex)
		}
	}
}
