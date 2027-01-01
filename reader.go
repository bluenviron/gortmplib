package gortmplib

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/av1"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"

	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/liberrors"
	"github.com/bluenviron/gortmplib/pkg/message"
)

const (
	analyzePeriod = 2 * time.Second
)

// OnDataAV1Func is the prototype of the callback passed to OnDataAV1().
// tu (temporal unit) is guaranteed to contain at least 1 element, each with at least 1 byte.
type OnDataAV1Func func(pts time.Duration, tu [][]byte)

// OnDataVP9Func is the prototype of the callback passed to OnDataVP9().
// frame is guaranteed to contain at least 1 byte.
type OnDataVP9Func func(pts time.Duration, frame []byte)

// OnDataH26xFunc is the prototype of the callback passed to OnDataH26x().
// au (access unit) is guaranteed to contain at least 1 element, each with at least 1 byte.
type OnDataH26xFunc func(pts time.Duration, dts time.Duration, au [][]byte)

// OnDataOpusFunc is the prototype of the callback passed to OnDataOpus().
// packet is guaranteed to contain at least 1 byte.
type OnDataOpusFunc func(pts time.Duration, packet []byte)

// OnDataFLACFunc is the prototype of the callback passed to OnDataFLAC().
// frame is guaranteed to contain at least 1 byte.
type OnDataFLACFunc func(pts time.Duration, frame []byte)

// OnDataMPEG4AudioFunc is the prototype of the callback passed to OnDataMPEG4Audio().
// au is guaranteed to contain at least 1 byte.
type OnDataMPEG4AudioFunc func(pts time.Duration, au []byte)

// OnDataMPEG1AudioFunc is the prototype of the callback passed to OnDataMPEG1Audio().
// frame is guaranteed to contain at least 1 byte.
type OnDataMPEG1AudioFunc func(pts time.Duration, frame []byte)

// OnDataAC3Func is the prototype of the callback passed to OnDataAC3().
// frame is guaranteed to contain at least 1 byte.
type OnDataAC3Func func(pts time.Duration, frame []byte)

// OnDataG711Func is the prototype of the callback passed to OnDataG711().
// samples is guaranteed to contain at least 1 byte.
type OnDataG711Func func(pts time.Duration, samples []byte)

// OnDataLPCMFunc is the prototype of the callback passed to OnDataLPCM().
// samples is guaranteed to contain at least 1 byte.
type OnDataLPCMFunc func(pts time.Duration, samples []byte)

// h265ParamsFromHvcC extracts exactly one VPS, SPS and PPS from a configuration record.
func h265ParamsFromHvcC(hvcc *mp4.HvcC) ([]byte, []byte, []byte, error) {
	var vps, sps, pps []byte

	for _, arr := range hvcc.NaluArrays {
		var param *[]byte
		switch h265.NALUType(arr.NaluType) {
		case h265.NALUType_VPS_NUT:
			param = &vps
		case h265.NALUType_SPS_NUT:
			param = &sps
		case h265.NALUType_PPS_NUT:
			param = &pps
		default:
			continue
		}

		if len(arr.Nalus) > 1 || *param != nil {
			return nil, nil, nil, fmt.Errorf("multiple H265 parameters are not supported")
		}
		if len(arr.Nalus) == 0 || len(arr.Nalus[0].NALUnit) == 0 {
			return nil, nil, nil, fmt.Errorf("H265 parameter not provided")
		}
		*param = arr.Nalus[0].NALUnit
	}

	if vps == nil || sps == nil || pps == nil {
		return nil, nil, nil, fmt.Errorf("H265 parameters not provided")
	}

	return vps, sps, pps, nil
}

// h264ParamsFromAvcC returns every SPS and every PPS of a configuration record.
func h264ParamsFromAvcC(avcc *mp4.AVCDecoderConfiguration) ([][]byte, [][]byte) {
	spss := make([][]byte, len(avcc.SequenceParameterSets))
	for i, ps := range avcc.SequenceParameterSets {
		spss[i] = ps.NALUnit
	}

	ppss := make([][]byte, len(avcc.PictureParameterSets))
	for i, ps := range avcc.PictureParameterSets {
		ppss[i] = ps.NALUnit
	}

	return spss, ppss
}

func audioTrackFromData(msg *message.Audio) (*Track, error) {
	switch msg.Codec {
	case message.CodecMPEG1Audio:
		return &Track{Codec: &codecs.MPEG1Audio{}}, nil

	case message.CodecPCMA:
		return &Track{Codec: &codecs.G711{
			MULaw: false,
			ChannelCount: func() int {
				if msg.IsStereo {
					return 2
				}
				return 1
			}(),
		}}, nil

	case message.CodecPCMU:
		return &Track{Codec: &codecs.G711{
			MULaw: true,
			ChannelCount: func() int {
				if msg.IsStereo {
					return 2
				}
				return 1
			}(),
		}}, nil

	case message.CodecLPCM:
		return &Track{Codec: &codecs.LPCM{
			BitDepth: func() int {
				if msg.Depth == message.AudioDepth16 {
					return 16
				}
				return 8
			}(),
			SampleRate: audioRateRTMPToInt(msg.Rate),
			ChannelCount: func() int {
				if msg.IsStereo {
					return 2
				}
				return 1
			}(),
		}}, nil

	default:
		panic("should not happen")
	}
}

func videoTrackFromSequenceStart(msg *message.VideoExSequenceStart) (*Track, error) {
	switch msg.FourCC {
	case message.FourCCAV1:
		// parse sequence header and metadata contained in ConfigOBUs, but do not use them
		var tu av1.Bitstream
		err := tu.Unmarshal(msg.AV1Config.ConfigOBUs)
		if err != nil {
			return nil, fmt.Errorf("invalid AV1 configuration: %w", err)
		}

		return &Track{Codec: &codecs.AV1{}}, nil

	case message.FourCCVP9:
		return &Track{Codec: &codecs.VP9{}}, nil

	case message.FourCCHEVC:
		vps, sps, pps, err := h265ParamsFromHvcC(msg.HEVCConfig)
		if err != nil {
			return nil, err
		}

		return &Track{Codec: &codecs.H265{
			VPSs: [][]byte{vps},
			SPSs: [][]byte{sps},
			PPSs: [][]byte{pps},
			VPS:  vps, //nolint:staticcheck
			SPS:  sps, //nolint:staticcheck
			PPS:  pps, //nolint:staticcheck
		}}, nil

	case message.FourCCAVC:
		// SPS, PPS are guaranteed to be present by message.VideoExSequenceStart
		spss, ppss := h264ParamsFromAvcC(msg.AVCConfig)

		return &Track{Codec: &codecs.H264{
			SPSs: spss,
			PPSs: ppss,
			SPS:  spss[0], //nolint:staticcheck
			PPS:  ppss[0], //nolint:staticcheck
		}}, nil

	default:
		panic("should not happen")
	}
}

func audioTrackFromExtendedMessages(
	sequenceStart *message.AudioExSequenceStart,
	frames *message.AudioExCodedFrames,
) (*Track, error) {
	if frames.FourCC != message.FourCCMP3 {
		if sequenceStart == nil {
			return nil, fmt.Errorf("sequence start not received")
		}
		if sequenceStart.FourCC != frames.FourCC {
			return nil, fmt.Errorf("AudioExSequenceStart FourCC and AudioExCodedFrames are different")
		}
	}

	switch frames.FourCC {
	case message.FourCCOpus:
		if len(frames.Payload) < 1 {
			return nil, fmt.Errorf("invalid Opus frame")
		}

		return &Track{Codec: &codecs.Opus{
			IDHeader: sequenceStart.OpusConfig,
		}}, nil

	case message.FourCCFLAC:
		return &Track{Codec: &codecs.FLAC{
			StreamInfo: sequenceStart.FlacConfig,
		}}, nil

	case message.FourCCMP4A:
		return &Track{Codec: &codecs.MPEG4Audio{
			Config: sequenceStart.AACConfig,
		}}, nil

	case message.FourCCMP3:
		return &Track{Codec: &codecs.MPEG1Audio{}}, nil

	case message.FourCCAC3:
		if len(frames.Payload) < 6 {
			return nil, fmt.Errorf("invalid AC-3 frame")
		}

		var syncInfo ac3.SyncInfo
		err := syncInfo.Unmarshal(frames.Payload)
		if err != nil {
			return nil, fmt.Errorf("invalid AC-3 frame: %w", err)
		}

		var bsi ac3.BSI
		err = bsi.Unmarshal(frames.Payload[5:])
		if err != nil {
			return nil, fmt.Errorf("invalid AC-3 frame: %w", err)
		}

		return &Track{Codec: &codecs.AC3{
			SampleRate:   syncInfo.SampleRate(),
			ChannelCount: bsi.ChannelCount(),
		}}, nil

	default:
		panic("should not happen")
	}
}

func sortedKeys(m map[uint8]*Track) []int {
	ret := make([]int, len(m))
	i := 0
	for k := range m {
		ret[i] = int(k)
		i++
	}
	sort.Ints(ret)
	return ret
}

func h264AUIsStandaloneSEI(au [][]byte) bool {
	return len(au) == 1 && h264.NALUType(au[0][0]&0x1F) == h264.NALUTypeSEI
}

func h264AUSize(au [][]byte) int {
	size := 0
	for _, nalu := range au {
		size += len(nalu)
	}
	return size
}

// Reader provides functions to read incoming data.
type Reader struct {
	Conn Conn

	videoTracks          map[uint8]*Track
	audioTracks          map[uint8]*Track
	onVideoData          map[uint8]func(message.Message) error
	onVideoDataFinalizer map[uint8]func()
	onAudioData          map[uint8]func(message.Message) error
}

// Initialize initializes Reader.
func (r *Reader) Initialize() error {
	if sc, ok := r.Conn.(*ServerConn); ok && !sc.actionAccepted {
		err := sc.AcceptAction()
		if err != nil {
			return err
		}
	}

	rc := &rewindableConn{Conn: r.Conn}
	r.Conn = rc

	var err error
	r.videoTracks, r.audioTracks, err = r.readTracks()
	if err != nil {
		return err
	}

	rc.Rewind()

	r.onVideoData = make(map[uint8]func(message.Message) error, len(r.videoTracks))
	for id := range r.videoTracks {
		r.onVideoData[id] = func(message.Message) error { return nil }
	}
	r.onVideoDataFinalizer = make(map[uint8]func())

	r.onAudioData = make(map[uint8]func(message.Message) error, len(r.audioTracks))
	for id := range r.audioTracks {
		r.onAudioData[id] = func(message.Message) error { return nil }
	}

	return nil
}

func (r *Reader) readTracks() (map[uint8]*Track, map[uint8]*Track, error) {
	firstReceived := false
	var startTime time.Duration
	var curTime time.Duration

	videoTracks := make(map[uint8]*Track)
	audioTracks := make(map[uint8]*Track)

	handleVideoSequenceStart := func(trackID uint8, msg *message.VideoExSequenceStart) error {
		if videoTracks[trackID] != nil {
			if _, ok := videoTracks[trackID].Codec.(*codecs.H265); ok && msg.FourCC == message.FourCCHEVC {
				return nil
			}
			return fmt.Errorf("video track %d already setupped", trackID)
		}

		var err error
		videoTracks[trackID], err = videoTrackFromSequenceStart(msg)
		if err != nil {
			return err
		}

		return nil
	}

	handleVideoExCodedFrames := func(_ uint8, msg *message.VideoExCodedFrames) error {
		if !firstReceived {
			firstReceived = true
			startTime = msg.DTS
		}
		curTime = msg.DTS
		return nil
	}

	handleVideoExFramesX := func(_ uint8, msg *message.VideoExFramesX) error {
		if !firstReceived {
			firstReceived = true
			startTime = msg.DTS
		}
		curTime = msg.DTS
		return nil
	}

	audioSequenceStarts := make(map[uint8]*message.AudioExSequenceStart)

	handleAudioSequenceStart := func(trackID uint8, msg *message.AudioExSequenceStart) error {
		if audioSequenceStarts[trackID] != nil {
			return fmt.Errorf("audio track %d already setupped", trackID)
		}

		audioSequenceStarts[trackID] = msg
		return nil
	}

	handleAudioCodedFrames := func(trackID uint8, msg *message.AudioExCodedFrames) error {
		if !firstReceived {
			firstReceived = true
			startTime = msg.DTS
		}
		curTime = msg.DTS

		if audioTracks[trackID] != nil {
			return nil
		}

		var err error
		audioTracks[trackID], err = audioTrackFromExtendedMessages(audioSequenceStarts[trackID], msg)
		if err != nil {
			return err
		}

		return nil
	}

	for {
		msg, err := r.Conn.Read()
		if err != nil {
			return nil, nil, err
		}

		switch msg := msg.(type) {
		case *message.Video:
			if msg.FrameType == message.VideoFrameTypeCommand {
				continue
			}

			if !firstReceived {
				firstReceived = true
				startTime = msg.DTS
			}
			curTime = msg.DTS

			if msg.PacketType == message.VideoPacketTypeConfig && videoTracks[0] == nil {
				switch msg.Codec {
				case message.CodecH264:
					if msg.AVCConfig != nil {
						// SPS, PPS are guaranteed to be present by message.Video
						spss, ppss := h264ParamsFromAvcC(msg.AVCConfig)

						videoTracks[0] = &Track{Codec: &codecs.H264{
							SPSs: spss,
							PPSs: ppss,
							SPS:  spss[0], //nolint:staticcheck
							PPS:  ppss[0], //nolint:staticcheck
						}}
					}

				case message.CodecH265:
					var vps, sps, pps []byte
					vps, sps, pps, err = h265ParamsFromHvcC(msg.HEVCConfig)
					if err != nil {
						return nil, nil, err
					}

					videoTracks[0] = &Track{Codec: &codecs.H265{
						VPSs: [][]byte{vps},
						SPSs: [][]byte{sps},
						PPSs: [][]byte{pps},
						VPS:  vps, //nolint:staticcheck
						SPS:  sps, //nolint:staticcheck
						PPS:  pps, //nolint:staticcheck
					}}
				}
			}

		case *message.VideoExSequenceStart:
			err = handleVideoSequenceStart(0, msg)
			if err != nil {
				return nil, nil, err
			}

		case *message.VideoExCodedFrames:
			err = handleVideoExCodedFrames(0, msg)
			if err != nil {
				return nil, nil, err
			}

		case *message.VideoExFramesX:
			err = handleVideoExFramesX(0, msg)
			if err != nil {
				return nil, nil, err
			}

		case *message.VideoExMultitrack:
			if _, ok := videoTracks[msg.TrackID]; !ok {
				videoTracks[msg.TrackID] = nil
			}

			switch wmsg := msg.Wrapped.(type) {
			case *message.VideoExSequenceStart:
				err = handleVideoSequenceStart(msg.TrackID, wmsg)
				if err != nil {
					return nil, nil, err
				}

			case *message.VideoExCodedFrames:
				err = handleVideoExCodedFrames(msg.TrackID, wmsg)
				if err != nil {
					return nil, nil, err
				}

			case *message.VideoExFramesX:
				err = handleVideoExFramesX(msg.TrackID, wmsg)
				if err != nil {
					return nil, nil, err
				}
			}

		case *message.Audio:
			if msg.Codec == 0 {
				continue
			}

			if !firstReceived {
				firstReceived = true
				startTime = msg.DTS
			}
			curTime = msg.DTS

			if audioTracks[0] == nil {
				if msg.Codec == message.CodecMPEG4Audio {
					if msg.AACType == message.AudioAACTypeConfig {
						if msg.AACConfig != nil {
							audioTracks[0] = &Track{Codec: &codecs.MPEG4Audio{
								Config: msg.AACConfig,
							}}
						}
					}
				} else {
					audioTracks[0], err = audioTrackFromData(msg)
					if err != nil {
						return nil, nil, err
					}
				}
			}

		case *message.AudioExSequenceStart:
			err = handleAudioSequenceStart(0, msg)
			if err != nil {
				return nil, nil, err
			}

		case *message.AudioExCodedFrames:
			err = handleAudioCodedFrames(0, msg)
			if err != nil {
				return nil, nil, err
			}

		case *message.AudioExMultitrack:
			if _, ok := audioTracks[msg.TrackID]; !ok {
				audioTracks[msg.TrackID] = nil
			}

			switch wmsg := msg.Wrapped.(type) {
			case *message.AudioExSequenceStart:
				err = handleAudioSequenceStart(msg.TrackID, wmsg)
				if err != nil {
					return nil, nil, err
				}

			case *message.AudioExCodedFrames:
				err = handleAudioCodedFrames(msg.TrackID, wmsg)
				if err != nil {
					return nil, nil, err
				}
			}
		}

		if (curTime - startTime) >= analyzePeriod {
			break
		}
	}

	if len(videoTracks) == 0 && len(audioTracks) == 0 {
		return nil, nil, fmt.Errorf("no tracks found")
	}

	for id, track := range videoTracks {
		if track == nil {
			return nil, nil, fmt.Errorf("video track %d not configured", id)
		}
	}

	for id, track := range audioTracks {
		if track == nil {
			return nil, nil, fmt.Errorf("audio track %d not configured", id)
		}
	}

	return videoTracks, audioTracks, nil
}

// Tracks returns detected tracks
func (r *Reader) Tracks() []*Track {
	ret := make([]*Track, len(r.videoTracks)+len(r.audioTracks))
	i := 0

	for _, k := range sortedKeys(r.videoTracks) {
		ret[i] = r.videoTracks[uint8(k)]
		i++
	}
	for _, k := range sortedKeys(r.audioTracks) {
		ret[i] = r.audioTracks[uint8(k)]
		i++
	}

	return ret
}

func (r *Reader) videoTrackID(t *Track) uint8 {
	for id, track := range r.videoTracks {
		if track == t {
			return id
		}
	}
	return 255
}

func (r *Reader) audioTrackID(t *Track) uint8 {
	for id, track := range r.audioTracks {
		if track == t {
			return id
		}
	}
	return 255
}

// OnDataAV1 sets a callback that is called when AV1 data is received.
func (r *Reader) OnDataAV1(track *Track, cb OnDataAV1Func) {
	r.onVideoData[r.videoTrackID(track)] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.VideoExFramesX:
			var tu av1.Bitstream
			err := tu.Unmarshal(msg.Payload)
			if err != nil {
				return fmt.Errorf("unable to decode bitstream: %w", err)
			}

			cb(msg.DTS, tu)

		case *message.VideoExCodedFrames:
			var tu av1.Bitstream
			err := tu.Unmarshal(msg.Payload)
			if err != nil {
				return fmt.Errorf("unable to decode bitstream: %w", err)
			}

			cb(msg.DTS+msg.PTSDelta, tu)
		}
		return nil
	}
}

// OnDataVP9 sets a callback that is called when VP9 data is received.
func (r *Reader) OnDataVP9(track *Track, cb OnDataVP9Func) {
	r.onVideoData[r.videoTrackID(track)] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.VideoExFramesX:
			cb(msg.DTS, msg.Payload)

		case *message.VideoExCodedFrames:
			cb(msg.DTS+msg.PTSDelta, msg.Payload)
		}
		return nil
	}
}

// OnDataH265 sets a callback that is called when H265 data is received.
func (r *Reader) OnDataH265(track *Track, cb OnDataH26xFunc) {
	initial := track.Codec.(*codecs.H265)
	vps, sps, pps := initial.VPS, initial.SPS, initial.PPS
	var pending [][]byte
	onEnhancedFrame := func(pts, dts time.Duration, au [][]byte) {
		if pending != nil {
			if !bytes.Equal(vps, pending[0]) || !bytes.Equal(sps, pending[1]) || !bytes.Equal(pps, pending[2]) {
				vps, sps, pps = pending[0], pending[1], pending[2]
				au = append(pending, au...)
			}
			pending = nil
		}
		for _, nalu := range au {
			var parameterSet *[]byte
			switch h265.NALUType((nalu[0] >> 1) & 0x3F) {
			case h265.NALUType_VPS_NUT:
				parameterSet = &vps
			case h265.NALUType_SPS_NUT:
				parameterSet = &sps
			case h265.NALUType_PPS_NUT:
				parameterSet = &pps
			default:
				continue
			}
			if !bytes.Equal(*parameterSet, nalu) {
				*parameterSet = bytes.Clone(nalu)
			}
		}

		cb(pts, dts, au)
	}

	r.onVideoData[r.videoTrackID(track)] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.Video:
			switch msg.PacketType {
			case message.VideoPacketTypeConfig:
				if msg.HEVCConfig != nil {
					vps, sps, pps, err := h265ParamsFromHvcC(msg.HEVCConfig)
					if err != nil {
						return err
					}
					cb(msg.DTS+msg.PTSDelta, msg.DTS, [][]byte{vps, sps, pps})
				}

			case message.VideoPacketTypeAU:
				var au h264.AVCC
				err := au.Unmarshal(msg.AU)
				if err != nil {
					if errors.Is(err, h264.ErrAVCCNoNALUs) {
						return nil
					}
					return fmt.Errorf("unable to decode AVCC: %w", err)
				}

				cb(msg.DTS+msg.PTSDelta, msg.DTS, au)
			}

			return nil

		case *message.VideoExSequenceStart:
			if msg.FourCC != message.FourCCHEVC {
				return nil
			}
			vps, sps, pps, err := h265FindParams(msg.HEVCConfig)
			if err != nil {
				return err
			}
			pending = [][]byte{vps, sps, pps}
			return nil

		case *message.VideoExFramesX:
			var au h264.AVCC
			err := au.Unmarshal(msg.Payload)
			if err != nil {
				if errors.Is(err, h264.ErrAVCCNoNALUs) {
					return nil
				}
				return fmt.Errorf("unable to decode AVCC: %w", err)
			}

			onEnhancedFrame(msg.DTS, msg.DTS, au)

		case *message.VideoExCodedFrames:
			var au h264.AVCC
			err := au.Unmarshal(msg.Payload)
			if err != nil {
				if errors.Is(err, h264.ErrAVCCNoNALUs) {
					return nil
				}
				return fmt.Errorf("unable to decode AVCC: %w", err)
			}

			onEnhancedFrame(msg.DTS+msg.PTSDelta, msg.DTS, au)
		}
		return nil
	}
}

// OnDataH264 sets a callback that is called when H264 data is received.
func (r *Reader) OnDataH264(track *Track, cb OnDataH26xFunc) {
	var pendingAU [][]byte
	var pendingPTS time.Duration
	var pendingDTS time.Duration

	flushPending := func() {
		if pendingAU != nil {
			cb(pendingPTS, pendingDTS, pendingAU)
			pendingAU = nil
		}
	}

	processAU := func(pts time.Duration, dts time.Duration, au [][]byte) error {
		// DJI drones often send standalone SEI NALUs
		// which should be part of the same access unit of following NALUs.
		// Merge them together.
		if h264AUIsStandaloneSEI(au) {
			if pendingAU != nil && (pendingPTS != pts || pendingDTS != dts) {
				flushPending()
			}

			if (len(pendingAU) + len(au)) > h264.MaxNALUsPerAccessUnit {
				return fmt.Errorf("H264 NALU count (%d) exceeds maximum allowed (%d)",
					len(pendingAU)+len(au), h264.MaxNALUsPerAccessUnit)
			}

			if (h264AUSize(pendingAU) + h264AUSize(au)) > h264.MaxAccessUnitSize {
				return fmt.Errorf("H264 access unit size (%d) is too big, maximum is %d",
					h264AUSize(pendingAU)+h264AUSize(au), h264.MaxAccessUnitSize)
			}

			if pendingAU == nil {
				pendingPTS = pts
				pendingDTS = dts
			}
			pendingAU = append(pendingAU, au...)
			return nil
		}

		if pendingAU != nil {
			if pendingPTS == pts && pendingDTS == dts {
				if (len(pendingAU) + len(au)) > h264.MaxNALUsPerAccessUnit {
					return fmt.Errorf("H264 NALU count (%d) exceeds maximum allowed (%d)",
						len(pendingAU)+len(au), h264.MaxNALUsPerAccessUnit)
				}

				if (h264AUSize(pendingAU) + h264AUSize(au)) > h264.MaxAccessUnitSize {
					return fmt.Errorf("H264 access unit size (%d) is too big, maximum is %d",
						h264AUSize(pendingAU)+h264AUSize(au), h264.MaxAccessUnitSize)
				}

				au = append(pendingAU, au...)
				pendingAU = nil
			} else {
				flushPending()
			}
		}

		cb(pts, dts, au)
		return nil
	}

	trackID := r.videoTrackID(track)
	r.onVideoDataFinalizer[trackID] = flushPending
	r.onVideoData[trackID] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.Video:
			switch msg.PacketType {
			case message.VideoPacketTypeConfig:
				flushPending()

				if msg.AVCConfig != nil {
					// SPS, PPS are guaranteed to be present by message.Video
					sps, pps := h264ParamsFromAvcC(msg.AVCConfig)
					cb(msg.DTS+msg.PTSDelta, msg.DTS, slices.Concat(sps, pps))
				}

			case message.VideoPacketTypeAU:
				var au h264.AVCC
				err := au.Unmarshal(msg.AU)
				if err != nil {
					if errors.Is(err, h264.ErrAVCCNoNALUs) {
						return nil
					}
					return fmt.Errorf("unable to decode AVCC: %w", err)
				}

				err = processAU(msg.DTS+msg.PTSDelta, msg.DTS, au)
				if err != nil {
					return err
				}

			case message.VideoPacketTypeEOS:
				flushPending()
			}

			return nil

		case *message.VideoExFramesX:
			var au h264.AVCC
			err := au.Unmarshal(msg.Payload)
			if err != nil {
				if errors.Is(err, h264.ErrAVCCNoNALUs) {
					return nil
				}
				return fmt.Errorf("unable to decode AVCC: %w", err)
			}

			err = processAU(msg.DTS, msg.DTS, au)
			if err != nil {
				return err
			}

		case *message.VideoExCodedFrames:
			var au h264.AVCC
			err := au.Unmarshal(msg.Payload)
			if err != nil {
				if errors.Is(err, h264.ErrAVCCNoNALUs) {
					return nil
				}
				return fmt.Errorf("unable to decode AVCC: %w", err)
			}

			err = processAU(msg.DTS+msg.PTSDelta, msg.DTS, au)
			if err != nil {
				return err
			}
		}
		return nil
	}
}

// OnDataOpus sets a callback that is called when Opus data is received.
func (r *Reader) OnDataOpus(track *Track, cb OnDataOpusFunc) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		if msg, ok := msg.(*message.AudioExCodedFrames); ok {
			cb(msg.DTS, msg.Payload)
		}
		return nil
	}
}

// OnDataFLAC sets a callback that is called when FLAC data is received.
func (r *Reader) OnDataFLAC(track *Track, cb OnDataFLACFunc) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		if msg, ok := msg.(*message.AudioExCodedFrames); ok {
			cb(msg.DTS, msg.Payload)
		}
		return nil
	}
}

// OnDataMPEG4Audio sets a callback that is called when MPEG-4 Audio data is received.
func (r *Reader) OnDataMPEG4Audio(track *Track, cb OnDataMPEG4AudioFunc) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.Audio:
			cb(msg.DTS, msg.AU)

		case *message.AudioExCodedFrames:
			cb(msg.DTS, msg.Payload)
		}
		return nil
	}
}

// OnDataMPEG1Audio sets a callback that is called when MPEG-1 Audio data is received.
func (r *Reader) OnDataMPEG1Audio(track *Track, cb OnDataMPEG1AudioFunc) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		switch msg := msg.(type) {
		case *message.Audio:
			cb(msg.DTS, msg.AU)

		case *message.AudioExCodedFrames:
			cb(msg.DTS, msg.Payload)
		}
		return nil
	}
}

// OnDataAC3 sets a callback that is called when AC-3 data is received.
func (r *Reader) OnDataAC3(track *Track, cb OnDataAC3Func) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		if msg, ok := msg.(*message.AudioExCodedFrames); ok {
			cb(msg.DTS, msg.Payload)
		}
		return nil
	}
}

// OnDataG711 sets a callback that is called when G711 data is received.
func (r *Reader) OnDataG711(track *Track, cb OnDataG711Func) {
	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		if msg, ok := msg.(*message.Audio); ok {
			cb(msg.DTS, msg.AU)
		}
		return nil
	}
}

// OnDataLPCM sets a callback that is called when LPCM data is received.
func (r *Reader) OnDataLPCM(track *Track, cb OnDataLPCMFunc) {
	codec := track.Codec.(*codecs.LPCM)
	bitDepth := codec.BitDepth

	r.onAudioData[r.audioTrackID(track)] = func(msg message.Message) error {
		if msg, ok := msg.(*message.Audio); ok {
			if bitDepth == 16 {
				// convert from little endian to big endian
				le := len(msg.AU)
				for i := 0; i+2 <= le; i += 2 {
					msg.AU[i], msg.AU[i+1] = msg.AU[i+1], msg.AU[i]
				}
			}

			cb(msg.DTS, msg.AU)
		}
		return nil
	}
}

// Read reads data.
func (r *Reader) Read() error {
	msg, err := r.Conn.Read()
	if err != nil {
		for _, finalizer := range r.onVideoDataFinalizer {
			finalizer()
		}
		return err
	}

	if video, ok := msg.(*message.Video); ok && video.FrameType == message.VideoFrameTypeCommand {
		return nil
	}

	switch msg := msg.(type) {
	case *message.CommandAMF0:
		switch msg.Name {
		case "FCUnpublish", "deleteStream", "closeStream":
			return liberrors.ErrReaderUnpublished{}
		}

	case *message.Video, *message.VideoExCodedFrames, *message.VideoExFramesX, *message.VideoExSequenceStart:
		if r.videoTracks[0] == nil {
			return fmt.Errorf("received a packet for video track 0, but track is not set up")
		}

		return r.onVideoData[0](msg)

	case *message.Audio:
		if msg.Codec == 0 {
			return nil
		}

		if r.audioTracks[0] == nil {
			return fmt.Errorf("received a packet for audio track 0, but track is not set up")
		}

		if len(msg.AU) == 0 {
			return nil
		}

		return r.onAudioData[0](msg)

	case *message.AudioExCodedFrames:
		if r.audioTracks[0] == nil {
			return fmt.Errorf("received a packet for audio track 0, but track is not set up")
		}

		return r.onAudioData[0](msg)

	case *message.VideoExMultitrack:
		switch wmsg := msg.Wrapped.(type) {
		case *message.VideoExCodedFrames, *message.VideoExFramesX, *message.VideoExSequenceStart:
			if r.videoTracks[msg.TrackID] == nil {
				return fmt.Errorf("received a packet for video track %d, but track is not set up", msg.TrackID)
			}

			return r.onVideoData[msg.TrackID](wmsg)
		}

	case *message.AudioExMultitrack:
		if wmsg, ok := msg.Wrapped.(*message.AudioExCodedFrames); ok {
			if r.audioTracks[msg.TrackID] == nil {
				return fmt.Errorf("received a packet for audio track %d, but track is not set up", msg.TrackID)
			}

			return r.onAudioData[msg.TrackID](wmsg)
		}
	}

	return nil
}
