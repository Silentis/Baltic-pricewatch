package engine

import (
	"net/http"
	"testing"
)

func TestNewClientUsesHTTP11Transport(t *testing.T) {
	client := NewClient(0, "BalticPriceWatch/test", 1024)
	transport, ok := client.HTTP.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", client.HTTP.Transport)
	}
	if transport.TLSNextProto == nil {
		t.Fatal("TLSNextProto must be non-nil to disable automatic HTTP/2")
	}
	if transport.ForceAttemptHTTP2 {
		t.Fatal("ForceAttemptHTTP2 must be false")
	}
}
