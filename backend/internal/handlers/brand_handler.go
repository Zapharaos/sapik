package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/go-chi/chi/v5"
)

// ListBrands handles GET /api/v1/brands
//
//	@Summary		List brands
//	@Description	Built-in and custom brands, with the aliases matched in expense titles.
//	@Tags			brands
//	@Produce		json
//	@Success		200	{array}	brand.Brand
//	@Router			/api/v1/brands [get]
func (h *Handler) ListBrands(w http.ResponseWriter, r *http.Request) {
	list, err := h.brands.List(r.Context())
	if err != nil {
		render.Error(w, r, err, "List brands")
		return
	}
	render.JSON(w, r, list)
}

// CreateBrand handles POST /api/v1/brands
//
//	@Summary	Add a custom brand (multipart: name, aliases separated by commas, logo file)
//	@Tags		brands
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		name	formData	string	true	"Name"
//	@Param		aliases	formData	string	false	"Other spellings, comma separated"
//	@Param		logo	formData	file	true	"Logo"
//	@Success	201		{object}	brand.Brand
//	@Router		/api/v1/brands [post]
func (h *Handler) CreateBrand(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUpload)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		render.BadRequest(w, r, fmt.Errorf("invalid multipart form: %w", err))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, _, err := r.FormFile("logo")
	if err != nil {
		render.BadRequest(w, r, errors.New(`a logo is required in the "logo" field`))
		return
	}
	defer file.Close()

	b, err := h.brands.Create(r.Context(), r.FormValue("name"), strings.Split(r.FormValue("aliases"), ","), file, userFrom(r).ID.String())
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	render.Created(w, r, b)
}

// DeleteBrand handles DELETE /api/v1/brands/{brandKey}
//
//	@Summary	Delete a custom brand (expenses tagged with it lose their brand), by who added it or an administrator
//	@Tags		brands
//	@Param		brandKey	path	string	true	"Brand key"
//	@Success	204
//	@Failure	409	{object}	render.ErrorResponse	"Built-in brand"
//	@Router		/api/v1/brands/{brandKey} [delete]
func (h *Handler) DeleteBrand(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "brandKey")
	// Custom brands are shared by everyone: only who added one, or an administrator, removes it.
	if b, err := h.brands.Get(r.Context(), key); err == nil && b.Custom {
		if u := userFrom(r); !u.Admin && b.CreatedBy != u.ID.String() {
			render.Forbidden(w, r)
			return
		}
	}
	if err := h.brands.Delete(r.Context(), key); err != nil {
		renderRepoError(w, r, err, "Delete brand")
		return
	}
	render.NoContent(w, r)
}

// GetBrandLogo handles GET /api/v1/brands/{brandKey}/logo
//
//	@Summary		Logo of a brand
//	@Description	Built-in logos are fetched from icon services on first use, then cached. 404 when none exists.
//	@Tags			brands
//	@Produce		image/*
//	@Param			brandKey	path	string	true	"Brand key"
//	@Success		200
//	@Failure		404	{object}	render.ErrorResponse
//	@Router			/api/v1/brands/{brandKey}/logo [get]
func (h *Handler) GetBrandLogo(w http.ResponseWriter, r *http.Request) {
	path, contentType, err := h.brands.Logo(r.Context(), chi.URLParam(r, "brandKey"))
	if err != nil {
		renderRepoError(w, r, err, "Get brand logo")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		render.NotFound(w, r, errors.New("logo file is missing"))
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, "", time.Time{}, file)
}
