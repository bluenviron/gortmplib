package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// H265 is the H265 codec.
type H265 struct {
	// VPSs of the stream.
	VPSs [][]byte

	// SPSs of the stream.
	SPSs [][]byte

	// PPSs of the stream.
	PPSs [][]byte

	// Deprecated: replaced by VPSs.
	VPS []byte

	// Deprecated: replaced by SPSs.
	SPS []byte

	// Deprecated: replaced by PPSs.
	PPS []byte
}

// IsVideo returns whether the codec is a video one.
func (*H265) IsVideo() bool {
	return true
}

// ID returns the codec ID.
func (*H265) ID() uint32 {
	return uint32(message.FourCCHEVC)
}
