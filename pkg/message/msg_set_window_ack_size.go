package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// SetWindowAckSize is a set window acknowledgement message.
type SetWindowAckSize struct {
	Value uint32
}

func (m *SetWindowAckSize) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 4 {
		return fmt.Errorf("invalid body size")
	}

	m.Value = binary.BigEndian.Uint32(raw.Body)

	return nil
}

func (m *SetWindowAckSize) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 4)

	binary.BigEndian.PutUint32(buf, m.Value)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeSetWindowAckSize),
		Body:          buf,
	}, nil
}
