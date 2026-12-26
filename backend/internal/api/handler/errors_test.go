package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
)

func TestWriteInternalError(t *testing.T) {
	status := func(err error) (int, string) {
		rec := httptest.NewRecorder()
		writeInternalError(rec, err, "failed to fetch post")
		return rec.Code, rec.Body.String()
	}

	code, body := status(errors.New("dial tcp 10.0.0.5: connection refused"))
	assert.Equal(t, http.StatusInternalServerError, code)
	assert.JSONEq(t, `{"error":"failed to fetch post"}`, body, "the cause is for the log, not the client")

	code, _ = status(fmt.Errorf("get post: %w", &pgconn.PgError{Code: "22P02"}))
	assert.Equal(t, http.StatusBadRequest, code, "a malformed id is the caller's mistake")
}
