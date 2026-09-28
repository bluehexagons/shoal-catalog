package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"io"
	"os"
)

// JPEG rotation is applied before metadata is discarded for listing exports.
func jpegOrientation(file *os.File) (int, error) {
	defer file.Seek(0, io.SeekStart)
	prefix, err := io.ReadAll(io.LimitReader(file, 256<<10))
	if err != nil {
		return 1, err
	}
	if len(prefix) < 4 || prefix[0] != 0xff || prefix[1] != 0xd8 {
		return 1, nil
	}
	for offset := 2; offset+4 <= len(prefix); {
		if prefix[offset] != 0xff {
			break
		}
		marker := prefix[offset+1]
		offset += 2
		if marker == 0xda || marker == 0xd9 {
			break
		}
		if marker == 0xff || marker == 0x00 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if offset+2 > len(prefix) {
			break
		}
		length := int(binary.BigEndian.Uint16(prefix[offset : offset+2]))
		if length < 2 || offset+length > len(prefix) {
			break
		}
		segment := prefix[offset+2 : offset+length]
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:]), nil
		}
		offset += length
	}
	return 1, nil
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}
	ifd := uint64(order.Uint32(data[4:8]))
	if ifd+2 > uint64(len(data)) {
		return 1
	}
	count := uint64(order.Uint16(data[ifd : ifd+2]))
	for index := uint64(0); index < count; index++ {
		entry := ifd + 2 + index*12
		if entry+12 > uint64(len(data)) {
			break
		}
		if order.Uint16(data[entry:entry+2]) == 0x0112 && order.Uint16(data[entry+2:entry+4]) == 3 && order.Uint32(data[entry+4:entry+8]) == 1 {
			orientation := int(order.Uint16(data[entry+8 : entry+10]))
			if orientation >= 1 && orientation <= 8 {
				return orientation
			}
		}
	}
	return 1
}

func orientImage(source image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return source
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	outputWidth, outputHeight := width, height
	if orientation >= 5 {
		outputWidth, outputHeight = height, width
	}
	output := image.NewRGBA(image.Rect(0, 0, outputWidth, outputHeight))
	for y := 0; y < outputHeight; y++ {
		for x := 0; x < outputWidth; x++ {
			sourceX, sourceY := x, y
			switch orientation {
			case 2:
				sourceX = width - 1 - x
			case 3:
				sourceX, sourceY = width-1-x, height-1-y
			case 4:
				sourceY = height - 1 - y
			case 5:
				sourceX, sourceY = y, x
			case 6:
				sourceX, sourceY = y, height-1-x
			case 7:
				sourceX, sourceY = width-1-y, height-1-x
			case 8:
				sourceX, sourceY = width-1-y, x
			}
			output.Set(x, y, source.At(bounds.Min.X+sourceX, bounds.Min.Y+sourceY))
		}
	}
	return output
}
