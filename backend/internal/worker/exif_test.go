package worker

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestParseJPEGEXIFMapsCameraExposureAndGPS(t *testing.T) {
	data := jpegWithEXIF(t)
	parsed, err := parseJPEGEXIF(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.CameraMake != "Apple" || parsed.CameraModel != "iPhone" || parsed.ISO != 200 || parsed.FocalLength != "4" || parsed.ShutterSpeed != "1/125" {
		t.Fatalf("parsed=%+v", parsed)
	}
	if parsed.Latitude == nil || parsed.Longitude == nil || *parsed.Latitude < 31.22 || *parsed.Latitude > 31.24 || *parsed.Longitude > 121.48 || *parsed.Longitude < 121.46 {
		t.Fatalf("coordinates lat=%v lon=%v", parsed.Latitude, parsed.Longitude)
	}
}

func jpegWithEXIF(t *testing.T) []byte {
	t.Helper()
	var imageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	if err := jpeg.Encode(&imageData, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	tiff := makeTIFF()
	segment := append([]byte("Exif\x00\x00"), tiff...)
	length := len(segment) + 2
	app1 := []byte{0xff, 0xe1, byte(length >> 8), byte(length)}
	app1 = append(app1, segment...)
	encoded := imageData.Bytes()
	return append(append(append([]byte{}, encoded[:2]...), app1...), encoded[2:]...)
}

func makeTIFF() []byte {
	const (
		makeOffset     = 86
		modelOffset    = 96
		exposureOffset = 108
		focalOffset    = 116
		gpsOffset      = 124
		latOffset      = 178
		lonOffset      = 202
	)
	data := make([]byte, 240)
	copy(data, []byte("II*\x00"))
	binary.LittleEndian.PutUint32(data[4:], 8)
	binary.LittleEndian.PutUint16(data[8:], 6)
	entry := func(index, tag, typ, count, value int) {
		at := 10 + index*12
		binary.LittleEndian.PutUint16(data[at:], uint16(tag))
		binary.LittleEndian.PutUint16(data[at+2:], uint16(typ))
		binary.LittleEndian.PutUint32(data[at+4:], uint32(count))
		binary.LittleEndian.PutUint32(data[at+8:], uint32(value))
	}
	entry(0, 0x010f, 2, 6, makeOffset)
	entry(1, 0x0110, 2, 6, modelOffset)
	entry(2, 0x829a, 5, 1, exposureOffset)
	entry(3, 0x8827, 3, 1, 200)
	entry(4, 0x920a, 5, 1, focalOffset)
	entry(5, 0x8825, 4, 1, gpsOffset)
	binary.LittleEndian.PutUint32(data[82:], 0)
	copy(data[makeOffset:], []byte("Apple\x00"))
	copy(data[modelOffset:], []byte("iPhone\x00"))
	binary.LittleEndian.PutUint32(data[exposureOffset:], 1)
	binary.LittleEndian.PutUint32(data[exposureOffset+4:], 125)
	binary.LittleEndian.PutUint32(data[focalOffset:], 4)
	binary.LittleEndian.PutUint32(data[focalOffset+4:], 1)
	binary.LittleEndian.PutUint16(data[gpsOffset:], 4)
	gpsEntry := func(index, tag, typ, count, value int) {
		at := gpsOffset + 2 + index*12
		binary.LittleEndian.PutUint16(data[at:], uint16(tag))
		binary.LittleEndian.PutUint16(data[at+2:], uint16(typ))
		binary.LittleEndian.PutUint32(data[at+4:], uint32(count))
		binary.LittleEndian.PutUint32(data[at+8:], uint32(value))
	}
	gpsEntry(0, 1, 2, 2, 0x004e)
	gpsEntry(1, 2, 5, 3, latOffset)
	gpsEntry(2, 3, 2, 2, 0x0045)
	gpsEntry(3, 4, 5, 3, lonOffset)
	putCoordinate := func(offset, degrees, minutes, seconds uint32) {
		for i, value := range [][2]uint32{{degrees, 1}, {minutes, 1}, {seconds, 1}} {
			at := int(offset) + i*8
			binary.LittleEndian.PutUint32(data[at:], value[0])
			binary.LittleEndian.PutUint32(data[at+4:], value[1])
		}
	}
	putCoordinate(latOffset, 31, 13, 48)
	putCoordinate(lonOffset, 121, 28, 48)
	return data
}
