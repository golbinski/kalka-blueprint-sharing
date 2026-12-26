package ghcli

import "testing"

func TestSplitResponse(t *testing.T) {
	st, body, ok := splitResponse([]byte("HTTP/2.0 404 Not Found\nX-A: b\r\n\r\n{\"message\":\"Not Found\"}"))
	if !ok || st != 404 || string(body) != `{"message":"Not Found"}` {
		t.Fatalf("%d %q %v", st, body, ok)
	}
	if _, _, ok := splitResponse([]byte("gh: not logged in")); ok {
		t.Fatal("garbage parsed")
	}
}
