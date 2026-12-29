package migrate

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
)

// plistDepth is how deep the values of a property list may lie in one another, which keeps one that holds itself from being read forever.
const plistDepth = 64

var errPlist = errors.New("the property list is cut short or damaged")

// plist decodes a property list, as XML or in the binary format, into maps, slices, strings, int64s, float64s and bools.
// A date is its text or its seconds, and data is dropped, as no connection is read from either.
func plist(data []byte) (any, error) {
	if bytes.HasPrefix(data, []byte("bplist")) {
		return binaryPlist(data)
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, errPlist
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local != "plist" {
			return xmlValue(d, el, 0)
		}
	}
}

func xmlValue(d *xml.Decoder, el xml.StartElement, depth int) (any, error) {
	if depth > plistDepth {
		return nil, errPlist
	}
	switch el.Name.Local {
	case "dict", "array":
		dict, list, key := map[string]any{}, []any{}, ""
		for {
			tok, err := d.Token()
			if err != nil {
				return nil, errPlist
			}
			switch t := tok.(type) {
			case xml.EndElement:
				if el.Name.Local == "dict" {
					return dict, nil
				}
				return list, nil
			case xml.StartElement:
				if t.Name.Local == "key" {
					if err := d.DecodeElement(&key, &t); err != nil {
						return nil, errPlist
					}
					continue
				}
				v, err := xmlValue(d, t, depth+1)
				if err != nil {
					return nil, err
				}
				dict[key], list = v, append(list, v)
			}
		}
	case "true", "false":
		return el.Name.Local == "true", d.Skip()
	}
	var s string
	if err := d.DecodeElement(&s, &el); err != nil {
		return nil, errPlist
	}
	switch el.Name.Local {
	case "integer":
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return nil, errPlist
		}
		return n, nil
	case "real":
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil, errPlist
		}
		return f, nil
	case "data":
		return nil, nil
	}
	return s, nil
}

// binary is a property list of the binary format: its objects lie anywhere in data, and offsets says where each starts.
type binaryList struct {
	data    []byte
	offsets []uint64
	// refSize is how many bytes name an object where an array or a dictionary lists what it holds.
	refSize int
}

func binaryPlist(data []byte) (any, error) {
	// The last 32 bytes say how the rest is laid out.
	if len(data) < 40 {
		return nil, errPlist
	}
	trailer := data[len(data)-32:]
	offsetSize, refSize := int(trailer[6]), int(trailer[7])
	count, top, table := binary.BigEndian.Uint64(trailer[8:]), binary.BigEndian.Uint64(trailer[16:]), binary.BigEndian.Uint64(trailer[24:])
	if offsetSize < 1 || offsetSize > 8 || refSize < 1 || refSize > 8 || count > uint64(len(data)) || table > uint64(len(data)) || top >= count {
		return nil, errPlist
	}
	if uint64(len(data))-table < count*uint64(offsetSize) {
		return nil, errPlist
	}
	b := &binaryList{data: data, refSize: refSize, offsets: make([]uint64, count)}
	for i := range b.offsets {
		b.offsets[i] = uintOf(data[int(table)+i*offsetSize:][:offsetSize])
	}
	return b.object(top, 0)
}

func uintOf(b []byte) uint64 {
	var n uint64
	for _, c := range b {
		n = n<<8 | uint64(c)
	}
	return n
}

// take gives the n bytes at at, or nothing where the file ends before them.
func (b *binaryList) take(at, n uint64) ([]byte, bool) {
	if at > uint64(len(b.data)) || n > uint64(len(b.data))-at {
		return nil, false
	}
	return b.data[at : at+n], true
}

func (b *binaryList) object(ref uint64, depth int) (any, error) {
	if ref >= uint64(len(b.offsets)) || depth > plistDepth {
		return nil, errPlist
	}
	at := b.offsets[ref]
	head, ok := b.take(at, 1)
	if !ok {
		return nil, errPlist
	}
	kind, low := head[0]>>4, uint64(head[0]&0x0f)
	at++
	switch kind {
	case 0x0:
		return low == 0x9, nil
	case 0x1, 0x2, 0x3:
		raw, ok := b.take(at, 1<<low)
		if !ok || low > 4 {
			return nil, errPlist
		}
		switch {
		case kind == 0x1:
			// Sixteen bytes hold a number no port or flag is, so the lower eight are all that is read.
			return int64(uintOf(raw[max(0, len(raw)-8):])), nil
		case len(raw) == 4:
			return float64(math.Float32frombits(uint32(uintOf(raw)))), nil
		case len(raw) == 8:
			return math.Float64frombits(uintOf(raw)), nil
		}
		return nil, errPlist
	}
	// What has a length keeps it in the low bits, or after them as a number of its own when it does not fit.
	n := low
	if low == 0xf {
		size, ok := b.take(at, 1)
		if !ok || size[0]>>4 != 0x1 || size[0]&0x0f > 3 {
			return nil, errPlist
		}
		raw, ok := b.take(at+1, 1<<(size[0]&0x0f))
		if !ok {
			return nil, errPlist
		}
		n, at = uintOf(raw), at+1+uint64(len(raw))
	}
	switch kind {
	case 0x4:
		return nil, nil
	case 0x5:
		raw, ok := b.take(at, n)
		if !ok {
			return nil, errPlist
		}
		return string(raw), nil
	case 0x6:
		if n > uint64(len(b.data)) {
			return nil, errPlist
		}
		raw, ok := b.take(at, n*2)
		if !ok {
			return nil, errPlist
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(raw[i*2:])
		}
		return string(utf16.Decode(units)), nil
	case 0xa, 0xd:
		if n > uint64(len(b.data)) {
			return nil, errPlist
		}
		// A dictionary lists its keys and then its values, an array its values alone.
		lists := uint64(1)
		if kind == 0xd {
			lists = 2
		}
		refs, ok := b.take(at, n*lists*uint64(b.refSize))
		if !ok {
			return nil, errPlist
		}
		values := make([]any, n*lists)
		for i := range values {
			v, err := b.object(uintOf(refs[i*b.refSize:][:b.refSize]), depth+1)
			if err != nil {
				return nil, err
			}
			values[i] = v
		}
		if kind == 0xa {
			return values, nil
		}
		dict := map[string]any{}
		for i := range n {
			key, ok := values[i].(string)
			if !ok {
				return nil, errPlist
			}
			dict[key] = values[n+i]
		}
		return dict, nil
	}
	return nil, errPlist
}

func readPlist(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root, err := plist(data)
	if err != nil {
		return nil, fmt.Errorf("%s is not a property list: %w", path, err)
	}
	return root, nil
}
