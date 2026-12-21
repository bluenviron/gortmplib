package message

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// VideoExSequenceEnd is a sequence end extended message.
type VideoExSequenceEnd struct {
	ChunkStreamID   byte
	MessageStreamID uint32
	FourCC          FourCC
}

func (m *VideoExSequenceEnd) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) > 0 && VideoFrameType((raw.Body[0]>>4)&0b111) == VideoFrameTypeCommand {
		return fmt.Errorf("video command frames in extended messages are not supported")
	}

	if len(raw.Body) != 5 {
		return fmt.Errorf("not enough bytes")
	}

	m.ChunkStreamID = raw.ChunkStreamID
	m.MessageStreamID = raw.MessageStreamID

	m.FourCC = FourCC(binary.BigEndian.Uint32(raw.Body[1:]))
	switch m.FourCC {
	case FourCCAV1, FourCCVP9, FourCCHEVC, FourCCAVC:
	default:
		return fmt.Errorf("unsupported fourCC: %v", m.FourCC)
	}

	return nil
}

func (m VideoExSequenceEnd) marshalBodySize() int {
	return 5
}

func (m VideoExSequenceEnd) marshal() (*rawmessage.Message, error) {
	body := make([]byte, m.marshalBodySize())

	body[0] = 0b10000000 | byte(VideoExTypeSequenceEnd)
	binary.BigEndian.PutUint32(body[1:], uint32(m.FourCC))

	return &rawmessage.Message{
		ChunkStreamID:   m.ChunkStreamID,
		Type:            uint8(TypeVideo),
		MessageStreamID: m.MessageStreamID,
		Body:            body,
	}, nil
}
