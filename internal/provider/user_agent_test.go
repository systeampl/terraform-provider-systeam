package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	syschecks "github.com/systeampl/syschecks-go"
)

func TestSDKClientSendsProviderUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	client, err := newSDKClient(srv.URL, "pat_test", "pulumi-systeam/1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = client.ContactMethods.ListContactMethods(context.Background())

	want := "pulumi-systeam/1.2.3 syschecks-go/" + syschecks.Version
	if got != want {
		t.Fatalf("User-Agent = %q, want %q", got, want)
	}
}

func TestNewWithUserAgentDefaultsWhenEmpty(t *testing.T) {
	p := NewWithUserAgent("").(*systeamProvider)
	if !strings.HasPrefix(p.userAgent, "terraform-provider-systeam/") {
		t.Fatalf("userAgent = %q", p.userAgent)
	}
}
