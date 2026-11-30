package judge0

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name           string
		status         int
		succeeded      bool
		wantError      bool
		runtimeFailure bool
	}{
		{"accepted", 3, true, false, false},
		{"timeout", 5, false, false, false},
		{"compile error", 6, false, false, false},
		{"runtime crash", 11, false, false, true},
		{"provider error", 13, false, true, false},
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
					fmt.Fprintf(w, "{\"status\":{\"id\":%d},\"stdout\":\"b3V0cHV0Cg==\",\"compile_output\":\"c3ludGF4IGVycm9y\"}", tc.status)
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
			result, err := client.RunGradingCase(t.Context(), "python", "print()", "input")
			output, succeeded := result.Output, result.Succeeded
			wantRuntimeStatus := 0
			if tc.runtimeFailure {
				wantRuntimeStatus = tc.status
			}
			if result.RuntimeErrorStatus != wantRuntimeStatus {
				t.Fatalf("runtime status = %d, want %d", result.RuntimeErrorStatus, wantRuntimeStatus)
			}
			if tc.status == 6 && output != "output\nsyntax error" {
				t.Fatalf("compile diagnostics lost: %q", output)
			}
			if succeeded != tc.succeeded || (err != nil) != tc.wantError || (succeeded && output != "output\n") {
				t.Fatalf("Run = %q, %v, %v", output, succeeded, err)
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
			out, success, err := client.Run(t.Context(), tc.language, tc.source, tc.input)
			if strings.Contains(tc.source, "candidate error") && !strings.Contains(out, "candidate error") {
				t.Fatalf("runtime diagnostic missing: %q", out)
			}
			if err != nil || success != tc.success || (success && out != tc.want) {
				t.Fatalf("output=%q success=%v error=%v", out, success, err)
			}
		})
	}
}
