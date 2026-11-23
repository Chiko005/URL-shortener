package main

import (
    "net/http"
    "net/http/httptest"
    "testing"
	"strings"
)

func TestHealthHandler(t *testing.T) {

    req := httptest.NewRequest(
        http.MethodGet,
        "/health",
        nil,
    )

    recorder := httptest.NewRecorder()

    healthHandler(recorder, req)

    response := recorder.Result()
    defer response.Body.Close()

    if response.StatusCode != http.StatusOK {
        t.Errorf(
            "Expected 200, got %d",
            response.StatusCode,
        )
    }
}

func TestShortenHandler(t *testing.T) {

    body := strings.NewReader(
        `{"url":"https://google.com"}`,
    )

    req := httptest.NewRequest(
        http.MethodPost,
        "/api/shorten",
        body,
    )

    req.Header.Set(
        "Content-Type",
        "application/json",
    )

    recorder := httptest.NewRecorder()

    shortenHandler(recorder, req)

    response := recorder.Result()
    defer response.Body.Close()

    if response.StatusCode != http.StatusCreated {
        t.Fatalf(
            "Expected 201, got %d",
            response.StatusCode,
        )
    }

    var result ShortenResponse

    err := json.NewDecoder(response.Body).Decode(&result)

    if err != nil {
        t.Fatal(err)
    }

    if result.Code == "" {
        t.Error("Expected generated code")
    }
}