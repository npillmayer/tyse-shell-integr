package stream

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

type frameReader struct{ r *bufio.Reader }

func newFrameReader(r io.Reader) frameReader {
	return frameReader{bufio.NewReaderSize(r, maxFrame+1)}
}

// next borrows the reader buffer until the next call. A frame must have its
// delimiter even at EOF. ReadSlice bounds memory before any JSON decoding.
func (r frameReader) next() ([]byte, error) {
	line, err := r.r.ReadSlice('\n')
	switch {
	case errors.Is(err, bufio.ErrBufferFull):
		return nil, fmt.Errorf("%w: frame too large", ErrLimit)
	case errors.Is(err, io.EOF) && len(line) > 0:
		return nil, fmt.Errorf("%w: truncated frame", ErrProtocol)
	case err != nil:
		return nil, err
	case !utf8.Valid(line):
		return nil, fmt.Errorf("%w: invalid UTF-8", ErrProtocol)
	}
	return line[:len(line)-1], nil
}

func writeFrame(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 || n > len(data) {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

// Use decoder tokens so duplicate IDs, outcomes and answers cannot silently
// overwrite one another. Only shallow, single-object messages are supported.
func parse(data []byte) (object, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	value, err := readJSON(d, 0)
	if err != nil {
		return nil, err
	}
	o, ok := value.(object)
	if _, err := d.Token(); !ok || err != io.EOF {
		return nil, ErrProtocol
	}
	return o, nil
}

func readJSON(d *json.Decoder, depth int) (any, error) {
	if depth > 8 {
		return nil, ErrProtocol
	}
	tok, err := d.Token()
	if err != nil {
		return nil, ErrProtocol
	}
	switch tok {
	case json.Delim('{'):
		o := object{}
		for d.More() {
			key, err := d.Token()
			k, ok := key.(string)
			if err != nil || !ok {
				return nil, ErrProtocol
			}
			if _, exists := o[k]; exists {
				return nil, ErrProtocol
			}
			v, err := readJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
			o[k] = v
		}
		if end, err := d.Token(); err != nil || end != json.Delim('}') {
			return nil, ErrProtocol
		}
		return o, nil
	case json.Delim('['):
		var a []any
		for d.More() {
			v, err := readJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		if end, err := d.Token(); err != nil || end != json.Delim(']') {
			return nil, ErrProtocol
		}
		return a, nil
	default:
		return tok, nil
	}
}
