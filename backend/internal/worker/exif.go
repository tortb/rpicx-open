package worker

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

type exifMetadata struct {
	Raw          map[string]interface{}
	Latitude     *float64
	Longitude    *float64
	CameraMake   string
	CameraModel  string
	ISO          int
	FocalLength  string
	ShutterSpeed string
}

func parseJPEGEXIF(data []byte) (exifMetadata, error) {
	const markerAPP1 = 0xE1
	for offset := 2; offset+4 <= len(data) && data[0] == 0xFF && data[1] == 0xD8; {
		if data[offset] != 0xFF {
			offset++
			continue
		}
		marker := data[offset+1]
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		segmentLength := int(binary.BigEndian.Uint16(data[offset+2 : offset+4]))
		if segmentLength < 2 || offset+2+segmentLength > len(data) {
			break
		}
		segment := data[offset+4 : offset+2+segmentLength]
		if marker == markerAPP1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return parseTIFF(segment[6:])
		}
		offset += 2 + segmentLength
	}
	return exifMetadata{Raw: map[string]interface{}{}}, nil
}

func parseTIFF(data []byte) (exifMetadata, error) {
	if len(data) < 8 {
		return exifMetadata{}, errors.New("invalid EXIF TIFF header")
	}
	var order binary.ByteOrder = binary.BigEndian
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
	default:
		return exifMetadata{}, errors.New("invalid EXIF byte order")
	}
	if order.Uint16(data[2:4]) != 42 {
		return exifMetadata{}, errors.New("invalid EXIF TIFF magic")
	}
	firstIFD := int(order.Uint32(data[4:8]))
	result := exifMetadata{Raw: map[string]interface{}{}}
	if err := readIFD(data, order, firstIFD, &result, false); err != nil {
		return exifMetadata{}, err
	}
	return result, nil
}

func readIFD(data []byte, order binary.ByteOrder, offset int, result *exifMetadata, gps bool) error {
	entries, err := ifdEntries(data, order, offset)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		value, err := entry.value(data, order)
		if err != nil {
			continue
		}
		if gps {
			readGPSEntry(result, entry.tag, value)
			continue
		}
		switch entry.tag {
		case 0x010F:
			result.CameraMake = stringValue(value)
			result.Raw["Make"] = result.CameraMake
		case 0x0110:
			result.CameraModel = stringValue(value)
			result.Raw["Model"] = result.CameraModel
		case 0x829A:
			result.ShutterSpeed = rationalString(value)
			result.Raw["ExposureTime"] = result.ShutterSpeed
		case 0x8827:
			result.ISO = intValue(value)
			result.Raw["ISOSpeedRatings"] = result.ISO
		case 0x920A:
			result.FocalLength = rationalString(value)
			result.Raw["FocalLength"] = result.FocalLength
		case 0x8769:
			if pointer := intValue(value); pointer > 0 {
				_ = readIFD(data, order, pointer, result, false)
			}
		case 0x8825:
			if pointer := intValue(value); pointer > 0 {
				_ = readIFD(data, order, pointer, result, true)
			}
		case 0x9003:
			result.Raw["DateTimeOriginal"] = stringValue(value)
		}
	}
	return nil
}

type ifdEntry struct {
	tag, typ, count, valueOffset int
	raw                          []byte
}

func ifdEntries(data []byte, order binary.ByteOrder, offset int) ([]ifdEntry, error) {
	if offset < 0 || offset+2 > len(data) {
		return nil, errors.New("invalid EXIF IFD offset")
	}
	count := int(order.Uint16(data[offset : offset+2]))
	if count > 1024 || offset+2+count*12 > len(data) {
		return nil, errors.New("invalid EXIF IFD entries")
	}
	entries := make([]ifdEntry, 0, count)
	for i := 0; i < count; i++ {
		start := offset + 2 + i*12
		entry := ifdEntry{tag: int(order.Uint16(data[start : start+2])), typ: int(order.Uint16(data[start+2 : start+4])), count: int(order.Uint32(data[start+4 : start+8])), valueOffset: start + 8}
		size := typeSize(entry.typ) * entry.count
		if size <= 4 {
			entry.raw = data[entry.valueOffset : entry.valueOffset+4]
		} else {
			pointer := int(order.Uint32(data[entry.valueOffset : entry.valueOffset+4]))
			if pointer < 0 || pointer+size > len(data) {
				continue
			}
			entry.raw = data[pointer : pointer+size]
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (e ifdEntry) value(_ []byte, order binary.ByteOrder) (interface{}, error) {
	if len(e.raw) == 0 {
		return nil, errors.New("empty EXIF value")
	}
	switch e.typ {
	case 2:
		return bytes.TrimRight(e.raw, "\x00"), nil
	case 3:
		if len(e.raw) < 2 {
			return nil, errors.New("invalid EXIF short")
		}
		return int(order.Uint16(e.raw)), nil
	case 4:
		if len(e.raw) < 4 {
			return nil, errors.New("invalid EXIF long")
		}
		return int(order.Uint32(e.raw)), nil
	case 5:
		if len(e.raw) < e.count*8 {
			return nil, errors.New("invalid EXIF rational")
		}
		values := make([][2]uint32, e.count)
		for i := range values {
			start := i * 8
			values[i] = [2]uint32{order.Uint32(e.raw[start:]), order.Uint32(e.raw[start+4:])}
		}
		if len(values) == 1 {
			return values[0], nil
		}
		return values, nil
	case 10:
		if len(e.raw) < 8 {
			return nil, errors.New("invalid EXIF signed rational")
		}
		return [2]int32{int32(order.Uint32(e.raw)), int32(order.Uint32(e.raw[4:]))}, nil
	default:
		return nil, errors.New("unsupported EXIF type")
	}
}

func typeSize(typ int) int {
	switch typ {
	case 1, 2, 6, 7:
		return 1
	case 3, 8:
		return 2
	case 4, 9:
		return 4
	case 5, 10:
		return 8
	default:
		return 0
	}
}
func stringValue(value interface{}) string {
	if data, ok := value.([]byte); ok {
		return string(bytes.TrimSpace(data))
	}
	return fmt.Sprint(value)
}
func intValue(value interface{}) int {
	if value, ok := value.(int); ok {
		return value
	}
	return 0
}
func rational(value interface{}) float64 {
	switch value := value.(type) {
	case [2]uint32:
		if value[1] != 0 {
			return float64(value[0]) / float64(value[1])
		}
	case [2]int32:
		if value[1] != 0 {
			return float64(value[0]) / float64(value[1])
		}
	}
	return 0
}
func rationalString(value interface{}) string {
	switch value := value.(type) {
	case [2]uint32:
		if value[1] == 0 {
			return ""
		}
		if value[1] == 1 {
			return fmt.Sprintf("%d", value[0])
		}
		return fmt.Sprintf("%d/%d", value[0], value[1])
	case [2]int32:
		if value[1] == 0 {
			return ""
		}
		if value[1] == 1 {
			return fmt.Sprintf("%d", value[0])
		}
		return fmt.Sprintf("%d/%d", value[0], value[1])
	default:
		return ""
	}
}

func readGPSEntry(result *exifMetadata, tag int, value interface{}) {
	switch tag {
	case 1:
		result.Raw["GPSLatitudeRef"] = stringValue(value)
	case 2:
		result.Raw["GPSLatitude"] = value
	case 3:
		result.Raw["GPSLongitudeRef"] = stringValue(value)
	case 4:
		result.Raw["GPSLongitude"] = value
	}
	lat, okLat := gpsCoordinate(result.Raw["GPSLatitude"], result.Raw["GPSLatitudeRef"])
	lon, okLon := gpsCoordinate(result.Raw["GPSLongitude"], result.Raw["GPSLongitudeRef"])
	if okLat {
		result.Latitude = &lat
	}
	if okLon {
		result.Longitude = &lon
	}
}

func gpsCoordinate(value interface{}, ref interface{}) (float64, bool) {
	values, ok := value.([][2]uint32)
	if !ok || len(values) < 3 {
		return 0, false
	}
	coordinate := rational(values[0]) + rational(values[1])/60 + rational(values[2])/3600
	direction := stringValue(ref)
	if direction == "S" || direction == "W" {
		coordinate = -coordinate
	}
	return coordinate, !math.IsNaN(coordinate)
}

func exifJSON(info exifMetadata) []byte { encoded, _ := json.Marshal(info.Raw); return encoded }
