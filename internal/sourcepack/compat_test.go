package sourcepack

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"testing"
)

const twoSources = `{"format":2,"id":"demo","version":"2.0.0","minClient":"1.0.0","sources":[{"id":"main","origin":"https://example.invalid","permissions":["network","search","resolve","check"],"codecs":["WAV"],"source":{"name":"Main","type":"http","enabled":false,"endpoint":"https://example.invalid/a"}},{"id":"extra","origin":"https://other.invalid","permissions":["network","search","resolve"],"codecs":["FLAC"],"source":{"name":"Extra","type":"mapped","enabled":false,"endpoint":"https://other.invalid/b","mapping":{"search":{"method":"GET","fields":{"id":"id","title":"title"}},"resolve":{"method":"POST","fields":{"url":"url"}}}}}]}`

// Freeze both v1 wire representations independently of the current struct tags and field order.
func TestPackWireVersions(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	check(t, err)
	for _, tc := range []struct{ name, domain, raw string }{
		{"http", "cloudymusic.source.v1\x00", `{"format":1,"id":"demo","version":"1.0.0","minClient":"1.0.0","origin":"https://example.invalid","permissions":["network"],"source":{"name":"Main","type":"http","enabled":false,"endpoint":"https://example.invalid/a"}}`},
		{"mapped", "cloudymusic.source.v1\x00", `{"format":1,"id":"demo","version":"1.0.0","minClient":"1.0.0","origin":"https://example.invalid","permissions":["network"],"source":{"mapping":{"search":{"method":"GET","fields":{"id":"id","title":"title"}},"resolve":{"method":"POST","fields":{"url":"url"}}},"name":"Extra","type":"mapped","enabled":false,"endpoint":"https://example.invalid/b"}}`},
		{"v2", "cloudymusic.source.v2\x00", `{"format":2,"id":"demo","version":"2.0.0","minClient":"1.0.0","sources":[{"id":"main","origin":"https://example.invalid","permissions":["network","search","resolve","check"],"codecs":["WAV"],"source":{"name":"Main","type":"http","enabled":false,"endpoint":"https://example.invalid/a"}},{"id":"extra","origin":"https://other.invalid","permissions":["network","search","resolve"],"codecs":["FLAC"],"source":{"mapping":{"search":{"method":"GET","fields":{"id":"id","title":"title"}},"resolve":{"method":"POST","fields":{"url":"url"}}},"name":"Extra","type":"mapped","enabled":false,"endpoint":"https://other.invalid/b"}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected, err := json.Marshal(envelope{[]byte(tc.raw), pub, ed25519.Sign(key, []byte(tc.domain+tc.raw))})
			check(t, err)
			input := tc.raw
			if tc.name == "v2" {
				input = twoSources
			}
			got, err := Sign([]byte(input), key)
			check(t, err)
			if !bytes.Equal(got, expected) {
				t.Fatal("signature input changed")
			}
			_, err = Parse(expected)
			check(t, err)
		})
	}
}
