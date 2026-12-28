package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// LPCM is the LPCM codec.
type LPCM struct {
	// either 8 or 16.
	BitDepth int

	// either 5512, 11025, 22050, or 44100.
	SampleRate int

	// either 1 or 2.
	ChannelCount int
}

// IsVideo returns whether the codec is a video one.
func (*LPCM) IsVideo() bool {
	return false
}

// ID returns the codec ID.
func (*LPCM) ID() uint32 {
	return uint32(message.CodecLPCM)
}
