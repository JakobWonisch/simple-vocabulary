package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jakob/simple-vocabulary/internal/accounts"
	"github.com/jakob/simple-vocabulary/internal/ai"
	"github.com/jakob/simple-vocabulary/internal/analytics"
	"github.com/jakob/simple-vocabulary/internal/api"
	"github.com/jakob/simple-vocabulary/internal/conjugation"
	"github.com/jakob/simple-vocabulary/internal/dictionary"
	"github.com/jakob/simple-vocabulary/internal/mail"
	"github.com/jakob/simple-vocabulary/internal/shared"
)

func main() {
	root := findRoot()
	dictPath := envOr("DICT_PATH", filepath.Join(root, "data", "spa-deu.json"))
	conjPath := envOr("CONJ_PATH", filepath.Join(root, "data", "spa-conj.json"))
	webDir := envOr("WEB_DIR", filepath.Join(root, "web"))
	initialPath := envOr("INITIAL_PATH", filepath.Join(root, "data", "simple-vocabulary-initial.json"))
	sharedDir := envOr("SHARED_DIR", filepath.Join(root, "data", "shared"))
	accountsDir := envOr("ACCOUNTS_DIR", filepath.Join(root, "data", "accounts"))

	dict, err := dictionary.LoadJSON(dictPath)
	if err != nil {
		log.Fatalf("load dictionary: %v", err)
	}
	log.Printf("dictionary loaded: %d entries (%s→%s)", dict.Size(), dict.SourceLang, dict.TargetLang)

	// Extra languages: every *.json under DICT_DIR loads by its own
	// sourceLang; the primary DICT_PATH language wins on a collision.
	extraDicts := map[string]*dictionary.Dictionary{}
	dictDir := envOr("DICT_DIR", filepath.Join(root, "data", "dict"))
	if paths, _ := filepath.Glob(filepath.Join(dictDir, "*.json")); len(paths) > 0 {
		for _, p := range paths {
			extra, err := dictionary.LoadJSON(p)
			if err != nil {
				log.Fatalf("load dictionary %s: %v", p, err)
			}
			if extra.SourceLang == dict.SourceLang {
				log.Printf("dictionary %s ignored: language %q already loaded", p, extra.SourceLang)
				continue
			}
			if _, dup := extraDicts[extra.SourceLang]; dup {
				log.Printf("dictionary %s ignored: language %q already loaded", p, extra.SourceLang)
				continue
			}
			extraDicts[extra.SourceLang] = extra
			log.Printf("dictionary loaded: %d entries (%s→%s) from %s", extra.Size(), extra.SourceLang, extra.TargetLang, p)
		}
	}

	conj, err := conjugation.LoadJSON(conjPath)
	if err != nil {
		log.Fatalf("load conjugations: %v", err)
	}
	conjLang := conj.SourceLang
	if conjLang == "" {
		conjLang = dict.SourceLang
	}
	conjs := map[string]*conjugation.Table{conjLang: conj}
	log.Printf("conjugations loaded: %d verbs (%s)", conj.Size(), conjLang)

	// Extra languages: every *.json under CONJ_DIR loads by its own
	// sourceLang; an already-loaded language wins on a collision.
	conjDir := envOr("CONJ_DIR", filepath.Join(root, "data", "conj"))
	if paths, _ := filepath.Glob(filepath.Join(conjDir, "*.json")); len(paths) > 0 {
		for _, p := range paths {
			extra, err := conjugation.LoadJSON(p)
			if err != nil {
				log.Fatalf("load conjugations %s: %v", p, err)
			}
			if extra.SourceLang == "" {
				log.Printf("conjugations %s ignored: missing sourceLang", p)
				continue
			}
			if _, dup := conjs[extra.SourceLang]; dup {
				log.Printf("conjugations %s ignored: language %q already loaded", p, extra.SourceLang)
				continue
			}
			conjs[extra.SourceLang] = extra
			log.Printf("conjugations loaded: %d verbs (%s) from %s", extra.Size(), extra.SourceLang, p)
		}
	}

	var provider ai.Provider
	if or, err := ai.NewOpenRouterFromEnv(); err != nil {
		log.Printf("AI disabled: %v", err)
	} else {
		provider = or
		log.Printf("AI provider: %s", provider.Name())
	}

	shareStore, err := shared.NewStore(sharedDir)
	if err != nil {
		log.Fatalf("shared store: %v", err)
	}
	log.Printf("shared sets: %s", sharedDir)

	accountStore, err := accounts.NewStore(accountsDir)
	if err != nil {
		log.Fatalf("accounts store: %v", err)
	}
	mailer := mail.FromEnv()
	log.Printf("accounts: %s (mail: %s)", filepath.Join(accountsDir, accounts.DBFile), mailer.Name())

	usage, err := analytics.NewStore(accountStore.DB())
	if err != nil {
		log.Fatalf("analytics store: %v", err)
	}
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminPassword == "" {
		log.Printf("admin page disabled (set ADMIN_PASSWORD)")
	} else {
		log.Printf("admin page: /admin")
	}

	srv := api.New(dict, provider, webDir)
	for lang, extra := range extraDicts {
		srv.Dicts[lang] = extra
	}
	srv.Conjs = conjs
	srv.InitialPath = initialPath
	srv.Shared = shareStore
	srv.Accounts = accountStore
	srv.Mail = mailer
	srv.Analytics = usage
	srv.AdminPassword = adminPassword
	if _, err := os.Stat(initialPath); err != nil {
		log.Printf("initial configuration not found: %s", initialPath)
	} else {
		log.Printf("initial configuration: %s", initialPath)
	}
	addr := api.AddrFromEnv()
	log.Printf("listening on %s (web: %s)", addr, webDir)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func findRoot() string {
	if v := os.Getenv("APP_ROOT"); v != "" {
		return v
	}
	// Walk up from executable / cwd looking for data/spa-deu.json or go.mod.
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := cwd
	for i := 0; i < 6; i++ {
		if fileExists(filepath.Join(dir, "go.mod")) || fileExists(filepath.Join(dir, "data", "spa-deu.json")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return cwd
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
