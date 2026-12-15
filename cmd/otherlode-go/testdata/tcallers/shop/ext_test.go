package shop_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/tcallers/shop"
	"example.com/tcallers/shopx"
)

func TestExternal(t *testing.T) {
	if shop.New().CalledByExternal() != 2 || shop.CallExport() != 5 || shop.Alias() != 10 || shopx.Other() != 1 {
		t.Fatal("external")
	}
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(shop.New())
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal(resp.Status)
	}
}
