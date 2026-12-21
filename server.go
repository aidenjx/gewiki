package main

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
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

type pageData struct {
	Title      string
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
	articles  []Article
	byKey     map[string]Article
	templates *template.Template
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

func NewServer(articles []Article) *Server {
	funcs := template.FuncMap{"articleURL": func(a Article) string {
		return "/articulos/" + a.Category + "/" + a.Slug
	}}
	t := template.Must(template.New("").Funcs(funcs).ParseFS(assets, "web/templates/*.html"))
	return &Server{
		articles:  articles,
		byKey:     indexArticles(articles),
		templates: t,
	}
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
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	category := r.URL.Query().Get("categoria")
	if category != "" {
		if _, ok := categoryNames[category]; !ok {
			http.Error(w, "categoría no válida", http.StatusBadRequest)
			return
		}
	}
	matches := make([]Article, 0, len(s.articles))
	for _, article := range s.articles {
		if category != "" && article.Category != category {
			continue
		}
		if query != "" && !strings.Contains(article.searchText, strings.ToLower(query)) {
			continue
		}
		matches = append(matches, article)
	}
	data := pageData{Title: "Biblioteca", Query: query, Category: category, Categories: categories(), Articles: matches}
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
	key := strings.TrimPrefix(r.URL.Path, "/articulos/")
	if strings.Contains(key, "..") || strings.Contains(key, "\\") {
		http.NotFound(w, r)
		return
	}
	article, ok := s.byKey[key]
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "article", pageData{Title: article.Title, Categories: categories(), Article: article})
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
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(css)
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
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
