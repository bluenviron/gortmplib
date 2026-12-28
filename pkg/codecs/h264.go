package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// H264 is the H264 codec.
type H264 struct {
	// SPSs of the stream.
	// This has a number of entries >= 1 and <= 31.
	// Each entry has a length >= 1 and <= 65535.
	// When writing, it can be empty. If one among SPSs/PPSs is empty, they are replaced by default values.
	SPSs [][]byte

	// PPSs of the stream.
	// This has a number of entries >= 1 and <= 255.
	// Each entry has a length >= 1 and <= 65535.
	// When writing, it can be empty. If one among SPSs/PPSs is empty, they are replaced by default values.
	PPSs [][]byte

	// Deprecated: replaced by SPSs.
	SPS []byte

	// Deprecated: replaced by PPSs.
	PPS []byte
}

// IsVideo returns whether the codec is a video one.
func (*H264) IsVideo() bool {
	return true
}

// ID returns the codec ID.
func (*H264) ID() uint32 {
	return uint32(message.CodecH264)
}
