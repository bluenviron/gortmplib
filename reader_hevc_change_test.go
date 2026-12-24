package gortmplib_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/message"
)

func TestReaderEnhancedHEVCConfigurationChange(t *testing.T) {
	for _, ca := range []struct {
		name         string
		trackID      uint8
		beforeChange time.Duration
		change       time.Duration
	}{
		{"single track", 0, 3 * time.Second, 4 * time.Second},
		{"multitrack", 2, 3 * time.Second, 4 * time.Second},
		{"change during track discovery", 0, 500 * time.Millisecond, time.Second},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var wire bytes.Buffer
			conn := &dummyConn{rw: &wire}
			conn.initialize()

			write := func(msg message.Message) {
				t.Helper()
				if ca.trackID != 0 {
					msg = &message.VideoExMultitrack{TrackID: ca.trackID, Wrapped: msg}
				}
				require.NoError(t, conn.Write(msg))
			}
			writeConfig := func(codec *codecs.H265) {
				t.Helper()
				write(&message.VideoExSequenceStart{
					ChunkStreamID:   6,
					MessageStreamID: 1,
					FourCC:          message.FourCCHEVC,
					HEVCConfig:      generateHvcC(t, codec.VPS, codec.SPS, codec.PPS),
				})
			}
			idr := []byte{0x28, 0x01, 0xac}
			writeFrame := func(dts time.Duration, parameterSets ...[]byte) {
				t.Helper()
				payload, err := h264.AVCC(append(parameterSets, idr)).Marshal()
				require.NoError(t, err)
				write(&message.VideoExFramesX{
					ChunkStreamID:   6,
					MessageStreamID: 1,
					FourCC:          message.FourCCHEVC,
					DTS:             dts,
					Payload:         payload,
				})
			}

			changed := *testCodecH265
			changed.PPS = bytes.Clone(changed.PPS)
			changed.PPS[len(changed.PPS)-1] ^= 0x01
			writeConfig(testCodecH265)
			writeFrame(0)
			writeFrame(ca.beforeChange)
			writeConfig(&changed)
			writeFrame(ca.change)
			writeConfig(&changed)
			writeFrame(5 * time.Second)
			writeConfig(testCodecH265)
			writeFrame(6 * time.Second)
			writeFrame(7*time.Second, changed.PPS)
			writeConfig(testCodecH265)
			writeFrame(8 * time.Second)

			reader := &gortmplib.Reader{Conn: conn}
			require.NoError(t, reader.Initialize())
			var timestamps []time.Duration
			var units [][][]byte
			reader.OnDataH265(reader.Tracks()[0], func(pts, dts time.Duration, au [][]byte) {
				require.Equal(t, dts, pts)
				timestamps = append(timestamps, dts)
				units = append(units, au)
			})
			for range 12 {
				require.NoError(t, reader.Read())
			}
			require.Equal(t, []time.Duration{0, ca.beforeChange, ca.change, 5 * time.Second, 6 * time.Second, 7 * time.Second, 8 * time.Second}, timestamps)
			require.Equal(t, [][][]byte{
				{idr},
				{idr},
				{changed.VPS, changed.SPS, changed.PPS, idr},
				{idr},
				{testCodecH265.VPS, testCodecH265.SPS, testCodecH265.PPS, idr},
				{changed.PPS, idr},
				{testCodecH265.VPS, testCodecH265.SPS, testCodecH265.PPS, idr},
			}, units)
		})
	}
}
