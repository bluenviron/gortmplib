package chunk

import (
	"encoding/binary"
	"io"
)

// Chunk2 is a type 2 chunk.
// Neither the stream ID nor the
// message length is included; this chunk has the same stream ID and
// message length as the preceding chunk.
type Chunk2 struct {
	ChunkStreamID  byte
	TimestampDelta uint32
	Body           []byte
}

// Read implements Chunk.
func (c *Chunk2) Read(r io.Reader, bodyLen uint32, _ bool) error {
	header := make([]byte, 4)
	_, err := io.ReadFull(r, header)
	if err != nil {
		return err
	}

	c.ChunkStreamID = header[0] & 0x3F
	c.TimestampDelta = bigEndianUint24(header[1:])

	if c.TimestampDelta >= 0xFFFFFF {
		_, err = io.ReadFull(r, header[:4])
		if err != nil {
			return err
		}

		c.TimestampDelta = binary.BigEndian.Uint32(header)
	}

	c.Body = make([]byte, bodyLen)
	_, err = io.ReadFull(r, c.Body)
	return err
}

func (c Chunk2) marshalSize() int {
	n := 4 + len(c.Body)
	if c.TimestampDelta >= 0xFFFFFF {
		n += 4
	}
	return n
}

func (c Chunk2) marshalHeaderTo(buf []byte) int {
	buf[0] = 2<<6 | c.ChunkStreamID

	if c.TimestampDelta >= 0xFFFFFF {
		bigEndianPutUint24(buf[1:], 0xFFFFFF)
		binary.BigEndian.PutUint32(buf[4:], c.TimestampDelta)
		return 8
	}

	bigEndianPutUint24(buf[1:], c.TimestampDelta)
	return 4
}

// Write implements Chunk.
func (c Chunk2) Write(w io.Writer, scratch []byte, _ bool) error {
	n := c.marshalHeaderTo(scratch)
	if _, err := w.Write(scratch[:n]); err != nil {
		return err
	}
	_, err := w.Write(c.Body)
	return err
}

// GetBody returns the chunk body.
//
// Deprecated: use the concrete chunk's Body field instead.
func (c Chunk2) GetBody() []byte {
	return c.Body
}

// MarshalHeaderTo implements Chunk.
//
// Deprecated: use Write instead.
func (c Chunk2) MarshalHeaderTo(buf []byte, _ bool) int {
	return c.marshalHeaderTo(buf)
}

// Marshal implements Chunk.
//
// Deprecated: not used anymore.
func (c Chunk2) Marshal(_ bool) ([]byte, error) {
	buf := make([]byte, c.marshalSize())
	n := c.marshalHeaderTo(buf)
	copy(buf[n:], c.Body)
	return buf, nil
}
