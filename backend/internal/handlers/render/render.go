package render

import (
	"encoding/json"
	"net/http"

	"go.uber.org/zap"
)

type ErrorResponse struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

// Error returns an HTTP status 500 with a specific error message
func Error(w http.ResponseWriter, r *http.Request, err error, message string) {
	resp := ErrorResponse{Title: "Internal Server Error - Please contact the administrator."}
	if err != nil {
		if message != "" {
			zap.L().Error(message, zap.Error(err))
		} else {
			resp.Message = err.Error()
		}
	}
	JSONStatus(w, r, http.StatusInternalServerError, resp)
}

// BadRequest returns an HTTP status 400 with a specific error message
func BadRequest(w http.ResponseWriter, r *http.Request, err error) {
	resp := ErrorResponse{Title: "Bad Request - Please check your request."}
	if err != nil {
		zap.L().Debug("Bad Request", zap.Error(err))
		resp.Message = err.Error()
	}
	JSONStatus(w, r, http.StatusBadRequest, resp)
}

// JSON returns an HTTP status 200 with data
func JSON(w http.ResponseWriter, r *http.Request, data interface{}) {
	JSONStatus(w, r, http.StatusOK, data)
}

// NotFound returns an HTTP status 404 with a specific error message
func NotFound(w http.ResponseWriter, r *http.Request, err error) {
	resp := ErrorResponse{Title: "Not Found"}
	if err != nil {
		zap.L().Debug("Not Found", zap.Error(err))
		resp.Message = err.Error()
	}
	JSONStatus(w, r, http.StatusNotFound, resp)
}

// JSONStatus encodes data as JSON with a specific HTTP status
func JSONStatus(w http.ResponseWriter, r *http.Request, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		zap.L().Error("Render JSON encode", zap.Error(err))
	}
}

// Created returns an HTTP status 201 with the created resource
func Created(w http.ResponseWriter, r *http.Request, data interface{}) {
	JSONStatus(w, r, http.StatusCreated, data)
}

// NoContent returns an HTTP status 204
func NoContent(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// Conflict returns an HTTP status 409 with a specific error message
func Conflict(w http.ResponseWriter, r *http.Request, err error) {
	resp := ErrorResponse{Title: "Conflict"}
	if err != nil {
		resp.Message = err.Error()
	}
	JSONStatus(w, r, http.StatusConflict, resp)
}

// BadGateway returns an HTTP status 502, used when an upstream provider fails
func BadGateway(w http.ResponseWriter, r *http.Request, err error) {
	resp := ErrorResponse{Title: "Bad Gateway - An external provider failed."}
	if err != nil {
		zap.L().Warn("Bad Gateway", zap.Error(err))
		resp.Message = err.Error()
	}
	JSONStatus(w, r, http.StatusBadGateway, resp)
}

// Unauthorized returns an HTTP status 401: signing in is needed
func Unauthorized(w http.ResponseWriter, r *http.Request) {
	JSONStatus(w, r, http.StatusUnauthorized, ErrorResponse{Title: "Unauthorized", Message: "sign in or open your invitation link"})
}

// Forbidden returns an HTTP status 403: signed in, but not allowed
func Forbidden(w http.ResponseWriter, r *http.Request) {
	JSONStatus(w, r, http.StatusForbidden, ErrorResponse{Title: "Forbidden", Message: "not allowed"})
}

// TooManyRequests returns an HTTP status 429, when too many attempts were made
func TooManyRequests(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "900")
	JSONStatus(w, r, http.StatusTooManyRequests, ErrorResponse{Title: "Too Many Requests", Message: "too many attempts, try again later"})
}
