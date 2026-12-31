package reviewvideo

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kitandbard/internal/artwork"
)

type jobHost struct {
	page   string
	result chan []byte
	close  func()
}

// Each process gets a loopback-only origin with its own single-use job capability.
// No dashboard session or provider credentials are given to the browser.
func (w *Worker) serveJob(ctx context.Context, job Job) (*jobHost, error) {
	lc := net.ListenConfig{}
	listener, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := listener.Addr().String()
	token := rand.Text()
	base := "/job/" + token
	h := &jobHost{page: "http://" + addr + "/review-renderer.html#" + token, result: make(chan []byte, 1)}
	files := http.FileServerFS(w.web)
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", files)
	mux.Handle("GET /review-renderer.html", files)
	mux.Handle("GET /icon-192.png", files)
	mux.HandleFunc("GET "+base, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(job)
	})
	mux.HandleFunc("GET "+base+"/art/{index}", w.jobArt(job))
	mux.HandleFunc("POST "+base+"/result", func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+addr {
			http.Error(rw, "origin", http.StatusForbidden)
			return
		}
		data := workerResult(rw, r, job.Width == 0)
		select {
		case h.result <- data:
		default:
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	handler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		rw.Header().Set("Referrer-Policy", "no-referrer")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		rw.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(rw, r)
	})
	srv := &http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 10 * time.Second}
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(listener) }()
	h.close = func() { _ = srv.Close(); <-done }
	return h, nil
}

func workerResult(w http.ResponseWriter, r *http.Request, probe bool) []byte {
	limit := int64(96 << 20)
	want := "video/mp4"
	if probe {
		limit, want = 1024, "application/json"
	}
	if r.Header.Get("Content-Type") != want {
		return nil
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || (!probe && (len(b) < 12 || string(b[4:8]) != "ftyp")) {
		return nil
	}
	return b
}

func (w *Worker) jobArt(job Job) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || i < 0 || i >= len(job.Cards) || job.Cards[i].Art == "" || w.art == nil {
			http.NotFound(rw, r)
			return
		}
		key, tile := strings.CutSuffix(job.Cards[i].Art, "/"+artwork.TileVariant)
		data, media, err := w.art.CachedCover(r.Context(), key, tile)
		if err != nil {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", media)
		_, _ = rw.Write(data)
	}
}
