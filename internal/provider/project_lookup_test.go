package provider_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
)

// withProjectLookup puts in front of a test's fake API the two reads a project
// reference resolves through: who the credential is, and a project by its
// organization and name. The fakes each know their projects by
// /api/v1/projects/{ref}, so the lookup is answered from that route; the
// credential belongs to one organization, which every project is in.
// With byName, a fake that answers that route with anything but a project is
// taken to model no project reads, and to know each project by the name it
// was given, which is then its id too.
func withProjectLookup(api http.Handler, byName bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/auth/me" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"type":"user","user":{"email":"tester@example.test"},"organization":{"id":"org-test","short_id":"tst"}}`))
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
		if r.Method == http.MethodGet && len(parts) == 4 && parts[0] == "orgs" && parts[2] == "projects" {
			inner := r.Clone(r.Context())
			inner.URL.Path = "/api/v1/projects/" + parts[3]
			inner.URL.RawPath = ""
			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, inner)
			if rec.Code == http.StatusOK || !byName {
				for k, v := range rec.Header() {
					w.Header()[k] = v
				}
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
			// A fake that models no project reads knows each project by the
			// name it was given, as its id.
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"id":%q,"name":%q,"organization_id":"org-test"}`, parts[3], parts[3])
			return
		}
		api.ServeHTTP(w, r)
	})
}

// newProjectServer is httptest.NewServer for a fake API, with withProjectLookup
// in front of it.
func newProjectServer(api http.Handler) *httptest.Server {
	return httptest.NewServer(withProjectLookup(api, false))
}

// newNamedProjectServer is newProjectServer for a fake that models no project
// reads: every project name it is asked about is a project, its id the name.
func newNamedProjectServer(api http.Handler) *httptest.Server {
	return httptest.NewServer(withProjectLookup(api, true))
}
