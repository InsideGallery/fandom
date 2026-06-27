package handlers

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type mediaHandlerFixture struct {
	app       *fiber.App
	pages     *handlerPageRepository
	revisions *handlerRevisionRepository
	store     *fakeMediaObjectStore
}

type fakeMediaObjectStore struct {
	uploadKey         string
	uploadContentType string
	uploadSize        int64
	uploadBody        []byte
	deletedKey        string
}

type mediaUploadEnvelope struct {
	Data  MediaUploadResponse      `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

type mediaDeleteEnvelope struct {
	Data  MediaDeleteResponse      `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newMediaHandlerFixture(t *testing.T) *mediaHandlerFixture {
	t.Helper()

	app := fiber.New(fiber.Config{BodyLimit: domainpage.MaxMediaSize + (1 << 20)})
	pages := newHandlerPageRepository()
	revisions := &handlerRevisionRepository{
		byID:  make(map[string]*domainpage.PageRevision),
		pages: pages,
	}
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)
	store := &fakeMediaObjectStore{}
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetObjectStore(store)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &mediaHandlerFixture{
		app:       app,
		pages:     pages,
		revisions: revisions,
		store:     store,
	}
}

func TestUploadMediaStoresAllowedImageAndAttachesPage(t *testing.T) {
	t.Parallel()

	fixture := newMediaHandlerFixture(t)
	now := time.Now().UTC()
	page := &domainpage.Page{
		ID:              "page-1",
		Slug:            "ackordion",
		Title:           "Ackordion",
		CurrentRevision: "revision-1",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	fixture.pages.byID[page.ID] = page
	fixture.pages.bySlug[page.Slug] = page
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:          "revision-1",
		PageID:      page.ID,
		Slug:        page.Slug,
		Title:       page.Title,
		Markdown:    "# Ackordion",
		PublishedBy: "moderator-1",
		PublishedAt: now,
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := mediaUpload(
		t,
		fixture.app,
		token,
		"page-1",
		"cover.png",
		"image/png",
		[]byte("png-bytes"),
	)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusCreated, body)
	}

	var got mediaUploadEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if !strings.HasPrefix(got.Data.Key, "media/page-1/") || !strings.HasSuffix(got.Data.Key, ".png") {
		t.Fatalf("key = %q, want media/page-1/*.png", got.Data.Key)
	}

	if got.Data.URL != "https://cdn.example.com/"+got.Data.Key {
		t.Fatalf("url = %q, want CDN URL for key %q", got.Data.URL, got.Data.Key)
	}

	if fixture.store.uploadKey != got.Data.Key {
		t.Fatalf("upload key = %q, want %q", fixture.store.uploadKey, got.Data.Key)
	}

	if fixture.store.uploadContentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", fixture.store.uploadContentType)
	}

	if string(fixture.store.uploadBody) != "png-bytes" || fixture.store.uploadSize != int64(len("png-bytes")) {
		t.Fatalf("uploaded body = %q size=%d", fixture.store.uploadBody, fixture.store.uploadSize)
	}

	if !containsString(page.MediaURLs, got.Data.URL) {
		t.Fatalf("page media_urls = %v, missing %q", page.MediaURLs, got.Data.URL)
	}

	if !containsString(fixture.revisions.byID["revision-1"].MediaURLs, got.Data.URL) {
		t.Fatalf("revision media_urls = %v, missing %q", fixture.revisions.byID["revision-1"].MediaURLs, got.Data.URL)
	}
}

func TestUploadMediaRejectsDisallowedMimeType(t *testing.T) {
	t.Parallel()

	fixture := newMediaHandlerFixture(t)
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := mediaUpload(
		t,
		fixture.app,
		token,
		"",
		"animated.gif",
		"image/gif",
		[]byte("gif-bytes"),
	)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusBadRequest, body)
	}

	if fixture.store.uploadKey != "" {
		t.Fatalf("upload key = %q, want no upload", fixture.store.uploadKey)
	}
}

func TestUploadMediaRejectsFilesOverTenMegabytes(t *testing.T) {
	t.Parallel()

	fixture := newMediaHandlerFixture(t)
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := mediaUpload(
		t,
		fixture.app,
		token,
		"",
		"large.png",
		"image/png",
		bytes.Repeat([]byte("x"), domainpage.MaxMediaSize+1),
	)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusBadRequest, body)
	}

	if fixture.store.uploadKey != "" {
		t.Fatalf("upload key = %q, want no upload", fixture.store.uploadKey)
	}
}

func TestUploadMediaStoresOrphanWhenPageIDIsOmitted(t *testing.T) {
	t.Parallel()

	fixture := newMediaHandlerFixture(t)
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := mediaUpload(
		t,
		fixture.app,
		token,
		"",
		"cover.webp",
		"image/webp",
		[]byte("webp-bytes"),
	)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusCreated, body)
	}

	var got mediaUploadEnvelope
	decodeJSON(t, body, &got)

	if !strings.HasPrefix(got.Data.Key, "media/orphan/") || !strings.HasSuffix(got.Data.Key, ".webp") {
		t.Fatalf("key = %q, want media/orphan/*.webp", got.Data.Key)
	}
}

func TestDeleteMediaParsesURLDeletesObjectAndDetachesPage(t *testing.T) {
	t.Parallel()

	fixture := newMediaHandlerFixture(t)
	mediaURL := "https://cdn.example.com/media/page-1/existing.png"
	page := &domainpage.Page{
		ID:        "page-1",
		Slug:      "ackordion",
		Title:     "Ackordion",
		MediaURLs: []string{mediaURL},
	}
	fixture.pages.byID[page.ID] = page
	fixture.pages.bySlug[page.Slug] = page
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:        "revision-1",
		PageID:    page.ID,
		MediaURLs: []string{mediaURL},
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := mediaDelete(t, fixture.app, token, mediaURL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got mediaDeleteEnvelope
	decodeJSON(t, body, &got)

	if got.Data.Key != "media/page-1/existing.png" {
		t.Fatalf("key = %q, want parsed object key", got.Data.Key)
	}

	if fixture.store.deletedKey != got.Data.Key {
		t.Fatalf("deleted key = %q, want %q", fixture.store.deletedKey, got.Data.Key)
	}

	if containsString(page.MediaURLs, mediaURL) {
		t.Fatalf("page media_urls = %v, want URL removed", page.MediaURLs)
	}

	if containsString(fixture.revisions.byID["revision-1"].MediaURLs, mediaURL) {
		t.Fatalf("revision media_urls = %v, want URL removed", fixture.revisions.byID["revision-1"].MediaURLs)
	}
}

func (s *fakeMediaObjectStore) Upload(
	_ context.Context,
	key string,
	reader io.Reader,
	size int64,
	contentType string,
) error {
	body, err := io.ReadAll(reader)
	if err != nil {
		return err
	}

	s.uploadKey = key
	s.uploadContentType = contentType
	s.uploadSize = size
	s.uploadBody = body

	return nil
}

func (s *fakeMediaObjectStore) Delete(_ context.Context, key string) error {
	s.deletedKey = key

	return nil
}

func (s *fakeMediaObjectStore) URL(key string) string {
	return "https://cdn.example.com/" + strings.TrimLeft(key, "/")
}

func (s *fakeMediaObjectStore) KeyFromURL(rawURL string) string {
	return strings.TrimPrefix(rawURL, "https://cdn.example.com/")
}

func (r *handlerPageRepository) AddMediaURL(_ context.Context, pageID, mediaURL string) error {
	page, ok := r.byID[pageID]
	if !ok {
		return domainpage.ErrPageNotFound
	}

	page.MediaURLs = appendUniqueString(page.MediaURLs, mediaURL)

	return nil
}

func (r *handlerPageRepository) RemoveMediaURL(_ context.Context, pageID, mediaURL string) error {
	page, ok := r.byID[pageID]
	if !ok {
		return domainpage.ErrPageNotFound
	}

	page.MediaURLs = removeString(page.MediaURLs, mediaURL)

	return nil
}

func (r *handlerRevisionRepository) AddMediaURL(_ context.Context, revisionID, mediaURL string) error {
	revision, ok := r.byID[revisionID]
	if !ok {
		return domainpage.ErrRevisionNotFound
	}

	revision.MediaURLs = appendUniqueString(revision.MediaURLs, mediaURL)

	return nil
}

func (r *handlerRevisionRepository) RemoveMediaURLByPage(_ context.Context, pageID, mediaURL string) error {
	for _, revision := range r.byID {
		if revision.PageID != pageID {
			continue
		}

		revision.MediaURLs = removeString(revision.MediaURLs, mediaURL)
	}

	return nil
}

func mediaUpload(
	t *testing.T,
	app *fiber.App,
	token string,
	pageID string,
	filename string,
	contentType string,
	payload []byte,
) (*http.Response, []byte) {
	t.Helper()

	body, multipartContentType := multipartMediaBody(t, pageID, filename, contentType, payload)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wiki/moderation/media", body)
	req.Header.Set("Content-Type", multipartContentType)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(upload media) error = %v", err)
	}

	return resp, readBody(t, resp)
}

func mediaDelete(t *testing.T, app *fiber.App, token, mediaURL string) (*http.Response, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/wiki/moderation/media?url="+mediaURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(delete media) error = %v", err)
	}

	return resp, readBody(t, resp)
}

func multipartMediaBody(
	t *testing.T,
	pageID string,
	filename string,
	contentType string,
	payload []byte,
) (*bytes.Reader, string) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if pageID != "" {
		if err := writer.WriteField("page_id", pageID); err != nil {
			t.Fatalf("WriteField(page_id) error = %v", err)
		}
	}

	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="media"; filename="`+filename+`"`)
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("CreatePart() error = %v", err)
	}

	if _, err = part.Write(payload); err != nil {
		t.Fatalf("part.Write() error = %v", err)
	}

	if err = writer.Close(); err != nil {
		t.Fatalf("writer.Close() error = %v", err)
	}

	return bytes.NewReader(body.Bytes()), writer.FormDataContentType()
}

func appendUniqueString(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}

	return append(values, value)
}

func removeString(values []string, value string) []string {
	filtered := values[:0]
	for _, item := range values {
		if item != value {
			filtered = append(filtered, item)
		}
	}

	return filtered
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
