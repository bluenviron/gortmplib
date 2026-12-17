package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// SetPeerBandwidth is a set peer bandwidth message.
type SetPeerBandwidth struct {
	Value uint32
	Type  byte
}

func (m *SetPeerBandwidth) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 5 {
		return fmt.Errorf("invalid body size")
	}

	m.Value = binary.BigEndian.Uint32(raw.Body)
	m.Type = raw.Body[4]

	return nil
}

func (m *SetPeerBandwidth) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 5)

	binary.BigEndian.PutUint32(buf, m.Value)
	buf[4] = m.Type

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeSetPeerBandwidth),
		Body:          buf,
	}, nil
}
