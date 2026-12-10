package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestClient wires a Client to talk to the given test server URL instead of
// the real F5 XC endpoint.
func newTestClient(serverURL, apiKey string) *Client {
	return &Client{
		tenant: "", // unused — URL is overridden in the test server
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		baseURL: serverURL,
	}
}

// TestFetchEvents_1hWindow checks that the 1h window computes a start_time
// approximately 1 hour before now.
func TestFetchEvents_1hWindow(t *testing.T) {
	before := time.Now().UTC()

	var capturedBody eventsRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(EventsResponse{RawEvents: []string{}})
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "test-key")
	_, err := client.FetchEvents(context.Background(), "test-ns", "my-lb", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	startTime, err := time.Parse(time.RFC3339, capturedBody.StartTime)
	if err != nil {
		t.Fatalf("parse start_time: %v", err)
	}

	want := before.Add(-1 * time.Hour)
	diff := startTime.Sub(want)
	if diff < -5*time.Second || diff > 5*time.Second {
		t.Errorf("start_time %v not within 5s of expected %v (diff %v)", startTime, want, diff)
	}
}

// TestFetchEvents_24hWindow checks that the 24h window computes a start_time
// approximately 24 hours before now.
func TestFetchEvents_24hWindow(t *testing.T) {
	before := time.Now().UTC()

	var capturedBody eventsRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(EventsResponse{RawEvents: []string{}})
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "test-key")
	_, err := client.FetchEvents(context.Background(), "test-ns", "", 24)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	startTime, err := time.Parse(time.RFC3339, capturedBody.StartTime)
	if err != nil {
		t.Fatalf("parse start_time: %v", err)
	}

	want := before.Add(-24 * time.Hour)
	diff := startTime.Sub(want)
	if diff < -5*time.Second || diff > 5*time.Second {
		t.Errorf("start_time %v not within 5s of expected %v (diff %v)", startTime, want, diff)
	}
}

// TestFetchEvents_AuthHeader verifies the APIToken header is sent.
func TestFetchEvents_AuthHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&eventsRequest{})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(EventsResponse{})
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "my-secret-key")
	client.FetchEvents(context.Background(), "ns", "", 1)

	if gotAuth != "APIToken my-secret-key" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "APIToken my-secret-key")
	}
}

// TestFetchEvents_Non200 checks that a non-200 response returns an error.
func TestFetchEvents_Non200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "bad-key")
	_, err := client.FetchEvents(context.Background(), "ns", "", 1)
	if err == nil {
		t.Fatal("expected error for non-200 response, got nil")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error %q does not mention status 401", err.Error())
	}
}

// TestFetchEvents_InvalidWindow checks that an out-of-range hours value returns an error.
func TestFetchEvents_InvalidWindow(t *testing.T) {
	client := &Client{httpClient: &http.Client{}}
	_, err := client.FetchEvents(context.Background(), "ns", "", 0)
	if err == nil {
		t.Fatal("expected error for hours=0, got nil")
	}
	_, err = client.FetchEvents(context.Background(), "ns", "", 25)
	if err == nil {
		t.Fatal("expected error for hours=25, got nil")
	}
}

// --- Tests for FetchAllNSEvents ---

// TestFetchAllNSEvents_SystemNamespace verifies the request uses "system" namespace
// and includes the limit and query in the body.
func TestFetchAllNSEvents_SystemNamespace(t *testing.T) {
	var capturedBody eventsRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(EventsResponse{RawEvents: []string{}})
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "test-key")
	query := `{waf_details.signatures.signature_id=~"200204138"}`
	_, err := client.FetchAllNSEvents(context.Background(), query, 500, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if capturedBody.Namespace != "system" {
		t.Errorf("namespace = %q, want %q", capturedBody.Namespace, "system")
	}
	if capturedBody.Query != query {
		t.Errorf("query = %q, want %q", capturedBody.Query, query)
	}
	if capturedBody.Limit != 500 {
		t.Errorf("limit = %d, want 500", capturedBody.Limit)
	}
}

// TestFetchAllNSEvents_TwoPassUnmarshal verifies the double-encoded events are parsed.
func TestFetchAllNSEvents_TwoPassUnmarshal(t *testing.T) {
	eventJSON := `{"src_ip":"10.0.0.1","sec_event_type":"waf_sec_event","vh_name":"ves-io-http-loadbalancer-app-a","namespace":"prod"}`
	raw, _ := json.Marshal(eventJSON) // double-encode: string inside JSON

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"events":[%s],"total_hits":"1","scroll_id":"","last_sort_values":null}`, string(raw))
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "test-key")
	events, err := client.FetchAllNSEvents(context.Background(), "", 100, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events[0].SrcIP != "10.0.0.1" {
		t.Errorf("src_ip = %q, want %q", events[0].SrcIP, "10.0.0.1")
	}
	if events[0].VhName != "ves-io-http-loadbalancer-app-a" {
		t.Errorf("vh_name = %q, want %q", events[0].VhName, "ves-io-http-loadbalancer-app-a")
	}
	if events[0].Namespace != "prod" {
		t.Errorf("namespace = %q, want %q", events[0].Namespace, "prod")
	}
}

// TestFetchAllNSEvents_InvalidWindow checks that invalid hours return an error.
func TestFetchAllNSEvents_InvalidWindow(t *testing.T) {
	client := &Client{httpClient: &http.Client{}}
	_, err := client.FetchAllNSEvents(context.Background(), "", 500, 0)
	if err == nil {
		t.Fatal("expected error for hours=0, got nil")
	}
	_, err = client.FetchAllNSEvents(context.Background(), "", 500, 25)
	if err == nil {
		t.Fatal("expected error for hours=25, got nil")
	}
}

// TestFetchAllNSEvents_AuthHeader verifies the APIToken header is sent.
func TestFetchAllNSEvents_AuthHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&eventsRequest{})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(EventsResponse{})
	}))
	defer srv.Close()

	client := newTestClient(srv.URL, "my-secret-key")
	client.FetchAllNSEvents(context.Background(), "", 100, 1)

	if gotAuth != "APIToken my-secret-key" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "APIToken my-secret-key")
	}
}
