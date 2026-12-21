package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadArticlesAndRejectUnsafeMarkdown(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "guias", "inicio.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Inicio\n\nGuía inicial.\n\n| Objeto | Uso |\n| --- | --- |\n| Crucifijo | Bloquea una cacería |\n\n<script>alert(1)</script>\n\n[mal](javascript:alert(1))"), 0o600); err != nil {
		t.Fatal(err)
	}
	articles, err := LoadArticles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 || articles[0].Title != "Inicio" {
		t.Fatalf("unexpected articles: %#v", articles)
	}
	body := string(articles[0].Body)
	if strings.Contains(body, "<script>") || strings.Contains(body, `href="javascript:`) {
		t.Fatalf("unsafe Markdown rendered: %s", body)
	}
	if !strings.Contains(body, "raw HTML omitted") {
		t.Fatalf("expected raw HTML to be omitted, got %s", body)
	}
	if !strings.Contains(body, "<table>") || !strings.Contains(body, "Crucifijo") {
		t.Fatalf("expected Markdown table to render as HTML, got %s", body)
	}

	response := httptest.NewRecorder()
	testServer(articles).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/articulos/guias/inicio", nil))
	if response.Code != http.StatusOK || strings.Count(response.Body.String(), "<h1>Inicio</h1>") != 1 {
		t.Fatalf("article should render one title, got %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("expected a restrictive content security policy")
	}
}

func TestSearchSupportsGETAndHTMXPartial(t *testing.T) {
	server := testServer([]Article{
		{Category: "fantasmas", CategoryLabel: "Fantasmas", Slug: "espiritu", Title: "Espíritu", Summary: "Prueba", searchText: "espíritu prueba"},
		{Category: "equipo", CategoryLabel: "Equipo", Slug: "emf", Title: "Lector EMF", Summary: "Equipo", searchText: "lector emf equipo"},
	})
	request := httptest.NewRequest(http.MethodGet, "/buscar?q=EMF", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Lector EMF") || strings.Contains(response.Body.String(), "Espíritu") {
		t.Fatalf("unexpected GET results (%d): %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/buscar?q=EMF", nil)
	request.Header.Set("HX-Request", "true")
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Lector EMF") || strings.Contains(response.Body.String(), "<!doctype") {
		t.Fatalf("unexpected HTMX partial (%d): %s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/buscar?categoria=fantasmas", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Espíritu") || strings.Contains(response.Body.String(), "Lector EMF") {
		t.Fatalf("unexpected category filter (%d): %s", response.Code, response.Body.String())
	}
}

func TestInvalidCategoryAndUnknownArticle(t *testing.T) {
	server := testServer(nil)
	for _, target := range []struct {
		path string
		want int
	}{
		{"/buscar?categoria=../../secret", http.StatusBadRequest},
		{"/articulos/guias/no-existe", http.StatusNotFound},
	} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target.path, nil))
		if response.Code != target.want {
			t.Errorf("%s: got %d, want %d", target.path, response.Code, target.want)
		}
		if response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: expected security headers", target.path)
		}
	}
}

func TestGhostRosterHasAllTypesListedAtResearchDate(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("content", "wikis", "phasmophobia", "fantasmas", "roster.md"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(line, "| ") && !strings.HasPrefix(line, "| Fantasma ") && !strings.HasPrefix(line, "|---") {
			count++
		}
	}
	if count != 30 {
		t.Fatalf("ghost roster has %d entries, want 30", count)
	}
}

func TestSearchDoesNotIndexCitationLists(t *testing.T) {
	articles, err := LoadArticles(filepath.Join("content", "wikis", "phasmophobia"))
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	testServer(articles).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/buscar?q=kineticgames.co.uk", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "No hay resultados") {
		t.Fatalf("source URLs should not pollute search results: %s", response.Body.String())
	}
}

func TestWikiCatalogAndSelection(t *testing.T) {
	root := t.TempDir()
	writeTestWiki(t, root, "fantasmas", "Fantasmas", "violet", "guias", "banshee", "# Banshee\n\nUna guía.")
	writeTestWiki(t, root, "plantas", "Plantas", "forest", "guias", "helecho", "# Helecho\n\nUna planta.")

	wikis, err := LoadWikis(root)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(wikis)

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Fantasmas") || !strings.Contains(response.Body.String(), "Plantas") {
		t.Fatalf("catalog should list all wikis, got %d: %s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?wiki=plantas", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Helecho") || strings.Contains(response.Body.String(), "Banshee") {
		t.Fatalf("wiki selection should isolate articles, got %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `name="wiki" value="plantas"`) || !strings.Contains(response.Body.String(), "/articulos/guias/helecho?wiki=plantas") {
		t.Fatal("search and article links should preserve the selected wiki")
	}

	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?wiki=no-existe", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown wiki should return 404, got %d", response.Code)
	}
}

func testServer(articles []Article) *Server {
	return NewServer([]Wiki{{
		Slug: "phasmophobia", Name: "Phasmophobia", Description: "Wiki de prueba.",
		Theme: "violet", Articles: articles,
	}})
}

func writeTestWiki(t *testing.T, root, slug, name, theme, category, articleSlug, article string) {
	t.Helper()
	dir := filepath.Join(root, slug)
	if err := os.MkdirAll(filepath.Join(dir, category), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{"name":"` + name + `","description":"Descripción de prueba","theme":"` + theme + `"}`
	if err := os.WriteFile(filepath.Join(dir, "wiki.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, category, articleSlug+".md"), []byte(article), 0o600); err != nil {
		t.Fatal(err)
	}
}
