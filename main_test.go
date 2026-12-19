package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWrapLine(t *testing.T) {
	t.Run("short line unchanged", func(t *testing.T) {
		got := wrapLine("hello", 10)
		if len(got) != 1 || got[0] != "hello" {
			t.Fatalf("got %q, want [\"hello\"]", got)
		}
	})

	t.Run("multibyte Japanese stays valid UTF-8", func(t *testing.T) {
		input := "札幌近郊の運行情報を表示するテスト文字列です"
		got := wrapLine(input, 10)
		if len(got) < 2 {
			t.Fatalf("expected wrapped lines, got %q", got)
		}
		for i, line := range got {
			if !utf8.ValidString(line) {
				t.Errorf("line %d is invalid UTF-8: %q", i, line)
			}
		}
		if strings.Join(got, "") != input {
			t.Errorf("joined lines mismatch: got %q, want %q", strings.Join(got, ""), input)
		}
	})

	t.Run("preserves ANSI escape sequences", func(t *testing.T) {
		input := "\x1b[31mあいうえおかきくけこ\x1b[0m"
		got := wrapLine(input, 8)
		if len(got) < 2 {
			t.Fatalf("expected wrapped lines, got %q", got)
		}
		if !strings.Contains(got[0], "\x1b[31m") {
			t.Errorf("expected ANSI prefix preserved in first line: %q", got[0])
		}
		if strings.Join(got, "") != input {
			t.Errorf("joined lines mismatch: got %q, want %q", strings.Join(got, ""), input)
		}
	})

	t.Run("non-positive maxWidth returns original", func(t *testing.T) {
		got := wrapLine("テスト", 0)
		if len(got) != 1 || got[0] != "テスト" {
			t.Fatalf("got %q, want [\"テスト\"]", got)
		}
	})
}

func TestFetchLine(t *testing.T) {
	origURL := baseURL
	origClient := httpClient
	t.Cleanup(func() {
		baseURL = origURL
		httpClient = origClient
	})

	t.Run("success with UTF-8 BOM", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("\xef\xbb\xbf" + `{"time":"2026/12/19 10:50","today":{"dateText":"12月19日","gaikyo":[{"time":"10:50","title":"概況","honbun":"平常運転"}],"unkyuTrains":[],"chienTrains":[]}}`))
		}))
		defer srv.Close()

		baseURL = srv.URL + "/senku_%02d.json"
		httpClient = srv.Client()

		got := fetchLine(Line{ID: 1, Name: "特急列車", Loading: true})
		if got.Loading {
			t.Error("expected Loading to be false")
		}
		if got.Err != nil {
			t.Fatalf("unexpected error: %v", got.Err)
		}
		if got.Response == nil || got.Response.Time != "2026/12/19 10:50" {
			t.Fatalf("unexpected response: %+v", got.Response)
		}
	})

	t.Run("HTTP error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		baseURL = srv.URL + "/senku_%02d.json"
		httpClient = srv.Client()

		got := fetchLine(Line{ID: 2, Name: "エアポート", Loading: true})
		if got.Err == nil {
			t.Fatal("expected error for HTTP 500, got nil")
		}
		if !strings.Contains(got.Err.Error(), "500") {
			t.Errorf("expected HTTP 500 in error, got %v", got.Err)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("{invalid"))
		}))
		defer srv.Close()

		baseURL = srv.URL + "/senku_%02d.json"
		httpClient = srv.Client()

		got := fetchLine(Line{ID: 3, Name: "函館・千歳線", Loading: true})
		if got.Err == nil {
			t.Fatal("expected error for invalid JSON, got nil")
		}
	})
}

func TestModelView(t *testing.T) {
	t.Run("loading state", func(t *testing.T) {
		m := &model{
			width:  100,
			height: 30,
			lines:  []Line{{ID: 1, Name: "特急列車", Loading: true}},
		}
		content := m.View().Content
		if !strings.Contains(content, "取得中...") {
			t.Errorf("expected loading text in view:\n%s", content)
		}
	})

	t.Run("error state", func(t *testing.T) {
		m := &model{
			width:  100,
			height: 30,
			lines:  []Line{{ID: 1, Name: "特急列車", Err: errors.New("timeout")}},
		}
		content := m.View().Content
		if !strings.Contains(content, "取得失敗") || !strings.Contains(content, "timeout") {
			t.Errorf("expected error text in view:\n%s", content)
		}
	})

	t.Run("normal response displays last updated time", func(t *testing.T) {
		m := &model{
			width:  100,
			height: 30,
			lines: []Line{{
				ID:   1,
				Name: "特急列車",
				Response: &Response{
					Time: "10:50",
					Today: Day{
						Gaikyo: []Gaikyo{{Honbun: "概況テスト"}},
					},
				},
			}},
		}
		content := m.View().Content
		if !strings.Contains(content, "最終更新: 10:50") {
			t.Errorf("expected last updated time in view:\n%s", content)
		}
		if !strings.Contains(content, "平常運転") {
			t.Errorf("expected normal status in view:\n%s", content)
		}
	})

	t.Run("suspend and delay status", func(t *testing.T) {
		m := &model{
			width:  100,
			height: 30,
			lines: []Line{{
				ID:   1,
				Name: "特急列車",
				Response: &Response{
					Today: Day{
						UnkyuTrains: []Train{{Name: "北斗1号"}},
						ChienTrains: []Train{{Name: "カムイ2号"}},
					},
				},
			}},
		}
		content := m.View().Content
		if !strings.Contains(content, "運休/遅延") {
			t.Errorf("expected combined status in view:\n%s", content)
		}
	})
}
