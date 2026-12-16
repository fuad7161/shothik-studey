// Command web runs the shothik. server and its admin tasks.
//
//	web                     start the server (applies migrations first)
//	web migrate             apply database migrations and exit
//	web create-admin -email you@example.com -name "Your Name"
//	web import [-publish=false] [-create-topics] [-dry-run] content/bcs_44th.csv
//	web import-written [-dry-run] content/written.csv
package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"shothik/internal/admin"
	"shothik/internal/app"
	"shothik/internal/auth"
	"shothik/internal/exam"
	"shothik/internal/ingest"
	"shothik/internal/platform/config"
	"shothik/internal/platform/db"
	"shothik/internal/platform/httpx"
	"shothik/internal/platform/view"
	"shothik/internal/prep"
	"shothik/internal/profile"
	"shothik/internal/written"
	"shothik/web"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if cfg.IsDev() {
		log = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(cfg, log)
	case "migrate":
		err = withDB(cfg, func(ctx context.Context, pool *pgxpool.Pool) error {
			if err := db.Migrate(pool); err != nil {
				return err
			}
			v, _ := db.MigrateStatus(pool)
			fmt.Println("database is at migration", v)
			return nil
		})
	case "create-admin":
		err = createAdmin(cfg, args)
	case "import":
		err = importFile(cfg, args)
	case "import-written":
		err = importWritten(cfg, args)
	case "export":
		err = exportFile(cfg, args)
	default:
		err = fmt.Errorf("unknown command %q (use serve, migrate, create-admin, import, import-written or export)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func withDB(cfg config.Config, fn func(context.Context, *pgxpool.Pool) error) error {
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	return fn(ctx, pool)
}

func serve(cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.AutoMigrate {
		if err := db.Migrate(pool); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	authSvc := auth.NewService(pool, !cfg.IsDev())
	templates, reload := web.Templates(), false
	if cfg.IsDev() {
		// read templates from disk so edits show on refresh
		if st, err := os.Stat("web/templates"); err == nil && st.IsDir() {
			templates, reload = os.DirFS("web/templates"), true
		}
	}
	exams := &exam.Service{DB: pool}
	events := &prep.Store{DB: pool}
	adm := &admin.Handler{DB: pool, Auth: authSvc, Ingest: &ingest.Service{DB: pool}, Exams: exams, Prep: events, Written: &written.Service{DB: pool}, Log: log,
		View: &view.Renderer{FS: templates, Reload: reload, Funcs: admin.Funcs}}
	writtenSvc := &written.Service{DB: pool}
	site := &app.Handler{DB: pool, Auth: authSvc, Exams: exams, Prep: events, Written: writtenSvc, Profile: &profile.Store{DB: pool}, Log: log,
		View: &view.Renderer{FS: templates, Reload: reload}}

	metrics := httpx.NewMetrics()
	metrics.Extra = func(w io.Writer) {
		st := pool.Stat()
		httpx.Gauge(w, "shothik_db_conns_total", "Open database connections.", float64(st.TotalConns()))
		httpx.Gauge(w, "shothik_db_conns_in_use", "Database connections in use.", float64(st.AcquiredConns()))
		httpx.Gauge(w, "shothik_db_conns_max", "Most connections the pool may open.", float64(st.MaxConns()))
		httpx.Gauge(w, "shothik_db_acquire_wait_seconds", "Total time spent waiting for a free connection.", st.AcquireDuration().Seconds())
	}
	metricsToken := os.Getenv("METRICS_TOKEN")

	mux := http.NewServeMux()
	// /metrics (Prometheus format): with "Authorization: Bearer $METRICS_TOKEN", or as logged-in staff
	mux.Handle("GET /metrics", metrics.Handler(func(r *http.Request) bool {
		if metricsToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+metricsToken)) == 1 {
			return true
		}
		u := auth.FromContext(r.Context())
		return u != nil && u.IsStaff()
	}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "db down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(cfg, staticFS(cfg))))
	mux.Handle("GET /demo/", http.StripPrefix("/demo/", noCache(http.FileServerFS(web.Prototype()))))
	adm.Mount(mux)
	site.Mount(mux)

	var h http.Handler = mux
	h = site.RememberLang(h)
	h = authSvc.Middleware(h)
	h = http.NewCrossOriginProtection().Handler(h) // rejects cross-site POSTs (CSRF)
	h = httpx.SecurityHeaders(h)
	h = httpx.Recover(log, h)
	h = metrics.Middleware(h)
	h = httpx.Logger(log, h)

	srv := &http.Server{Addr: cfg.Addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			authSvc.PurgeExpired(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	errc := make(chan error, 1)
	go func() {
		log.Info("web listening", "site", "http://localhost"+cfg.Addr, "admin", "http://localhost"+cfg.Addr+"/admin", "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("web stopped")
	return nil
}

func staticFS(cfg config.Config) http.Handler {
	var fsys fs.FS = web.Static()
	if cfg.IsDev() {
		if st, err := os.Stat("web/static"); err == nil && st.IsDir() {
			fsys = os.DirFS("web/static")
		}
	}
	return http.FileServerFS(fsys)
}

func cacheStatic(cfg config.Config, next http.Handler) http.Handler {
	if cfg.IsDev() {
		return noCache(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// ── create-admin ───────────────────────────────────────────────────────

func createAdmin(cfg config.Config, args []string) error {
	fl := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	email := fl.String("email", "", "login email")
	name := fl.String("name", "", "display name")
	role := fl.String("role", "admin", "admin, editor or reviewer")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *email == "" {
		return errors.New("usage: web create-admin -email you@example.com -name \"Your Name\"")
	}
	pw := os.Getenv("SHOTHIK_PASSWORD")
	if pw == "" {
		var err error
		if pw, err = askPassword(); err != nil {
			return err
		}
	}
	return withDB(cfg, func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := db.Migrate(pool); err != nil {
			return err
		}
		u, err := auth.NewService(pool, false).CreateStaff(ctx, *email, *name, pw, *role)
		if err != nil {
			return err
		}
		fmt.Printf("✓ %s account ready: %s (id %d). Sign in at http://localhost%s/admin\n", u.Role, u.Email, u.ID, cfg.Addr)
		return nil
	})
}

func askPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		return strings.TrimSpace(line), err
	}
	fmt.Print("Password (10+ characters): ")
	a, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", err
	}
	fmt.Print("Repeat password: ")
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", err
	}
	if string(a) != string(b) {
		return "", errors.New("passwords don't match")
	}
	return string(a), nil
}

// ── export ─────────────────────────────────────────────────────────────

// exportFile writes all questions as an importable CSV (see ingest.Export).
func exportFile(cfg config.Config, args []string) error {
	fl := flag.NewFlagSet("export", flag.ContinueOnError)
	out := fl.String("o", "", "output file (default: standard output)")
	retired := fl.Bool("retired", false, "also export retired questions")
	if err := fl.Parse(args); err != nil {
		return err
	}
	return withDB(cfg, func(ctx context.Context, pool *pgxpool.Pool) error {
		w := io.Writer(os.Stdout)
		var f *os.File
		if *out != "" {
			var err error
			if f, err = os.Create(*out + ".part"); err != nil {
				return err
			}
			defer os.Remove(f.Name()) // no-op after the rename below
			w = f
		}
		n, err := ingest.Export(ctx, pool, w, *retired)
		if err != nil {
			return err
		}
		if f != nil {
			if err := f.Close(); err != nil {
				return err
			}
			if err := os.Rename(f.Name(), *out); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "✓ %d questions → %s\n", n, *out)
		}
		return nil
	})
}

// ── import ─────────────────────────────────────────────────────────────

// importWritten loads written-exam questions (content/WRITTEN_FORMAT.md).
// All or nothing: one row with a problem and nothing is saved.
func importWritten(cfg config.Config, args []string) error {
	fl := flag.NewFlagSet("import-written", flag.ContinueOnError)
	dry := fl.Bool("dry-run", false, "only validate; don't import")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 1 {
		return errors.New("usage: web import-written [-dry-run] path/to/written.csv")
	}
	raw, err := os.ReadFile(fl.Arg(0))
	if err != nil {
		return err
	}
	rows, err := written.Parse(raw)
	if err != nil {
		return err
	}
	return withDB(cfg, func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := db.Migrate(pool); err != nil {
			return err
		}
		res, err := (&written.Service{DB: pool}).Import(ctx, rows, *dry)
		if err != nil {
			return err
		}
		for _, r := range rows {
			for _, e := range r.Errors {
				fmt.Printf("  line %d  ERROR  %s\n", r.Line, e)
			}
			if r.Note != "" {
				fmt.Printf("  line %d  note   %s\n", r.Line, r.Note)
			}
		}
		verb := "imported"
		if *dry || res.Errors > 0 {
			verb = "would import"
		}
		fmt.Printf("%s: %d written questions → %s %d new, %d updated, %d errors\n", fl.Arg(0), len(rows), verb, res.New, res.Updated, res.Errors)
		if res.Errors > 0 {
			return errors.New("nothing was saved: fix the errors above")
		}
		return nil
	})
}

func importFile(cfg config.Config, args []string) error {
	fl := flag.NewFlagSet("import", flag.ContinueOnError)
	publish := fl.Bool("publish", true, "publish clean rows (rows with a note always go to review)")
	dry := fl.Bool("dry-run", false, "only validate; don't import")
	createTopics := fl.Bool("create-topics", false, "allow topics that are neither in the catalog nor in content/topics.csv")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 1 {
		return errors.New("usage: web import [-publish=false] [-create-topics] [-dry-run] path/to/questions.csv")
	}
	path := fl.Arg(0)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	format := ""
	if strings.EqualFold(filepath.Ext(path), ".json") {
		format = "json"
	}
	return withDB(cfg, func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := db.Migrate(pool); err != nil {
			return err
		}
		svc := &ingest.Service{DB: pool}
		id, err := svc.Preview(ctx, filepath.Base(path), format, raw, ingest.Options{Publish: *publish, CreateTopics: *createTopics}, 0)
		if err != nil {
			return err
		}
		im, err := svc.Get(ctx, id)
		if err != nil {
			return err
		}
		if !*dry {
			if im, err = svc.Commit(ctx, id, 0); err != nil {
				return err
			}
		} else {
			_ = svc.Discard(ctx, id)
		}
		for _, r := range im.Results {
			for _, e := range r.Errors {
				fmt.Printf("  line %d  ERROR  %s\n", r.Line, e)
			}
			for _, w := range r.Warnings {
				fmt.Printf("  line %d  note   %s\n", r.Line, w)
			}
		}
		c := im.Counts()
		verb := "imported"
		if *dry {
			verb = "would import"
		}
		fmt.Printf("%s: %d rows → %s %d new, %d linked (asked again), %d duplicates skipped, %d errors\n",
			path, len(im.Results), verb, c[ingest.StatusNew], c[ingest.StatusLinked], c[ingest.StatusDuplicate], c[ingest.StatusError])
		if !*dry {
			fmt.Printf("see it at http://localhost%s/admin/import/%d\n", cfg.Addr, id)
		}
		return nil
	})
}
