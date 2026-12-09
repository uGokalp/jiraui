package jira

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestReadsRetryABusySiteButWritesDoNot(t *testing.T) {
	var gets, puts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &gets
		if r.Method != http.MethodGet {
			n = &puts
		}
		if n.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"me"}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL, "bearer", "", "t", "")
	if err != nil {
		t.Fatal(err)
	}
	if u, _, _, err := c.Myself(context.Background(), ""); err != nil || u.Name != "me" || gets.Load() != 2 {
		t.Fatalf("read: %v %v after %d tries", u, err, gets.Load())
	}
	if err := c.Assign(context.Background(), "X-1", nil); err == nil || puts.Load() != 1 {
		t.Fatalf("write: %v after %d tries", err, puts.Load())
	}
}
