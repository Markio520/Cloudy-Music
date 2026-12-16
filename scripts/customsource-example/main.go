// Command customsource-example serves a single folder of lossless recordings
// on the loopback interface. Only catalogue IDs are exposed to clients.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

func main() {
	dir := flag.String("dir", "", "存放 FLAC 和 WAV 文件的目录（必填）")
	port := flag.Int("port", 8080, "本机监听端口")
	flag.Parse()
	if *dir == "" || *port < 1 || *port > 65535 || flag.NArg() != 0 {
		log.Fatal("用法：customsource-example -dir 曲库目录 [-port 8080]")
	}
	root, err := os.OpenRoot(*dir)
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()
	host := fmt.Sprintf("127.0.0.1:%d", *port)
	srv := http.Server{
		Addr: host, Handler: library(root, host),
		ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
	}
	log.Printf("本机曲库 http://%s/resolve，按 Ctrl+C 停止", host)
	log.Fatal(srv.ListenAndServe())
}

func readRequest(w http.ResponseWriter, r *http.Request, v any) bool {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil || json.Unmarshal(data, v) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

// library accepts only local clients using the advertised address.
// Browser requests shouldn't be able to probe which songs exist.
func library(root *os.Root, host string) http.Handler {
	lib, err := scanLibrary(root, host)
	if err != nil {
		log.Printf("读取曲库失败：%v", err)
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /search", lib.search)
	mux.HandleFunc("POST /resolve", func(w http.ResponseWriter, r *http.Request) {
		var song customsource.Track
		if !readRequest(w, r, &song) {
			return
		}
		if song.ID <= 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		entry, ok := lib.byID[song.ID]
		if !ok {
			http.NotFound(w, r)
			return
		}
		info, err := root.Lstat(entry.name)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(customsource.Result{
			URL: "http://" + host + "/audio/" + entry.audioName(), Format: entry.format, Size: info.Size(),
			DurationMS: entry.track.DurationMS, Downloadable: entry.track.Downloadable,
		})
	})
	mux.HandleFunc("GET /audio/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		entry, ok := lib.byName[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		info, err := root.Lstat(entry.name)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		f, err := root.Open(entry.name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "audio/"+entry.format)
		http.ServeContent(w, r, name, info.ModTime(), f)
	})
	mux.HandleFunc("GET /cover/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		entry, ok := lib.byID[id]
		if err != nil || !ok || entry.track.CoverURL == "" || !entry.serveCover(root, w) {
			http.NotFound(w, r)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Header.Values("Origin") != nil || r.Header.Values("Sec-Fetch-Site") != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}
