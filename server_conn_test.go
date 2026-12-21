package gortmplib_test

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/bytecounter"
	"github.com/bluenviron/gortmplib/pkg/handshake"
	"github.com/bluenviron/gortmplib/pkg/message"
)

func authResponse(user, pass, salt, opaque, challenge, challenge2 string) string {
	h := md5.New()
	h.Write([]byte(user))
	h.Write([]byte(salt))
	h.Write([]byte(pass))
	str := base64.StdEncoding.EncodeToString(h.Sum(nil))

	h = md5.New()
	h.Write([]byte(str))
	if opaque != "" {
		h.Write([]byte(opaque))
	} else {
		h.Write([]byte(challenge))
	}
	h.Write([]byte(challenge2))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func TestServerConn(t *testing.T) {
	for _, ca := range []string{
		"auth 1",
		"auth 2",
		"auth 3",
		"read",
		"publish",
	} {
		t.Run(ca, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer ln.Close()

			done := make(chan struct{})

			go func() {
				defer close(done)

				nconn, err2 := ln.Accept()
				require.NoError(t, err2)
				defer nconn.Close()

				conn := &gortmplib.ServerConn{
					RW: nconn,
				}
				err2 = conn.Initialize()
				require.NoError(t, err2)

				if ca == "auth 1" || ca == "auth 2" || ca == "auth 3" {
					err2 = conn.AcceptIfCredentialsMatch("myuser", "mypass")
					switch ca {
					case "auth 1":
						require.Error(t, err2, "need auth")
						return
					case "auth 2":
						require.Error(t, err2, "need auth 2")
						return
					case "auth 3":
						require.NoError(t, err2)
					}
				} else {
					err2 = conn.AcceptConn()
					require.NoError(t, err2)
				}

				require.Equal(t, "rtmp://127.0.0.1:9121/stream?key=val", conn.URL2)
				require.Equal(t, (ca == "publish"), conn.Publish)
				require.Equal(t, "LNX 9,0,124,2", conn.FlashVer)

				err2 = conn.AcceptAction()
				require.NoError(t, err2)
			}()

			conn, err := net.Dial("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer conn.Close()
			bc := bytecounter.NewReadWriter(conn)

			_, _, err = handshake.DoClient(bc, false, false)
			require.NoError(t, err)

			mrw := message.NewReadWriter(bc, bc, true)

			switch ca {
			case "auth 1": //nolint:dupl
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "connect",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "app", Value: "stream?key=val"},
							{Key: "flashVer", Value: "LNX 9,0,124,2"},
							{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream?key=val"},
							{Key: "fpad", Value: false},
							{Key: "capabilities", Value: float64(15)},
							{Key: "audioCodecs", Value: float64(4071)},
							{Key: "videoCodecs", Value: float64(252)},
							{Key: "videoFunction", Value: float64(1)},
						},
					},
				})
				require.NoError(t, err)

				var msg message.Message
				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_error",
					CommandID:     1,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "error"},
							{Key: "code", Value: "NetConnection.Connect.Rejected"},
							{Key: "description", Value: "code=403 need auth; authmod=adobe"},
						},
					},
				}, msg)

			case "auth 2": //nolint:dupl
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "connect",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "app", Value: "stream?key=val?authmod=adobe&user=myuser"},
							{Key: "flashVer", Value: "LNX 9,0,124,2"},
							{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream?key=val?authmod=adobe&user=myuser"},
							{Key: "fpad", Value: false},
							{Key: "capabilities", Value: float64(15)},
							{Key: "audioCodecs", Value: float64(4071)},
							{Key: "videoCodecs", Value: float64(252)},
							{Key: "videoFunction", Value: float64(1)},
						},
					},
				})
				require.NoError(t, err)

				var msg message.Message
				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_error",
					CommandID:     1,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "error"},
							{Key: "code", Value: "NetConnection.Connect.Rejected"},
							{Key: "description", Value: "authmod=adobe ?reason=needauth&user=myuser&salt=testsalt&challenge=testchallenge"},
						},
					},
				}, msg)

			case "auth 3":
				clientChallenge := uuid.New().String()
				response := authResponse("myuser", "mypass", "testsalt", "", "testchallenge", clientChallenge)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "connect",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{
								Key: "app",
								Value: fmt.Sprintf("stream?key=val?authmod=adobe&user=myuser&challenge=%s&response=%s",
									clientChallenge, response),
							},
							{Key: "flashVer", Value: "LNX 9,0,124,2"},
							{
								Key: "tcUrl",
								Value: fmt.Sprintf("rtmp://127.0.0.1:9121/stream?key=val?authmod=adobe&user=myuser&challenge=%s&response=%s",
									clientChallenge, response),
							},
							{Key: "fpad", Value: false},
							{Key: "capabilities", Value: float64(15)},
							{Key: "audioCodecs", Value: float64(4071)},
							{Key: "videoCodecs", Value: float64(252)},
							{Key: "videoFunction", Value: float64(1)},
						},
					},
				})
				require.NoError(t, err)

				var msg message.Message
				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetWindowAckSize{
					Value: 2500000,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetPeerBandwidth{
					Value: 2500000,
					Type:  2,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetChunkSize{
					Value: 65536,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "fmsVer", Value: "LNX 9,0,124,2"},
							{Key: "capabilities", Value: float64(31)},
						},
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetConnection.Connect.Success"},
							{Key: "description", Value: "Connection succeeded."},
							{Key: "objectEncoding", Value: float64(0)},
						},
					},
				}, msg)

				err = mrw.Write(&message.SetChunkSize{
					Value: 65536,
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "createStream",
					CommandID:     2,
					Arguments: []any{
						nil,
					},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     2,
					Arguments: []any{
						nil,
						float64(1),
					},
				}, msg)

				err = mrw.Write(&message.UserControlSetBufferLength{
					BufferLength: 0x64,
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "play",
					CommandID:       0,
					Arguments: []any{
						nil,
						"",
					},
				})
				require.NoError(t, err)

			case "read":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "connect",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "app", Value: "stream?key=val"},
							{Key: "flashVer", Value: "LNX 9,0,124,2"},
							{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream?key=val"},
							{Key: "fpad", Value: false},
							{Key: "capabilities", Value: float64(15)},
							{Key: "audioCodecs", Value: float64(4071)},
							{Key: "videoCodecs", Value: float64(252)},
							{Key: "videoFunction", Value: float64(1)},
						},
					},
				})
				require.NoError(t, err)

				var msg message.Message
				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetWindowAckSize{
					Value: 2500000,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetPeerBandwidth{
					Value: 2500000,
					Type:  2,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetChunkSize{
					Value: 65536,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "fmsVer", Value: "LNX 9,0,124,2"},
							{Key: "capabilities", Value: float64(31)},
						},
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetConnection.Connect.Success"},
							{Key: "description", Value: "Connection succeeded."},
							{Key: "objectEncoding", Value: float64(0)},
						},
					},
				}, msg)

				err = mrw.Write(&message.SetChunkSize{
					Value: 65536,
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "createStream",
					CommandID:     2,
					Arguments: []any{
						nil,
					},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     2,
					Arguments: []any{
						nil,
						float64(1),
					},
				}, msg)

				err = mrw.Write(&message.UserControlSetBufferLength{
					BufferLength: 0x64,
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "play",
					Arguments: []any{
						nil,
						"",
					},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.UserControlStreamIsRecorded{StreamID: 1}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.UserControlStreamBegin{StreamID: 1}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.Reset"},
							{Key: "description", Value: "play reset"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.Start"},
							{Key: "description", Value: "play start"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Data.Start"},
							{Key: "description", Value: "data start"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.PublishNotify"},
							{Key: "description", Value: "publish notify"},
						},
					},
				}, msg)

			case "publish":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "connect",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "app", Value: "stream?key=val"},
							{Key: "flashVer", Value: "LNX 9,0,124,2"},
							{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream?key=val"},
							{Key: "fpad", Value: false},
							{Key: "capabilities", Value: float64(15)},
							{Key: "audioCodecs", Value: float64(4071)},
							{Key: "videoCodecs", Value: float64(252)},
							{Key: "videoFunction", Value: float64(1)},
						},
					},
				})
				require.NoError(t, err)

				var msg message.Message
				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetWindowAckSize{
					Value: 2500000,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetPeerBandwidth{
					Value: 2500000,
					Type:  2,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.SetChunkSize{
					Value: 65536,
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     1,
					Arguments: []any{
						amf0.Object{
							{Key: "fmsVer", Value: "LNX 9,0,124,2"},
							{Key: "capabilities", Value: float64(31)},
						},
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetConnection.Connect.Success"},
							{Key: "description", Value: "Connection succeeded."},
							{Key: "objectEncoding", Value: float64(0)},
						},
					},
				}, msg)

				err = mrw.Write(&message.SetChunkSize{
					Value: 65536,
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "releaseStream",
					CommandID:     2,
					Arguments: []any{
						nil,
						"",
					},
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "FCPublish",
					CommandID:     3,
					Arguments: []any{
						nil,
						"",
					},
				})
				require.NoError(t, err)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "createStream",
					CommandID:     4,
					Arguments: []any{
						nil,
					},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID: 3,
					Name:          "_result",
					CommandID:     4,
					Arguments: []any{
						nil,
						float64(1),
					},
				}, msg)

				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "publish",
					CommandID:       5,
					Arguments: []any{
						nil,
						"",
						"live",
					},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       5,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Publish.Start"},
							{Key: "description", Value: "publish start"},
						},
					},
				}, msg)
			}

			<-done
		})
	}
}

func TestServerConnURL(t *testing.T) {
	for _, ca := range []struct {
		name        string
		tcurl       string
		app         string
		streamKey   string
		expectedURL string
	}{
		{
			name:        "ffmpeg, publish, single-component path",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1",
		},
		{
			name:        "ffmpeg, publish, single-component path, with query",
			tcurl:       "rtmp://localhost:1935/comp1?key=val",
			app:         "comp1?key=val",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1?key=val",
		},
		{
			name:        "ffmpeg, publish, two-component path",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "comp2",
			expectedURL: "rtmp://localhost:1935/comp1/comp2",
		},
		{
			name:        "ffmpeg, publish, two-component path, with query",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "comp2?key=val",
			expectedURL: "rtmp://localhost:1935/comp1/comp2?key=val",
		},
		{
			name:        "gstreamer, publish, rtmpsink, single-component path",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1",
		},
		{
			name:        "gstreamer, publish, rtmpsink, single-component path, with query",
			tcurl:       "rtmp://localhost/comp1?key=val",
			app:         "comp1?key=val",
			streamKey:   "",
			expectedURL: "rtmp://localhost/comp1?key=val",
		},
		{
			name:        "gstreamer, publish, rtmpsink, two-component path",
			tcurl:       "rtmp://localhost/comp1",
			app:         "comp1",
			streamKey:   "comp2",
			expectedURL: "rtmp://localhost/comp1/comp2",
		},
		{
			name:        "gstreamer, publish, rtmpsink, two-component path, with query",
			tcurl:       "rtmp://localhost/comp1",
			app:         "comp1",
			streamKey:   "comp2?key=val",
			expectedURL: "rtmp://localhost/comp1/comp2?key=val",
		},
		{
			name:        "OBS, single-component path",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1",
		},
		{
			name:        "OBS, single-component path, with query",
			tcurl:       "rtmp://localhost:1935/comp1?key=val&tee=taa",
			app:         "comp1?key=val&tee=taa",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1?key=val&tee=taa",
		},
		{
			name:        "OBS, two-component path",
			tcurl:       "rtmp://localhost:1935/comp1/comp2",
			app:         "comp1/comp2",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1/comp2",
		},
		{
			name:        "OBS, two-component path, with query",
			tcurl:       "rtmp://localhost:1935/comp1/comp2?key=val",
			app:         "comp1/comp2?key=val",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1/comp2?key=val",
		},
		{
			name:        "OBS, multi-rendition, single-component path",
			tcurl:       "rtmp://localhost/comp1",
			app:         "comp1",
			streamKey:   "",
			expectedURL: "rtmp://localhost/comp1",
		},
		{
			name:        "OBS, multi-rendition, two-component path",
			tcurl:       "rtmp://localhost:1935/comp1/comp2",
			app:         "comp1/comp2",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1/comp2",
		},
		{
			name:        "OBS, multi-rendition, two-component path, with query",
			tcurl:       "rtmp://localhost:1935/comp1/comp2?key=val",
			app:         "comp1/comp2?key=val",
			streamKey:   "?key=val",
			expectedURL: "rtmp://localhost:1935/comp1/comp2?key=val",
		},
		{
			name:        "Neko",
			tcurl:       "'rtmp://localhost:1935/stream",
			app:         "stream",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/stream",
		},
		{
			name:        "auth parameters always stripped",
			tcurl:       "rtmp://localhost:1935/comp1?authmod=adobe&user=myuser&challenge=1234&response=5678",
			app:         "comp1?authmod=adobe&user=myuser&challenge=1234&response=5678",
			streamKey:   "",
			expectedURL: "rtmp://localhost:1935/comp1",
		},
		{
			name:        "two-component path, with tcURL query",
			tcurl:       "rtmp://localhost:1935/comp1?key=val",
			app:         "comp1?key=val",
			streamKey:   "comp2",
			expectedURL: "rtmp://localhost:1935/comp1/comp2?key=val",
		},
		{
			name:        "two-component path, with both queries",
			tcurl:       "rtmp://localhost:1935/comp1?key1=val1",
			app:         "comp1?key1=val1",
			streamKey:   "comp2?key2=val2",
			expectedURL: "rtmp://localhost:1935/comp1/comp2?key1=val1&key2=val2",
		},
		{
			name:        "escaped two-component path, with tcURL query",
			tcurl:       "rtmp://localhost:1935/comp%2F1?key=val",
			app:         "comp%2F1?key=val",
			streamKey:   "comp%2F2",
			expectedURL: "rtmp://localhost:1935/comp%2F1/comp%2F2?key=val",
		},
		{
			name:        "stream key with leading question mark",
			tcurl:       "rtmp://localhost:1935/comp1",
			app:         "comp1",
			streamKey:   "?key2=val2",
			expectedURL: "rtmp://localhost:1935/comp1/?key2=val2",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer ln.Close()

			done := make(chan struct{})

			go func() {
				defer close(done)

				nconn, err2 := ln.Accept()
				require.NoError(t, err2)
				defer nconn.Close()

				conn := &gortmplib.ServerConn{
					RW: nconn,
				}
				err2 = conn.Initialize()
				require.NoError(t, err2)

				err2 = conn.AcceptConn()
				require.NoError(t, err2)

				require.Equal(t, ca.expectedURL, conn.URL2)
			}()

			conn, err := net.Dial("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer conn.Close()
			bc := bytecounter.NewReadWriter(conn)

			_, _, err = handshake.DoClient(bc, false, false)
			require.NoError(t, err)

			mrw := message.NewReadWriter(bc, bc, true)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "connect",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "app", Value: ca.app},
						{Key: "flashVer", Value: "LNX 9,0,124,2"},
						{Key: "tcUrl", Value: ca.tcurl},
						{Key: "fpad", Value: false},
						{Key: "capabilities", Value: float64(15)},
						{Key: "audioCodecs", Value: float64(4071)},
						{Key: "videoCodecs", Value: float64(252)},
						{Key: "videoFunction", Value: float64(1)},
					},
				},
			})
			require.NoError(t, err)

			msg, err := mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetWindowAckSize{
				Value: 2500000,
			}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetPeerBandwidth{
				Value: 2500000,
				Type:  2,
			}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetChunkSize{
				Value: 65536,
			}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "fmsVer", Value: "LNX 9,0,124,2"},
						{Key: "capabilities", Value: float64(31)},
					},
					amf0.Object{
						{Key: "level", Value: "status"},
						{Key: "code", Value: "NetConnection.Connect.Success"},
						{Key: "description", Value: "Connection succeeded."},
						{Key: "objectEncoding", Value: float64(0)},
					},
				},
			}, msg)

			err = mrw.Write(&message.SetChunkSize{
				Value: 65536,
			})
			require.NoError(t, err)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "createStream",
				CommandID:     2,
				Arguments: []any{
					nil,
				},
			})
			require.NoError(t, err)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     2,
				Arguments: []any{
					nil,
					float64(1),
				},
			}, msg)

			err = mrw.Write(&message.UserControlSetBufferLength{
				BufferLength: 0x64,
			})
			require.NoError(t, err)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID:   4,
				MessageStreamID: 0x1000000,
				Name:            "play",
				CommandID:       0,
				Arguments: []any{
					nil,
					ca.streamKey,
				},
			})
			require.NoError(t, err)

			<-done
		})
	}
}

func TestServerConnInvalidURL(t *testing.T) {
	for _, ca := range []struct {
		name        string
		tcurl       string
		expectedErr string
	}{
		{
			name:        "unsupported scheme",
			tcurl:       "http://localhost:1935/app",
			expectedErr: "unsupported scheme",
		},
		{
			name:        "missing hostname",
			tcurl:       "rtmp:///app",
			expectedErr: "missing hostname",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer ln.Close()

			done := make(chan struct{})

			go func() {
				defer close(done)

				nconn, err2 := ln.Accept()
				require.NoError(t, err2)
				defer nconn.Close()

				conn := &gortmplib.ServerConn{
					RW: nconn,
				}
				err2 = conn.Initialize()
				require.NoError(t, err2)

				err2 = conn.AcceptConn()
				require.EqualError(t, err2, ca.expectedErr)
			}()

			nconn, err := net.Dial("tcp", "127.0.0.1:9121")
			require.NoError(t, err)
			defer nconn.Close()
			bc := bytecounter.NewReadWriter(nconn)

			_, _, err = handshake.DoClient(bc, false, false)
			require.NoError(t, err)

			mrw := message.NewReadWriter(bc, bc, true)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "connect",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "app", Value: "app"},
						{Key: "tcUrl", Value: ca.tcurl},
					},
				},
			})
			require.NoError(t, err)

			for range 4 {
				_, err = mrw.Read()
				require.NoError(t, err)
			}

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID:   4,
				MessageStreamID: 0x1000000,
				Name:            "play",
				CommandID:       0,
				Arguments: []any{
					nil,
					"stream",
				},
			})
			require.NoError(t, err)

			<-done
		})
	}
}

func TestServerConnFourCcList(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:9121")
	require.NoError(t, err)
	defer ln.Close()

	done := make(chan struct{})

	go func() {
		defer close(done)

		nconn, err2 := ln.Accept()
		require.NoError(t, err2)
		defer nconn.Close()

		conn := &gortmplib.ServerConn{
			RW: nconn,
		}
		err2 = conn.Initialize()
		require.NoError(t, err2)

		require.Equal(t, amf0.StrictArray{
			"av01",
			"Avc1",
		}, conn.FourCcList)
	}()

	conn, err := net.Dial("tcp", "127.0.0.1:9121")
	require.NoError(t, err)
	defer conn.Close()
	bc := bytecounter.NewReadWriter(conn)

	_, _, err = handshake.DoClient(bc, false, false)
	require.NoError(t, err)

	mrw := message.NewReadWriter(bc, bc, true)

	err = mrw.Write(&message.CommandAMF0{
		ChunkStreamID: 3,
		Name:          "connect",
		CommandID:     1,
		Arguments: []any{
			amf0.Object{
				{Key: "app", Value: "stream?key=val"},
				{Key: "flashVer", Value: "LNX 9,0,124,2"},
				{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream?key=val"},
				{Key: "fpad", Value: false},
				{Key: "capabilities", Value: float64(15)},
				{Key: "audioCodecs", Value: float64(4071)},
				{Key: "videoCodecs", Value: float64(252)},
				{Key: "videoFunction", Value: float64(1)},
				{Key: "fourCcList", Value: amf0.StrictArray{
					"av01",
					"Avc1",
				}},
			},
		},
	})
	require.NoError(t, err)

	<-done
}

func TestServerConnImplicitAcceptAction(t *testing.T) {
	for _, ca := range []string{
		"read",
		"publish",
	} {
		t.Run(ca, func(t *testing.T) {
			serverConn, clientConn := net.Pipe()
			defer clientConn.Close()

			done := make(chan struct{})

			go func() {
				defer close(done)
				defer serverConn.Close()

				conn := &gortmplib.ServerConn{RW: serverConn}
				err := conn.Initialize()
				require.NoError(t, err)

				err = conn.AcceptConn()
				require.NoError(t, err)

				switch ca {
				case "read":
					w := &gortmplib.Writer{Conn: conn}
					err = w.Initialize()
					require.NoError(t, err)

				case "publish":
					r := &gortmplib.Reader{Conn: conn}
					err = r.Initialize()
					require.NoError(t, err)
				}
			}()

			bc := bytecounter.NewReadWriter(clientConn)
			_, _, err := handshake.DoClient(bc, false, false)
			require.NoError(t, err)

			mrw := message.NewReadWriter(bc, bc, true)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "connect",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "app", Value: "stream"},
						{Key: "flashVer", Value: "LNX 9,0,124,2"},
						{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream"},
						{Key: "fpad", Value: false},
						{Key: "capabilities", Value: float64(15)},
						{Key: "audioCodecs", Value: float64(4071)},
						{Key: "videoCodecs", Value: float64(252)},
						{Key: "videoFunction", Value: float64(1)},
					},
				},
			})
			require.NoError(t, err)

			var msg message.Message
			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetWindowAckSize{Value: 2500000}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetPeerBandwidth{Value: 2500000, Type: 2}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetChunkSize{Value: 65536}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "fmsVer", Value: "LNX 9,0,124,2"},
						{Key: "capabilities", Value: float64(31)},
					},
					amf0.Object{
						{Key: "level", Value: "status"},
						{Key: "code", Value: "NetConnection.Connect.Success"},
						{Key: "description", Value: "Connection succeeded."},
						{Key: "objectEncoding", Value: float64(0)},
					},
				},
			}, msg)

			err = mrw.Write(&message.SetChunkSize{Value: 65536})
			require.NoError(t, err)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "createStream",
				CommandID:     2,
				Arguments:     []any{nil},
			})
			require.NoError(t, err)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     2,
				Arguments:     []any{nil, float64(1)},
			}, msg)

			switch ca {
			case "read":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "play",
					CommandID:       0,
					Arguments:       []any{nil, ""},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.UserControlStreamIsRecorded{StreamID: 1}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.UserControlStreamBegin{StreamID: 1}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.Reset"},
							{Key: "description", Value: "play reset"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.Start"},
							{Key: "description", Value: "play start"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Data.Start"},
							{Key: "description", Value: "data start"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Play.PublishNotify"},
							{Key: "description", Value: "publish notify"},
						},
					},
				}, msg)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.DataAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Payload: []any{
						"@setDataFrame",
						"onMetaData",
						amf0.Object{
							{Key: "videocodecid", Value: float64(0)},
							{Key: "videodatarate", Value: float64(0)},
							{Key: "audiocodecid", Value: float64(0)},
							{Key: "audiodatarate", Value: float64(0)},
						},
					},
				}, msg)

			case "publish":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "publish",
					CommandID:       0,
					Arguments:       []any{nil, "", "live"},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "status"},
							{Key: "code", Value: "NetStream.Publish.Start"},
							{Key: "description", Value: "publish start"},
						},
					},
				}, msg)

				err = mrw.Write(&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeConfig,
					AACConfig: &mpeg4audio.AudioSpecificConfig{
						Type:          2,
						SampleRate:    44100,
						ChannelConfig: 2,
						ChannelCount:  2, //nolint:staticcheck
					},
				})
				require.NoError(t, err)

				err = mrw.Write(&message.Audio{
					ChunkStreamID:   message.AudioChunkStreamID,
					DTS:             2 * time.Second,
					MessageStreamID: 0x1000000,
					Codec:           message.CodecMPEG4Audio,
					Rate:            message.AudioRate44100,
					Depth:           message.AudioDepth16,
					IsStereo:        true,
					AACType:         message.AudioAACTypeAU,
					AU:              []byte{0x11, 0x88},
				})
				require.NoError(t, err)
			}

			<-done
		})
	}
}

func TestServerConnRejectAction(t *testing.T) {
	for _, ca := range []string{
		"read",
		"publish",
	} {
		t.Run(ca, func(t *testing.T) {
			serverConn, clientConn := net.Pipe()
			defer clientConn.Close()

			done := make(chan struct{})

			go func() {
				defer close(done)
				defer serverConn.Close()

				conn := &gortmplib.ServerConn{RW: serverConn}
				err := conn.Initialize()
				require.NoError(t, err)

				err = conn.AcceptConn()
				require.NoError(t, err)

				err = conn.RejectAction()
				require.NoError(t, err)
			}()

			bc := bytecounter.NewReadWriter(clientConn)
			_, _, err := handshake.DoClient(bc, false, false)
			require.NoError(t, err)

			mrw := message.NewReadWriter(bc, bc, true)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "connect",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "app", Value: "stream"},
						{Key: "flashVer", Value: "LNX 9,0,124,2"},
						{Key: "tcUrl", Value: "rtmp://127.0.0.1:9121/stream"},
						{Key: "fpad", Value: false},
						{Key: "capabilities", Value: float64(15)},
						{Key: "audioCodecs", Value: float64(4071)},
						{Key: "videoCodecs", Value: float64(252)},
						{Key: "videoFunction", Value: float64(1)},
					},
				},
			})
			require.NoError(t, err)

			var msg message.Message
			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetWindowAckSize{Value: 2500000}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetPeerBandwidth{Value: 2500000, Type: 2}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.SetChunkSize{Value: 65536}, msg)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     1,
				Arguments: []any{
					amf0.Object{
						{Key: "fmsVer", Value: "LNX 9,0,124,2"},
						{Key: "capabilities", Value: float64(31)},
					},
					amf0.Object{
						{Key: "level", Value: "status"},
						{Key: "code", Value: "NetConnection.Connect.Success"},
						{Key: "description", Value: "Connection succeeded."},
						{Key: "objectEncoding", Value: float64(0)},
					},
				},
			}, msg)

			err = mrw.Write(&message.SetChunkSize{Value: 65536})
			require.NoError(t, err)

			err = mrw.Write(&message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "createStream",
				CommandID:     2,
				Arguments:     []any{nil},
			})
			require.NoError(t, err)

			msg, err = mrw.Read()
			require.NoError(t, err)
			require.Equal(t, &message.CommandAMF0{
				ChunkStreamID: 3,
				Name:          "_result",
				CommandID:     2,
				Arguments:     []any{nil, float64(1)},
			}, msg)

			switch ca {
			case "read":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "play",
					CommandID:       0,
					Arguments:       []any{nil, ""},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "error"},
							{Key: "code", Value: "NetStream.Play.Failed"},
							{Key: "description", Value: "authentication failed"},
						},
					},
				}, msg)

			case "publish":
				err = mrw.Write(&message.CommandAMF0{
					ChunkStreamID:   4,
					MessageStreamID: 0x1000000,
					Name:            "publish",
					CommandID:       0,
					Arguments:       []any{nil, "", "live"},
				})
				require.NoError(t, err)

				msg, err = mrw.Read()
				require.NoError(t, err)
				require.Equal(t, &message.CommandAMF0{
					ChunkStreamID:   5,
					MessageStreamID: 0x1000000,
					Name:            "onStatus",
					CommandID:       0,
					Arguments: []any{
						nil,
						amf0.Object{
							{Key: "level", Value: "error"},
							{Key: "code", Value: "NetStream.Publish.Unauthorized"},
							{Key: "description", Value: "authentication failed"},
						},
					},
				}, msg)
			}

			<-done
		})
	}
}
