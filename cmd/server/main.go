package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
    mathrand "math/rand"
	"url-shortener/internals/cache"
	"url-shortener/internals/database"
	"url-shortener/internals/repository"
    "url-shortener/internals/metrics"
    "golang.org/x/sync/singleflight"
)

type App struct {
    urlRepo *repository.URLRepository
    cache *cache.RedisCache
    metrics metrics.CacheMetrics
    urlFlights singleflight.Group
}

type ShortenRequest struct {
	URL string `json:"url"`
}
type ShortenResponse struct {
	Code string `json:"code"`
	ShortURL string `json:"short_url"`
}
type ErrorResponse struct {
    Error   string `json:"error"`
    Message string `json:"message"`
}
type UpdateURLRequest struct {
    URL string `json:"url"`
}

type URLLookupResult struct {
    OriginalURL string
    NotFound    bool
}
func generateCode()(string, error){
	bytes := make([]byte,4)
	_, err := rand.Read(bytes)
	if err != nil{
		return "",err
	}
	return hex.EncodeToString(bytes), nil
}

func randomTTL(base time.Duration) time.Duration {
    jitter := time.Duration(mathrand.Int63n(int64(5 * time.Minute)))
    return base + jitter
}
func (a *App) cacheMetricsHandler(
    w http.ResponseWriter,
    r *http.Request,
) {
    snapshot := a.metrics.Snapshot()

    writeJSON(
        w,
        http.StatusOK,
        snapshot,
    )
}
func (a *App) healthHandler(w http.ResponseWriter,r * http.Request){
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
	})
}
func writeJSON(w http.ResponseWriter,status int,data any,) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)

    json.NewEncoder(w).Encode(data)
}
func writeError(w http.ResponseWriter,status int,code string,message string,) {
    writeJSON(w, status, ErrorResponse{
        Error:   code,
        Message: message,
    })
}

func (a *App) shortenHandler(
    w http.ResponseWriter,
    r *http.Request,
) {
    mediaType, _, err := mime.ParseMediaType(
        r.Header.Get("Content-Type"),
    )

    if err != nil || mediaType != "application/json" {
        writeError(
            w,
            http.StatusUnsupportedMediaType,
            "unsupported_media_type",
            "Content-Type must be application/json",
        )
        return
    }

    r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
    defer r.Body.Close()

    var req ShortenRequest

    decoder := json.NewDecoder(r.Body)
    decoder.DisallowUnknownFields()

    if err := decoder.Decode(&req); err != nil {
        var maxBytesErr *http.MaxBytesError

        if errors.As(err, &maxBytesErr) {
            writeError(
                w,
                http.StatusRequestEntityTooLarge,
                "body_too_large",
                "Request body exceeds 1 MiB",
            )
            return
        }

        writeError(
            w,
            http.StatusBadRequest,
            "invalid_json",
            "Request contains invalid JSON",
        )
        return
    }

    if err := decoder.Decode(&struct{}{}); err != io.EOF {
        writeError(
            w,
            http.StatusBadRequest,
            "invalid_json",
            "Request must contain exactly one JSON object",
        )
        return
    }

    parsedURL, err := url.ParseRequestURI(req.URL)

    if err != nil ||
        parsedURL.Scheme == "" ||
        parsedURL.Host == "" ||
        (parsedURL.Scheme != "http" &&
            parsedURL.Scheme != "https") {

        writeError(
            w,
            http.StatusBadRequest,
            "invalid_url",
            "Invalid URL",
        )
        return
    }

    // Give database operations a bounded execution time.
    ctx, cancel := context.WithTimeout(
        r.Context(),
        3*time.Second,
    )
    defer cancel()

    var created *repository.URL
    for attempt := 0; attempt < 5; attempt++ {
        code, err := generateCode()
        if err != nil {
            writeError(
                w,
                http.StatusInternalServerError,
                "code_generation_failed",
                "Could not generate short code",
            )
            return
        }
        created, err = a.urlRepo.Create(
            ctx,
            code,
            req.URL,
        )
        if err == nil {
            break
        }
        if errors.Is(err, repository.ErrShortCodeExists) {
            continue
        }
        log.Printf("Database error creating URL: %v", err)

        writeError(
            w,
            http.StatusInternalServerError,
            "database_error",
            "Could not store URL",
        )
        return
    }
    if created == nil {
        writeError(
            w,
            http.StatusInternalServerError,
            "code_generation_failed",
            "Could not generate a unique short code",
        )
        return
    }
    //Cache invalidation after successful creation
    if a.cache != nil {
    cacheCtx, cacheCancel := context.WithTimeout(
        r.Context(),
        200*time.Millisecond,
    )

    err := a.cache.Delete(
        cacheCtx,
        "url:"+created.ShortCode,
    )
    cacheCancel()
    if err != nil {
        log.Printf("Cache invalidation after creation failed: %v", err)
    }
    }
    response := ShortenResponse{
        Code: created.ShortCode,
        ShortURL: "http://" + r.Host + "/" + created.ShortCode,
    }
    writeJSON(w, http.StatusCreated, response)
}

func (a *App) updateHandler(w http.ResponseWriter, r *http.Request,){
    code := r.PathValue("code")
    var req UpdateURLRequest
    decoder := json.NewDecoder(r.Body)
    decoder.DisallowUnknownFields()
    if err := decoder.Decode(&req); err != nil {
        writeError(
            w, http.StatusBadRequest, "invalid_json", "invalid JSON request",
        )
        return
    }
    parsedURL, err := url.ParseRequestURI(req.URL)
    if err != nil ||
        parsedURL.Scheme == "" ||
        parsedURL.Host == "" ||
        (parsedURL.Scheme != "http" &&
            parsedURL.Scheme != "https") {

        writeError(
            w,
            http.StatusBadRequest,
            "invalid_url",
            "Invalid URL",
        )
        return
    }

    ctx, cancel := context.WithTimeout(
        r.Context(),
        3*time.Second,
    )
    defer cancel()

    updated, err := a.urlRepo.Update(
        ctx,
        code,
        req.URL,
    )

    if err != nil {
        log.Printf("Database update failed: %v", err)

        writeError(
            w,
            http.StatusInternalServerError,
            "database_error",
            "Could not update URL",
        )
        return
    }

    if !updated {
        writeError(
            w,
            http.StatusNotFound,
            "url_not_found",
            "Short URL does not exist",
        )
        return
    }

    // Invalidate Redis after successful DB update.
    if a.cache != nil {
        cacheCtx, cacheCancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )

        err := a.cache.Delete(
            cacheCtx,
            "url:"+code,
        )

        cacheCancel()

        if err != nil {
            log.Printf("Cache invalidation failed: %v", err)
        }
    }

    writeJSON(
        w,
        http.StatusOK,
        map[string]string{
            "message": "URL updated successfully",
        },
    )
}


func (a *App) deleteHandler(
    w http.ResponseWriter,
    r *http.Request,
) {
    code := r.PathValue("code")

    ctx, cancel := context.WithTimeout(
        r.Context(),
        3*time.Second,
    )
    defer cancel()

    deleted, err := a.urlRepo.Delete(ctx, code)

    if err != nil {
        log.Printf("Database delete failed: %v", err)

        writeError(
            w,
            http.StatusInternalServerError,
            "database_error",
            "Could not delete URL",
        )
        return
    }

    if !deleted {
        writeError(
            w,
            http.StatusNotFound,
            "url_not_found",
            "Short URL does not exist",
        )
        return
    }

    // Invalidate Redis.
    if a.cache != nil {
        cacheCtx, cacheCancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )

        err := a.cache.Delete(
            cacheCtx,
            "url:"+code,
        )

        cacheCancel()

        if err != nil {
            log.Printf("Cache invalidation failed: %v", err)
        }
    }

    writeJSON(
        w,
        http.StatusOK,
        map[string]string{
            "message": "URL deleted successfully",
        },
    )
}
    
func (a *App) redirectHandler(
    w http.ResponseWriter,
    r *http.Request,
) {
    code := r.PathValue("code")
    cacheKey := "url:" + code

    // 1. Initial Redis lookup.
    if a.cache != nil {
        cacheCtx, cancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )

        value, err := a.cache.Get(cacheCtx, cacheKey)
        cancel()

        if err == nil {
            log.Println("CACHE HIT:", code)
            http.Redirect(w, r, value, http.StatusFound)
            a.metrics.Hits.Add(1)
            return
        }

        if errors.Is(err, cache.ErrNegativeCacheHit) {
            log.Println("NEGATIVE CACHE HIT:", code)
            a.metrics.NegativeHits.Add(1)
            writeError(
                w,
                http.StatusNotFound,
                "url_not_found",
                "Short URL does not exist",
            )
            return
        }

        if errors.Is(err, cache.ErrCacheMiss) {
            log.Println("CACHE MISS:", code)
            a.metrics.Misses.Add(1)
        } else {
            log.Printf("Redis GET failed: %v", err)
            a.metrics.Errors.Add(1)
        }
    }

    // 2. Coalesce concurrent requests for the same code.
    result, err, shared := a.urlFlights.Do(
        code,
        func() (any, error) {

            // 3. Double-check Redis.
            if a.cache != nil {
                cacheCtx, cancel := context.WithTimeout(
                    r.Context(),
                    200*time.Millisecond,
                )

                value, cacheErr := a.cache.Get(
                    cacheCtx,
                    cacheKey,
                )
                cancel()

                if cacheErr == nil {
                    return URLLookupResult{
                        OriginalURL: value,
                    }, nil
                }

                if errors.Is(
                    cacheErr,
                    cache.ErrNegativeCacheHit,
                ) {
                    return URLLookupResult{
                        NotFound: true,
                    }, nil
                }
            }

            // 4. PostgreSQL fallback.
            dbCtx, dbCancel := context.WithTimeout(
                r.Context(),
                3*time.Second,
            )
            defer dbCancel()
            a.metrics.DBLookups.Add(1)
            record, dbErr := a.urlRepo.GetByShortCode(
                dbCtx,
                code,
            )

            if dbErr != nil {
                return nil, dbErr
            }

            // 5. Negative caching.
            if record == nil {
                if a.cache != nil {
                    cacheCtx, cancel := context.WithTimeout(
                        r.Context(),
                        200*time.Millisecond,
                    )

                    cacheErr := a.cache.Set(
                        cacheCtx,
                        cacheKey,
                        cache.NegativeCacheValue,
                        30*time.Second,
                    )
                    cancel()

                    if cacheErr != nil {
                        log.Printf(
                            "Negative cache SET failed: %v",
                            cacheErr,
                        )
                    }
                }

                return URLLookupResult{
                    NotFound: true,
                }, nil
            }

            // 6. Populate positive cache.
            if a.cache != nil {
                cacheCtx, cancel := context.WithTimeout(
                    r.Context(),
                    200*time.Millisecond,
                )

                cacheErr := a.cache.Set(
                    cacheCtx,
                    cacheKey,
                    record.OriginalURL,
                    randomTTL(time.Hour),
                )
                cancel()

                if cacheErr != nil {
                    log.Printf("Redis SET failed: %v", cacheErr)
                    a.metrics.SetFailures.Add(1)
                }
            }

            return URLLookupResult{
                OriginalURL: record.OriginalURL,
            }, nil
        },
    )

    if shared {
        log.Println("SINGLEFLIGHT: shared result:", code)
    }

    // 7. Handle shared result.
    if err != nil {
        log.Printf("Database lookup failed: %v", err)

        writeError(
            w,
            http.StatusInternalServerError,
            "database_error",
            "Could not retrieve URL",
        )
        return
    }

    lookup := result.(URLLookupResult)

    if lookup.NotFound {
        writeError(
            w,
            http.StatusNotFound,
            "url_not_found",
            "Short URL does not exist",
        )
        return
    }

    http.Redirect(
        w,
        r,
        lookup.OriginalURL,
        http.StatusFound,
    )
}

func main() {
    //Establish database connection
    dbCtx, dbCancel := context.WithTimeout(
        context.Background(),
        5*time.Second,
    )

    db, err := database.Connect(dbCtx)
    dbCancel()

    if err != nil {
        log.Fatal("Database connection failed: ", err)
    }
    defer db.Close()

    log.Println("Connected to PostgreSQL")

    // Initialize repository
    urlRepo := repository.NewURLRepository(db)

    // Initialize Redis cache

    // redisCtx, redisCancel := context.WithTimeout(
    //     context.Background(),
    //     5*time.Second,
    // )
    redisCache := cache.NewRedisCache()
    // redisCancel()
    // if err != nil {
    //     log.Fatal("Redis connection failed: ", err)
    // }
    defer redisCache.Close()

    log.Println("Redis Client initialized")

    // Inject repository into application
    app := &App{
        urlRepo: urlRepo,
        cache: redisCache,
    }


    //Register HTTP routes
    mux := http.NewServeMux()

    mux.HandleFunc("GET /hello", app.healthHandler)
    mux.HandleFunc("POST /api/shorten", app.shortenHandler)
    mux.HandleFunc("GET /{code}", app.redirectHandler)
    mux.HandleFunc("PUT /api/urls/{code}", app.updateHandler)
    mux.HandleFunc("DELETE /api/urls/{code}", app.deleteHandler)
    mux.HandleFunc("GET /debug/cache",app.cacheMetricsHandler,)

    // 5. Configure HTTP server
    server := &http.Server{
        Addr:    ":8080",
        Handler: mux,

        ReadHeaderTimeout: 5 * time.Second,
        ReadTimeout:       10 * time.Second,
        WriteTimeout:      10 * time.Second,
        IdleTimeout:       60 * time.Second,

        MaxHeaderBytes: 1 << 20,
    }

    // 6. Graceful shutdown
    ctx, stop := signal.NotifyContext(
        context.Background(),
        os.Interrupt,
        syscall.SIGTERM,
    )
    defer stop()

    serverErrors := make(chan error, 1)

    go func() {
        log.Println("Server starting on :8080")

        err := server.ListenAndServe()

        if err != nil && err != http.ErrServerClosed {
            serverErrors <- err
        }
    }()

    select {
    case <-ctx.Done():
        log.Println("Shutting down server...")

    case err := <-serverErrors:
        log.Printf("HTTP server failed: %v", err)
    }

    shutdownCtx, cancel := context.WithTimeout(
        context.Background(),
        10*time.Second,
    )
    defer cancel()

    if err := server.Shutdown(shutdownCtx); err != nil {
        log.Printf("Graceful shutdown failed: %v", err)

        if closeErr := server.Close(); closeErr != nil {
            log.Printf("Force close failed: %v", closeErr)
        }
    }

    log.Println("Server stopped")
}

