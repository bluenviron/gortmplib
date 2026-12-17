package message

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// VideoExFramesX is a FramesX extended message.
type VideoExFramesX struct {
	ChunkStreamID   byte
	DTS             time.Duration
	MessageStreamID uint32
	FrameType       VideoFrameType
	FourCC          FourCC
	Payload         []byte
}

func (m *VideoExFramesX) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) < 6 {
		return fmt.Errorf("not enough bytes")
	}

	m.ChunkStreamID = raw.ChunkStreamID
	m.DTS = raw.Timestamp
	m.MessageStreamID = raw.MessageStreamID
	m.FrameType = VideoFrameType((raw.Body[0] >> 4) & 0b111)

	if m.FrameType == VideoFrameTypeCommand {
		return fmt.Errorf("video command frames in extended messages are not supported")
	}

	m.FourCC = FourCC(binary.BigEndian.Uint32(raw.Body[1:]))
	switch m.FourCC {
	case FourCCAV1, FourCCVP9, FourCCHEVC, FourCCAVC:
	default:
		return fmt.Errorf("unsupported fourCC: %v", m.FourCC)
	}

	m.Payload = raw.Body[5:]

	return nil
}

func (m VideoExFramesX) marshalBodySize() int {
	return 5 + len(m.Payload)
}

func (m VideoExFramesX) marshal() (*rawmessage.Message, error) {
	body := make([]byte, m.marshalBodySize())

	// support frameType = 0 for backward compatibility
	frameType := m.FrameType
	if frameType == 0 {
		frameType = VideoFrameTypeInterFrame
	}

	body[0] = 0b10000000 | byte(frameType&0b111)<<4 | byte(VideoExTypeFramesX)
	binary.BigEndian.PutUint32(body[1:], uint32(m.FourCC))
	copy(body[5:], m.Payload)

	return &rawmessage.Message{
		ChunkStreamID:   m.ChunkStreamID,
		Timestamp:       m.DTS,
		Type:            uint8(TypeVideo),
		MessageStreamID: m.MessageStreamID,
		Body:            body,
	}, nil
}
