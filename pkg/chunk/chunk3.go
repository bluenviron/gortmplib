package chunk

import (
	"encoding/binary"
	"io"
)

// Chunk3 is a type 3 chunk.
// Type 3 chunks have no message header. The stream ID, message length
// and timestamp delta fields are not present; chunks of this type take
// values from the preceding chunk for the same Chunk Stream ID. When a
// single message is split into chunks, all chunks of a message except
// the first one SHOULD use this type.
type Chunk3 struct {
	ChunkStreamID     byte
	ExtendedTimestamp uint32
	Body              []byte
}

// Read implements Chunk.
func (c *Chunk3) Read(r io.Reader, bodyLen uint32, hasExtendedTimestamp bool) error {
	header := make([]byte, 4)
	_, err := io.ReadFull(r, header[:1])
	if err != nil {
		return err
	}

	c.ChunkStreamID = header[0] & 0x3F
	c.ExtendedTimestamp = 0

	if hasExtendedTimestamp {
		_, err = io.ReadFull(r, header[:4])
		if err != nil {
			return err
		}
		c.ExtendedTimestamp = binary.BigEndian.Uint32(header)
	}

	c.Body = make([]byte, bodyLen)
	_, err = io.ReadFull(r, c.Body)
	return err
}

func (c Chunk3) marshalSize(hasExtendedTimestamp bool) int {
	n := 1 + len(c.Body)
	if hasExtendedTimestamp {
		n += 4
	}
	return n
}

func (c Chunk3) marshalHeaderTo(buf []byte, hasExtendedTimestamp bool) int {
	buf[0] = 3<<6 | c.ChunkStreamID

	if hasExtendedTimestamp {
		binary.BigEndian.PutUint32(buf[1:], c.ExtendedTimestamp)
		return 5
	}

	return 1
}

// Write implements Chunk.
func (c Chunk3) Write(w io.Writer, scratch []byte, hasExtendedTimestamp bool) error {
	n := c.marshalHeaderTo(scratch, hasExtendedTimestamp)
	if _, err := w.Write(scratch[:n]); err != nil {
		return err
	}
	_, err := w.Write(c.Body)
	return err
}

// GetBody returns the chunk body.
//
// Deprecated: use the concrete chunk's Body field instead.
func (c Chunk3) GetBody() []byte {
	return c.Body
}

// MarshalHeaderTo implements Chunk.
//
// Deprecated: use Write instead.
func (c Chunk3) MarshalHeaderTo(buf []byte, hasExtendedTimestamp bool) int {
	return c.marshalHeaderTo(buf, hasExtendedTimestamp)
}

// Marshal implements Chunk.
//
// Deprecated: not used anymore.
func (c Chunk3) Marshal(hasExtendedTimestamp bool) ([]byte, error) {
	buf := make([]byte, c.marshalSize(hasExtendedTimestamp))
	n := c.marshalHeaderTo(buf, hasExtendedTimestamp)
	copy(buf[n:], c.Body)
	return buf, nil
}
