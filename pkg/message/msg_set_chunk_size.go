package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// SetChunkSize is a set chunk size message.
type SetChunkSize struct {
	Value uint32
}

func (m *SetChunkSize) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 4 {
		return fmt.Errorf("invalid body size")
	}

	m.Value = binary.BigEndian.Uint32(raw.Body)

	return nil
}

func (m *SetChunkSize) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 4)

	binary.BigEndian.PutUint32(buf, m.Value)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeSetChunkSize),
		Body:          buf,
	}, nil
}
