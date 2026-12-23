package repo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/v56/github"
)

func TestHasBranch(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		want    bool
		wantErr bool
	}{
		{name: "branch exists", status: http.StatusOK, want: true},
		{name: "branch missing", status: http.StatusNotFound, want: false},
		{name: "api failure", status: http.StatusInternalServerError, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/org/svc/branches/dev" {
					t.Errorf("path = %s", r.URL.Path)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"name":"dev"}`))
			}))
			defer srv.Close()

			client := github.NewClient(srv.Client())
			client.BaseURL, _ = url.Parse(srv.URL + "/")
			c := &githubClient{client: client}

			got, err := c.HasBranch(context.Background(), "org", "svc", "dev")
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("HasBranch = %v, want %v", got, tt.want)
			}
		})
	}
}
