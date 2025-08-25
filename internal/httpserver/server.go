package httpserver

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
)

type Server struct {
	mux       *http.ServeMux
	templates map[string]*template.Template
	staticFS  http.Handler
}

func NewServer() *Server {
	s := &Server{mux: http.NewServeMux()}

	// Templates on disk
	s.templates = mustBuildTemplates("web/templates")

	// Static files from disk
	staticDir := filepath.Join("web", "static")
	s.staticFS = http.FileServer(http.Dir(staticDir))

	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.Handle("/static/", http.StripPrefix("/static/", s.staticFS))
	s.mux.HandleFunc("/", s.handleHome)
	s.mux.HandleFunc("/trim", s.handleTrim)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

type pageData struct {
	Title string
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	t := s.templates["home"]
	data := pageData{Title: "MediaFlow"}
	if err := t.ExecuteTemplate(w, "base", data); err != nil {
		log.Printf("template render /: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (s *Server) handleTrim(w http.ResponseWriter, r *http.Request) {
	t := s.templates["trim"]
	data := pageData{Title: "MediaFlow – Cortar"}
	if err := t.ExecuteTemplate(w, "base", data); err != nil {
		log.Printf("template render /trim: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func mustBuildTemplates(base string) map[string]*template.Template {
	baseT := template.New("base")
	if _, err := baseT.ParseFiles(
		filepath.Join(base, "base.html"),
	); err != nil {
		log.Fatal(err)
	}
	if _, err := baseT.ParseGlob(filepath.Join(base, "partials", "*.html")); err != nil {
		log.Fatal(err)
	}

	// home
	homeT, err := baseT.Clone()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := homeT.ParseFiles(filepath.Join(base, "pages", "home.html")); err != nil {
		log.Fatal(err)
	}

	// trim
	trimT, err := baseT.Clone()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := trimT.ParseFiles(filepath.Join(base, "pages", "trim.html")); err != nil {
		log.Fatal(err)
	}

	return map[string]*template.Template{
		"home": homeT,
		"trim": trimT,
	}
}
