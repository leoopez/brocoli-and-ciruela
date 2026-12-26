package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/leoopez/brocoli-and-ciruela/internal/photos"
	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 6)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// upload sends file in the multipart field "photo" to an item's photo route.
func upload(t *testing.T, h http.Handler, itemID, token string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("photo", "bed.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(file)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/v1/items/"+itemID+"/photos", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func photoServer(t *testing.T, st Store) (http.Handler, *photos.Disk) {
	t.Helper()
	disk, err := photos.NewDisk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), WithPhotoStorage(disk)), disk
}

// photoStore is a member's store that records photos for any item but
// someID, which belongs to someone else.
type photoStore struct {
	loggedInStore
	keys []string
}

func (p *photoStore) AddItemPhoto(_ context.Context, _, itemID, key string) (store.Photo, error) {
	if itemID == someID {
		return store.Photo{}, store.ErrItemNotFound
	}
	p.keys = append(p.keys, key)
	return store.Photo{ID: "p1", URL: store.PhotoURLPrefix + key}, nil
}

func TestPhotoUploadErrors(t *testing.T) {
	st := &photoStore{}
	h, disk := photoServer(t, st)
	const mine = "00000000-0000-0000-0000-00000000beef"

	wantError(t, upload(t, h, "x", "tok", jpegBytes(t)), http.StatusBadRequest, "invalid_body")
	wantError(t, send(t, h, "POST", "/v1/items/"+mine+"/photos", "tok", "not a form"), http.StatusBadRequest, "invalid_body")
	wantError(t, upload(t, h, mine, "tok", []byte("<html>")), http.StatusUnprocessableEntity, "invalid_photo")
	wantError(t, upload(t, h, mine, "tok", make([]byte, maxPhotoBytes+1)), http.StatusRequestEntityTooLarge, "photo_too_large")

	// Someone else's item: the stored file is removed again.
	wantError(t, upload(t, h, someID, "tok", jpegBytes(t)), http.StatusNotFound, "item_not_found")
	if len(st.keys) != 0 {
		t.Fatalf("recorded %v", st.keys)
	}

	photo := decode[store.Photo](t, upload(t, h, mine, "tok", jpegBytes(t)), http.StatusCreated)
	if len(st.keys) != 1 || photo.URL != "/v1/photos/"+st.keys[0] {
		t.Fatalf("photo %+v, keys %v", photo, st.keys)
	}
	f, err := disk.Open(st.keys[0])
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestServePhoto(t *testing.T) {
	h, disk := photoServer(t, &fakeStore{})
	key := photos.NewKey()
	if err := disk.Put(key, jpegBytes(t)); err != nil {
		t.Fatal(err)
	}

	rec := get(t, h, "/v1/photos/"+key)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") || !bytes.Equal(rec.Body.Bytes(), jpegBytes(t)) {
		t.Fatalf("got %d %v", rec.Code, rec.Header())
	}
	wantError(t, get(t, h, "/v1/photos/"+photos.NewKey()), http.StatusNotFound, "photo_not_found")
	wantError(t, get(t, h, "/v1/photos/..%2Fsecret"), http.StatusNotFound, "photo_not_found")
}

func TestPhotosNeedStorage(t *testing.T) {
	h := newTestServer(loggedInStore{})
	wantError(t, upload(t, h, someID, "tok", jpegBytes(t)), http.StatusServiceUnavailable, "photos_unavailable")
	wantError(t, get(t, h, "/v1/photos/"+photos.NewKey()), http.StatusServiceUnavailable, "photos_unavailable")
}

func TestItemPhotos(t *testing.T) {
	e := newEnv(t)
	h, _ := photoServer(t, store.New(e.pool))
	ana, ben := e.signup("ana-photos"), e.signup("ben-photos")
	send(t, h, "POST", "/v1/locations", ana, `{"lat":60.01,"lng":10.02}`)
	item := decode[store.Item](t, send(t, h, "POST", "/v1/items", ana, bedBody), http.StatusCreated)
	if item.Photos == nil || len(item.Photos) != 0 {
		t.Fatalf("new item photos: %#v, want an empty list", item.Photos)
	}

	wantError(t, upload(t, h, item.ID, ben, jpegBytes(t)), http.StatusNotFound, "item_not_found")
	var urls []string
	for range store.MaxItemPhotos {
		urls = append(urls, decode[store.Photo](t, upload(t, h, item.ID, ana, jpegBytes(t)), http.StatusCreated).URL)
	}
	wantError(t, upload(t, h, item.ID, ana, jpegBytes(t)), http.StatusConflict, "too_many_photos")

	items := decode[listResponse[store.Item]](t, send(t, h, "GET", "/v1/items", ana, ""), http.StatusOK).Data
	if len(items) != 1 || len(items[0].Photos) != store.MaxItemPhotos {
		t.Fatalf("items: %+v", items)
	}
	for i, p := range items[0].Photos {
		if p.URL != urls[i] {
			t.Fatalf("photo %d is %s, want %s: photos keep upload order", i, p.URL, urls[i])
		}
	}
	if rec := get(t, h, urls[0]); rec.Code != http.StatusOK {
		t.Fatalf("serving %s: %d", urls[0], rec.Code)
	}
}
