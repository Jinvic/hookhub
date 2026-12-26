package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("denied"))
	}))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = Do(srv.Client(), req, "ntfy")
	if err == nil || err.Error() != "ntfy 401 Unauthorized: denied" {
		t.Fatalf("err = %v", err)
	}
}
