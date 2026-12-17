package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// UserControlPingResponse is a user control message.
type UserControlPingResponse struct {
	ServerTime uint32
}

func (m *UserControlPingResponse) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 6 {
		return fmt.Errorf("invalid body size")
	}

	m.ServerTime = binary.BigEndian.Uint32(raw.Body[2:])

	return nil
}

func (m UserControlPingResponse) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 6)

	binary.BigEndian.PutUint16(buf, uint16(UserControlTypePingResponse))
	binary.BigEndian.PutUint32(buf[2:], m.ServerTime)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeUserControl),
		Body:          buf,
	}, nil
}
