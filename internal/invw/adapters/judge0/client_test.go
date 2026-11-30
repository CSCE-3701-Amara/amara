package judge0

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		wallTime  string
		wantMs    *int64
		succeeded bool
		wantError bool
	}{
		{"accepted", 3, `"0.0246"`, new(int64(25)), true, false},
		{"zero", 3, `"0.000"`, new(int64(0)), true, false},
		{"time limit", 5, `2.05`, new(int64(2050)), false, false},
		{"compile error", 6, `null`, nil, false, false},
		{"runtime crash", 11, `"0.5"`, new(int64(500)), false, false},
		{"missing timing", 3, "", nil, true, false},
		{"malformed timing", 3, `"unknown"`, nil, true, false},
		{"negative timing", 3, `"-1"`, nil, true, false},
		{"provider error", 13, `"0.123"`, nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Auth-Token") != "test-token" || r.URL.Query().Get("base64_encoded") != "true" {
					t.Error("missing authentication or encoding option")
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/submissions":
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if body["source_code"] != "cHJpbnQoKQ==" || body["stdin"] != "aW5wdXQ=" ||
						body["language_id"] != float64(71) || body["enable_network"] != false ||
						body["expected_output"] != nil || r.URL.Query().Get("wait") != "false" {
						t.Errorf("unexpected submission: %v", body)
					}
					fmt.Fprint(w, "{\"token\":\"run-1\"}")
				case r.Method == http.MethodGet && r.URL.Path == "/submissions/run-1":
					if !slices.Contains(strings.Split(r.URL.Query().Get("fields"), ","), "wall_time") {
						t.Error("poll did not request wall_time")
					}
					result := map[string]any{"status": map[string]int{"id": tc.status}, "stdout": "b3V0cHV0Cg==", "compile_output": "c3ludGF4IGVycm9y", "memory": 12}
					if tc.wallTime != "" {
						result["wall_time"] = json.RawMessage(tc.wallTime)
					}
					_ = json.NewEncoder(w).Encode(result)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			client, err := New(server.URL, "test-token", nil, false)
			if err != nil {
				t.Fatal(err)
			}
			client.http.Transport = server.Client().Transport
			run, err := client.RunGradingCase(t.Context(), "python", "print()", "input")
			if tc.status == 6 && run.Output != "output\nsyntax error" {
				t.Fatalf("compile diagnostics lost: %q", run.Output)
			}
			if run.Succeeded != tc.succeeded || (err != nil) != tc.wantError || (run.Succeeded && run.Output != "output\n") {
				t.Fatalf("Run = %+v, %v", run, err)
			}
			if !tc.wantError && (run.PeakMemoryBytes == nil || *run.PeakMemoryBytes != 12*1024) {
				t.Fatalf("peak memory = %v, want %d bytes", run.PeakMemoryBytes, 12*1024)
			}
			if (run.RuntimeErrorStatus != 0) != (tc.status == 11) || run.TimedOut != (tc.status == 5) {
				t.Fatalf("unexpected failure metadata: %+v", run)
			}
			if (run.RuntimeMs == nil) != (tc.wantMs == nil) || (tc.wantMs != nil && *run.RuntimeMs != *tc.wantMs) {
				t.Errorf("runtimeMs = %v, want %v", run.RuntimeMs, tc.wantMs)
			}
		})
	}
}

func TestNewPlaintextPolicy(t *testing.T) {
	for _, tc := range []struct {
		url, token                string
		allowLocalHTTP, wantError bool
	}{
		{"http://127.0.0.1", "secret", true, true},
		{"http://127.0.0.1", "", false, true},
		{"http://192.0.2.1", "", true, true},
		{"http://127.0.0.1", "", true, false},
		{"https://judge.example", "secret", false, false},
	} {
		if _, err := New(tc.url, tc.token, nil, tc.allowLocalHTTP); (err != nil) != tc.wantError {
			t.Errorf("New(%q, allowLocalHTTP=%v, credentialed=%v) = %v", tc.url, tc.allowLocalHTTP, tc.token != "", err)
		}
	}
}

func TestDockerDevelopmentSandbox(t *testing.T) {
	base := os.Getenv("AMARA_SANDBOX_URL")
	if base == "" {
		t.Skip("set AMARA_SANDBOX_URL to exercise the real Docker development sandbox")
	}
	client, err := New(base, "", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		language, source, input, want string
		success                       bool
	}{
		{"python", "print(input())", "hello", "hello\n", true},
		{"javascript", "console.log('hello')", "", "hello\n", true},
		{"typescript", "const x: number = 42; console.log(x)", "", "42\n", true},
		{"python", "raise RuntimeError('candidate error')", "", "", false},
		{"python", "while True: pass", "", "", false},
		{"python", "import socket\ntry: socket.create_connection(('1.1.1.1',80),timeout=1); print('network enabled')\nexcept OSError: print('network blocked')", "", "network blocked\n", true},
	} {
		t.Run(tc.language+tc.source, func(t *testing.T) {
			run, err := client.RunGradingCase(t.Context(), tc.language, tc.source, tc.input)
			if strings.Contains(tc.source, "candidate error") && !strings.Contains(run.Output, "candidate error") {
				t.Fatalf("runtime diagnostic missing: %q", run.Output)
			}
			if err != nil || run.Succeeded != tc.success || (run.Succeeded && run.Output != tc.want) || run.RuntimeMs == nil {
				t.Fatalf("run=%+v error=%v", run, err)
			}
		})
	}
}
