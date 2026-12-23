package transport

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/carlmjohnson/be"
)

var (
	rfcChunkedRPC = []byte(`
#4
<rpc
#18
 message-id="102"

#79
     xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <close-session/>
</rpc>
##
`)

	rfcUnchunkedRPC = []byte(`<rpc message-id="102"
     xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <close-session/>
</rpc>`)
)

func TestChunkedReaderMessageBoundary(t *testing.T) {
	for _, bytewise := range []bool{false, true} {
		t.Run(fmt.Sprint(bytewise), func(t *testing.T) {
			f := NewFramer(strings.NewReader("\n#3\nfoo\n##\n\n#3\nbar\n##\n"), io.Discard)
			f.Upgrade()
			r, err := f.MsgReader()
			be.NilErr(t, err)
			got, err := io.ReadAll(r)
			be.NilErr(t, err)
			be.Equal(t, "foo", string(got))
			for range 2 {
				if bytewise {
					_, err = r.(io.ByteReader).ReadByte()
				} else {
					_, err = r.Read(make([]byte, 16))
				}
				be.True(t, errors.Is(err, io.EOF))
			}
			be.NilErr(t, r.Close())
			r, err = f.MsgReader()
			be.NilErr(t, err)
			got, err = io.ReadAll(r)
			be.NilErr(t, err)
			be.Equal(t, "bar", string(got))
			be.NilErr(t, r.Close())
		})
	}
}

func TestChunkedReaderTruncatedPayload(t *testing.T) {
	for _, input := range []string{"\n#3\n", "\n#3\nfo"} {
		for _, method := range []string{"Read", "ReadByte", "Close"} {
			t.Run(fmt.Sprintf("%q/%s", input, method), func(t *testing.T) {
				r := &chunkedReader{r: bufio.NewReader(strings.NewReader(input))}
				var err error
				switch method {
				case "Read":
					_, err = io.ReadAll(r)
				case "ReadByte":
					for err == nil {
						_, err = r.ReadByte()
					}
				case "Close":
					err = r.Close()
				}
				be.True(t, errors.Is(err, io.ErrUnexpectedEOF))
			})
		}
	}
}

func TestChunkedReaderEmptyRead(t *testing.T) {
	r := &chunkedReader{r: bufio.NewReader(iotest.ErrReader(errors.New("must not read")))}
	n, err := r.Read(nil)
	be.NilErr(t, err)
	be.Zero(t, n)
}

func TestChunkedReaderLeadingZero(t *testing.T) {
	for _, input := range []string{"\n#01\nx\n##\n", "\n#00000000000000000001\nx\n##\n"} {
		r := &chunkedReader{r: bufio.NewReader(strings.NewReader(input))}
		_, err := io.ReadAll(r)
		be.True(t, errors.Is(err, ErrMalformedChunk))
	}
}

func TestFramerStreamsAndDebugCapture(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		t.Run(fmt.Sprint(chunked), func(t *testing.T) {
			var wire, input, output bytes.Buffer
			f := NewFramer(&wire, &wire)
			f.DebugCapture(&input, &output)
			if chunked {
				f.Upgrade()
			}
			w, err := f.MsgWriter()
			be.NilErr(t, err)
			_, err = f.MsgWriter()
			be.True(t, errors.Is(err, ErrStreamBusy))
			_, err = w.Write([]byte("payload"))
			be.NilErr(t, err)
			be.NilErr(t, w.Close())
			be.NilErr(t, w.Close())
			_, err = w.Write(nil)
			be.True(t, errors.Is(err, ErrInvalidIO))
			r, err := f.MsgReader()
			be.NilErr(t, err)
			_, err = f.MsgReader()
			be.True(t, errors.Is(err, ErrStreamBusy))
			got, err := io.ReadAll(r)
			be.NilErr(t, err)
			be.Equal(t, "payload", string(got))
			be.NilErr(t, r.Close())
			_, err = r.(io.ByteReader).ReadByte()
			be.True(t, errors.Is(err, ErrInvalidIO))
			be.Nonzero(t, output.Len())
			be.AllEqual(t, output.Bytes(), input.Bytes())
		})
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestFramerWriteFailure(t *testing.T) {
	wantErr := errors.New("write failed")
	for _, chunked := range []bool{false, true} {
		for _, size := range []int{1, 20, 8192} {
			t.Run(fmt.Sprintf("chunked=%t/bytes=%d", chunked, size), func(t *testing.T) {
				f := NewFramer(nil, failingWriter{wantErr})
				if chunked {
					f.Upgrade()
				}
				w, err := f.MsgWriter()
				be.NilErr(t, err)
				_, writeErr := w.Write(make([]byte, size))
				if size > 4096 {
					be.True(t, errors.Is(writeErr, wantErr))
				}
				err = w.Close()
				be.True(t, errors.Is(err, wantErr))
				_, err = f.MsgWriter()
				be.NilErr(t, err)
			})
		}
	}
}

type fragmentedReader struct {
	io.Reader
	limit int
}

func (r fragmentedReader) Read(p []byte) (int, error) {
	return r.Reader.Read(p[:min(len(p), r.limit)])
}

func FuzzFramerRoundTrip(f *testing.F) {
	f.Add([]byte("<rpc>hello</rpc>"), uint16(1), uint16(1), uint16(0), false)
	f.Add([]byte("x]]x]]>x"), uint16(3), uint16(2), uint16(4), false)
	f.Add(bytes.Repeat([]byte("x"), 8192), uint16(4096), uint16(4095), uint16(4097), false)
	f.Add([]byte("\x00]]>]]>\xff"), uint16(1), uint16(1), uint16(3), true)
	f.Fuzz(func(t *testing.T, payload []byte, writeSize, readSize, skip uint16, chunked bool) {
		if len(payload) == 0 || len(payload) > 64*1024 {
			t.Skip()
		}
		if !chunked {
			// EOM framing cannot encode a delimiter in the payload, including
			// one formed by a payload suffix overlapping the closing marker.
			wire := append(bytes.Clone(payload), endOfMsg...)
			if bytes.Index(wire, endOfMsg) != len(payload) {
				t.Skip()
			}
		}
		var wire bytes.Buffer
		writer := NewFramer(nil, &wire)
		if chunked {
			writer.Upgrade()
		}
		for range 2 {
			w, err := writer.MsgWriter()
			be.NilErr(t, err)
			for remaining := payload; len(remaining) > 0; {
				n := min(len(remaining), 1+int(writeSize))
				written, err := w.Write(remaining[:n])
				be.NilErr(t, err)
				be.Equal(t, n, written)
				remaining = remaining[n:]
			}
			be.NilErr(t, w.Close())
		}
		reader := NewFramer(fragmentedReader{&wire, 1 + int(readSize)}, io.Discard)
		if chunked {
			reader.Upgrade()
		}
		for message := range 2 {
			r, err := reader.MsgReader()
			be.NilErr(t, err)
			if message == 0 {
				prefix := make([]byte, min(int(skip), len(payload)))
				_, err = io.ReadFull(r, prefix)
				be.NilErr(t, err)
				be.AllEqual(t, payload[:len(prefix)], prefix)
			} else {
				got, err := io.ReadAll(r)
				be.NilErr(t, err)
				be.AllEqual(t, payload, got)
				_, err = r.(io.ByteReader).ReadByte()
				be.True(t, errors.Is(err, io.EOF))
				_, err = r.Read(make([]byte, 1))
				be.True(t, errors.Is(err, io.EOF))
			}
			be.NilErr(t, r.Close())
		}
	})
}

func TestChunkedReader_readHeader(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSize uint32
		wantErr  error // If nil, we expect no error
	}{
		// --- Valid Cases ---
		{
			name:     "simpleChunk",
			input:    "\n#100\n",
			wantSize: 100,
		},
		{
			name:     "singleDigit",
			input:    "\n#1\n",
			wantSize: 1,
		},
		{
			name:     "maxChunk",
			input:    "\n#4294967295\n",
			wantSize: math.MaxUint32,
		},
		{
			name:     "endOfChunks",
			input:    "\n##\n",
			wantSize: 0,
		},

		// --- Structural/Syntax Errors ---
		{
			name:    "missingLeadingNewline",
			input:   "x#100\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name:    "missingHash",
			input:   "\n!100\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name:    "incomplete",
			input:   "\n#1", // Less than 4 bytes
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "missingTralingNewline",
			input:   "\n#123", // 4+ bytes but no ending newline
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:  "emptySize",
			input: "\n#\n",
			// This is technically the same as short read (less than 4 bytes)
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "zeroChunkSize",
			input:   "\n#0\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name:    "manyZeros",
			input:   "\n#000\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name:    "nonDigit",
			input:   "\n#12a3\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name:    "negativeSize",
			input:   "\n#-5\n",
			wantErr: ErrMalformedChunk,
		},

		// --- Overflow Checks ---
		{
			name: "overflowMultiplication",
			// 5000000000 is > MaxUint32
			// Fails at: chunkSize > MaxUint32/10 check
			input:   "\n#5000000000\n",
			wantErr: ErrMalformedChunk,
		},
		{
			name: "overflowAddition",
			// 4294967296 is MaxUint32 + 1
			// Passes multiplication check (429496729 < Max/10)
			// Fails at: chunkSize > Max - digit check
			input:   "\n#4294967296\n",
			wantErr: ErrMalformedChunk,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &chunkedReader{
				r: bufio.NewReader(strings.NewReader(tt.input)),
			}

			got, err := r.readHeader()
			be.True(t, errors.Is(err, tt.wantErr))
			be.Equal(t, tt.wantSize, got)
		})
	}
}

var chunkedTests = []struct {
	name        string
	input, want []byte
	err         error
}{
	{
		"normal",
		[]byte("\n#3\nfoo\n##\n"),
		[]byte("foo"),
		nil,
	},
	{
		"empty frame",
		[]byte("\n##\n"),
		[]byte(""),
		nil,
	},
	{
		"multichunk",
		[]byte("\n#3\nfoo\n#3\nbar\n##\n"),
		[]byte("foobar"),
		nil,
	},
	{
		"missing header",
		[]byte("uhoh"),
		[]byte(""),
		ErrMalformedChunk,
	},
	{
		"eof in header",
		[]byte("\n#\n"),
		[]byte(""),
		io.ErrUnexpectedEOF,
	},
	{
		"no headler",
		[]byte("\n00\n"),
		[]byte(""),
		ErrMalformedChunk,
	},
	{
		"malformed header",
		[]byte("\n#big\n"),
		[]byte(""),
		ErrMalformedChunk,
	},
	{
		"zero len chunk",
		[]byte("\n#0\n"),
		[]byte(""),
		ErrMalformedChunk,
	},
	{
		"too big chunk",
		[]byte("\n#4294967296\n"),
		[]byte(""),
		ErrMalformedChunk,
	},
	{"rfc example rpc", rfcChunkedRPC, rfcUnchunkedRPC, nil},
}

func TestChunkReaderReadByte(t *testing.T) {
	for _, tc := range chunkedTests {
		t.Run(tc.name, func(t *testing.T) {
			r := &chunkedReader{
				r: bufio.NewReader(bytes.NewReader(tc.input)),
			}

			buf := make([]byte, 8192)

			var (
				b   byte
				n   int
				err error
			)
			for {
				b, err = r.ReadByte()
				if err != nil {
					break
				}
				buf[n] = b
				n++
			}
			buf = buf[:n]

			if !errors.Is(err, io.EOF) {
				be.Equal(t, tc.err, err)
			}
			be.Equal(t, string(tc.want), string(buf))

			closeErr := r.Close()
			if tc.err == nil {
				be.NilErr(t, closeErr)
			}
		})
	}
}

func TestChunkReaderRead(t *testing.T) {
	for _, tc := range chunkedTests {
		t.Run(tc.name, func(t *testing.T) {
			r := &chunkedReader{
				r: bufio.NewReader(bytes.NewReader(tc.input)),
			}

			got, err := io.ReadAll(r)
			be.Equal(t, tc.err, err)
			be.Equal(t, string(tc.want), string(got))

			closeErr := r.Close()
			if tc.err == nil {
				be.NilErr(t, closeErr)
			}
		})
	}
}

func TestChunkWriter(t *testing.T) {
	buf := bytes.Buffer{}
	w := &chunkedWriter{w: bufio.NewWriter(&buf)}

	n, err := w.Write([]byte("foo"))
	be.NilErr(t, err)
	be.Equal(t, 3, n)

	n, err = w.Write([]byte("quux"))
	be.NilErr(t, err)
	be.Equal(t, 4, n)

	err = w.Close()
	be.NilErr(t, err)

	want := []byte("\n#3\nfoo\n#4\nquux\n##\n")
	be.Equal(t, string(want), buf.String())
}

var (
	rfcMarkedRPC = []byte(`
<?xml version="1.0" encoding="UTF-8"?>
<rpc message-id="105"
xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <get-config>
    <source><running/></source>
    <config xmlns="http://example.com/schema/1.2/config">
     <users/>
    </config>
  </get-config>
</rpc>
]]>]]>`)
	rfcUnframedRPC = rfcMarkedRPC[:len(rfcMarkedRPC)-6]
)

var framedTests = []struct {
	name        string
	input, want []byte
	err         error
}{
	{
		"normal",
		[]byte("foo]]>]]>"),
		[]byte("foo"),
		nil,
	},
	{
		"empty frame",
		[]byte("]]>]]>"),
		[]byte(""),
		nil,
	},
	{
		"next message",
		[]byte("foo]]>]]>bar]]>]]>"),
		[]byte("foo"), nil,
	},
	{
		"no delim",
		[]byte("uhohwhathappened"),
		[]byte("uhohwhathappened"),
		io.ErrUnexpectedEOF,
	},
	{
		"truncated delim",
		[]byte("foo]]>"),
		[]byte("foo"),
		io.ErrUnexpectedEOF,
	},
	{
		"partial delim",
		[]byte("foo]]>]]bar]]>]]>"),
		[]byte("foo]]>]]bar"),
		nil,
	},
	{"rfc example rpc", rfcMarkedRPC, rfcUnframedRPC, nil},
}

func TestMarkedReadByte(t *testing.T) {
	for _, tc := range framedTests {
		t.Run(tc.name, func(t *testing.T) {
			r := &markedReader{
				r: bufio.NewReader(bytes.NewReader(tc.input)),
			}

			buf := make([]byte, 8192)
			var (
				b   byte
				n   int
				err error
			)
			for {
				b, err = r.ReadByte()
				if err != nil {
					break
				}
				buf[n] = b
				n++
			}
			buf = buf[:n]

			if !errors.Is(err, io.EOF) {
				be.Equal(t, err, tc.err)
			}

			be.Equal(t, string(tc.want), string(buf))

			closeErr := r.Close()
			if tc.err == nil {
				be.NilErr(t, closeErr)
			}
		})
	}
}

func TestMarkedRead(t *testing.T) {
	for _, tc := range framedTests {
		t.Run(tc.name, func(t *testing.T) {
			r := &markedReader{
				r: bufio.NewReader(bytes.NewReader(tc.input)),
			}
			got, err := io.ReadAll(r)
			be.Equal(t, err, tc.err)
			be.Equal(t, string(tc.want), string(got))

			closeErr := r.Close()
			if tc.err == nil {
				be.NilErr(t, closeErr)
			}
		})
	}
}

// openMessageReader delivers the supplied fragments without closing the stream.
// An extra read would block on a live connection, so fail immediately instead.
type openMessageReader struct {
	t      *testing.T
	chunks []string
}

func (r *openMessageReader) Read(p []byte) (int, error) {
	if len(r.chunks) == 0 {
		r.t.Error("read past a complete message on an open stream")
		return 0, io.ErrNoProgress
	}
	n := copy(p, r.chunks[0])
	r.chunks[0] = r.chunks[0][n:]
	if len(r.chunks[0]) == 0 {
		r.chunks = r.chunks[1:]
	}
	return n, nil
}

func TestMarkedReadOpenStream(t *testing.T) {
	for _, size := range []int{1, 512, 4096, 32768} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			src := &openMessageReader{t: t, chunks: []string{"foo]]>]]>"}}
			r := &markedReader{r: bufio.NewReader(src)}
			buf := make([]byte, size)
			var got []byte
			for {
				n, err := r.Read(buf)
				got = append(got, buf[:n]...)
				if errors.Is(err, io.EOF) {
					break
				}
				be.NilErr(t, err)
			}
			be.Equal(t, "foo", string(got))
			n, err := r.Read(buf)
			be.Equal(t, 0, n)
			be.True(t, errors.Is(err, io.EOF))
			be.NilErr(t, r.Close())
		})
	}
}

func TestMarkedReadSplitDelimiter(t *testing.T) {
	// Move the delimiter across the 16-byte bufio buffer boundary and split
	// every position in the delimiter across separate underlying reads.
	for _, pattern := range []string{"x", "x]", "x]]", "x]]>", "x]]>]", "x]]>]]"} {
		for padding := 10; padding <= 16; padding++ {
			for split := 1; split < len(endOfMsg); split++ {
				t.Run(fmt.Sprintf("pattern=%s/padding=%d/split=%d", pattern, padding, split), func(t *testing.T) {
					want := strings.Repeat(pattern, 16) + strings.Repeat("x", padding)
					src := &openMessageReader{t: t, chunks: []string{
						want + string(endOfMsg[:split]), string(endOfMsg[split:]),
					}}
					r := &markedReader{r: bufio.NewReaderSize(src, 16)}
					got, err := io.ReadAll(r)
					be.NilErr(t, err)
					be.Equal(t, want, string(got))
					be.NilErr(t, r.Close())
				})
			}
		}
	}
}

func TestMarkedReadNextMessage(t *testing.T) {
	src := &openMessageReader{t: t, chunks: []string{"foo]]>]]>bar]]>]]>"}}
	f := NewFramer(src, io.Discard)
	for _, want := range []string{"foo", "bar"} {
		r, err := f.MsgReader()
		be.NilErr(t, err)
		got, err := io.ReadAll(r)
		be.NilErr(t, err)
		be.Equal(t, want, string(got))
		be.NilErr(t, r.Close())
	}
}

func TestFramerCloseDrainsMessage(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		for _, prefix := range []int{0, 1, 4095, 8192} {
			t.Run(fmt.Sprintf("chunked=%t/read=%d", chunked, prefix), func(t *testing.T) {
				var wire bytes.Buffer
				f := NewFramer(&wire, &wire)
				if chunked {
					f.Upgrade()
				}
				for _, payload := range []string{strings.Repeat("x]]y", 4096), "next"} {
					w, err := f.MsgWriter()
					be.NilErr(t, err)
					_, err = io.WriteString(w, payload)
					be.NilErr(t, err)
					be.NilErr(t, w.Close())
				}
				r, err := f.MsgReader()
				be.NilErr(t, err)
				_, err = io.ReadFull(r, make([]byte, prefix))
				be.NilErr(t, err)
				be.NilErr(t, r.Close())
				be.NilErr(t, r.Close())
				_, err = r.Read(make([]byte, 1))
				be.True(t, errors.Is(err, ErrInvalidIO))
				r, err = f.MsgReader()
				be.NilErr(t, err)
				got, err := io.ReadAll(r)
				be.NilErr(t, err)
				be.Equal(t, "next", string(got))
				be.NilErr(t, r.Close())
			})
		}
	}
}

func TestMarkedWriter(t *testing.T) {
	buf := bytes.Buffer{}
	w := &markedWriter{w: bufio.NewWriter(&buf)}

	n, err := w.Write([]byte("foo"))
	be.NilErr(t, err)
	be.Equal(t, 3, n)

	err = w.Close()
	be.NilErr(t, err)

	want := []byte("foo]]>]]>")
	be.Equal(t, string(want), buf.String())
}

const (
	// Chunk size used for generating synthetic data.
	// 4KB is a reasonable default for many network implementations.
	benchChunkSize = 4096
)

// generateChunkedData creates a valid chunked message of approx totalSize bytes.
func generateChunkedData(totalSize int) []byte {
	buf := bytes.Buffer{}
	// Use a recognizable pattern
	payload := []byte("0123456789abcdef")

	current := 0
	for current < totalSize {
		// Determine size for this specific chunk
		size := min(totalSize-current, benchChunkSize)

		// Write header: \n#<len>\n
		fmt.Fprintf(&buf, "\n#%d\n", size)

		// Write payload repeating the pattern
		for i := range size {
			buf.WriteByte(payload[i%len(payload)])
		}
		current += size
	}

	// Write End-of-Chunks
	buf.Write([]byte("\n##\n"))
	return buf.Bytes()
}

// generateMarkedData creates a valid end-of-message delimited message of approx
// totalSize bytes.
func generateMarkedData(totalSize int) []byte {
	buf := bytes.Buffer{}
	payload := []byte("0123456789abcdef")

	for i := range totalSize {
		buf.WriteByte(payload[i%len(payload)])
	}
	buf.Write(endOfMsg)
	return buf.Bytes()
}

// These benchmarks reuse the connection buffers but create a fresh message
// reader/writer each time, just as a long-lived transport does.
func BenchmarkFramerWrite(b *testing.B) {
	for _, chunked := range []bool{false, true} {
		for _, size := range []int{200, 4096, 128 * 1024} {
			b.Run(fmt.Sprintf("chunked=%t/bytes=%d", chunked, size), func(b *testing.B) {
				data := bytes.Repeat([]byte("x"), size)
				f := NewFramer(nil, io.Discard)
				if chunked {
					f.Upgrade()
				}
				b.ReportAllocs()
				b.SetBytes(int64(size))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					w, err := f.MsgWriter()
					if err != nil {
						b.Fatal(err)
					}
					if n, err := w.Write(data); err != nil || n != size {
						b.Fatalf("Write = %d, %v", n, err)
					}
					if err := w.Close(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkFramerDrain(b *testing.B) {
	for _, chunked := range []bool{false, true} {
		for _, size := range []int{200, 128 * 1024, 10 * 1024 * 1024} {
			b.Run(fmt.Sprintf("chunked=%t/bytes=%d", chunked, size), func(b *testing.B) {
				data := generateMarkedData(size)
				if chunked {
					data = generateChunkedData(size)
				}
				src := bytes.NewReader(data)
				f := NewFramer(src, io.Discard)
				if chunked {
					f.Upgrade()
				}
				b.ReportAllocs()
				b.SetBytes(int64(size))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					src.Reset(data)
					f.br.Reset(src)
					r, err := f.MsgReader()
					if err != nil {
						b.Fatal(err)
					}
					if err := r.Close(); err != nil {
						b.Fatal(err)
					}
					if src.Len()+f.br.Buffered() != 0 {
						b.Fatal("message not fully drained")
					}
				}
			})
		}
	}
}

// Delimiter candidates are common in XML containing lists or CDATA. Keep a
// separate workload so a fast path for plain text does not hide regressions.
func BenchmarkMarkedReadCandidates(b *testing.B) {
	data := bytes.Repeat([]byte("<value>]]x]</value>"), 8192)
	size := len(data)
	data = append(data, endOfMsg...)
	src := bytes.NewReader(data)
	br := bufio.NewReader(src)
	r := &markedReader{r: br}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src.Reset(data)
		br.Reset(src)
		r.eof = false
		if n, err := io.Copy(io.Discard, r); err != nil || n != int64(size) {
			b.Fatalf("Copy = %d, %v", n, err)
		}
	}
}

func BenchmarkChunkedRead(b *testing.B) {
	benchmarks := []struct {
		name string
		size int
	}{
		{"Small_200B", 200},
		{"Medium_128KB", 128 * 1024},
		{"Large_10MB", 10 * 1024 * 1024},
	}

	dst := io.Discard

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			data := generateChunkedData(bm.size)
			src := bytes.NewReader(data)

			br := bufio.NewReader(src)
			r := &chunkedReader{r: br}

			b.SetBytes(int64(bm.size))
			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				src.Reset(data)
				br.Reset(src)
				r.eof = false

				n, err := io.Copy(dst, r)
				if err != nil {
					b.Fatal(err)
				}
				if n != int64(bm.size) {
					b.Fatalf("read %d bytes, want %d", n, bm.size)
				}
			}
		})
	}
}

func BenchmarkChunkedReadByte(b *testing.B) {
	benchmarks := []struct {
		name string
		size int
	}{
		{"Small_200B", 200},
		{"Medium_128KB", 128 * 1024},
		// ReadByte on 10MB is extremely slow and mostly tests CPU patience,
		// but included for completeness if desired.
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			data := generateChunkedData(bm.size)
			src := bytes.NewReader(data)

			br := bufio.NewReader(src)
			r := &chunkedReader{r: br}

			b.SetBytes(int64(bm.size))
			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				src.Reset(data)
				br.Reset(src)
				r.eof = false

				n := 0
				for {
					_, err := r.ReadByte()
					if err != nil {
						if errors.Is(err, io.EOF) {
							break
						}
						b.Fatal(err)
					}
					n++
				}
				if n != bm.size {
					b.Fatalf("read %d bytes, want %d", n, bm.size)
				}
			}
		})
	}
}

func BenchmarkMarkedRead(b *testing.B) {
	benchmarks := []struct {
		name string
		size int
	}{
		{"Small_200B", 200},
		{"Medium_128KB", 128 * 1024},
		{"Large_10MB", 10 * 1024 * 1024},
	}

	dst := io.Discard

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			data := generateMarkedData(bm.size)
			src := bytes.NewReader(data)

			br := bufio.NewReader(src)
			r := &markedReader{r: br}

			b.SetBytes(int64(bm.size))
			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				src.Reset(data)
				br.Reset(src)
				r.eof = false

				n, err := io.Copy(dst, r)
				if err != nil {
					b.Fatal(err)
				}
				if n != int64(bm.size) {
					b.Fatalf("read %d bytes, want %d", n, bm.size)
				}
			}
		})
	}
}

func BenchmarkMarkedReadByte(b *testing.B) {
	benchmarks := []struct {
		name string
		size int
	}{
		{"Small_200B", 200},
		{"Medium_128KB", 128 * 1024},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			data := generateMarkedData(bm.size)
			src := bytes.NewReader(data)

			br := bufio.NewReader(src)
			r := &markedReader{r: br}

			b.SetBytes(int64(bm.size))
			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				src.Reset(data)
				br.Reset(src)
				r.eof = false

				n := 0
				for {
					_, err := r.ReadByte()
					if err != nil {
						if errors.Is(err, io.EOF) {
							break
						}
						b.Fatal(err)
					}
					n++
				}
				if n != bm.size {
					b.Fatalf("read %d bytes, want %d", n, bm.size)
				}
			}
		})
	}
}

func TestWriterCloseWithoutWrite(t *testing.T) {
	for _, tc := range []struct {
		name    string
		chunked bool
		want    string
	}{
		{name: "end of message", want: "foo]]>]]>"},
		{name: "chunked", chunked: true, want: "\n#3\nfoo\n##\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			f := NewFramer(nil, &out)
			if tc.chunked {
				f.Upgrade()
			}

			w, err := f.MsgWriter()
			be.NilErr(t, err)
			be.NilErr(t, w.Close())
			be.Equal(t, "", out.String())

			// The writer has been released for the next message.
			w, err = f.MsgWriter()
			be.NilErr(t, err)
			_, err = io.WriteString(w, "foo")
			be.NilErr(t, err)
			be.NilErr(t, w.Close())
			be.Equal(t, tc.want, out.String())
		})
	}
}
