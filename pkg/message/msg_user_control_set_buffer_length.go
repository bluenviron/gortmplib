package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// UserControlSetBufferLength is a user control message.
type UserControlSetBufferLength struct {
	StreamID     uint32
	BufferLength uint32
}

func (m *UserControlSetBufferLength) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 10 {
		return fmt.Errorf("invalid body size")
	}

	m.StreamID = binary.BigEndian.Uint32(raw.Body[2:])
	m.BufferLength = binary.BigEndian.Uint32(raw.Body[6:])

	return nil
}

func (m UserControlSetBufferLength) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 10)

	binary.BigEndian.PutUint16(buf, uint16(UserControlTypeSetBufferLength))
	binary.BigEndian.PutUint32(buf[2:], m.StreamID)
	binary.BigEndian.PutUint32(buf[6:], m.BufferLength)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeUserControl),
		Body:          buf,
	}, nil
}
