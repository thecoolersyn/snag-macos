//go:build darwin

package recorder

import (
	"testing"

	"snag/internal/helper"
)

func TestEncoderIDFromEvent(t *testing.T) {
	for _, tc := range []struct {
		ev   helper.EventData
		want string
	}{
		{helper.EventData{EncoderID: "com.apple.videotoolbox.videoencoder.ave.hevc"}, "com.apple.videotoolbox.videoencoder.ave.hevc"},
		{helper.EventData{Name: "com.apple.videotoolbox.videoencoder.ave.avc"}, "com.apple.videotoolbox.videoencoder.ave.avc"},
		{helper.EventData{}, ""},
	} {
		if got := encoderIDFromEvent(tc.ev); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}
