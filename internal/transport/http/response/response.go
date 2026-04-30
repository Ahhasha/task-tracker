package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"

	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
)

func JSON(w http.ResponseWriter, status int, payload any) {
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Slice && v.IsNil() {
		payload = reflect.MakeSlice(v.Type(), 0, 0).Interface()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(payload)
}

func Error(w http.ResponseWriter, status int, err error) {
	JSON(w, status, map[string]string{
		"error": err.Error(),
	})
}

func UsecaseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pkgErrors.ErrNotFound):
		Error(w, http.StatusNotFound, err)
	case errors.Is(err, pkgErrors.ErrInvalidInput):
		fallthrough
	case errors.Is(err, pkgErrors.ErrInvalidID):
		fallthrough
	case errors.Is(err, pkgErrors.ErrMissingID):
		Error(w, http.StatusBadRequest, err)
	default:
		Error(w, http.StatusInternalServerError, err)
	}
}
