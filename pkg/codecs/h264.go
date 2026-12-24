package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// H264 is the H264 codec.
type H264 struct {
	// Deprecated: replaced by SPS2.
	SPS []byte

	// Deprecated: replaced by PPS2.
	PPS []byte

	// every SPS of the stream.
	SPS2 [][]byte

	// every PPS of the stream.
	// Some encoders (e.g. Wowza) send more than one.
	PPS2 [][]byte
}

// IsVideo returns whether the codec is a video one.
func (*H264) IsVideo() bool {
	return true
}

// ID returns the codec ID.
func (*H264) ID() uint32 {
	return uint32(message.CodecH264)
}
