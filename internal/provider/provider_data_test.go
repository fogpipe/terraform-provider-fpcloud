package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fogpipe/cloud-cli/pkg/client"
)

// A project name is looked up in one organization: the one it names, else the
// provider's org, else the credential's own. Two orgs each hold a project
// called shop; the credential belongs to bbb.
func TestAProjectNameIsLookedUpInOneOrganization(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
		switch {
		case r.URL.Path == "/api/v1/auth/me":
			_, _ = w.Write([]byte(`{"type":"serviceAccount","organization":{"id":"bbb","short_id":"bbb"}}`))
		case len(parts) == 4 && parts[0] == "orgs" && parts[3] == "shop":
			_, _ = w.Write([]byte(`{"id":"shop-in-` + parts[1] + `","name":"shop"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"project not found","code":"NOT_FOUND"}`))
		}
	}))
	t.Cleanup(srv.Close)

	const id = "2a11900f-4773-47ce-8b6e-7182e628fdbf"
	cases := []struct{ org, ref, want, err string }{
		{ref: "aaa/shop", want: "shop-in-aaa"},
		{org: "aaa", ref: "shop", want: "shop-in-aaa"},
		{org: "aaa", ref: "bbb/shop", want: "shop-in-bbb"},
		{ref: "shop", want: "shop-in-bbb"},
		{ref: id, want: id},
		{ref: "/shop", err: "<org>/<project>"},
		{org: "aaa", ref: "nope", err: "not found"},
	}
	for _, c := range cases {
		d := &providerData{Client: client.New(srv.URL, "fp-test"), org: c.org}
		got, err := d.projectID(context.Background(), c.ref)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("org %q ref %q: err %v, want one saying %q", c.org, c.ref, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("org %q ref %q = %q, %v; want %q", c.org, c.ref, got, err, c.want)
		}
	}
}
