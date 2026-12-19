//go:build livekit

package rtc_test

import (
	"encoding/hex"
	"testing"

	lksdk "github.com/livekit/server-sdk-go/v2"
)

// server-sdk-go's own derivation (the one LiveKitMediaKeySink stores) equals the JavaScript SDK's frame keys.
func TestLiveKitDeriveKeyFromBytesEqualsJavaScriptFrameKeys(t *testing.T) {
	for _, v := range frameKeyVectors {
		mediaKey, err := hex.DecodeString(v.mediaHex)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		frameKey, err := lksdk.DeriveKeyFromBytes(mediaKey)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		if got := hex.EncodeToString(frameKey); got != v.hkdfHex {
			t.Fatalf("%s: lksdk.DeriveKeyFromBytes = %s, want %s", v.name, got, v.hkdfHex)
		}
	}
}
