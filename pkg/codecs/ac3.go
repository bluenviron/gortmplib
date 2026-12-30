package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// AC3 is the AC-3 codec.
type AC3 struct {
	// either 32000, 44100, or 48000.
	// When writing, this is ignored.
	SampleRate int

	// >= 1 and <= 6.
	// When writing, this is ignored.
	ChannelCount int
}

// IsVideo returns whether the codec is a video one.
func (*AC3) IsVideo() bool {
	return false
}

// ID returns the codec ID.
func (*AC3) ID() uint32 {
	return uint32(message.FourCCAC3)
}
