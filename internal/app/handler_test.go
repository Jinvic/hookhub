package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Jinvic/hookhub/internal/model"
	"github.com/Jinvic/hookhub/internal/source"
	"github.com/Jinvic/hookhub/internal/target"
)

type stubSource struct {
	verifyErr error
	parseErr  error
	ev        *model.Event
}

func (s *stubSource) Driver() string { return "stub" }

func (s *stubSource) Verify(*http.Request, []byte) error { return s.verifyErr }

func (s *stubSource) Parse(*http.Request, []byte) (*model.Event, error) {
	if s.parseErr != nil {
		return nil, s.parseErr
	}
	if s.ev != nil {
		cp := *s.ev
		return &cp, nil
	}
	return &model.Event{ID: "e1", Type: "t"}, nil
}

var _ source.Source = (*stubSource)(nil)

func testHookApp(src source.Source, tgt target.Target) *App {
	return &App{
		cfg:     &Config{Server: ServerConfig{maxBodyBytes: defaultMaxBody}},
		sources: map[string]runtimeSource{"src": {src: src}},
		targets: map[string]target.Target{"dst": tgt},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}
}

func TestHandleHookUnknownSource(t *testing.T) {
	a := testHookApp(&stubSource{}, &failTarget{name: "dst"})
	req := httptest.NewRequest(http.MethodPost, "/hook/missing", strings.NewReader(`{}`))
	req.SetPathValue("name", "missing")
	rr := httptest.NewRecorder()
	a.handleHook(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestHandleHookVerifyFailed(t *testing.T) {
	a := testHookApp(&stubSource{verifyErr: errors.New("bad sig")}, &failTarget{name: "dst"})
	req := httptest.NewRequest(http.MethodPost, "/hook/src", strings.NewReader(`{}`))
	req.SetPathValue("name", "src")
	rr := httptest.NewRecorder()
	a.handleHook(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestHandleHookParseFailed(t *testing.T) {
	a := testHookApp(&stubSource{parseErr: errors.New("bad body")}, &failTarget{name: "dst"})
	req := httptest.NewRequest(http.MethodPost, "/hook/src", strings.NewReader(`{}`))
	req.SetPathValue("name", "src")
	rr := httptest.NewRecorder()
	a.handleHook(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestHandleHookDebugDoesNotForward(t *testing.T) {
	ft := &failTarget{name: "dst"}
	a := testHookApp(&stubSource{ev: &model.Event{ID: "e1", Type: "comment.created"}}, ft)
	a.cfg.Routes = []model.Route{{
		Name:  "r1",
		Match: model.Match{Source: "src"},
		Actions: []model.Action{{
			Target:   "dst",
			Template: model.Template{Body: "x"},
		}},
	}}
	req := httptest.NewRequest(http.MethodPost, "/hook/src?debug=1", strings.NewReader(`{}`))
	req.SetPathValue("name", "src")
	rr := httptest.NewRecorder()
	a.handleHook(rr, req)
	if rr.Code != http.StatusOK || rr.Body.String() != "debug" {
		t.Fatalf("status = %d body = %q", rr.Code, rr.Body.String())
	}
	if len(ft.msgs) != 0 {
		t.Fatalf("debug forwarded %d messages", len(ft.msgs))
	}
}

type blockTarget struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockTarget) Driver() string { return "dst" }

func (b *blockTarget) Send(context.Context, *model.Message) error {
	close(b.started)
	<-b.release
	return nil
}

func TestHandleHookInflightWait(t *testing.T) {
	bt := &blockTarget{started: make(chan struct{}), release: make(chan struct{})}
	a := testHookApp(&stubSource{ev: &model.Event{ID: "e1", Type: "comment.created"}}, bt)
	a.targets["dst"] = bt
	a.routes = mustCompileRoutes(t, []model.Route{{
		Name:  "r1",
		Match: model.Match{Source: "src"},
		Actions: []model.Action{{
			Target:   "dst",
			Template: model.Template{Body: "x"},
		}},
	}})

	req := httptest.NewRequest(http.MethodPost, "/hook/src", strings.NewReader(`{}`))
	req.SetPathValue("name", "src")
	rr := httptest.NewRecorder()
	a.handleHook(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}

	select {
	case <-bt.started:
	case <-time.After(2 * time.Second):
		t.Fatal("send did not start")
	}

	done := make(chan struct{})
	go func() {
		a.inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("wait returned before send finished")
	case <-time.After(50 * time.Millisecond):
	}

	close(bt.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after send finished")
	}
}

type failTarget struct {
	name string
	err  error
	msgs []*model.Message
}

func (f *failTarget) Driver() string { return f.name }

func (f *failTarget) Send(_ context.Context, msg *model.Message) error {
	if f.err != nil {
		return f.err
	}
	cp := *msg
	f.msgs = append(f.msgs, &cp)
	return nil
}

var _ target.Target = (*failTarget)(nil)

func TestHandleTestTargetOK(t *testing.T) {
	ft := &failTarget{name: "ntfy"}
	a := &App{
		targets: map[string]target.Target{"ntfy": ft},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}

	req := httptest.NewRequest(http.MethodPost, "/test/target/ntfy", strings.NewReader(`{"title":"t","body":"b"}`))
	req.SetPathValue("name", "ntfy")
	rr := httptest.NewRecorder()
	a.handleTestTarget(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rr.Code, rr.Body.String())
	}
	if rr.Body.String() != "ok" {
		t.Fatalf("body = %q", rr.Body.String())
	}
	if len(ft.msgs) != 1 || ft.msgs[0].Title != "t" || ft.msgs[0].Body != "b" {
		t.Fatalf("msgs = %+v", ft.msgs)
	}
}

func TestHandleTestTargetDefaultMessage(t *testing.T) {
	ft := &failTarget{name: "ntfy"}
	a := &App{
		targets: map[string]target.Target{"ntfy": ft},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}

	req := httptest.NewRequest(http.MethodPost, "/test/target/ntfy", nil)
	req.SetPathValue("name", "ntfy")
	rr := httptest.NewRecorder()
	a.handleTestTarget(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if len(ft.msgs) != 1 {
		t.Fatalf("msgs = %d", len(ft.msgs))
	}
	if ft.msgs[0].Title != "HookHub test" {
		t.Fatalf("title = %q", ft.msgs[0].Title)
	}
	if !strings.Contains(ft.msgs[0].Body, "connectivity check") {
		t.Fatalf("body = %q", ft.msgs[0].Body)
	}
}

func TestHandleTestTargetUnknown(t *testing.T) {
	a := &App{
		targets: map[string]target.Target{},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}
	req := httptest.NewRequest(http.MethodPost, "/test/target/missing", nil)
	req.SetPathValue("name", "missing")
	rr := httptest.NewRecorder()
	a.handleTestTarget(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestHandleTestTargetSendFailed(t *testing.T) {
	ft := &failTarget{name: "ntfy", err: errors.New("boom")}
	a := &App{
		targets: map[string]target.Target{"ntfy": ft},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}
	req := httptest.NewRequest(http.MethodPost, "/test/target/ntfy", bytes.NewReader(nil))
	req.SetPathValue("name", "ntfy")
	rr := httptest.NewRecorder()
	a.handleTestTarget(rr, req)
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("status = %d body = %q", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "boom") {
		t.Fatalf("body = %q", rr.Body.String())
	}
}

func TestHandleTestTargetInvalidJSON(t *testing.T) {
	ft := &failTarget{name: "ntfy"}
	a := &App{
		targets: map[string]target.Target{"ntfy": ft},
		log:     slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}
	req := httptest.NewRequest(http.MethodPost, "/test/target/ntfy", strings.NewReader(`{`))
	req.SetPathValue("name", "ntfy")
	rr := httptest.NewRecorder()
	a.handleTestTarget(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}
