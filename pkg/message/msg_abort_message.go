package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// AbortMessage is an abort message.
type AbortMessage struct {
	ChunkStreamID uint32
}

func (m *AbortMessage) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 4 {
		return fmt.Errorf("invalid body size")
	}

	m.ChunkStreamID = binary.BigEndian.Uint32(raw.Body)

	return nil
}

func (m *AbortMessage) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 4)

	binary.BigEndian.PutUint32(buf, m.ChunkStreamID)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeAbortMessage),
		Body:          buf,
	}, nil
}
