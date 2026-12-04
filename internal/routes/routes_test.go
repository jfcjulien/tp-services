package routes

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tp-services/internal/config"
	"tp-services/internal/controllers"
	"tp-services/internal/docker"
	"tp-services/internal/store"
)

const testKey = "cle-de-test"

// setup branche un vrai store SQLite (fichier temporaire) et un faux démon Docker.
func setup(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"Id":"cid-1"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"),
			r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(daemon.Close)

	cfg := config.Config{APIKey: testKey, CORSOrigin: "http://localhost:3000"}
	h := &controllers.Services{Store: st, Docker: docker.New(daemon.URL)}
	return New(cfg, h)
}

func do(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.RemoteAddr = "127.0.0.1:50000"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func withKey() map[string]string {
	return map[string]string{"X-API-Key": testKey, "Content-Type": "application/json"}
}

func bodyOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("statut : attendu %d, obtenu %d, corps=%s", want, rec.Code, rec.Body.String())
	}
}

func TestHealthIsPublic(t *testing.T) {
	h := setup(t)
	expectStatus(t, do(t, h, "GET", "/health", "", nil), http.StatusOK)
}

func TestProtectedRoutesRequireKey(t *testing.T) {
	h := setup(t)
	expectStatus(t, do(t, h, "GET", "/services", "", nil), http.StatusUnauthorized)
	expectStatus(t, do(t, h, "GET", "/services", "", map[string]string{"X-API-Key": "mauvaise"}), http.StatusUnauthorized)
}

func TestCRUDLifecycle(t *testing.T) {
	h := setup(t)

	// Création : 201 et identifiant renvoyé.
	rec := do(t, h, "POST", "/services", `{"name":"web","image":"nginx:alpine","port":8080}`, withKey())
	expectStatus(t, rec, http.StatusCreated)
	var created struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == 0 || created.Status != "created" {
		t.Fatalf("création : %s (%v)", rec.Body.String(), err)
	}
	base := "/services/" + strconv.FormatInt(created.ID, 10)

	expectStatus(t, do(t, h, "GET", "/services", "", withKey()), http.StatusOK)
	expectStatus(t, do(t, h, "GET", base, "", withKey()), http.StatusOK)
	expectStatus(t, do(t, h, "PUT", base, `{"name":"web2","image":"nginx:1.27","port":9090}`, withKey()), http.StatusOK)

	// Démarrage, puis second démarrage refusé par le contrôleur (409).
	expectStatus(t, do(t, h, "POST", base+"/start", "", withKey()), http.StatusOK)
	expectStatus(t, do(t, h, "POST", base+"/start", "", withKey()), http.StatusConflict)
	expectStatus(t, do(t, h, "POST", base+"/stop", "", withKey()), http.StatusOK)

	// Suppression : 204, puis 404.
	expectStatus(t, do(t, h, "DELETE", base, "", withKey()), http.StatusNoContent)
	expectStatus(t, do(t, h, "GET", base, "", withKey()), http.StatusNotFound)
}

func TestValidationAndErrors(t *testing.T) {
	h := setup(t)
	expectStatus(t, do(t, h, "POST", "/services", `{"name":"web","image":"nginx","port":8080,"extra":1}`, withKey()), http.StatusBadRequest)
	expectStatus(t, do(t, h, "POST", "/services", `{"name":"mauvais nom!","image":"nginx","port":8080}`, withKey()), http.StatusBadRequest)
	expectStatus(t, do(t, h, "POST", "/services", `{"name":"web","image":"nginx","port":70000}`, withKey()), http.StatusBadRequest)
	expectStatus(t, do(t, h, "POST", "/services", `pas du json`, withKey()), http.StatusBadRequest)
	expectStatus(t, do(t, h, "GET", "/services/abc", "", withKey()), http.StatusBadRequest)
	expectStatus(t, do(t, h, "GET", "/services/999", "", withKey()), http.StatusNotFound)
}

func TestConflictOnDuplicateName(t *testing.T) {
	h := setup(t)
	body := `{"name":"dup","image":"alpine","port":80}`
	expectStatus(t, do(t, h, "POST", "/services", body, withKey()), http.StatusCreated)
	expectStatus(t, do(t, h, "POST", "/services", body, withKey()), http.StatusConflict)
}

func TestMethodNotAllowedAndUnknownRoute(t *testing.T) {
	h := setup(t)
	expectStatus(t, do(t, h, "PATCH", "/services", "", withKey()), http.StatusMethodNotAllowed)
	expectStatus(t, do(t, h, "GET", "/n-existe-pas", "", nil), http.StatusNotFound)
}

func TestCORSPreflightAndHeaders(t *testing.T) {
	h := setup(t)
	pre := do(t, h, "OPTIONS", "/services", "", map[string]string{
		"Origin":                        "http://localhost:3000",
		"Access-Control-Request-Method": "DELETE",
	})
	expectStatus(t, pre, http.StatusNoContent)
	if got := pre.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("ACAO : %q", got)
	}

	other := do(t, h, "GET", "/health", "", map[string]string{"Origin": "http://evil.example"})
	if got := other.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("origine non autorisée reçue : %q", got)
	}
}

func TestResponseTimeHeader(t *testing.T) {
	h := setup(t)
	rec := do(t, h, "GET", "/health", "", nil)
	if rec.Header().Get("X-Response-Time") == "" {
		t.Fatal("en-tête X-Response-Time absent")
	}
}
