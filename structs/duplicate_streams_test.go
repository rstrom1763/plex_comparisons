package structs

import "testing"

func TestVideoStreamMetadata(t *testing.T) {
	for _, tc := range []struct {
		extra string
		depth int
		dr    string
	}{
		{`{"ma:bitDepth":"10","ma:colorTrc":"bt709"}`, 10, "SDR"},
		{`ma%3AcolorTrc=arib-std-b67&ma%3AbitDepth=10`, 10, "HDR (HLG)"},
		{`{"ma:DOVIPresent":true,"ma:colorTrc":"smpte2084"}`, 0, "Dolby Vision"},
		{`ma%3AbitDepth=10&ma%3ADOVIPresent=0`, 10, ""},
		{`{"ma:profile":"main 10","ma:colorPrimaries":"bt2020"}`, 0, ""},
		{`ma%3AbitDepth=bad&ma%3AcolorTrc=unknown`, 0, ""},
		{"", 0, ""},
	} {
		var streams MovieStreams
		streams.readVideo(tc.extra)
		if streams.BitDepth != tc.depth || streams.DynamicRange != tc.dr {
			t.Errorf("readVideo(%q) = %+v, want depth %d and range %q", tc.extra, streams, tc.depth, tc.dr)
		}
	}
}
