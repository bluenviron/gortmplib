package gortmplib_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/flac"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/opus"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/bytecounter"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/liberrors"
	"github.com/bluenviron/gortmplib/pkg/message"
)

var testCodecH264 = &codecs.H264{
	SPS: []byte{ //nolint:staticcheck
		0x67, 0x42, 0xc0, 0x28, 0xd9, 0x00, 0x78, 0x02,
		0x27, 0xe5, 0x84, 0x00, 0x00, 0x03, 0x00, 0x04,
		0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc9, 0x20,
	},
	PPS: []byte{0x68, 0xce, 0x3c, 0x80}, //nolint:staticcheck
	SPSs: [][]byte{{ // 1920x1080 baseline
		0x67, 0x42, 0xc0, 0x28, 0xd9, 0x00, 0x78, 0x02,
		0x27, 0xe5, 0x84, 0x00, 0x00, 0x03, 0x00, 0x04,
		0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc9, 0x20,
	}},
	PPSs: [][]byte{{0x68, 0xce, 0x3c, 0x80}},
}

var (
	testH265VPS = []byte{
		0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x02, 0x20,
		0x00, 0x00, 0x03, 0x00, 0xb0, 0x00, 0x00, 0x03,
		0x00, 0x00, 0x03, 0x00, 0x7b, 0x18, 0xb0, 0x24,
	}
	testH265SPS = []byte{
		0x42, 0x01, 0x01, 0x02, 0x20, 0x00, 0x00, 0x03,
		0x00, 0xb0, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03,
		0x00, 0x7b, 0xa0, 0x07, 0x82, 0x00, 0x88, 0x7d,
		0xb6, 0x71, 0x8b, 0x92, 0x44, 0x80, 0x53, 0x88,
		0x88, 0x92, 0xcf, 0x24, 0xa6, 0x92, 0x72, 0xc9,
		0x12, 0x49, 0x22, 0xdc, 0x91, 0xaa, 0x48, 0xfc,
		0xa2, 0x23, 0xff, 0x00, 0x01, 0x00, 0x01, 0x6a,
		0x02, 0x02, 0x02, 0x01,
	}
	testH265PPS = []byte{
		0x44, 0x01, 0xc0, 0x25, 0x2f, 0x05, 0x32, 0x40,
	}
	testCodecH265 = &codecs.H265{
		VPSs: [][]byte{testH265VPS},
		SPSs: [][]byte{testH265SPS},
		PPSs: [][]byte{testH265PPS},
		VPS:  testH265VPS, //nolint:staticcheck
		SPS:  testH265SPS, //nolint:staticcheck
		PPS:  testH265PPS, //nolint:staticcheck
	}
)

func boolToUint8(v bool) uint8 {
	if v {
		return 1
	}
	return 0
}

func generateAvcC(t *testing.T, sps, pps [][]byte) *mp4.AVCDecoderConfiguration {
	t.Helper()

	var psps h264.SPS
	err := psps.Unmarshal(sps[0])
	require.NoError(t, err)

	avcc := &mp4.AVCDecoderConfiguration{ // <avcc/>
		AnyTypeBox: mp4.AnyTypeBox{
			Type: mp4.BoxTypeAvcC(),
		},
		ConfigurationVersion:       1,
		Profile:                    psps.ProfileIdc,
		ProfileCompatibility:       sps[0][2],
		Level:                      psps.LevelIdc,
		Reserved:                   0b111111,
		LengthSizeMinusOne:         3,
		Reserved2:                  0b111,
		NumOfSequenceParameterSets: uint8(len(sps)),
		NumOfPictureParameterSets:  uint8(len(pps)),
	}

	for _, ps := range sps {
		avcc.SequenceParameterSets = append(avcc.SequenceParameterSets, mp4.AVCParameterSet{
			Length:  uint16(len(ps)),
			NALUnit: ps,
		})
	}

	for _, ps := range pps {
		avcc.PictureParameterSets = append(avcc.PictureParameterSets, mp4.AVCParameterSet{
			Length:  uint16(len(ps)),
			NALUnit: ps,
		})
	}

	return avcc
}

func generateHvcC(t *testing.T, vps, sps, pps []byte) *mp4.HvcC {
	t.Helper()

	var psps h265.SPS
	err := psps.Unmarshal(sps)
	require.NoError(t, err)

	var constraintIndicator [6]uint8
	copy(constraintIndicator[:], h264.EmulationPreventionRemove(sps)[8:14])

	return &mp4.HvcC{
		ConfigurationVersion:        1,
		GeneralProfileSpace:         psps.ProfileTierLevel.GeneralProfileSpace,
		GeneralTierFlag:             psps.ProfileTierLevel.GeneralTierFlag != 0,
		GeneralProfileIdc:           psps.ProfileTierLevel.GeneralProfileIdc,
		GeneralProfileCompatibility: psps.ProfileTierLevel.GeneralProfileCompatibilityFlag,
		GeneralConstraintIndicator:  constraintIndicator,
		GeneralLevelIdc:             psps.ProfileTierLevel.GeneralLevelIdc,
		Reserved1:                   0b1111,
		// MinSpatialSegmentationIdc
		Reserved2: 0b111111,
		// ParallelismType
		Reserved3:            0b111111,
		ChromaFormatIdc:      uint8(psps.ChromaFormatIdc),
		Reserved4:            0b11111,
		BitDepthLumaMinus8:   uint8(psps.BitDepthLumaMinus8),
		Reserved5:            0b11111,
		BitDepthChromaMinus8: uint8(psps.BitDepthChromaMinus8),
		// AvgFrameRate
		// ConstantFrameRate
		NumTemporalLayers:  (psps.MaxSubLayersMinus1 + 1),
		TemporalIdNested:   boolToUint8(psps.TemporalIDNestingFlag),
		LengthSizeMinusOne: 3,
		NumOfNaluArrays:    3,
		NaluArrays: []mp4.HEVCNaluArray{
			{
				NaluType: byte(h265.NALUType_VPS_NUT),
				NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{
					Length:  uint16(len(vps)),
					NALUnit: vps,
				}},
			},
			{
				NaluType: byte(h265.NALUType_SPS_NUT),
				NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{
					Length:  uint16(len(sps)),
					NALUnit: sps,
				}},
			},
			{
				NaluType: byte(h265.NALUType_PPS_NUT),
				NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{
					Length:  uint16(len(pps)),
					NALUnit: pps,
				}},
			},
		},
	}
}

type dummyConn struct {
	rw io.ReadWriter

	bc  *bytecounter.ReadWriter
	mrw *message.ReadWriter
}

func (c *dummyConn) initialize() {
	c.bc = bytecounter.NewReadWriter(c.rw)
	c.mrw = message.NewReadWriter(c.bc, c.bc, false)
}

// BytesReceived returns the number of bytes received.
func (c *dummyConn) BytesReceived() uint64 {
	return c.bc.Reader.Count()
}

// BytesSent returns the number of bytes sent.
func (c *dummyConn) BytesSent() uint64 {
	return c.bc.Writer.Count()
}

func (c *dummyConn) Read() (message.Message, error) {
	return c.mrw.Read()
}

func (c *dummyConn) Write(msg message.Message) error {
	return c.mrw.Write(msg)
}

type decodedMessageConn struct {
	gortmplib.Conn
	msg message.Message
}

func (c *decodedMessageConn) Read() (message.Message, error) {
	if c.msg == nil {
		return nil, io.EOF
	}
	msg := c.msg
	c.msg = nil
	return msg, nil
}

func TestReadTracks(t *testing.T) {
	for _, ca := range []struct {
		name     string
		tracks   []*gortmplib.Track
		messages []message.Message
	}{
		{
			"h264 + aac",
			[]*gortmplib.Track{
				{Codec: testCodecH264},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.CodecH264),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(message.CodecMPEG4Audio),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				},
			},
		},
		{
			"h264",
			[]*gortmplib.Track{{Codec: testCodecH264}},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.CodecH264),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(0),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{1},
				},
			},
		},
		{
			"issue mediamtx/5105 (h265, codec id 12)",
			[]*gortmplib.Track{{Codec: testCodecH265}},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.CodecH265),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(0),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH265,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					HEVCConfig:      generateHvcC(t, testH265VPS, testH265SPS, testH265PPS),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH265,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{1},
				},
			},
		},
		{
			"issue mediamtx/386 (missing metadata, video + audio)",
			[]*gortmplib.Track{
				{Codec: testCodecH264},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				},
			},
		},
		{
			"issue mediamtx/3301 (metadata without tracks)",
			[]*gortmplib.Track{
				{Codec: testCodecH264},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "metadatacreator",
								Value: "Agora.io SDK",
							},
							{
								Key:   "encoder",
								Value: "Agora.io Encoder",
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				},
			},
		},
		{
			"issue mediamtx/386 (missing metadata, audio only)",
			[]*gortmplib.Track{
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:         2,
						SampleRate:   44100,
						ChannelCount: 2, //nolint:staticcheck
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeAU,
					AU:              []byte{1},
				},
			},
		},
		{
			"issue mediamtx/3414 (empty AAC config)",
			[]*gortmplib.Track{
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(0),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(message.CodecMPEG4Audio),
							},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig:       nil,
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeAU,
					AU:              []byte{1},
				},
			},
		},
		{
			"issue mediamtx/6132 (empty H264 config)",
			[]*gortmplib.Track{{Codec: testCodecH264}},
			[]message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       nil,
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{1},
				},
			},
		},
		{
			"issue mediamtx/2232 (xsplit broadcaster)",
			[]*gortmplib.Track{
				{Codec: testCodecH265},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: "hvc1",
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(0),
							},
						},
					},
				},
				&message.VideoExSequenceStart{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					HEVCConfig:      generateHvcC(t, testH265VPS, testH265SPS, testH265PPS),
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					Payload:         []byte{1},
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					DTS:             2 * time.Second,
					Payload:         []byte{1},
				},
			},
		},
		{
			"h265, obs 30.0",
			[]*gortmplib.Track{
				{Codec: testCodecH265},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.FourCCHEVC),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(0),
							},
						},
					},
				},
				&message.VideoExSequenceStart{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					HEVCConfig:      generateHvcC(t, testH265VPS, testH265SPS, testH265PPS),
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   6,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					Payload:         []byte{1},
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   6,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCHEVC,
					DTS:             2 * time.Second,
					Payload:         []byte{1},
				},
			},
		},
		{
			"av1, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.AV1{}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "duration",
								Value: float64(0),
							},
							{
								Key:   "width",
								Value: float64(1920),
							},
							{
								Key:   "height",
								Value: float64(1080),
							},
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "framerate",
								Value: float64(30),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.FourCCAV1),
							},
							{
								Key:   "encoder",
								Value: "Lavf60.10.101",
							},
							{
								Key:   "filesize",
								Value: float64(0),
							},
						},
					},
				},
				&message.VideoExSequenceStart{
					ChunkStreamID:   6,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCAV1,
					AV1Config: &mp4.Av1C{
						Marker:             0x1,
						Version:            0x1,
						SeqLevelIdx0:       0x8,
						ChromaSubsamplingX: 0x1,
						ChromaSubsamplingY: 0x1,
						ConfigOBUs:         []uint8{0xa, 0xb, 0x0, 0x0, 0x0, 0x42, 0xab, 0xbf, 0xc3, 0x70, 0xb, 0xe0, 0x1},
					},
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   6,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCAV1,
					Payload:         []byte{1},
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   6,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCAV1,
					DTS:             2 * time.Second,
					Payload:         []byte{1},
				},
			},
		},
		{
			"issue mediamtx/2289 (missing videocodecid)",
			[]*gortmplib.Track{
				{Codec: &codecs.H264{
					SPS: []byte{ //nolint:staticcheck
						0x67, 0x64, 0x00, 0x1f, 0xac, 0x2c, 0x6a, 0x81,
						0x40, 0x16, 0xe9, 0xb8, 0x28, 0x08, 0x2a, 0x00,
						0x00, 0x03, 0x00, 0x02, 0x00, 0x00, 0x03, 0x00,
						0xc9, 0x08,
					},
					PPS: []byte{0x68, 0xee, 0x31, 0xb2, 0x1b}, //nolint:staticcheck
					SPSs: [][]byte{{
						0x67, 0x64, 0x00, 0x1f, 0xac, 0x2c, 0x6a, 0x81,
						0x40, 0x16, 0xe9, 0xb8, 0x28, 0x08, 0x2a, 0x00,
						0x00, 0x03, 0x00, 0x02, 0x00, 0x00, 0x03, 0x00,
						0xc9, 0x08,
					}},
					PPSs: [][]byte{{0x68, 0xee, 0x31, 0xb2, 0x1b}},
				}},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    48000,
						ChannelConfig: 1,
						ChannelCount:  1, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "width",
								Value: float64(1280),
							},
							{
								Key:   "height",
								Value: float64(720),
							},
							{
								Key:   "framerate",
								Value: float64(30),
							},
							{
								Key:   "audiocodecid",
								Value: float64(10),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   0x15,
					MessageStreamID: 0x1000000,
					Codec:           0x7,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig: generateAvcC(t,
						[][]byte{{
							0x67, 0x64, 0x00, 0x1f, 0xac, 0x2c, 0x6a, 0x81,
							0x40, 0x16, 0xe9, 0xb8, 0x28, 0x08, 0x2a, 0x00,
							0x00, 0x03, 0x00, 0x02, 0x00, 0x00, 0x03, 0x00,
							0xc9, 0x08,
						}},
						[][]byte{{0x68, 0xee, 0x31, 0xb2, 0x1b}},
					),
				},
				&message.Audio{
					ChunkStreamID:   0x14,
					MessageStreamID: 0x1000000,
					Codec:           0xa,
					Rate:            0x3,
					Depth:           0x1,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: func() *mpeg4audio.AudioSpecificConfig {
						var conf mpeg4audio.AudioSpecificConfig
						err2 := conf.Unmarshal([]uint8{0x11, 0x88})
						require.NoError(t, err2)
						return &conf
					}(),
				},
				&message.Audio{
					ChunkStreamID:   0x14,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           0xa,
					Rate:            0x3,
					Depth:           0x1,
					IsStereo:        true,
					AACType:         message.AudioAACTypeAU,
					AU:              []uint8{0x11, 0x88},
				},
			},
		},
		{
			"issue mediamtx/2352 (streamlabs)",
			[]*gortmplib.Track{
				{Codec: testCodecH264},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   8,
					MessageStreamID: 0x1000000,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "audiodatarate",
								Value: float64(128),
							},
							{
								Key:   "framerate",
								Value: float64(30),
							},
							{
								Key:   "videocodecid",
								Value: float64(7),
							},
							{
								Key:   "videodatarate",
								Value: float64(2500),
							},
							{
								Key:   "audiocodecid",
								Value: float64(10),
							},
							{
								Key:   "height",
								Value: float64(720),
							},
							{
								Key:   "width",
								Value: float64(1280),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           0x7,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []uint8{5},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           0x7,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []uint8{5},
				},
			},
		},
		{
			"mpeg-1 audio, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.MPEG1Audio{}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{Key: "duration", Value: float64(0)},
							{Key: "audiocodecid", Value: float64(2)},
							{Key: "encoder", Value: "Lavf58.45.100"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG1Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG1Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
			},
		},
		{ //nolint:dupl
			"pcma, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.G711{
					MULaw:        false,
					ChannelCount: 1,
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{Key: "duration", Value: float64(0)},
							{Key: "audiocodecid", Value: float64(7)},
							{Key: "encoder", Value: "Lavf58.45.100"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecPCMA,
					Rate:            message.AudioRate5512,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecPCMA,
					Rate:            message.AudioRate5512,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
			},
		},
		{ //nolint:dupl
			"pcmu, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.G711{
					MULaw:        true,
					ChannelCount: 1,
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{Key: "duration", Value: float64(0)},
							{Key: "audiocodecid", Value: float64(8)},
							{Key: "encoder", Value: "Lavf58.45.100"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecPCMU,
					Rate:            message.AudioRate5512,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecPCMU,
					Rate:            message.AudioRate5512,
					Depth:           message.AudioDepth16,
					IsStereo:        false,
					AU:              []byte{1, 2, 3, 4},
				},
			},
		},
		{
			"lpcm, gstreamer",
			[]*gortmplib.Track{
				{Codec: &codecs.LPCM{
					BitDepth:     16,
					SampleRate:   44100,
					ChannelCount: 2,
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{Key: "duration", Value: float64(0)},
							{Key: "audiocodecid", Value: float64(3)},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecLPCM,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AU:              []byte{1, 2, 3, 4},
				},
				&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecLPCM,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AU:              []byte{1, 2, 3, 4},
				},
			},
		},
		{
			"h264+aac+aac, obs 31 vod track",
			[]*gortmplib.Track{
				{Codec: &codecs.H264{
					SPS: []byte{ //nolint:staticcheck
						0x67, 0x64, 0x00, 0x2a, 0xac, 0x2b, 0x20, 0x0f,
						0x00, 0x44, 0xfc, 0xb8, 0x0b, 0x50, 0x10, 0x10,
						0x14, 0x00, 0x00, 0x0f, 0xa0, 0x00, 0x07, 0x53,
						0x03, 0x80, 0x00, 0x00, 0x5b, 0x8d, 0x80, 0x00,
						0x0b, 0x71, 0xb1, 0xbb, 0xcb, 0x82, 0x80,
					},
					PPS: []byte{ //nolint:staticcheck
						0x68, 0xeb, 0x8f, 0x2c,
					},
					SPSs: [][]byte{{
						0x67, 0x64, 0x00, 0x2a, 0xac, 0x2b, 0x20, 0x0f,
						0x00, 0x44, 0xfc, 0xb8, 0x0b, 0x50, 0x10, 0x10,
						0x14, 0x00, 0x00, 0x0f, 0xa0, 0x00, 0x07, 0x53,
						0x03, 0x80, 0x00, 0x00, 0x5b, 0x8d, 0x80, 0x00,
						0x0b, 0x71, 0xb1, 0xbb, 0xcb, 0x82, 0x80,
					}},
					PPSs: [][]byte{{
						0x68, 0xeb, 0x8f, 0x2c,
					}},
				}},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    48000,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    48000,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{ //nolint:dupl
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.ECMAArray{
							{Key: "duration", Value: float64(0)},
							{Key: "fileSize", Value: float64(0)},
							{Key: "width", Value: float64(1920)},
							{Key: "height", Value: float64(1080)},
							{Key: "videocodecid", Value: float64(7)},
							{Key: "videodatarate", Value: float64(6000)},
							{Key: "framerate", Value: float64(60)},
							{Key: "audiocodecid", Value: float64(10)},
							{Key: "audiodatarate", Value: float64(160)},
							{Key: "audiosamplerate", Value: float64(48000)},
							{Key: "audiosamplesize", Value: float64(16)},
							{Key: "audiochannels", Value: float64(2)},
							{Key: "stereo", Value: true},
							{Key: "2.1", Value: false},
							{Key: "3.1", Value: false},
							{Key: "4.0", Value: false},
							{Key: "4.1", Value: false},
							{Key: "5.1", Value: false},
							{Key: "7.1", Value: false},
							{Key: "encoder", Value: "obs-output module (libobs version 31.0.0)"},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					Codec:           0xa,
					Rate:            0x3,
					Depth:           0x1,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: func() *mpeg4audio.AudioSpecificConfig {
						var conf mpeg4audio.AudioSpecificConfig
						err2 := conf.Unmarshal([]uint8{0x11, 0x90, 0x56, 0xe5, 0x0})
						require.NoError(t, err2)
						return &conf
					}(),
				},
				&message.Video{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					Codec:           0x7,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig: generateAvcC(t,
						[][]byte{{
							0x67, 0x64, 0x00, 0x2a, 0xac, 0x2b, 0x20, 0x0f,
							0x00, 0x44, 0xfc, 0xb8, 0x0b, 0x50, 0x10, 0x10,
							0x14, 0x00, 0x00, 0x0f, 0xa0, 0x00, 0x07, 0x53,
							0x03, 0x80, 0x00, 0x00, 0x5b, 0x8d, 0x80, 0x00,
							0x0b, 0x71, 0xb1, 0xbb, 0xcb, 0x82, 0x80,
						}},
						[][]byte{{0x68, 0xeb, 0x8f, 0x2c}},
					),
				},
				&message.AudioExMultitrack{
					MultitrackType: 0x0,
					TrackID:        0x1,
					Wrapped: &message.AudioExSequenceStart{
						ChunkStreamID:   0x4,
						MessageStreamID: 0x1000000,
						FourCC:          0x6d703461,
						AACConfig: &mpeg4audio.AudioSpecificConfig{
							Type:          mpeg4audio.ObjectTypeAACLC,
							SampleRate:    48000,
							ChannelConfig: 2,
							ChannelCount:  2, //nolint:staticcheck
						},
					},
				},
				&message.AudioExMultitrack{
					MultitrackType: 0x0,
					TrackID:        0x1,
					Wrapped: &message.AudioExCodedFrames{
						ChunkStreamID:   0x4,
						MessageStreamID: 0x1000000,
						FourCC:          0x6d703461,
						DTS:             2 * time.Second,
						Payload:         []byte{1},
					},
				},
			},
		},
		{
			"h264+h264+aac, obs 31 multitrack video",
			[]*gortmplib.Track{
				{Codec: &codecs.H264{
					SPS: []byte{ //nolint:staticcheck
						0x67, 0x64, 0x00, 0x2a, 0xac, 0x2c, 0xac, 0x07,
						0x80, 0x22, 0x7e, 0x5c, 0x05, 0xa8, 0x08, 0x08,
						0x0a, 0x00, 0x00, 0x07, 0xd0, 0x00, 0x03, 0xa9,
						0x81, 0xc0, 0x00, 0x00, 0x2d, 0xc6, 0xc0, 0x00,
						0x05, 0xb8, 0xd8, 0xdd, 0xe5, 0xc1, 0x40,
					},
					PPS: []byte{ //nolint:staticcheck
						0x68, 0xee, 0x3c, 0xb0,
					},
					SPSs: [][]byte{{
						0x67, 0x64, 0x00, 0x2a, 0xac, 0x2c, 0xac, 0x07,
						0x80, 0x22, 0x7e, 0x5c, 0x05, 0xa8, 0x08, 0x08,
						0x0a, 0x00, 0x00, 0x07, 0xd0, 0x00, 0x03, 0xa9,
						0x81, 0xc0, 0x00, 0x00, 0x2d, 0xc6, 0xc0, 0x00,
						0x05, 0xb8, 0xd8, 0xdd, 0xe5, 0xc1, 0x40,
					}},
					PPSs: [][]byte{{
						0x68, 0xee, 0x3c, 0xb0,
					}},
				}},
				{Codec: &codecs.H264{
					SPS: []byte{ //nolint:staticcheck
						0x67, 0x4d, 0x40, 0x1e, 0x96, 0x56, 0x05, 0x01,
						0x7f, 0xcb, 0x80, 0xb5, 0x01, 0x01, 0x01, 0x40,
						0x00, 0x00, 0xfa, 0x00, 0x00, 0x3a, 0x98, 0x38,
						0x00, 0x00, 0x7a, 0x10, 0x00, 0x0f, 0x42, 0x5b,
						0xbc, 0xb8, 0x28,
					},
					PPS: []byte{ //nolint:staticcheck
						0x68, 0xee, 0x3c, 0x80,
					},
					SPSs: [][]byte{{
						0x67, 0x4d, 0x40, 0x1e, 0x96, 0x56, 0x05, 0x01,
						0x7f, 0xcb, 0x80, 0xb5, 0x01, 0x01, 0x01, 0x40,
						0x00, 0x00, 0xfa, 0x00, 0x00, 0x3a, 0x98, 0x38,
						0x00, 0x00, 0x7a, 0x10, 0x00, 0x0f, 0x42, 0x5b,
						0xbc, 0xb8, 0x28,
					}},
					PPSs: [][]byte{{
						0x68, 0xee, 0x3c, 0x80,
					}},
				}},
				{Codec: &codecs.MPEG4Audio{
					Config: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    48000,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{ //nolint:dupl
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.ECMAArray{
							{Key: "duration", Value: float64(0)},
							{Key: "fileSize", Value: float64(0)},
							{Key: "width", Value: float64(1920)},
							{Key: "height", Value: float64(1080)},
							{Key: "videocodecid", Value: float64(7)},
							{Key: "videodatarate", Value: float64(6000)},
							{Key: "framerate", Value: float64(60)},
							{Key: "audiocodecid", Value: float64(10)},
							{Key: "audiodatarate", Value: float64(160)},
							{Key: "audiosamplerate", Value: float64(48000)},
							{Key: "audiosamplesize", Value: float64(16)},
							{Key: "audiochannels", Value: float64(2)},
							{Key: "stereo", Value: true},
							{Key: "2.1", Value: false},
							{Key: "3.1", Value: false},
							{Key: "4.0", Value: false},
							{Key: "4.1", Value: false},
							{Key: "5.1", Value: false},
							{Key: "7.1", Value: false},
							{Key: "encoder", Value: "obs-output module (libobs version 31.0.0)"},
						},
					},
				},
				&message.Audio{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					Codec:           0xa,
					Rate:            0x3,
					Depth:           0x1,
					IsStereo:        true,
					AACType:         0x0,
					AACConfig: func() *mpeg4audio.AudioSpecificConfig {
						var conf mpeg4audio.AudioSpecificConfig
						err2 := conf.Unmarshal([]uint8{0x11, 0x90, 0x56, 0xe5, 0x0})
						require.NoError(t, err2)
						return &conf
					}(),
				},
				&message.Video{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					Codec:           0x7,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      0x0,
					AVCConfig: generateAvcC(t,
						[][]byte{{
							0x67, 0x64, 0x00, 0x2a, 0xac, 0x2c, 0xac, 0x07,
							0x80, 0x22, 0x7e, 0x5c, 0x05, 0xa8, 0x08, 0x08,
							0x0a, 0x00, 0x00, 0x07, 0xd0, 0x00, 0x03, 0xa9,
							0x81, 0xc0, 0x00, 0x00, 0x2d, 0xc6, 0xc0, 0x00,
							0x05, 0xb8, 0xd8, 0xdd, 0xe5, 0xc1, 0x40,
						}},
						[][]byte{{0x68, 0xee, 0x3c, 0xb0}},
					),
				},
				&message.VideoExMultitrack{
					MultitrackType: 0x0,
					TrackID:        0x1,
					Wrapped: &message.VideoExSequenceStart{
						ChunkStreamID:   0x4,
						MessageStreamID: 0x1000000,
						FourCC:          0x61766331,
						AVCConfig: &mp4.AVCDecoderConfiguration{
							AnyTypeBox:                 mp4.AnyTypeBox{Type: mp4.BoxType{0x61, 0x76, 0x63, 0x43}},
							ConfigurationVersion:       0x1,
							Profile:                    0x4d,
							ProfileCompatibility:       0x40,
							Level:                      0x1e,
							Reserved:                   0x3f,
							LengthSizeMinusOne:         0x3,
							Reserved2:                  0x7,
							NumOfSequenceParameterSets: 0x1,
							SequenceParameterSets: []mp4.AVCParameterSet{
								{
									Length: 0x23,
									NALUnit: []uint8{
										0x67, 0x4d, 0x40, 0x1e, 0x96, 0x56, 0x05, 0x01,
										0x7f, 0xcb, 0x80, 0xb5, 0x01, 0x01, 0x01, 0x40,
										0x00, 0x00, 0xfa, 0x00, 0x00, 0x3a, 0x98, 0x38,
										0x00, 0x00, 0x7a, 0x10, 0x00, 0x0f, 0x42, 0x5b,
										0xbc, 0xb8, 0x28,
									},
								},
							},
							NumOfPictureParameterSets: 0x1,
							PictureParameterSets: []mp4.AVCParameterSet{
								{
									Length:  0x4,
									NALUnit: []uint8{0x68, 0xee, 0x3c, 0x80},
								},
							},
						},
					},
				},
				&message.VideoExMultitrack{
					MultitrackType: 0x0,
					TrackID:        0x1,
					Wrapped: &message.VideoExCodedFrames{
						ChunkStreamID:   0x4,
						DTS:             2 * time.Second,
						MessageStreamID: 0x1000000,
						FourCC:          0x61766331,
						PTSDelta:        100000000,
						Payload:         []byte{1},
					},
				},
			},
		},
		{
			"ac-3, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.AC3{
					SampleRate:   48000,
					ChannelCount: 3,
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.ECMAArray{
							{Key: "duration", Value: float64(0)},
							{Key: "audiodatarate", Value: float64(62.5)},
							{Key: "audiosamplerate", Value: float64(48000)},
							{Key: "audiosamplesize", Value: float64(16)},
							{Key: "stereo", Value: false},
							{Key: "audiocodecid", Value: float64(1.633889587e+09)},
							{Key: "encoder", Value: "Lavf61.9.102"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.AudioExSequenceStart{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					FourCC:          0x61632d33,
				},
				&message.AudioExMultichannelConfig{
					ChunkStreamID:     0x4,
					MessageStreamID:   0x1000000,
					FourCC:            0x61632d33,
					AudioChannelOrder: 0x1,
					ChannelCount:      0x3,
					AudioChannelFlags: 0x103,
				},
				&message.AudioExCodedFrames{ //nolint:dupl
					ChunkStreamID:   0x4,
					DTS:             0,
					MessageStreamID: 0x1000000,
					FourCC:          0x61632d33,
					Payload: []uint8{ //nolint:dupl
						0x0b, 0x77, 0x93, 0x98, 0x08, 0x40, 0x8b, 0xe1,
						0x03, 0xbe, 0x00, 0x43, 0x03, 0x03, 0x08, 0x60,
						0x60, 0x61, 0xfc, 0x3c, 0x3c, 0x3f, 0x5a, 0x1b,
						0xea, 0xee, 0x8b, 0xdc, 0x31, 0xd1, 0x7b, 0x86,
						0x7f, 0xce, 0xaf, 0x9f, 0x3e, 0x7c, 0xf9, 0xf3,
						0xe7, 0xcf, 0x9f, 0x19, 0x7f, 0x48, 0x20, 0x40,
						0x81, 0x20, 0x09, 0xe7, 0x57, 0xee, 0xa2, 0x1f,
						0xfb, 0xe8, 0x84, 0xf7, 0xd9, 0x27, 0x5d, 0x61,
						0x56, 0x70, 0xb6, 0xde, 0xa7, 0x4e, 0xb1, 0xd8,
						0xc6, 0xf1, 0x0a, 0xad, 0x2f, 0xd4, 0xc2, 0xf5,
						0x07, 0x31, 0x2b, 0x67, 0x2e, 0x19, 0x99, 0x09,
						0x83, 0xe6, 0x26, 0x9e, 0x75, 0x7e, 0xea, 0x21,
						0xff, 0xbe, 0x88, 0x4f, 0x7d, 0x92, 0x75, 0xd2,
						0xb3, 0x85, 0xb6, 0xf5, 0x3a, 0x75, 0x8d, 0xa6,
						0x37, 0x88, 0x49, 0x1c, 0x1a, 0x94, 0xe9, 0xf2,
						0x69, 0x0b, 0x27, 0xbf, 0xca, 0xef, 0xab, 0xbb,
						0x58, 0x31, 0x52, 0xa2, 0x42, 0xc9, 0xef, 0xf2,
						0xbb, 0xea, 0xee, 0xd6, 0x0c, 0x54, 0xa8, 0x01,
						0xa8, 0x10, 0x26, 0x03, 0xb3, 0x3f, 0x30, 0xf3,
						0xc1, 0xa8, 0x10, 0x26, 0x03, 0xb3, 0x3f, 0x30,
						0x91, 0xc1, 0x81, 0x31, 0x1f, 0x26, 0x01, 0x61,
						0x8c, 0x18, 0x6a, 0x21, 0x29, 0x20, 0x92, 0xd1,
						0x61, 0x8c, 0x18, 0x6a, 0x21, 0x29, 0x20, 0x91,
						0xc1, 0x81, 0x4f, 0x6b, 0x3f, 0x00, 0x32, 0x07,
						0xfc, 0x8a, 0x79, 0x62, 0x7a, 0x91, 0xe0, 0x32,
						0x07, 0xfc, 0x8a, 0x79, 0x62, 0x7a, 0x91, 0xc1,
						0x81, 0x36, 0xed, 0xa6, 0x06, 0xe1, 0x2b, 0xe2,
						0x4f, 0x56, 0x2f, 0x58, 0xc0, 0xf6, 0xe1, 0x2b,
						0xe2, 0x4f, 0x56, 0x2f, 0x58, 0x91, 0xc1, 0x81,
						0x35, 0xe9, 0x57, 0x06, 0x57, 0x87, 0xdd, 0xdf,
						0xce, 0x87, 0x51, 0x20, 0x06, 0x57, 0x87, 0xdd,
						0xdf, 0xce, 0x87, 0x50, 0x90, 0x00, 0x07, 0x6a,
					},
				},
				&message.AudioExCodedFrames{
					ChunkStreamID:   0x4,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					FourCC:          0x61632d33,
					Payload: []uint8{ //nolint:dupl
						0x0b, 0x77, 0x93, 0x98, 0x08, 0x40, 0x8b, 0xe1,
						0x03, 0xbe, 0x00, 0x43, 0x03, 0x03, 0x08, 0x60,
						0x60, 0x61, 0xfc, 0x3c, 0x3c, 0x3f, 0x5a, 0x1b,
						0xea, 0xee, 0x8b, 0xdc, 0x31, 0xd1, 0x7b, 0x86,
						0x7f, 0xce, 0xaf, 0x9f, 0x3e, 0x7c, 0xf9, 0xf3,
						0xe7, 0xcf, 0x9f, 0x19, 0x7f, 0x48, 0x20, 0x40,
						0x81, 0x20, 0x09, 0xe7, 0x57, 0xee, 0xa2, 0x1f,
						0xfb, 0xe8, 0x84, 0xf7, 0xd9, 0x27, 0x5d, 0x61,
						0x56, 0x70, 0xb6, 0xde, 0xa7, 0x4e, 0xb1, 0xd8,
						0xc6, 0xf1, 0x0a, 0xad, 0x2f, 0xd4, 0xc2, 0xf5,
						0x07, 0x31, 0x2b, 0x67, 0x2e, 0x19, 0x99, 0x09,
						0x83, 0xe6, 0x26, 0x9e, 0x75, 0x7e, 0xea, 0x21,
						0xff, 0xbe, 0x88, 0x4f, 0x7d, 0x92, 0x75, 0xd2,
						0xb3, 0x85, 0xb6, 0xf5, 0x3a, 0x75, 0x8d, 0xa6,
						0x37, 0x88, 0x49, 0x1c, 0x1a, 0x94, 0xe9, 0xf2,
						0x69, 0x0b, 0x27, 0xbf, 0xca, 0xef, 0xab, 0xbb,
						0x58, 0x31, 0x52, 0xa2, 0x42, 0xc9, 0xef, 0xf2,
						0xbb, 0xea, 0xee, 0xd6, 0x0c, 0x54, 0xa8, 0x01,
						0xa8, 0x10, 0x26, 0x03, 0xb3, 0x3f, 0x30, 0xf3,
						0xc1, 0xa8, 0x10, 0x26, 0x03, 0xb3, 0x3f, 0x30,
						0x91, 0xc1, 0x81, 0x31, 0x1f, 0x26, 0x01, 0x61,
						0x8c, 0x18, 0x6a, 0x21, 0x29, 0x20, 0x92, 0xd1,
						0x61, 0x8c, 0x18, 0x6a, 0x21, 0x29, 0x20, 0x91,
						0xc1, 0x81, 0x4f, 0x6b, 0x3f, 0x00, 0x32, 0x07,
						0xfc, 0x8a, 0x79, 0x62, 0x7a, 0x91, 0xe0, 0x32,
						0x07, 0xfc, 0x8a, 0x79, 0x62, 0x7a, 0x91, 0xc1,
						0x81, 0x36, 0xed, 0xa6, 0x06, 0xe1, 0x2b, 0xe2,
						0x4f, 0x56, 0x2f, 0x58, 0xc0, 0xf6, 0xe1, 0x2b,
						0xe2, 0x4f, 0x56, 0x2f, 0x58, 0x91, 0xc1, 0x81,
						0x35, 0xe9, 0x57, 0x06, 0x57, 0x87, 0xdd, 0xdf,
						0xce, 0x87, 0x51, 0x20, 0x06, 0x57, 0x87, 0xdd,
						0xdf, 0xce, 0x87, 0x50, 0x90, 0x00, 0x07, 0x6a,
					},
				},
			},
		},
		{
			"opus, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.Opus{
					IDHeader: &opus.IDHeader{
						Version:             0x1,
						ChannelCount:        2,
						PreSkip:             14337,
						InputSampleRate:     3227320320,
						ChannelMappingTable: []uint8{},
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.ECMAArray{
							{Key: "duration", Value: float64(0)},
							{Key: "audiodatarate", Value: float64(62.5)},
							{Key: "audiosamplerate", Value: float64(48000)},
							{Key: "audiosamplesize", Value: float64(16)},
							{Key: "stereo", Value: false},
							{Key: "audiocodecid", Value: float64(1.332770163e+09)},
							{Key: "encoder", Value: "Lavf61.9.102"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.AudioExSequenceStart{
					ChunkStreamID:   0x4,
					MessageStreamID: 0x1000000,
					FourCC:          0x4f707573,
					OpusConfig: &opus.IDHeader{
						Version:              0x1,
						ChannelCount:         0x2,
						PreSkip:              0x3801,
						InputSampleRate:      0xc05d0000,
						OutputGain:           0x0,
						ChannelMappingFamily: 0x0,
						ChannelMappingTable:  []uint8{},
					},
				},
				&message.AudioExMultichannelConfig{
					ChunkStreamID:     0x4,
					MessageStreamID:   0x1000000,
					FourCC:            0x4f707573,
					AudioChannelOrder: 0x1,
					ChannelCount:      0x2,
					AudioChannelFlags: 0x03,
				},
				&message.AudioExCodedFrames{ //nolint:dupl
					ChunkStreamID:   0x4,
					DTS:             0,
					MessageStreamID: 0x1000000,
					FourCC:          0x4f707573,
					Payload: []uint8{ //nolint:dupl
						0xdc, 0xb4, 0x06, 0xa0, 0x80, 0x22, 0x38, 0x7d,
						0x05, 0x32, 0x20, 0xdc, 0xd5, 0xea, 0x34, 0xa6,
						0xd3, 0xd9, 0x21, 0xee, 0x94, 0x5f, 0x16, 0xce,
						0xb7, 0x43, 0x24, 0xa2, 0x5a, 0x9d, 0x6b, 0x01,
						0x00, 0x38, 0x03, 0xcb, 0x7f, 0x71, 0x27, 0x9b,
						0x78, 0x49, 0xa3, 0x03, 0xcb, 0xdf, 0x6c, 0x8f,
						0xc9, 0x6a, 0x50, 0x58, 0x41, 0xa7, 0xe7, 0xa9,
						0xa1, 0xcd, 0x7f, 0x18, 0x25, 0x3a, 0x56, 0x9a,
						0x50, 0x9e, 0x05, 0x2b, 0x0b, 0xb4, 0xc2, 0xca,
						0xb2, 0x68, 0x06, 0x26, 0x0e, 0xab, 0x2a, 0x3e,
						0x4e, 0x63, 0xbc, 0xa3, 0x50, 0xce, 0x18, 0xc1,
						0x63, 0xf6, 0xac, 0x56, 0x35, 0x68, 0x41, 0xaa,
						0x07, 0x15, 0x81, 0xd2, 0x67, 0xd8, 0x74, 0xe1,
						0x2d, 0x55, 0x29, 0x8d, 0x49, 0xb5, 0xb9, 0xa1,
						0xec, 0x88, 0x7d, 0x12, 0xff, 0x08, 0xb7, 0xc2,
						0x4a, 0x32, 0x6b, 0xe1, 0xb9, 0xa4, 0x59, 0x04,
						0xdd, 0xf6, 0x17, 0x67, 0x22, 0x36, 0xc3, 0x3d,
						0xc8, 0x37, 0xa3, 0x43, 0xdd, 0xec, 0x1c, 0x1f,
						0x54, 0x4f, 0xce, 0x08, 0x92, 0x1d, 0xee, 0x84,
						0xaf, 0x7c, 0xd7, 0x8a, 0x68, 0x83, 0x36, 0x78,
						0x5a, 0x61, 0x32, 0x38, 0x50, 0x78, 0x4f, 0xcf,
						0x26, 0x97, 0x0b, 0x90, 0x0c, 0xce, 0x13, 0x1b,
						0x74, 0xfb, 0xbb, 0x4a, 0x42, 0xab, 0xe2, 0x3c,
						0xf7, 0xd4, 0x8a, 0x02, 0x53, 0x22, 0x5c, 0xf6,
						0x06, 0x97, 0xe0, 0x3d, 0xdd, 0x65, 0x8b, 0x38,
						0x23, 0x56, 0x5c, 0x46, 0x3d, 0xd6, 0x88, 0x22,
						0x96, 0x93, 0x10, 0x35, 0x17, 0xd2, 0xf6, 0x3e,
						0x7f, 0x01, 0xf0, 0xf0, 0xfd, 0xf6, 0x00, 0xac,
						0x63, 0x1d, 0xba, 0xa9, 0x02, 0xc2, 0x53, 0xd4,
						0x64, 0x9c, 0xf0, 0x91, 0x8c, 0x45, 0x8a, 0xe1,
						0x42, 0x2d, 0x20, 0x1b, 0x37, 0x68, 0x1b, 0x37,
						0x4b, 0xf2, 0x02, 0x92, 0x95, 0x2a, 0x5f, 0x79,
					},
				},
				&message.AudioExCodedFrames{
					ChunkStreamID:   0x4,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					FourCC:          0x4f707573,
					Payload: []uint8{
						0xdc, 0xb1, 0xa4, 0x8c, 0xcc, 0x5c, 0x50, 0xe7,
						0x15, 0x1e, 0x33, 0x13, 0x87, 0x83, 0x39, 0xfc,
						0x7b, 0x8f, 0x58, 0x16, 0xa5, 0x34, 0xca, 0xcf,
						0x2e, 0x39, 0xa3, 0x5a, 0xff, 0xf6, 0x87, 0x00,
						0x51, 0x04, 0xd0, 0xa0, 0x95, 0x84, 0x0a, 0x56,
						0x62, 0xc4, 0xd2, 0xaf, 0x43, 0xaa, 0x09, 0x40,
						0x41, 0xfa, 0x57, 0xbf, 0x3d, 0x57, 0xcf, 0x77,
						0x41, 0xd5, 0x6f, 0x43, 0x87, 0xe8, 0x76, 0x9f,
						0xb8, 0x05, 0x1b, 0x39, 0xd9, 0xc2, 0x86, 0xe0,
						0xa0, 0xde, 0x33, 0xca, 0x47, 0x66, 0x35, 0xcf,
						0xd5, 0xc2, 0x04, 0xfa, 0x56, 0xc5, 0x63, 0x9a,
						0xd0, 0xbb, 0x07, 0x93, 0x87, 0x70, 0x68, 0x1c,
						0xa0, 0x6a, 0xe0, 0x09, 0xd0, 0x2f, 0x06, 0xa6,
						0x81, 0xb6, 0x12, 0x5f, 0x67, 0x8d, 0x64, 0xea,
						0xd8, 0x50, 0x54, 0x05, 0x49, 0x3f, 0x6d, 0x56,
						0x11, 0xab, 0x29, 0x6c, 0x77, 0x1a, 0xb8, 0x1c,
						0x0d, 0xd4, 0x3a, 0x10, 0x40, 0xf1, 0xd5, 0x9c,
						0x52, 0xba, 0xc8, 0x88, 0x67, 0xad, 0x96, 0xd9,
						0xd9, 0xf8, 0xb2, 0xaf, 0xce, 0x5f, 0xea, 0x96,
						0xcd, 0xcf, 0x96, 0x78, 0x3c, 0x5c, 0x9b, 0x3e,
						0x27, 0xd0, 0xec, 0xb7, 0x7d, 0x82, 0x4b, 0x70,
						0x48, 0xd2, 0xbc, 0x88, 0x53, 0xca, 0x0d, 0x4b,
						0x17, 0x46, 0x66, 0x73, 0x03, 0x23, 0x00, 0xe9,
						0x4f, 0xa6, 0x96, 0x8a, 0x0a, 0x64, 0x36, 0xfc,
						0xa9, 0x5f, 0x5c, 0xd3, 0x25, 0x2f, 0x22, 0x8c,
						0x71, 0xe4, 0x8b, 0xe5, 0x2e, 0xf9, 0x7f, 0xf7,
						0xfb, 0x7b, 0x49, 0x68, 0x00, 0x2a, 0xd7, 0x94,
						0x01, 0x99, 0xce, 0x5e, 0xec, 0x64, 0x63, 0xb9,
					},
				},
			},
		},
		{
			"flac, ffmpeg",
			[]*gortmplib.Track{
				{Codec: &codecs.FLAC{
					StreamInfo: &flac.StreamInfo{
						MinBlockSize: 4096,
						MaxBlockSize: 4096,
						SampleRate:   44100,
						ChannelCount: 2,
						BitDepth:     16,
					},
				}},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.ECMAArray{
							{Key: "duration", Value: float64(0)},
							{Key: "audiodatarate", Value: float64(0)},
							{Key: "audiosamplerate", Value: float64(44100)},
							{Key: "audiosamplesize", Value: float64(16)},
							{Key: "stereo", Value: true},
							{Key: "audiocodecid", Value: float64(message.FourCCFLAC)},
							{Key: "encoder", Value: "Lavf61.9.102"},
							{Key: "filesize", Value: float64(0)},
						},
					},
				},
				&message.AudioExSequenceStart{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCFLAC,
					FlacConfig: &flac.StreamInfo{
						MinBlockSize: 4096,
						MaxBlockSize: 4096,
						SampleRate:   44100,
						ChannelCount: 2,
						BitDepth:     16,
					},
				},
				&message.AudioExCodedFrames{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             0,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCFLAC,
					Payload:         []byte{1, 2, 3, 4},
				},
				&message.AudioExCodedFrames{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					FourCC:          message.FourCCFLAC,
					Payload:         []byte{1, 2, 3, 4},
				},
			},
		},
		{
			"issue mediamtx/3802 (double video config)",
			[]*gortmplib.Track{
				{Codec: testCodecH264},
			},
			[]message.Message{
				&message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 1,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{
								Key:   "videodatarate",
								Value: float64(0),
							},
							{
								Key:   "videocodecid",
								Value: float64(message.CodecH264),
							},
							{
								Key:   "audiodatarate",
								Value: float64(0),
							},
							{
								Key:   "audiocodecid",
								Value: float64(0),
							},
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{1},
				},
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var buf bytes.Buffer
			bc := bytecounter.NewReadWriter(&buf)
			mrw := message.NewReadWriter(bc, bc, true)

			for _, msg := range ca.messages {
				err := mrw.Write(msg)
				require.NoError(t, err)
			}

			c := &dummyConn{
				rw: &buf,
			}
			c.initialize()

			r := &gortmplib.Reader{
				Conn: c,
			}
			err := r.Initialize()
			require.NoError(t, err)

			tracks := r.Tracks()
			require.Equal(t, ca.tracks, tracks)
		})
	}
}

func TestReadTracksErrors(t *testing.T) {
	for _, ca := range []struct {
		name     string
		errMsg   string
		messages []message.Message
	}{
		{
			"video multitrack coded frames without sequence start",
			"video track 1 not configured",
			[]message.Message{
				&message.VideoExMultitrack{
					MultitrackType: 0,
					TrackID:        1,
					Wrapped: &message.VideoExCodedFrames{
						ChunkStreamID:   message.VideoChunkStreamID,
						MessageStreamID: 0x1000000,
						FourCC:          message.FourCCAVC,
						DTS:             0,
						Payload:         []byte{1},
					},
				},
				&message.VideoExMultitrack{
					MultitrackType: 0,
					TrackID:        1,
					Wrapped: &message.VideoExCodedFrames{
						ChunkStreamID:   message.VideoChunkStreamID,
						MessageStreamID: 0x1000000,
						FourCC:          message.FourCCAVC,
						DTS:             2 * time.Second,
						Payload:         []byte{1},
					},
				},
			},
		},
		{
			"audio multitrack sequence start without coded frames",
			"audio track 1 not configured",
			[]message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					PacketType:      message.VideoPacketTypeAU,
					DTS:             0,
					AU:              []byte{1},
				},
				&message.AudioExMultitrack{
					MultitrackType: 0,
					TrackID:        1,
					Wrapped: &message.AudioExSequenceStart{
						ChunkStreamID:   message.AudioChunkStreamID,
						MessageStreamID: 0x1000000,
						FourCC:          message.FourCCMP4A,
						AACConfig: &mpeg4audio.AudioSpecificConfig{
							Type:          mpeg4audio.ObjectTypeAACLC,
							SampleRate:    48000,
							ChannelConfig: 2,
							ChannelCount:  2, //nolint:staticcheck
						},
					},
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					PacketType:      message.VideoPacketTypeAU,
					DTS:             2 * time.Second,
					AU:              []byte{1},
				},
			},
		},
		{
			"h264 config with an empty pps",
			"unable to parse H264 config: H264 parameters not provided",
			[]message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, [][]byte{testCodecH264.PPSs[0], {}}),
				},
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var buf bytes.Buffer
			bc := bytecounter.NewReadWriter(&buf)
			mrw := message.NewReadWriter(bc, bc, true)

			for _, msg := range ca.messages {
				err := mrw.Write(msg)
				require.NoError(t, err)
			}

			c := &dummyConn{rw: &buf}
			c.initialize()

			r := &gortmplib.Reader{Conn: c}
			err := r.Initialize()
			require.EqualError(t, err, ca.errMsg)
		})
	}
}

func TestReaderH264SeparateSEI(t *testing.T) {
	messages := []message.Message{
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0, 0, 0, 2, 6, 1},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0, 0, 0, 2, 6, 2},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0, 0, 0, 2, 5, 3},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             3 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0, 0, 0, 2, 6, 4},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             3 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0, 0, 0, 2, 6, 5},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             3 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeEOS,
		},
	}

	var buf bytes.Buffer
	bc := bytecounter.NewReadWriter(&buf)
	mrw := message.NewReadWriter(bc, bc, true)

	for _, msg := range messages {
		err := mrw.Write(msg)
		require.NoError(t, err)
	}

	c := &dummyConn{rw: &buf}
	c.initialize()

	r := &gortmplib.Reader{Conn: c}
	err := r.Initialize()
	require.NoError(t, err)

	var received []struct {
		pts time.Duration
		dts time.Duration
		au  [][]byte
	}

	r.OnDataH264(r.Tracks()[0], func(pts time.Duration, dts time.Duration, au [][]byte) {
		received = append(received, struct {
			pts time.Duration
			dts time.Duration
			au  [][]byte
		}{pts, dts, au})
	})

	for {
		err = r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
	}

	require.Equal(t, []struct {
		pts time.Duration
		dts time.Duration
		au  [][]byte
	}{
		{0, 0, [][]byte{testCodecH264.SPSs[0], testCodecH264.PPSs[0]}},
		{2 * time.Second, 2 * time.Second, [][]byte{{6, 1}, {6, 2}, {5, 3}}},
		{3 * time.Second, 3 * time.Second, [][]byte{{6, 4}, {6, 5}}},
	}, received)
}

func TestReaderH264SeparateSEILimits(t *testing.T) {
	t.Run("NALU count", func(t *testing.T) {
		messages := make([]message.Message, 0, h264.MaxNALUsPerAccessUnit+2)

		messages = append(messages, &message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		})

		for range h264.MaxNALUsPerAccessUnit + 1 {
			messages = append(messages, &message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             2 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				PacketType:      message.VideoPacketTypeAU,
				AU:              []byte{0, 0, 0, 2, 6, 1},
			})
		}

		var buf bytes.Buffer
		bc := bytecounter.NewReadWriter(&buf)
		mrw := message.NewReadWriter(bc, bc, true)
		for _, msg := range messages {
			err := mrw.Write(msg)
			require.NoError(t, err)
		}

		c := &dummyConn{rw: &buf}
		c.initialize()

		r := &gortmplib.Reader{Conn: c}
		err := r.Initialize()
		require.NoError(t, err)
		r.OnDataH264(r.Tracks()[0], func(time.Duration, time.Duration, [][]byte) {})

		for range messages {
			err = r.Read()
		}

		require.EqualError(t, err, "H264 NALU count (51) exceeds maximum allowed (50)")
	})

	t.Run("access unit size", func(t *testing.T) {
		sei := make([]byte, h264.MaxAccessUnitSize)
		sei[0] = byte(h264.NALUTypeSEI)
		avcc, err := h264.AVCC{sei}.Marshal()
		require.NoError(t, err)

		messages := []message.Message{
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeConfig,
				AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
			},
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             2 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				PacketType:      message.VideoPacketTypeAU,
				AU:              avcc,
			},
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             2 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				PacketType:      message.VideoPacketTypeAU,
				AU:              []byte{0, 0, 0, 2, 6, 1},
			},
		}

		var buf bytes.Buffer
		bc := bytecounter.NewReadWriter(&buf)
		mrw := message.NewReadWriter(bc, bc, true)
		for _, msg := range messages {
			err = mrw.Write(msg)
			require.NoError(t, err)
		}

		c := &dummyConn{rw: &buf}
		c.initialize()

		r := &gortmplib.Reader{Conn: c}
		err = r.Initialize()
		require.NoError(t, err)
		r.OnDataH264(r.Tracks()[0], func(time.Duration, time.Duration, [][]byte) {})

		for range messages {
			err = r.Read()
		}

		require.EqualError(t, err,
			"H264 access unit size (8388610) is too big, maximum is 8388608")
	})
}

func TestReaderRewind(t *testing.T) {
	messages := []message.Message{
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             100 * time.Millisecond,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             200 * time.Millisecond,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeInterFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeInterFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
	}

	var buf bytes.Buffer
	bc := bytecounter.NewReadWriter(&buf)
	mrw := message.NewReadWriter(bc, bc, true)

	for _, msg := range messages {
		err := mrw.Write(msg)
		require.NoError(t, err)
	}

	c := &dummyConn{
		rw: &buf,
	}
	c.initialize()

	r := &gortmplib.Reader{
		Conn: c,
	}

	err := r.Initialize()
	require.NoError(t, err)

	tracks := r.Tracks()
	require.Equal(t, []*gortmplib.Track{{Codec: testCodecH264}}, tracks)

	receivedCount := 0
	r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, _ [][]byte) {
		receivedCount++
	})

	for {
		err = r.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Error(err)
		}
	}

	require.Equal(t, 4, receivedCount)
}

func TestReaderOptionalCallbacks(t *testing.T) {
	var buf bytes.Buffer
	bc := bytecounter.NewReadWriter(&buf)
	mrw := message.NewReadWriter(bc, bc, true)

	for _, msg := range []message.Message{
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		},
		&message.Audio{
			ChunkStreamID:   message.AudioChunkStreamID,
			DTS:             100 * time.Millisecond,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecPCMA,
			AU:              []byte{0xd5},
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
	} {
		require.NoError(t, mrw.Write(msg))
	}

	c := &dummyConn{rw: &buf}
	c.initialize()

	r := &gortmplib.Reader{Conn: c}
	require.NoError(t, r.Initialize())

	tracks := r.Tracks()
	require.Len(t, tracks, 2)
	require.NoError(t, r.Read())
	require.NoError(t, r.Read())

	var received [][]byte
	r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, au [][]byte) {
		received = au
	})
	require.NoError(t, r.Read())
	require.Equal(t, [][]byte{{0x09, 0xf0}}, received)
	require.ErrorIs(t, r.Read(), io.EOF)
}

func TestReaderEmptyH264Config(t *testing.T) {
	messages := []message.Message{
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       nil,
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
	}

	var buf bytes.Buffer
	bc := bytecounter.NewReadWriter(&buf)
	mrw := message.NewReadWriter(bc, bc, true)

	for _, msg := range messages {
		err := mrw.Write(msg)
		require.NoError(t, err)
	}

	c := &dummyConn{rw: &buf}
	c.initialize()

	r := &gortmplib.Reader{Conn: c}
	err := r.Initialize()
	require.NoError(t, err)

	tracks := r.Tracks()
	require.Equal(t, []*gortmplib.Track{{Codec: testCodecH264}}, tracks)

	receivedCount := 0
	r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, _ [][]byte) {
		receivedCount++
	})

	for {
		err = r.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Error(err)
		}
	}

	require.Equal(t, 2, receivedCount)
}

func TestReaderH265RejectsMultipleParameterSets(t *testing.T) {
	for i, name := range []string{"VPS", "SPS", "PPS"} {
		for _, layout := range []string{"one array", "two arrays"} {
			t.Run(name+"/"+layout, func(t *testing.T) {
				hvcc := generateHvcC(t, testH265VPS, testH265SPS, testH265PPS)
				errText := "multiple H265 parameters are not supported"
				if layout == "one array" {
					arr := &hvcc.NaluArrays[i]
					arr.Nalus = append(arr.Nalus, arr.Nalus[0])
					arr.NumNalus++
				} else {
					hvcc.NaluArrays = append(hvcc.NaluArrays, hvcc.NaluArrays[i])
					hvcc.NumOfNaluArrays++
					errText = "multiple H265 " + name + " are not supported"
				}

				for _, msg := range []message.Message{
					&message.Video{
						ChunkStreamID:   message.VideoChunkStreamID,
						MessageStreamID: 0x1000000,
						Codec:           message.CodecH265,
						FrameType:       message.VideoFrameTypeKeyFrame,
						PacketType:      message.VideoPacketTypeConfig,
						HEVCConfig:      hvcc,
					},
					&message.VideoExSequenceStart{
						ChunkStreamID:   message.VideoChunkStreamID,
						MessageStreamID: 0x1000000,
						FrameType:       message.VideoFrameTypeKeyFrame,
						FourCC:          message.FourCCHEVC,
						HEVCConfig:      hvcc,
					},
				} {
					c := &dummyConn{rw: &bytes.Buffer{}}
					c.initialize()
					require.NoError(t, c.Write(msg))

					r := &gortmplib.Reader{Conn: c}
					require.EqualError(t, r.Initialize(), "unable to parse H265 config: "+errText)

					// Bypass wire decoding to exercise the reader's own validation.
					r = &gortmplib.Reader{Conn: &decodedMessageConn{msg: msg}}
					require.EqualError(t, r.Initialize(), "multiple H265 parameters are not supported")
				}
			})
		}
	}
}

func TestReaderH264MultipleParameterSets(t *testing.T) {
	pps := [][]byte{testCodecH264.PPSs[0], {0x68, 0x53, 0x8f, 0x20}} // the second one has ID 1
	avcc := generateAvcC(t, testCodecH264.SPSs, pps)

	for _, ca := range []struct {
		name     string
		configAU bool // the configuration is passed to OnDataH264
		messages []message.Message
	}{
		{
			"video",
			true,
			[]message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       avcc,
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
				},
			},
		},
		{
			"video ex sequence start",
			false,
			[]message.Message{
				&message.VideoExSequenceStart{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					FrameType:       message.VideoFrameTypeKeyFrame,
					FourCC:          message.FourCCAVC,
					AVCConfig:       avcc,
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					FrameType:       message.VideoFrameTypeKeyFrame,
					FourCC:          message.FourCCAVC,
					Payload:         []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
				},
				&message.VideoExCodedFrames{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					FrameType:       message.VideoFrameTypeKeyFrame,
					FourCC:          message.FourCCAVC,
					Payload:         []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
				},
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var buf bytes.Buffer
			bc := bytecounter.NewReadWriter(&buf)
			mrw := message.NewReadWriter(bc, bc, true)

			for _, msg := range ca.messages {
				err := mrw.Write(msg)
				require.NoError(t, err)
			}

			c := &dummyConn{rw: &buf}
			c.initialize()

			r := &gortmplib.Reader{Conn: c}
			err := r.Initialize()
			require.NoError(t, err)

			tracks := r.Tracks()
			require.Equal(t, []*gortmplib.Track{{Codec: &codecs.H264{
				SPS:  testCodecH264.SPSs[0], //nolint:staticcheck
				PPS:  pps[0],                //nolint:staticcheck
				SPSs: testCodecH264.SPSs,
				PPSs: pps,
			}}}, tracks)

			var aus [][][]byte
			r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, au [][]byte) {
				aus = append(aus, au)
			})

			for {
				err = r.Read()
				if err != nil {
					require.ErrorIs(t, err, io.EOF)
					break
				}
			}

			require.NotEmpty(t, aus)
			if ca.configAU {
				require.Equal(t, [][]byte{testCodecH264.SPSs[0], pps[0], pps[1]}, aus[0])
			}
		})
	}
}

func TestReaderCommandFramesAndEmptyAudio(t *testing.T) {
	messages := []message.Message{
		&message.Audio{
			ChunkStreamID:   message.AudioChunkStreamID,
			MessageStreamID: 0x1000000,
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeCommand,
			Command:         message.VideoCommandStartSeek,
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeConfig,
			AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             1 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeCommand,
			Command:         message.VideoCommandStartSeek,
		},
		&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			DTS:             2 * time.Second,
			MessageStreamID: 0x1000000,
			Codec:           message.CodecH264,
			FrameType:       message.VideoFrameTypeKeyFrame,
			PacketType:      message.VideoPacketTypeAU,
			AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
		},
	}

	var buf bytes.Buffer
	bc := bytecounter.NewReadWriter(&buf)
	mrw := message.NewReadWriter(bc, bc, true)

	for _, msg := range messages {
		err := mrw.Write(msg)
		require.NoError(t, err)
	}

	c := &dummyConn{rw: &buf}
	c.initialize()

	r := &gortmplib.Reader{Conn: c}
	err := r.Initialize()
	require.NoError(t, err)

	tracks := r.Tracks()
	require.Equal(t, []*gortmplib.Track{{Codec: testCodecH264}}, tracks)

	receivedCount := 0
	r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, _ [][]byte) {
		receivedCount++
	})

	for {
		err = r.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Error(err)
		}
	}

	require.Equal(t, 2, receivedCount)
}

func TestReaderEmptyH26xConfigNALUs(t *testing.T) {
	t.Run("H264 first", func(t *testing.T) {
		messages := []message.Message{
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeConfig,
				AVCConfig: &mp4.AVCDecoderConfiguration{ // <avcc/>
					AnyTypeBox:                 mp4.AnyTypeBox{Type: mp4.BoxTypeAvcC()},
					ConfigurationVersion:       0x1,
					Profile:                    0x4d,
					ProfileCompatibility:       0x40,
					Level:                      0x1e,
					Reserved:                   0x3f,
					LengthSizeMinusOne:         0x3,
					Reserved2:                  0x7,
					NumOfSequenceParameterSets: 1,
					SequenceParameterSets:      []mp4.AVCParameterSet{{NALUnit: nil}},
					NumOfPictureParameterSets:  1,
					PictureParameterSets:       []mp4.AVCParameterSet{{NALUnit: nil}},
				},
			},
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             2 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeAU,
				AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
			},
		}

		var buf bytes.Buffer
		bc := bytecounter.NewReadWriter(&buf)
		mrw := message.NewReadWriter(bc, bc, true)

		for _, msg := range messages {
			err := mrw.Write(msg)
			require.NoError(t, err)
		}

		c := &dummyConn{rw: &buf}
		c.initialize()

		r := &gortmplib.Reader{Conn: c}
		err := r.Initialize()
		require.EqualError(t, err, "unable to parse H264 config: H264 parameters not provided")
	})

	t.Run("H264 following", func(t *testing.T) {
		messages := []message.Message{
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeConfig,
				AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
			},
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             2 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeAU,
				AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
			},
			&message.Video{
				ChunkStreamID:   message.VideoChunkStreamID,
				DTS:             3 * time.Second,
				MessageStreamID: 0x1000000,
				Codec:           message.CodecH264,
				FrameType:       message.VideoFrameTypeKeyFrame,
				PacketType:      message.VideoPacketTypeConfig,
				AVCConfig: &mp4.AVCDecoderConfiguration{
					AnyTypeBox:                 mp4.AnyTypeBox{Type: mp4.BoxTypeAvcC()},
					ConfigurationVersion:       0x1,
					Profile:                    0x4d,
					ProfileCompatibility:       0x40,
					Level:                      0x1e,
					Reserved:                   0x3f,
					LengthSizeMinusOne:         0x3,
					Reserved2:                  0x7,
					NumOfSequenceParameterSets: 1,
					SequenceParameterSets:      []mp4.AVCParameterSet{{NALUnit: nil}},
					NumOfPictureParameterSets:  1,
					PictureParameterSets:       []mp4.AVCParameterSet{{NALUnit: nil}},
				},
			},
		}

		var buf bytes.Buffer
		bc := bytecounter.NewReadWriter(&buf)
		mrw := message.NewReadWriter(bc, bc, true)

		for _, msg := range messages {
			err := mrw.Write(msg)
			require.NoError(t, err)
		}

		c := &dummyConn{rw: &buf}
		c.initialize()

		r := &gortmplib.Reader{Conn: c}
		err := r.Initialize()
		require.NoError(t, err)

		tracks := r.Tracks()
		require.Equal(t, []*gortmplib.Track{{Codec: testCodecH264}}, tracks)

		receivedCount := 0
		r.OnDataH264(tracks[0], func(_ time.Duration, _ time.Duration, _ [][]byte) {
			receivedCount++
		})

		for {
			err = r.Read()
			if err != nil {
				require.EqualError(t, err, "unable to parse H264 config: H264 parameters not provided")
				break
			}
		}

		require.Equal(t, 2, receivedCount)
	})
}

func TestReaderUnpublish(t *testing.T) {
	for _, ca := range []string{
		"FCUnpublish",
		"deleteStream",
		"closeStream",
	} {
		t.Run(ca, func(t *testing.T) {
			var buf bytes.Buffer
			bc := bytecounter.NewReadWriter(&buf)
			mrw := message.NewReadWriter(bc, bc, true)

			for _, msg := range []message.Message{
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeConfig,
					AVCConfig:       generateAvcC(t, testCodecH264.SPSs, testCodecH264.PPSs),
				},
				&message.Video{
					ChunkStreamID:   message.VideoChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecH264,
					FrameType:       message.VideoFrameTypeKeyFrame,
					PacketType:      message.VideoPacketTypeAU,
					AU:              []byte{0x00, 0x00, 0x00, 0x02, 0x09, 0xf0},
				},
				&message.CommandAMF0{
					ChunkStreamID:   3,
					MessageStreamID: 0x1000000,
					Name:            ca,
					CommandID:       5,
					Arguments:       []any{nil, float64(1)},
				},
			} {
				err := mrw.Write(msg)
				require.NoError(t, err)
			}

			c := &dummyConn{
				rw: &buf,
			}
			c.initialize()

			r := &gortmplib.Reader{
				Conn: c,
			}
			err := r.Initialize()
			require.NoError(t, err)

			r.OnDataH264(r.Tracks()[0], func(_ time.Duration, _ time.Duration, _ [][]byte) {})

			for {
				err = r.Read()
				if err != nil {
					break
				}
			}
			require.ErrorAs(t, err, &liberrors.ErrReaderUnpublished{})
			require.EqualError(t, err, "stream unpublished")
		})
	}
}
