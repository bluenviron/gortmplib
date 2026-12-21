package message

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// VideoExMetadata is a metadata extended message.
type VideoExMetadata struct {
	ChunkStreamID   byte
	DTS             time.Duration
	MessageStreamID uint32
	FourCC          FourCC
	Payload         amf0.Data
}

func (m *VideoExMetadata) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) < 6 {
		return fmt.Errorf("invalid body size")
	}

	m.ChunkStreamID = raw.ChunkStreamID
	m.DTS = raw.Timestamp
	m.MessageStreamID = raw.MessageStreamID

	m.FourCC = FourCC(binary.BigEndian.Uint32(raw.Body[1:]))
	switch m.FourCC {
	case FourCCAV1, FourCCVP9, FourCCHEVC:
	default:
		return fmt.Errorf("unsupported fourCC: %v", m.FourCC)
	}

	var err error
	m.Payload, err = amf0.Unmarshal(raw.Body[5:])
	if err != nil {
		return err
	}

	return nil
}

func (m VideoExMetadata) marshalBodySize() (int, error) {
	ms, err := m.Payload.MarshalSize()
	if err != nil {
		return 0, err
	}
	return 5 + ms, nil
}

func (m VideoExMetadata) marshal() (*rawmessage.Message, error) {
	mbs, err := m.marshalBodySize()
	if err != nil {
		return nil, err
	}
	body := make([]byte, mbs)

	body[0] = 0b10000000 | byte(VideoExTypeMetadata)
	binary.BigEndian.PutUint32(body[1:], uint32(m.FourCC))

	_, err = m.Payload.MarshalTo(body[5:])
	if err != nil {
		return nil, err
	}

	return &rawmessage.Message{
		ChunkStreamID:   m.ChunkStreamID,
		Timestamp:       m.DTS,
		Type:            uint8(TypeVideo),
		MessageStreamID: m.MessageStreamID,
		Body:            body,
	}, nil
}
