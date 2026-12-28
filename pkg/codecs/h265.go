package codecs

import "github.com/bluenviron/gortmplib/pkg/message"

// H265 is the H265 codec.
type H265 struct {
	// VPSs of the stream.
	// When read, it is guaranteed to have at least 1 entry, and each entry to have at least 1 byte.
	// When written, it can be omitted, in that case a default value is used.
	VPSs [][]byte

	// SPSs of the stream.
	// When read, it is guaranteed to have at least 1 entry, and each entry to have at least 1 byte.
	// When written, it can be omitted, in that case a default value is used.
	SPSs [][]byte

	// PPSs of the stream.
	// When read, it is guaranteed to have at least 1 entry, and each entry to have at least 1 byte.
	// When written, it can be omitted, in that case a default value is used.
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
