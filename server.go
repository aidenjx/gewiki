package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

//go:embed web/templates/*.html web/static/*.css
var assets embed.FS

var validSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var categoryNames = map[string]string{
	"guias":        "Guías",
	"evidencias":   "Evidencias",
	"equipo":       "Equipo",
	"fantasmas":    "Fantasmas",
	"comparativas": "Comparativas",
}

type Article struct {
	Category      string
	CategoryLabel string
	Slug          string
	Title         string
	Summary       string
	Body          template.HTML
	searchText    string
}

type Wiki struct {
	Slug        string
	Name        string
	Description string
	Theme       string
	Articles    []Article
	byKey       map[string]Article
}

type wikiConfig struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Theme       string `json:"theme"`
}

type wikiOption struct {
	Slug         string
	Name         string
	Description  string
	Theme        string
	ArticleCount int
}

type pageData struct {
	Title      string
	Catalog    bool
	Wiki       Wiki
	Wikis      []wikiOption
	Query      string
	Category   string
	Categories []categoryOption
	Articles   []Article
	Article    Article
}

type categoryOption struct {
	Value string
	Label string
}

type Server struct {
	wikis     []Wiki
	bySlug    map[string]*Wiki
	templates *template.Template
}

var validThemes = map[string]bool{
	"violet": true,
	"ember":  true,
	"ocean":  true,
	"forest": true,
}

func LoadWikis(root string) ([]Wiki, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("list wikis in %s: %w", root, err)
	}

	var wikis []Wiki
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		slug := entry.Name()
		if !validSlug.MatchString(slug) {
			return nil, fmt.Errorf("%s: wiki directory must be a lowercase slug", filepath.Join(root, slug))
		}
		dir := filepath.Join(root, slug)
		configBytes, err := os.ReadFile(filepath.Join(dir, "wiki.json"))
		if err != nil {
			return nil, fmt.Errorf("%s: read wiki metadata: %w", dir, err)
		}
		var config wikiConfig
		if err := json.Unmarshal(configBytes, &config); err != nil {
			return nil, fmt.Errorf("%s: parse wiki metadata: %w", dir, err)
		}
		if strings.TrimSpace(config.Name) == "" || strings.TrimSpace(config.Description) == "" {
			return nil, fmt.Errorf("%s: wiki name and description are required", dir)
		}
		if !validThemes[config.Theme] {
			return nil, fmt.Errorf("%s: unsupported theme %q", dir, config.Theme)
		}
		articles, err := LoadArticles(dir)
		if err != nil {
			return nil, err
		}
		if len(articles) == 0 {
			return nil, fmt.Errorf("%s: wiki must contain at least one article", dir)
		}
		wikis = append(wikis, Wiki{
			Slug: slug, Name: strings.TrimSpace(config.Name),
			Description: strings.TrimSpace(config.Description), Theme: config.Theme,
			Articles: articles,
		})
	}
	if len(wikis) == 0 {
		return nil, fmt.Errorf("%s: no wikis found", root)
	}
	sort.Slice(wikis, func(i, j int) bool {
		return strings.ToLower(wikis[i].Name) < strings.ToLower(wikis[j].Name)
	})
	return wikis, nil
}

func LoadArticles(root string) ([]Article, error) {
	var articles []Article
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".md" {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if len(parts) != 2 {
			return fmt.Errorf("%s: Markdown must be directly inside a category folder", path)
		}
		label, ok := categoryNames[parts[0]]
		if !ok {
			return fmt.Errorf("%s: unknown content category %q", path, parts[0])
		}
		slug := strings.TrimSuffix(parts[1], filepath.Ext(parts[1]))
		if !validSlug.MatchString(slug) {
			return fmt.Errorf("%s: filename must be a lowercase slug", path)
		}

		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		title, summary := articleMetadata(string(source), slug)
		bodySource := source
		lines := bytes.SplitN(source, []byte("\n"), 2)
		if len(lines) == 2 && bytes.HasPrefix(lines[0], []byte("# ")) {
			bodySource = lines[1]
		}
		rendered, err := renderMarkdown(bodySource)
		if err != nil {
			return fmt.Errorf("%s: render Markdown: %w", path, err)
		}
		searchable := strings.SplitN(string(source), "Fuentes y alcance", 2)[0]
		articles = append(articles, Article{
			Category: parts[0], CategoryLabel: label, Slug: slug,
			Title: title, Summary: summary, Body: template.HTML(rendered),
			searchText: strings.ToLower(title + " " + summary + " " + searchable),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load content from %s: %w", root, err)
	}
	sort.Slice(articles, func(i, j int) bool {
		if articles[i].CategoryLabel == articles[j].CategoryLabel {
			return strings.ToLower(articles[i].Title) < strings.ToLower(articles[j].Title)
		}
		return articles[i].CategoryLabel < articles[j].CategoryLabel
	})
	return articles, nil
}

func NewServer(wikis []Wiki) *Server {
	funcs := template.FuncMap{
		"wikiURL": func(slug string) string {
			return "/?wiki=" + url.QueryEscape(slug)
		},
		"articleURL": func(wikiSlug string, a Article) string {
			return "/articulos/" + a.Category + "/" + a.Slug + "?wiki=" + url.QueryEscape(wikiSlug)
		},
	}
	t := template.Must(template.New("").Funcs(funcs).ParseFS(assets, "web/templates/*.html"))
	server := &Server{wikis: wikis, bySlug: make(map[string]*Wiki, len(wikis)), templates: t}
	for i := range server.wikis {
		wiki := &server.wikis[i]
		wiki.byKey = indexArticles(wiki.Articles)
		server.bySlug[wiki.Slug] = wiki
	}
	return server
}

func indexArticles(articles []Article) map[string]Article {
	index := make(map[string]Article, len(articles))
	for _, article := range articles {
		index[article.Category+"/"+article.Slug] = article
	}
	return index
}

func renderMarkdown(source []byte) ([]byte, error) {
	var rendered bytes.Buffer
	if err := goldmark.New(goldmark.WithExtensions(extension.Table)).Convert(source, &rendered); err != nil {
		return nil, err
	}
	return rendered.Bytes(), nil
}

func articleMetadata(source, slug string) (string, string) {
	title, summary := strings.ReplaceAll(slug, "-", " "), ""
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			continue
		}
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "|") && !strings.HasPrefix(line, "[") {
			summary = strings.Trim(line, "*_` ")
			break
		}
	}
	if summary == "" {
		summary = title
	}
	return title, summary
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://unpkg.com; style-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	switch {
	case r.URL.Path == "/":
		s.list(w, r)
	case r.URL.Path == "/buscar":
		s.list(w, r)
	case r.URL.Path == "/static/site.css":
		s.serveCSS(w, r)
	case strings.HasPrefix(r.URL.Path, "/articulos/"):
		s.article(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	wiki, ok := s.wikiFor(r, r.URL.Path != "/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if wiki == nil {
		s.render(w, "catalog", pageData{Title: "Mis wikis", Catalog: true, Wikis: s.wikiOptions()})
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	category := r.URL.Query().Get("categoria")
	if category != "" {
		if _, ok := categoryNames[category]; !ok {
			http.Error(w, "categoría no válida", http.StatusBadRequest)
			return
		}
	}
	matches := make([]Article, 0, len(wiki.Articles))
	for _, article := range wiki.Articles {
		if category != "" && article.Category != category {
			continue
		}
		if query != "" && !strings.Contains(article.searchText, strings.ToLower(query)) {
			continue
		}
		matches = append(matches, article)
	}
	data := pageData{
		Title: "Biblioteca", Wiki: *wiki, Wikis: s.wikiOptions(),
		Query: query, Category: category, Categories: categories(), Articles: matches,
	}
	if r.URL.Path == "/buscar" && r.Header.Get("HX-Request") == "true" {
		s.render(w, "cards", data)
		return
	}
	s.render(w, "index", data)
}

func (s *Server) article(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	wiki, ok := s.wikiFor(r, true)
	if !ok || wiki == nil {
		http.NotFound(w, r)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/articulos/")
	if strings.Contains(key, "..") || strings.Contains(key, "\\") {
		http.NotFound(w, r)
		return
	}
	article, ok := wiki.byKey[key]
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "article", pageData{
		Title: article.Title, Wiki: *wiki, Wikis: s.wikiOptions(),
		Categories: categories(), Article: article,
	})
}

func (s *Server) wikiFor(r *http.Request, defaultToFirst bool) (*Wiki, bool) {
	slug := r.URL.Query().Get("wiki")
	if slug == "" {
		if defaultToFirst && len(s.wikis) > 0 {
			return &s.wikis[0], true
		}
		return nil, true
	}
	wiki, ok := s.bySlug[slug]
	return wiki, ok
}

func (s *Server) wikiOptions() []wikiOption {
	options := make([]wikiOption, 0, len(s.wikis))
	for _, wiki := range s.wikis {
		options = append(options, wikiOption{
			Slug: wiki.Slug, Name: wiki.Name, Description: wiki.Description,
			Theme: wiki.Theme, ArticleCount: len(wiki.Articles),
		})
	}
	return options
}

func (s *Server) serveCSS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	css, err := assets.ReadFile("web/static/site.css")
	if err != nil {
		http.Error(w, "no se pudo leer el estilo", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(css)
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "no se pudo renderizar la página", http.StatusInternalServerError)
	}
}

func categories() []categoryOption {
	result := make([]categoryOption, 0, len(categoryNames))
	for value, label := range categoryNames {
		result = append(result, categoryOption{Value: value, Label: label})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Label < result[j].Label })
	return result
}
