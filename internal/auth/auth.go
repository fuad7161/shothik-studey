package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	CookieName = "shothik_session"
	sessionTTL = 30 * 24 * time.Hour
)

var ErrBadLogin = errors.New("wrong email or password")

type User struct {
	ID        int64
	Email     string
	Phone     string
	Name      string
	Role      string
	Disabled  bool
	LastSeen  *time.Time
	CreatedAt time.Time
}

// IsStaff: anyone who may open the admin portal.
func (u *User) IsStaff() bool {
	return u != nil && (u.Role == "admin" || u.Role == "editor" || u.Role == "reviewer")
}
func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }
func (u *User) CanEdit() bool { return u != nil && (u.Role == "admin" || u.Role == "editor") }
func (u *User) Initials() string {
	f := strings.Fields(u.Name)
	switch {
	case len(f) >= 2:
		return strings.ToUpper(string([]rune(f[0])[:1]) + string([]rune(f[1])[:1]))
	case len(f) == 1:
		return strings.ToUpper(string([]rune(f[0])[:1]))
	case u.Email != "":
		return strings.ToUpper(u.Email[:1])
	}
	return "?"
}

var Roles = []string{"student", "editor", "reviewer", "admin"}

type Service struct {
	DB     *pgxpool.Pool
	Secure bool // set the Secure flag on cookies (prod, HTTPS)
	limit  *limiter
	signup *limiter
}

func NewService(pool *pgxpool.Pool, secure bool) *Service {
	return &Service{DB: pool, Secure: secure, limit: newLimiter(8, 15*time.Minute), signup: newLimiter(5, time.Hour)}
}

var ErrEmailTaken = errors.New("an account with this email already exists: log in instead")

// SignUp creates a student account with email + password and logs them in.
func (s *Service) SignUp(ctx context.Context, w http.ResponseWriter, r *http.Request, name, email, password string) (*User, error) {
	name = strings.Join(strings.Fields(name), " ")
	email = strings.ToLower(strings.TrimSpace(email))
	switch {
	case name == "":
		return nil, errors.New("enter your name")
	case len([]rune(name)) > 60:
		return nil, errors.New("name is too long")
	case !strings.Contains(email, "@") || !strings.Contains(email[strings.Index(email, "@"):], ".") || len(email) > 120:
		return nil, errors.New("enter a valid email")
	}
	if !s.signup.allow(clientIP(r)) {
		return nil, errors.New("too many sign-ups from this network, try again in an hour")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	u, err := scanUser(s.DB.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, role) VALUES ($1, $2, $3, 'student')
		ON CONFLICT (email) DO NOTHING
		RETURNING `+userCols, email, name, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEmailTaken
	}
	if err != nil {
		return nil, err
	}
	if err := s.startSession(ctx, w, r, u.ID); err != nil {
		return nil, err
	}
	return u, nil
}

const userCols = `id, coalesce(email,''), coalesce(phone,''), name, role, disabled, last_seen_at, created_at`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &u.Role, &u.Disabled, &u.LastSeen, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateStaff makes (or updates the password and role of) a staff account.
func (s *Service) CreateStaff(ctx context.Context, email, name, password, role string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") {
		return nil, errors.New("enter a valid email")
	}
	if role == "student" || !validRole(role) {
		return nil, errors.New("staff role must be editor, reviewer or admin")
	}
	if len(password) < 10 {
		return nil, errors.New("staff passwords must be at least 10 characters")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	return scanUser(s.DB.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, role) VALUES ($1, $2, $3, $4)
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name, password_hash = EXCLUDED.password_hash,
		    role = EXCLUDED.role, disabled = false
		RETURNING `+userCols, email, strings.TrimSpace(name), hash, role))
}

func validRole(r string) bool {
	for _, x := range Roles {
		if x == r {
			return true
		}
	}
	return false
}

// Login checks the password and creates a session. key identifies the client for rate limiting.
func (s *Service) Login(ctx context.Context, w http.ResponseWriter, r *http.Request, email, password string) (*User, error) {
	key := clientIP(r) + "|" + strings.ToLower(email)
	if !s.limit.allow(key) {
		return nil, errors.New("too many attempts, wait 15 minutes and try again")
	}
	var hash *string
	u, err := scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email = lower($1)`, strings.TrimSpace(email)))
	if err == nil {
		_ = s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, u.ID).Scan(&hash)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if u == nil || hash == nil || u.Disabled || !CheckPassword(*hash, password) {
		if u == nil || hash == nil {
			CheckPassword("pbkdf2-sha256$600000$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", password) // same timing
		}
		return nil, ErrBadLogin
	}
	s.limit.reset(key)
	if err := s.startSession(ctx, w, r, u.ID); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) startSession(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int64) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	exp := time.Now().Add(sessionTTL)
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, user_agent) VALUES ($1, $2, $3, $4)`,
		sum[:], userID, exp, ua); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", Expires: exp,
		HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode})
	return nil
}

// Logout deletes the current session.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		sum := sha256.Sum256([]byte(c.Value))
		_, _ = s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, sum[:])
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode})
}

type ctxKey struct{}

// FromContext returns the logged-in user, or nil.
func FromContext(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// Middleware loads the user from the session cookie (if any) into the request context.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sum := sha256.Sum256([]byte(c.Value))
		u, err := scanUser(s.DB.QueryRow(r.Context(), `
			UPDATE users u SET last_seen_at = now()
			FROM sessions s
			WHERE s.token_hash = $1 AND s.expires_at > now() AND s.user_id = u.id AND NOT u.disabled
			RETURNING u.id, coalesce(u.email,''), coalesce(u.phone,''), u.name, u.role, u.disabled, u.last_seen_at, u.created_at`, sum[:]))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// PurgeExpired removes old sessions. Call it now and then.
func (s *Service) PurgeExpired(ctx context.Context) {
	_, _ = s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
}

func clientIP(r *http.Request) string {
	// Behind Caddy, trust the first X-Forwarded-For hop.
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}

// limiter: at most n failures per key per window. In memory; fine for one server.
type limiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(n int, window time.Duration) *limiter {
	return &limiter{n: n, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.n {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}

// FirstName is the first word of the name, or the email.
func (u *User) FirstName() string {
	if f := strings.Fields(u.Name); len(f) > 0 {
		return f[0]
	}
	return u.Email
}

// SetPassword replaces a user's password and ends all their sessions.
func (s *Service) SetPassword(ctx context.Context, userID int64, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("user not found")
	}
	_, err = s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}
