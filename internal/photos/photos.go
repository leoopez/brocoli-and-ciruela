// Package photos cleans uploaded item photos and keeps them on disk.
package photos

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // register the PNG decoder
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// MaxSide is the largest width or height accepted, in pixels. A phone's
// full-size photo (4032 × 3024) fits.
const MaxSide = 4096

var (
	ErrNotImage = errors.New("photo must be a JPEG or PNG image")
	ErrTooLarge = fmt.Errorf("photo must be at most %d pixels on each side", MaxSide)
	ErrNotFound = errors.New("photo not found")
)

// Clean decodes a JPEG or PNG and encodes it again as a JPEG. Encoding it
// again drops its metadata, such as the GPS position a phone writes into
// photos, so a photo can't reveal where its owner lives.
func Clean(r io.Reader) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, ErrNotImage
	}
	// Checked before decoding, so a small file can't claim a huge image.
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil, ErrTooLarge
	}
	img, _, err := image.Decode(&buf)
	if err != nil {
		return nil, ErrNotImage
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// keyPattern matches the keys NewKey makes, and nothing that could leave the
// photo folder.
var keyPattern = regexp.MustCompile(`^[0-9a-f]{32}\.jpg$`)

// NewKey returns a random, unguessable name for a photo. Anyone with the
// key can view the photo, so it must not be predictable.
func NewKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails
	return fmt.Sprintf("%x.jpg", b)
}

// ValidKey reports whether key could have come from NewKey.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// Disk keeps photos as files in one folder.
type Disk struct{ dir string }

// NewDisk uses dir, making it if it's missing.
func NewDisk(dir string) (*Disk, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("photo folder: %w", err)
	}
	return &Disk{dir: dir}, nil
}

func (d *Disk) path(key string) (string, error) {
	if !ValidKey(key) {
		return "", ErrNotFound
	}
	return filepath.Join(d.dir, key), nil
}

// Put writes a photo. It writes to a temporary file first, so a reader never
// sees half a photo.
func (d *Disk) Put(key string, data []byte) error {
	path, err := d.path(key)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d.dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Open returns the photo's file. The caller closes it.
func (d *Disk) Open(key string) (io.ReadSeekCloser, error) {
	path, err := d.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Delete removes a photo. A missing one is not an error.
func (d *Disk) Delete(key string) error {
	path, err := d.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
