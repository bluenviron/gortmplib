package message

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/flac"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/opus"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// AudioExSequenceStart is a sequence start extended message.
type AudioExSequenceStart struct {
	ChunkStreamID   byte
	MessageStreamID uint32
	FourCC          FourCC
	OpusConfig      *opus.IDHeader
	AACConfig       *mpeg4audio.AudioSpecificConfig
	FlacConfig      *flac.StreamInfo
}

func (m *AudioExSequenceStart) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) < 5 {
		return fmt.Errorf("not enough bytes")
	}

	m.ChunkStreamID = raw.ChunkStreamID
	m.MessageStreamID = raw.MessageStreamID

	m.FourCC = FourCC(binary.BigEndian.Uint32(raw.Body[1:]))
	switch m.FourCC {
	case FourCCOpus:
		m.OpusConfig = &opus.IDHeader{}
		err := m.OpusConfig.Unmarshal(raw.Body[5:])
		if err != nil {
			return fmt.Errorf("invalid Opus ID header: %w", err)
		}

	case FourCCAC3, FourCCMP3:
		if len(raw.Body) != 5 {
			return fmt.Errorf("unexpected size")
		}

	case FourCCFLAC:
		m.FlacConfig = &flac.StreamInfo{}
		err := m.FlacConfig.Unmarshal(raw.Body[5:])
		if err != nil {
			return fmt.Errorf("invalid FLAC STREAMINFO: %w", err)
		}

	case FourCCMP4A:
		m.AACConfig = &mpeg4audio.AudioSpecificConfig{}
		err := m.AACConfig.Unmarshal(raw.Body[5:])
		if err != nil {
			return fmt.Errorf("invalid MPEG-4 audio config: %w", err)
		}

	default:
		return fmt.Errorf("unsupported fourCC: %v", m.FourCC)
	}

	return nil
}

func (m AudioExSequenceStart) marshal() (*rawmessage.Message, error) {
	var addBody []byte

	switch m.FourCC {
	case FourCCOpus:
		buf, err := m.OpusConfig.Marshal()
		if err != nil {
			return nil, err
		}
		addBody = buf

	case FourCCFLAC:
		buf, err := m.FlacConfig.Marshal()
		if err != nil {
			return nil, err
		}
		addBody = buf

	case FourCCMP4A:
		buf, err := m.AACConfig.Marshal()
		if err != nil {
			return nil, err
		}
		addBody = buf
	}

	body := make([]byte, 5+len(addBody))

	body[0] = (9 << 4) | byte(AudioExTypeSequenceStart)
	binary.BigEndian.PutUint32(body[1:], uint32(m.FourCC))
	copy(body[5:], addBody)

	return &rawmessage.Message{
		ChunkStreamID:   m.ChunkStreamID,
		Type:            uint8(TypeAudio),
		MessageStreamID: m.MessageStreamID,
		Body:            body,
	}, nil
}
