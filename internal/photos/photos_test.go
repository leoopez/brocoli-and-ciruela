package photos

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
)

func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	return img
}

func encodeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, testImage(w, h), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withEXIF puts an APP1 (EXIF) segment holding marker right after the JPEG's
// start-of-image marker, as a phone camera does.
func withEXIF(jpg []byte, marker string) []byte {
	payload := append([]byte("Exif\x00\x00"), marker...)
	n := len(payload) + 2
	seg := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	return append(append(append([]byte{}, jpg[:2]...), seg...), jpg[2:]...)
}

func TestCleanDropsMetadata(t *testing.T) {
	const gps = "GPS 19.4326N 99.1332W"
	in := withEXIF(encodeJPEG(t, 40, 30), gps)
	if _, err := jpeg.Decode(bytes.NewReader(in)); err != nil {
		t.Fatalf("test photo is not a valid JPEG: %v", err)
	}

	out, err := Clean(bytes.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte(gps)) || bytes.Contains(out, []byte("Exif")) {
		t.Fatal("cleaned photo still has its EXIF data")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || format != "jpeg" || cfg.Width != 40 || cfg.Height != 30 {
		t.Fatalf("got %s %dx%d, %v; want a 40x30 jpeg", format, cfg.Width, cfg.Height, err)
	}
}

func TestCleanTurnsPNGIntoJPEG(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(10, 10)); err != nil {
		t.Fatal(err)
	}
	out, err := Clean(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, format, _ := image.DecodeConfig(bytes.NewReader(out)); format != "jpeg" {
		t.Fatalf("format %q, want jpeg", format)
	}
}

func TestCleanRejects(t *testing.T) {
	cases := map[string]struct {
		in   io.Reader
		want error
	}{
		"text":      {strings.NewReader("<svg></svg>"), ErrNotImage},
		"empty":     {strings.NewReader(""), ErrNotImage},
		"cut short": {bytes.NewReader(encodeJPEG(t, 20, 20)[:100]), ErrNotImage},
		"too wide":  {bytes.NewReader(encodeJPEG(t, MaxSide+1, 1)), ErrTooLarge},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Clean(c.in); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestDisk(t *testing.T) {
	d, err := NewDisk(t.TempDir() + "/photos")
	if err != nil {
		t.Fatal(err)
	}
	key := NewKey()
	if !ValidKey(key) || key == NewKey() {
		t.Fatalf("key %q should be valid and random", key)
	}
	if err := d.Put(key, []byte("jpeg bytes")); err != nil {
		t.Fatal(err)
	}
	f, err := d.Open(key)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	f.Close()
	if string(got) != "jpeg bytes" {
		t.Fatalf("read %q", got)
	}

	if err := d.Delete(key); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Open(key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	for _, bad := range []string{"../../etc/passwd", "", strings.Repeat("a", 32) + ".png", ".upload-1"} {
		if _, err := d.Open(bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("Open(%q): %v, want ErrNotFound", bad, err)
		}
		if err := d.Put(bad, nil); !errors.Is(err, ErrNotFound) {
			t.Errorf("Put(%q): %v, want ErrNotFound", bad, err)
		}
	}
}
