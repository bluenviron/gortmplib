package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// UserControlStreamEOF is a user control message.
type UserControlStreamEOF struct {
	StreamID uint32
}

func (m *UserControlStreamEOF) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 6 {
		return fmt.Errorf("invalid body size")
	}

	m.StreamID = binary.BigEndian.Uint32(raw.Body[2:])

	return nil
}

func (m UserControlStreamEOF) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 6)

	binary.BigEndian.PutUint16(buf, uint16(UserControlTypeStreamEOF))
	binary.BigEndian.PutUint32(buf[2:], m.StreamID)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeUserControl),
		Body:          buf,
	}, nil
}
