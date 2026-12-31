package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckRelease(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
		ok         bool
	}{
		{200, `{"tag_name":"v1.10.0"}`, "v1.10.0", true},
		{200, `{"tag_name":"v1.9.0"}`, "", true},
		{200, `{"tag_name":"v1.8.9"}`, "", true},
		{200, `{"tag_name":"v2.0.0-beta"}`, "", false},
		{200, `{"tag_name":"v2.0.0","prerelease":true}`, "", false},
		{200, `{"tag_name":"v2.0.0","draft":true}`, "", false},
		{200, `{"tag_name":"invalid"}`, "", false},
		{200, `{`, "", false},
		{403, `{"tag_name":"v2.0.0"}`, "", false},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		}))
		tag, ok := checkRelease(t.Context(), s.URL, "v1.9.0")
		s.Close()
		if tag != tc.want || ok != tc.ok {
			t.Errorf("%d %s: got %q, %t", tc.status, tc.body, tag, ok)
		}
	}
}
