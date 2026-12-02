package workbench

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed ui
var assets embed.FS

func Handler() http.Handler {
	ui, err := fs.Sub(assets, "ui")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/demo", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("variant") {
		case "repeat", "repeats", "burst":
			reply(w, http.StatusOK, demoRepeats())
		default:
			reply(w, http.StatusOK, demo())
		}
	})
	mux.HandleFunc("GET /api/demo-repeats", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, demoRepeats())
	})
	mux.HandleFunc("POST /api/run", runHTTP)
	mux.Handle("GET /", http.FileServer(http.FS(ui)))
	return mux
}
