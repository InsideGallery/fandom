package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/validate"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	webserver "github.com/InsideGallery/core/server/webserver"
)

const (
	mediaFormField = "media"
	mediaKeyPrefix = "media"
	orphanMediaID  = "orphan"
)

type mediaObjectStore interface {
	Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, key string) error
	URL(key string) string
	KeyFromURL(rawURL string) string
}

type MediaUploadResponse struct {
	Key    string `json:"key"`
	URL    string `json:"url"`
	PageID string `json:"page_id,omitempty"`
}

type MediaDeleteResponse struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// UploadMedia godoc
//
//	@Summary		Upload wiki media
//	@Description	Upload an image to object storage for moderation/editorial use. Accepts JPEG, PNG, and WebP only. Maximum size is 10 MB.
//	@Tags			Wiki Moderation
//	@Accept			multipart/form-data
//	@Produce		json
//	@Security		BearerAuth
//	@Param			media	formData	file	true	"Image file (JPEG, PNG, WebP; max 10MB)"
//	@Param			page_id	formData	string	false	"Existing page ID; omit for orphan media"
//	@Success		201		{object}	webserver.Response{data=MediaUploadResponse}	"Uploaded media"
//	@Failure		400		{object}	webserver.Response								"Invalid file, type, size, or page ID"
//	@Failure		401		{object}	webserver.Response								"Unauthorized"
//	@Failure		403		{object}	webserver.Response								"Forbidden"
//	@Failure		404		{object}	webserver.Response								"Page not found"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Failure		503		{object}	webserver.Response								"Media storage unavailable"
//	@Router			/api/v1/wiki/moderation/media [post]
func (h *Handler) UploadMedia(c fiber.Ctx) error {
	if err := h.ensureMediaObjectStore(); err != nil {
		return pageError(c, fiber.StatusServiceUnavailable, err)
	}

	pageID, keyOwner, err := uploadMediaPageID(c.FormValue("page_id"))
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	if pageID != "" {
		if h == nil || h.pageService == nil {
			return pageError(c, fiber.StatusInternalServerError, errors.New("page service is required"))
		}

		if _, err = h.pageService.GetPageByID(c.Context(), pageID); err != nil {
			return handleMediaPageError(c, err, "get page for media upload failed", "failed to upload media")
		}
	}

	fileHeader, err := c.FormFile(mediaFormField)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, errors.New("media field is required"))
	}

	if fileHeader.Size > domainpage.MaxMediaSize {
		return pageError(c, fiber.StatusBadRequest, domainpage.ErrMediaFileTooLarge)
	}

	contentType := strings.TrimSpace(fileHeader.Header.Get("Content-Type"))

	ext, ok := domainpage.AllowedMediaContentTypes[contentType]
	if !ok {
		return pageError(c, fiber.StatusBadRequest, domainpage.ErrMediaTypeNotAllowed)
	}

	file, err := fileHeader.Open()
	if err != nil {
		return pageError(c, fiber.StatusInternalServerError, err)
	}
	defer file.Close()

	objectKey := fmt.Sprintf("%s/%s/%s%s", mediaKeyPrefix, keyOwner, uuid.NewString(), ext)
	if err = h.objectStore.Upload(c.Context(), objectKey, file, fileHeader.Size, contentType); err != nil {
		slog.Error("media upload failed", "page_id", pageID, "key", objectKey, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("media upload failed"))
	}

	mediaURL := h.objectStore.URL(objectKey)
	if pageID != "" {
		if err = h.pageService.AttachMediaURL(c.Context(), domainpage.MediaReferenceInput{
			PageID: pageID,
			URL:    mediaURL,
		}); err != nil {
			cleanupUploadedMedia(c.Context(), h.objectStore, objectKey)

			return handleMediaPageError(c, err, "attach media url failed", "failed to attach media")
		}
	}

	return c.Status(fiber.StatusCreated).JSON(webserver.GetSuccessResponse(MediaUploadResponse{
		Key:    objectKey,
		URL:    mediaURL,
		PageID: pageID,
	}))
}

// DeleteMedia godoc
//
//	@Summary		Delete wiki media
//	@Description	Delete an uploaded media object by its public URL. The object key is reverse-parsed from the URL.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			url	query		string	true	"Public media URL returned by upload"
//	@Success		200	{object}	webserver.Response{data=MediaDeleteResponse}	"Deleted media"
//	@Failure		400	{object}	webserver.Response							"Invalid media URL"
//	@Failure		401	{object}	webserver.Response							"Unauthorized"
//	@Failure		403	{object}	webserver.Response							"Forbidden"
//	@Failure		500	{object}	webserver.Response							"Internal error"
//	@Failure		503	{object}	webserver.Response							"Media storage unavailable"
//	@Router			/api/v1/wiki/moderation/media [delete]
func (h *Handler) DeleteMedia(c fiber.Ctx) error {
	if err := h.ensureMediaObjectStore(); err != nil {
		return pageError(c, fiber.StatusServiceUnavailable, err)
	}

	mediaURL := strings.TrimSpace(c.Query("url"))
	if mediaURL == "" {
		return pageError(c, fiber.StatusBadRequest, errors.New("media url is required"))
	}

	objectKey := h.objectStore.KeyFromURL(mediaURL)
	if !isWikiMediaKey(objectKey) {
		return pageError(c, fiber.StatusBadRequest, errors.New("invalid media url"))
	}

	pageID := pageIDFromMediaKey(objectKey)
	if pageID != "" && (h == nil || h.pageService == nil) {
		return pageError(c, fiber.StatusInternalServerError, errors.New("page service is required"))
	}

	if err := h.objectStore.Delete(c.Context(), objectKey); err != nil {
		slog.Error("media delete failed", "key", objectKey, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("media delete failed"))
	}

	if pageID != "" {
		if err := h.pageService.DetachMediaURL(c.Context(), domainpage.MediaReferenceInput{
			PageID: pageID,
			URL:    mediaURL,
		}); err != nil {
			return handleMediaPageError(c, err, "detach media url failed", "failed to detach media")
		}
	}

	return c.JSON(webserver.GetSuccessResponse(MediaDeleteResponse{
		Key: objectKey,
		URL: mediaURL,
	}))
}

func (h *Handler) ensureMediaObjectStore() error {
	if h == nil || h.objectStore == nil {
		return errors.New("media storage unavailable")
	}

	return nil
}

func uploadMediaPageID(raw string) (string, string, error) {
	pageID := strings.TrimSpace(raw)
	if pageID == "" {
		return "", orphanMediaID, nil
	}

	if err := validate.MongoID(pageID); err != nil {
		return "", "", fmt.Errorf("%w: page id: %w", domainpage.ErrInvalidInput, err)
	}

	if strings.ContainsAny(pageID, `/\`) {
		return "", "", fmt.Errorf("%w: page id must be a path segment", domainpage.ErrInvalidInput)
	}

	return pageID, pageID, nil
}

func isWikiMediaKey(key string) bool {
	parts := strings.Split(key, "/")

	return len(parts) == 3 && parts[0] == mediaKeyPrefix && parts[1] != "" && parts[2] != ""
}

func pageIDFromMediaKey(key string) string {
	parts := strings.Split(key, "/")
	if len(parts) != 3 || parts[0] != mediaKeyPrefix || parts[1] == orphanMediaID {
		return ""
	}

	return parts[1]
}

func cleanupUploadedMedia(ctx context.Context, objectStore mediaObjectStore, objectKey string) {
	if objectStore == nil || objectKey == "" {
		return
	}

	if err := objectStore.Delete(ctx, objectKey); err != nil {
		slog.Error("failed to cleanup unattached media", "key", objectKey, "err", err)
	}
}

func handleMediaPageError(c fiber.Ctx, err error, logMessage, publicMessage string) error {
	switch {
	case errors.Is(err, domainpage.ErrInvalidInput):
		return pageError(c, fiber.StatusBadRequest, err)
	case errors.Is(err, domainpage.ErrPageNotFound),
		errors.Is(err, domainpage.ErrRevisionNotFound):
		return pageError(c, fiber.StatusNotFound, err)
	default:
		slog.Error(logMessage, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New(publicMessage))
	}
}
