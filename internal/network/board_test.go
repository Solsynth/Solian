package network

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientAccountBoard(t *testing.T) {
	var putBody string
	var method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/accounts/me/board" && r.Method == http.MethodGet:
			w.Write([]byte(`[{"id":"b1","order":0,"kind":0,"widget_key":"activity","is_enabled":true,"payload":{}}]`))
		case r.URL.Path == "/stargate/accounts/me/board" && r.Method == http.MethodPut:
			raw, _ := io.ReadAll(r.Body)
			putBody = string(raw)
			method = r.Method
			w.Write([]byte(`[]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	items, err := c.GetMyAccountBoard(ctx)
	if err != nil || len(items) != 1 || items[0].WidgetKey != "activity" || !items[0].IsEnabled {
		t.Fatalf("GetMyAccountBoard = %+v, %v", items, err)
	}
	err = c.UpdateMyAccountBoard(ctx, []AccountBoardItem{
		{ID: "b1", Kind: 0, WidgetKey: "activity", IsEnabled: true, Payload: map[string]any{}},
		{Kind: 0, WidgetKey: "text", IsEnabled: true, Payload: map[string]any{"content": "hi"}},
	})
	if err != nil || method != http.MethodPut {
		t.Fatalf("UpdateMyAccountBoard = %v, method %q", err, method)
	}
	if !strings.Contains(putBody, `"id":"b1"`) || strings.Contains(putBody, `"id":""`) ||
		!strings.Contains(putBody, `"widget_key":"text"`) || !strings.Contains(putBody, `"content":"hi"`) ||
		!strings.Contains(putBody, `"order":1`) {
		t.Fatalf("board PUT body = %s", putBody)
	}
}
