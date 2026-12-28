package codecs

import (
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/flac"

	"github.com/bluenviron/gortmplib/pkg/message"
)

// FLAC is the FLAC codec.
type FLAC struct {
	// non-nil.
	StreamInfo *flac.StreamInfo
}

// IsVideo returns whether the codec is a video one.
func (*FLAC) IsVideo() bool {
	return false
}

// ID returns the codec ID.
func (*FLAC) ID() uint32 {
	return uint32(message.FourCCFLAC)
}
