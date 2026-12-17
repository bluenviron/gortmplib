package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// Acknowledge is an acknowledgement message.
type Acknowledge struct {
	Value uint32
}

func (m *Acknowledge) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 4 {
		return fmt.Errorf("unexpected body size")
	}

	m.Value = binary.BigEndian.Uint32(raw.Body)

	return nil
}

func (m *Acknowledge) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 4)

	binary.BigEndian.PutUint32(buf, m.Value)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeAcknowledge),
		Body:          buf,
	}, nil
}
