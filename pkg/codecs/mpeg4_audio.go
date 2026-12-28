package codecs

import (
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"

	"github.com/bluenviron/gortmplib/pkg/message"
)

// MPEG4Audio is a MPEG-4 Audio codec.
type MPEG4Audio struct {
	// non-nil.
	Config *mpeg4audio.AudioSpecificConfig
}

// IsVideo returns whether the codec is a video one.
func (*MPEG4Audio) IsVideo() bool {
	return false
}

// ID returns the codec ID.
func (*MPEG4Audio) ID() uint32 {
	return uint32(message.CodecMPEG4Audio)
}
