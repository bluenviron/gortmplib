package codecs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/message"
)

func TestIsVideo(t *testing.T) {
	for _, ca := range []struct {
		name    string
		codec   codecs.Codec
		isVideo bool
	}{
		{"AV1", &codecs.AV1{}, true},
		{"H264", &codecs.H264{}, true},
		{"H265", &codecs.H265{}, true},
		{"VP9", &codecs.VP9{}, true},
		{"AC3", &codecs.AC3{}, false},
		{"FLAC", &codecs.FLAC{}, false},
		{"G711", &codecs.G711{}, false},
		{"LPCM", &codecs.LPCM{}, false},
		{"MPEG1Audio", &codecs.MPEG1Audio{}, false},
		{"MPEG4Audio", &codecs.MPEG4Audio{}, false},
		{"Opus", &codecs.Opus{}, false},
	} {
		t.Run(ca.name, func(t *testing.T) {
			require.Equal(t, ca.isVideo, ca.codec.IsVideo())
		})
	}
}

func TestID(t *testing.T) {
	for _, ca := range []struct {
		name  string
		codec codecs.Codec
		id    uint32
	}{
		{"AV1", &codecs.AV1{}, uint32(message.FourCCAV1)},
		{"H264", &codecs.H264{}, message.CodecH264},
		{"H265", &codecs.H265{}, uint32(message.FourCCHEVC)},
		{"VP9", &codecs.VP9{}, uint32(message.FourCCVP9)},
		{"AC3", &codecs.AC3{}, uint32(message.FourCCAC3)},
		{"FLAC", &codecs.FLAC{}, uint32(message.FourCCFLAC)},
		{"G711 A-law", &codecs.G711{}, message.CodecPCMA},
		{"G711 mu-law", &codecs.G711{MULaw: true}, message.CodecPCMU},
		{"LPCM", &codecs.LPCM{}, message.CodecLPCM},
		{"MPEG1Audio", &codecs.MPEG1Audio{}, message.CodecMPEG1Audio},
		{"MPEG4Audio", &codecs.MPEG4Audio{}, message.CodecMPEG4Audio},
		{"Opus", &codecs.Opus{}, uint32(message.FourCCOpus)},
	} {
		t.Run(ca.name, func(t *testing.T) {
			require.Equal(t, ca.id, ca.codec.ID())
		})
	}
}
