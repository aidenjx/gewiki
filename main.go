package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	reindex := flag.Bool("reindex", false, "validate and count Markdown content, then exit")
	flag.Parse()

	contentDir := os.Getenv("GEWIKI_CONTENT_DIR")
	if contentDir == "" {
		contentDir = filepath.Join("content", "wikis")
	}

	wikis, err := LoadWikis(contentDir)
	if err != nil {
		log.Fatal(err)
	}
	if *reindex {
		articles := 0
		for _, wiki := range wikis {
			articles += len(wiki.Articles)
		}
		log.Printf("Indexed %d wikis and %d Markdown articles from %s", len(wikis), articles, contentDir)
		return
	}

	addr := os.Getenv("GEWIKI_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	log.Printf("Gewiki listening on %s with content from %s", addr, contentDir)
	server := &http.Server{
		Addr:              addr,
		Handler:           NewServer(wikis),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
