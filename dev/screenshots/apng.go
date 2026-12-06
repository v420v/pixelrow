package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"time"
)

type still struct {
	img image.Image
	// stay is 65 seconds at most, which is what the format holds of milliseconds.
	stay time.Duration
}

const pngHeader = "\x89PNG\r\n\x1a\n"

// A viewer that knows nothing of animation shows the first of stills.
// The stills must be of one size and one kind of pixel, as they share the header of the first.
func writeAPNG(w io.Writer, stills []still) error {
	if len(stills) == 0 {
		return errors.New("an animation needs a still")
	}
	var out bytes.Buffer
	out.WriteString(pngHeader)
	var header []byte
	// The chunks of the animation are numbered in the order they come, the ones that control and the ones that hold pixels alike.
	seq := uint32(0)
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	for i, s := range stills {
		var one bytes.Buffer
		if err := encoder.Encode(&one, s.img); err != nil {
			return err
		}
		chunks, err := readChunks(one.Bytes())
		if err != nil {
			return err
		}
		if i == 0 {
			header = chunks[0].data
			writeChunk(&out, "IHDR", header)
			// The 0 is how many times to play, which is without end.
			writeChunk(&out, "acTL", binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(len(stills))), 0))
		} else if !bytes.Equal(chunks[0].data, header) {
			return fmt.Errorf("still %d is not of the size and the kind of pixel of the first", i)
		}
		size := s.img.Bounds().Size()
		control := binary.BigEndian.AppendUint32(nil, seq)
		control = binary.BigEndian.AppendUint32(control, uint32(size.X))
		control = binary.BigEndian.AppendUint32(control, uint32(size.Y))
		// At the corner of the picture, which every still covers whole.
		control = binary.BigEndian.AppendUint32(control, 0)
		control = binary.BigEndian.AppendUint32(control, 0)
		control = binary.BigEndian.AppendUint16(control, uint16(s.stay/time.Millisecond))
		control = binary.BigEndian.AppendUint16(control, 1000)
		// Left as it is when its time is over, and put in place of what was there.
		control = append(control, 0, 0)
		writeChunk(&out, "fcTL", control)
		seq++
		for _, c := range chunks {
			if c.kind != "IDAT" {
				continue
			}
			if i == 0 {
				writeChunk(&out, "IDAT", c.data)
				continue
			}
			writeChunk(&out, "fdAT", append(binary.BigEndian.AppendUint32(nil, seq), c.data...))
			seq++
		}
	}
	writeChunk(&out, "IEND", nil)
	_, err := w.Write(out.Bytes())
	return err
}

type chunk struct {
	kind string
	data []byte
}

func readChunks(file []byte) ([]chunk, error) {
	var chunks []chunk
	left := file[len(pngHeader):]
	for len(left) >= 12 {
		n := int(binary.BigEndian.Uint32(left))
		if len(left) < 12+n {
			break
		}
		chunks = append(chunks, chunk{kind: string(left[4:8]), data: left[8 : 8+n]})
		left = left[12+n:]
	}
	if len(chunks) == 0 || chunks[0].kind != "IHDR" {
		return nil, fmt.Errorf("the encoder wrote a PNG that does not start with its header")
	}
	return chunks, nil
}

func writeChunk(out *bytes.Buffer, kind string, data []byte) {
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data))))
	body := append([]byte(kind), data...)
	out.Write(body)
	out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(body)))
}

// A last row or column that has no pair is left out.
// The colors are not weighed by how much they cover, so img must be opaque.
func halve(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			at := out.PixOffset(x, y)
			for ch := range 4 {
				sum := 0
				for _, p := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					sum += int(img.Pix[img.PixOffset(b.Min.X+2*x+p[0], b.Min.Y+2*y+p[1])+ch])
				}
				out.Pix[at+ch] = uint8((sum + 2) / 4)
			}
		}
	}
	return out
}
