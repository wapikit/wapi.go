package manager

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/wapikit/wapi.go/internal/request_client"
	"github.com/wapikit/wapi.go/pkg/events"
)

func newUsernameTestManager(requester *request_client.RequestClient) *PhoneNumberManager {
	return NewPhoneNumberManager(&PhoneNumberManagerConfig{BusinessAccountId: "waba", ApiAccessToken: "t", Requester: requester})
}

func TestGetUsername(t *testing.T) {
	cases := []struct {
		name     string
		response string
		username string
		status   string
	}{
		{"approved", `{"username":"example_store","status":"approved"}`, "example_store", "approved"},
		{"reserved", `{"username":"example_store","status":"reserved"}`, "example_store", "reserved"},
		{"unknown status", `{"username":"example_store","status":"something_else"}`, "example_store", "something_else"},
		{"no username", `{}`, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requester, seen := newGraphStub(t, tc.response)
			res, err := newUsernameTestManager(requester).GetUsername("pn-1")
			if err != nil {
				t.Fatalf("GetUsername: %v", err)
			}
			if seen.method != http.MethodGet || seen.path != "/v20.0/pn-1/username" {
				t.Fatalf("sent %s %s", seen.method, seen.path)
			}
			if res.Username != tc.username || res.Status != tc.status {
				t.Fatalf("res = %+v", res)
			}
		})
	}
}

func TestSetUsername(t *testing.T) {
	cases := []struct {
		name     string
		opts     []UsernameOption
		response string
		body     string
		status   string
	}{
		{"default", nil, `{"status":"approved"}`, `{"username":"example_store"}`, "approved"},
		{"force transfer", []UsernameOption{WithForceTransfer()}, `{"status":"reserved"}`, `{"transfer_action":"force_transfer","username":"example_store"}`, "reserved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requester, seen := newGraphStub(t, tc.response)
			res, err := newUsernameTestManager(requester).SetUsername("pn-1", "example_store", tc.opts...)
			if err != nil {
				t.Fatalf("SetUsername: %v", err)
			}
			if seen.method != http.MethodPost || seen.path != "/v20.0/pn-1/username" {
				t.Fatalf("sent %s %s", seen.method, seen.path)
			}
			if seen.body != tc.body {
				t.Fatalf("body = %s, want %s", seen.body, tc.body)
			}
			if res.Status != tc.status {
				t.Fatalf("res = %+v", res)
			}
		})
	}
}

func TestDeleteUsername(t *testing.T) {
	requester, seen := newGraphStub(t, `{"success":true}`)
	res, err := newUsernameTestManager(requester).DeleteUsername("pn-1")
	if err != nil {
		t.Fatalf("DeleteUsername: %v", err)
	}
	if seen.method != http.MethodDelete || seen.path != "/v20.0/pn-1/username" {
		t.Fatalf("sent %s %s", seen.method, seen.path)
	}
	if !res.Success {
		t.Fatalf("res = %+v", res)
	}
}

func TestGetUsernameSuggestions(t *testing.T) {
	requester, seen := newGraphStub(t, `{"data":[{"username_suggestions":["example_store","example.store"]},{"username_suggestions":["examplestore"]}]}`)
	got, err := newUsernameTestManager(requester).GetUsernameSuggestions("pn-1")
	if err != nil {
		t.Fatalf("GetUsernameSuggestions: %v", err)
	}
	if seen.method != http.MethodGet || seen.path != "/v20.0/pn-1/username_suggestions" {
		t.Fatalf("sent %s %s", seen.method, seen.path)
	}
	want := []string{"example_store", "example.store", "examplestore"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
}

func TestUsernameCallsReturnGraphAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"Invalid parameter","type":"OAuthException","code":100}}`)
	}))
	t.Cleanup(srv.Close)
	pm := newUsernameTestManager(request_client.NewRequestClientWithOptions("t", request_client.Options{BaseURL: srv.URL}))

	_, setErr := pm.SetUsername("pn-1", "example_store")
	_, suggestErr := pm.GetUsernameSuggestions("pn-1")
	for _, err := range []error{setErr, suggestErr} {
		var apiErr *request_client.GraphAPIError
		if !errors.As(err, &apiErr) || apiErr.Code != 100 {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestBusinessUsernameUpdateWebhook(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  events.BusinessUsernameUpdateEvent
	}{
		{
			"approved",
			`{"display_phone_number":"15550000000","username":"example_store","status":"approved"}`,
			events.BusinessUsernameUpdateEvent{DisplayPhoneNumber: "15550000000", Username: "example_store", Status: "approved"},
		},
		{
			"reserved",
			`{"display_phone_number":"15550000000","username":"example_store","status":"reserved"}`,
			events.BusinessUsernameUpdateEvent{DisplayPhoneNumber: "15550000000", Username: "example_store", Status: "reserved"},
		},
		{
			"deleted",
			`{"display_phone_number":"15550000000","status":"deleted"}`,
			events.BusinessUsernameUpdateEvent{DisplayPhoneNumber: "15550000000", Status: "deleted"},
		},
		{
			"revoked",
			`{"display_phone_number":"15550000000","status":"deleted","context":"revoked"}`,
			events.BusinessUsernameUpdateEvent{DisplayPhoneNumber: "15550000000", Status: "deleted", Context: "revoked"},
		},
		{
			"metadata shape",
			`{"metadata":{"display_phone_number":"15550000000","phone_number_id":"pn-1"},"username":"example_store","previous_username":"example","event":"updated"}`,
			events.BusinessUsernameUpdateEvent{PhoneNumberId: "pn-1", Username: "example_store", PreviousUsername: "example", Event: "updated"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wh := newTestWebhook(t, "")
			got := captureEvents(t, wh, events.BusinessUsernameUpdateEventType)
			postAndExpect200(t, wh, businessPayload("business_username_updates", tc.value))
			waitFor(t, "username event", func() bool { return len(got(events.BusinessUsernameUpdateEventType)) == 1 })

			event := *got(events.BusinessUsernameUpdateEventType)[0].(*events.BusinessUsernameUpdateEvent)
			if event.BusinessAccountId != "waba-1" {
				t.Fatalf("business account id = %q", event.BusinessAccountId)
			}
			event.BaseBusinessAccountEvent = events.BaseBusinessAccountEvent{}
			if event != tc.want {
				t.Fatalf("event = %+v, want %+v", event, tc.want)
			}
		})
	}
}
