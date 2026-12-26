package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/photos"
	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// maxPhotoBytes caps an upload. The web app shrinks photos well below it
// before sending them.
const maxPhotoBytes = 10 << 20

// PhotoStorage keeps photo files by key. *photos.Disk is one.
type PhotoStorage interface {
	Put(key string, data []byte) error
	Open(key string) (io.ReadSeekCloser, error)
	Delete(key string) error
}

// WithPhotoStorage enables item photos. Without it, their routes answer 503.
func WithPhotoStorage(p PhotoStorage) Option {
	return func(s *server) { s.photos = p }
}

// addItemPhoto handles POST /v1/items/{id}/photos: a multipart form with one
// image in the field "photo".
func (s *server) addItemPhoto(w http.ResponseWriter, r *http.Request) {
	if s.photos == nil {
		writeError(w, http.StatusServiceUnavailable, "photos_unavailable", "photo uploads are not set up on this server")
		return
	}
	itemID := r.PathValue("id")
	if err := checkID("id", itemID, true); err != nil {
		writeInvalidBody(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoBytes)
	file, _, err := r.FormFile("photo")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "photo_too_large", "a photo can be at most 10 MB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_body", "send a multipart form with the image in the field \"photo\"")
		return
	}
	defer file.Close()
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	data, err := photos.Clean(file)
	switch {
	case errors.Is(err, photos.ErrNotImage), errors.Is(err, photos.ErrTooLarge):
		writeError(w, http.StatusUnprocessableEntity, "invalid_photo", err.Error())
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}

	key := photos.NewKey()
	if err := s.photos.Put(key, data); err != nil {
		s.internalError(w, r, err)
		return
	}
	photo, err := s.store.AddItemPhoto(r.Context(), sessionFrom(r.Context()).user.ID, itemID, key)
	if err != nil {
		// Nothing points at the file, so don't keep it.
		if delErr := s.photos.Delete(key); delErr != nil {
			s.log.WarnContext(r.Context(), "unused photo not deleted", "key", key, "err", delErr)
		}
	}
	switch {
	case errors.Is(err, store.ErrItemNotFound):
		writeError(w, http.StatusNotFound, "item_not_found", "no item of yours has that id")
	case errors.Is(err, store.ErrTooManyPhotos):
		writeError(w, http.StatusConflict, "too_many_photos", err.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, photo)
	}
}

// photo handles GET /v1/photos/{key}. Keys are random, so knowing the URL is
// what lets someone see a photo, as with a shared link.
func (s *server) photo(w http.ResponseWriter, r *http.Request) {
	if s.photos == nil {
		writeError(w, http.StatusServiceUnavailable, "photos_unavailable", "photo uploads are not set up on this server")
		return
	}
	f, err := s.photos.Open(r.PathValue("key"))
	if errors.Is(err, photos.ErrNotFound) {
		writeError(w, http.StatusNotFound, "photo_not_found", "no photo has that key")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer f.Close()
	// A key always names the same bytes, so the photo can be cached for good.
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}
