package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type TranslationLinkResponse struct {
	Language string `json:"language"`
	PageID   string `json:"page_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

type PageSummaryResponse struct {
	ID               string    `json:"id"`
	Slug             string    `json:"slug"`
	Title            string    `json:"title"`
	Language         string    `json:"language"`
	TranslationGroup string    `json:"translation_group,omitempty"`
	CurrentRevision  string    `json:"current_revision,omitempty"`
	MediaURLs        []string  `json:"media_urls"`
	Categories       []string  `json:"categories"`
	IsStub           bool      `json:"is_stub"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type PageListResponse struct {
	Pages      []PageSummaryResponse `json:"pages"`
	NextCursor string                `json:"next_cursor,omitempty"`
}

type PageReadResponse struct {
	ID               string                    `json:"id"`
	Slug             string                    `json:"slug"`
	Title            string                    `json:"title"`
	Language         string                    `json:"language"`
	TranslationGroup string                    `json:"translation_group,omitempty"`
	Translations     []TranslationLinkResponse `json:"translations"`
	CurrentRevision  string                    `json:"current_revision,omitempty"`
	IsStub           bool                      `json:"is_stub"`
	HTML             string                    `json:"html,omitempty"`
	Markdown         string                    `json:"markdown,omitempty"`
	MediaURLs        []string                  `json:"media_urls"`
	Categories       []string                  `json:"categories"`
	Infobox          InfoboxDTO                `json:"infobox"`
	Links            []LinkDTO                 `json:"links"`
	Headings         []HeadingDTO              `json:"headings"`
	RedirectedFrom   string                    `json:"redirected_from,omitempty"`
	RedirectLoop     bool                      `json:"redirect_loop,omitempty"`
	PublishedAt      *time.Time                `json:"published_at,omitempty"`
	PublishedBy      string                    `json:"published_by,omitempty"`
	Author           *AuthorDTO                `json:"author,omitempty"`
	CreatedAt        time.Time                 `json:"created_at"`
	UpdatedAt        time.Time                 `json:"updated_at"`
}

// ListPages godoc
//
//	@Summary		List public wiki pages
//	@Description	List wiki page summaries ordered by Russian collation. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			cursor	query		string	false	"Continuation cursor from the previous page"
//	@Success		200		{object}	webserver.Response{data=PageListResponse}	"Pages"
//	@Failure		400		{object}	webserver.Response							"Invalid pagination"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/{lang}/pages [get]
func (h *Handler) ListPages(c fiber.Ctx) error {
	cursor, requestedLimit, err := parsePageCursor(c)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	cursor.Language = c.Params("lang")

	result, err := h.pageService.List(c.Context(), cursor)
	if err != nil {
		return handlePageServiceError(c, err, "list public pages failed", "failed to list pages")
	}

	return c.JSON(pageListEnvelope(pageListResponse(result), requestedLimit))
}

// GetPage godoc
//
//	@Summary		Read public wiki page
//	@Description	Return page metadata plus stored sanitized HTML, raw markdown, infobox, headings, and resolved links.
//	@Description	Supports conditional GET via ETag (W/"<revision_id>") and Last-Modified. Returns 304 when the
//	@Description	client's cached revision matches, skipping serialization. Cache-Control: public, no-cache.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Param			slug	path		string	true	"Page slug"
//	@Success		200		{object}	webserver.Response{data=PageReadResponse}	"Page"
//	@Success		304		{object}	nil											"Not modified (ETag/Last-Modified matched)"
//	@Failure		400		{object}	webserver.Response							"Invalid slug or language"
//	@Failure		404		{object}	webserver.Response							"Page not found"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/{lang}/pages/{slug} [get]
func (h *Handler) GetPage(c fiber.Ctx) error {
	lang := c.Params("lang")
	slug := c.Params("slug")

	var (
		result *domainpage.PageRead
		err    error
	)

	if c.Query("redirect") == "no" {
		result, err = h.pageService.GetByLangSlugDirect(c.Context(), lang, slug)
	} else {
		result, err = h.pageService.GetByLangSlug(c.Context(), lang, slug)
	}

	if err != nil {
		return handlePageServiceError(c, err, "read public page failed", "failed to read page")
	}

	if result == nil || result.Page == nil {
		return pageError(c, fiber.StatusNotFound, domainpage.ErrPageNotFound)
	}

	// Conditional GET: weak ETag from current_revision + Last-Modified from PublishedAt.
	// Only applied when a revision is known; stub pages (no CurrentRevision) skip caching.
	if result.Page.CurrentRevision != "" {
		etag := `W/"` + result.Page.CurrentRevision + `"`

		c.Set(fiber.HeaderCacheControl, "public, no-cache")
		c.Set(fiber.HeaderETag, etag)

		var publishedAt time.Time
		if result.Revision != nil {
			publishedAt = result.Revision.PublishedAt.UTC()
			c.Set(fiber.HeaderLastModified, publishedAt.Format(http.TimeFormat))
		}

		ifNoneMatch := c.Get(fiber.HeaderIfNoneMatch)
		if ifNoneMatch == etag || ifNoneMatch == "*" {
			return c.SendStatus(fiber.StatusNotModified)
		}

		if !publishedAt.IsZero() {
			ifModifiedSince := c.Get(fiber.HeaderIfModifiedSince)
			if ifModifiedSince != "" {
				if ims, parseErr := http.ParseTime(ifModifiedSince); parseErr == nil && !publishedAt.After(ims) {
					return c.SendStatus(fiber.StatusNotModified)
				}
			}
		}
	}

	var author *AuthorDTO
	if result != nil && result.Revision != nil {
		author = h.resolveAuthorForID(c.Context(), result.Revision.PublishedBy)
	}

	return c.JSON(webserver.GetSuccessResponse(pageReadResponse(result, author)))
}

// SearchPages godoc
//
//	@Summary		Search public wiki pages
//	@Description	Search wiki pages using the MongoDB text index. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Param			q		query		string	true	"Search query"
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			cursor	query		string	false	"Continuation cursor from the previous page"
//	@Success		200		{object}	webserver.Response{data=PageListResponse}	"Matching pages"
//	@Failure		400		{object}	webserver.Response							"Invalid query or pagination"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/{lang}/search [get]
func (h *Handler) SearchPages(c fiber.Ctx) error {
	cursor, requestedLimit, err := parsePageCursor(c)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	cursor.Language = c.Params("lang")

	result, err := h.pageService.Search(c.Context(), c.Query("q"), cursor)
	if err != nil {
		return handlePageServiceError(c, err, "search public pages failed", "failed to search pages")
	}

	return c.JSON(pageListEnvelope(pageListResponse(result), requestedLimit))
}

func parsePageCursor(c fiber.Ctx) (domainpage.Cursor, int, error) {
	limit, err := parsePageLimit(c.Query("limit"))
	if err != nil {
		return domainpage.Cursor{}, 0, err
	}

	lastID := strings.TrimSpace(c.Query("cursor"))
	if lastID == "" {
		lastID = strings.TrimSpace(c.Query("last_id"))
	}

	return domainpage.Cursor{
		LastID: lastID,
		Limit:  limit,
		Prefix: strings.TrimSpace(c.Query("prefix")),
	}, limit, nil
}

// RandomPage godoc
//
//	@Summary		Random published wiki page
//	@Description	Returns one random published page for the given language via MongoDB $sample.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang		path		string	true	"Content language (en, uk, ru)"
//	@Param			category	query		string	false	"Optional category filter"
//	@Success		200			{object}	webserver.Response{data=PageSummaryResponse}	"Random page"
//	@Failure		400			{object}	webserver.Response								"Invalid language"
//	@Failure		404			{object}	webserver.Response								"No published pages found"
//	@Failure		500			{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/{lang}/random [get]
func (h *Handler) RandomPage(c fiber.Ctx) error {
	lang := c.Params("lang")
	category := c.Query("category")

	page, err := h.pageService.RandomPage(c.Context(), lang, category)
	if err != nil {
		return handlePageServiceError(c, err, "random page failed", "failed to get random page")
	}

	return c.JSON(webserver.GetSuccessResponse(pageSummaryResponse(page)))
}

func parsePageLimit(raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return domainpage.DefaultListLimit, nil
	}

	limit, err := strconv.Atoi(value)
	if err != nil {
		return 0, errors.New("limit must be an integer")
	}

	if limit < 1 {
		return 0, errors.New("limit must be greater than zero")
	}

	if limit > domainpage.MaxListLimit {
		return domainpage.MaxListLimit, nil
	}

	return limit, nil
}

func pageListEnvelope(data PageListResponse, requestedLimit int) *webserver.Response {
	return webserver.GetSuccessResponseList(data, len(data.Pages), 1, requestedLimit)
}

func pageListResponse(result domainpage.ListResult) PageListResponse {
	pages := make([]PageSummaryResponse, 0, len(result.Pages))
	for _, page := range result.Pages {
		pages = append(pages, pageSummaryResponse(page))
	}

	return PageListResponse{
		Pages:      pages,
		NextCursor: result.NextCursor,
	}
}

func pageSummaryResponse(page *domainpage.Page) PageSummaryResponse {
	if page == nil {
		return PageSummaryResponse{}
	}

	return PageSummaryResponse{
		ID:               page.ID,
		Slug:             page.Slug,
		Title:            page.Title,
		Language:         page.Language,
		TranslationGroup: page.TranslationGroup,
		CurrentRevision:  page.CurrentRevision,
		MediaURLs:        mediaURLsResponse(page.MediaURLs),
		Categories:       categoriesResponse(page.Categories),
		IsStub:           page.IsStub(),
		CreatedAt:        page.CreatedAt,
		UpdatedAt:        page.UpdatedAt,
	}
}

func pageReadResponse(result *domainpage.PageRead, author *AuthorDTO) PageReadResponse {
	response := PageReadResponse{
		Translations: []TranslationLinkResponse{},
	}

	if result == nil || result.Page == nil {
		return response
	}

	response.ID = result.Page.ID
	response.Slug = result.Page.Slug
	response.Title = result.Page.Title
	response.Language = result.Page.Language
	response.TranslationGroup = result.Page.TranslationGroup
	response.CurrentRevision = result.Page.CurrentRevision
	response.IsStub = result.Page.IsStub()
	response.CreatedAt = result.Page.CreatedAt
	response.UpdatedAt = result.Page.UpdatedAt
	response.MediaURLs = mediaURLsResponse(result.Page.MediaURLs)
	response.Categories = categoriesResponse(result.Page.Categories)
	response.RedirectedFrom = result.RedirectedFrom
	response.RedirectLoop = result.RedirectLoop
	response.Links = []LinkDTO{}
	response.Headings = []HeadingDTO{}
	response.Infobox = InfoboxDTO{Items: []InfoboxItemDTO{}}
	response.Translations = translationLinksResponse(result.Translations)

	if result.Revision == nil {
		return response
	}

	publishedAt := result.Revision.PublishedAt
	response.HTML = result.Revision.RenderedHTML
	response.Markdown = result.Revision.Markdown

	if len(result.Revision.MediaURLs) > 0 {
		response.MediaURLs = mediaURLsResponse(result.Revision.MediaURLs)
	}

	response.Infobox = infoboxResponse(result.Revision.Infobox)
	response.Links = linksResponse(result.Revision.Links)
	response.Headings = headingsResponse(result.Revision.Headings)
	response.PublishedAt = &publishedAt
	response.PublishedBy = result.Revision.PublishedBy
	response.Author = author

	return response
}

func translationLinksResponse(links []domainpage.TranslationLink) []TranslationLinkResponse {
	if len(links) == 0 {
		return []TranslationLinkResponse{}
	}

	result := make([]TranslationLinkResponse, 0, len(links))
	for _, l := range links {
		result = append(result, TranslationLinkResponse{
			Language: l.Language,
			PageID:   l.PageID,
			Slug:     l.Slug,
			Title:    l.Title,
		})
	}

	return result
}

func mediaURLsResponse(mediaURLs []string) []string {
	if mediaURLs == nil {
		return []string{}
	}

	return mediaURLs
}

func categoriesResponse(categories []string) []string {
	if categories == nil {
		return []string{}
	}

	return categories
}

func handlePageServiceError(c fiber.Ctx, err error, logMessage, publicMessage string) error {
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

func pageError(c fiber.Ctx, status int, err error) error {
	return c.Status(status).JSON(webserver.GetResponseWithError(err, status))
}
