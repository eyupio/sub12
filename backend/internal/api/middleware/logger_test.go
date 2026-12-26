package middleware

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A backup or restore asks for minutes. The logging wrapper used to hide the
// connection from ResponseController, so the server hung up at WriteTimeout.
func TestRequestLogger_HandlersCanExtendTheDeadline(t *testing.T) {
	srv := httptest.NewUnstartedServer(RequestLogger(zerolog.Nop())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5*time.Second)))
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	})))
	srv.Config.WriteTimeout = 50 * time.Millisecond
	srv.Start()
	defer srv.Close()

	res, err := http.Get(srv.URL)
	require.NoError(t, err)
	defer res.Body.Close()
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
}

func TestRequestLogger_LogsTheCauseOfAFailure(t *testing.T) {
	var out bytes.Buffer
	h := RequestLogger(zerolog.New(&out))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		RecordError(w, errors.New("connection refused"))
		w.WriteHeader(http.StatusInternalServerError)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	assert.Contains(t, out.String(), `"error":"connection refused"`)
	assert.Contains(t, out.String(), `"level":"error"`)
}
