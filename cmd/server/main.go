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

	"url-shortener/internals/cache"
	"url-shortener/internals/database"
	"url-shortener/internals/repository"
)

type App struct {
    urlRepo *repository.URLRepository
    cache *cache.RedisCache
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

func generateCode()(string, error){
	bytes := make([]byte,4)
	_, err := rand.Read(bytes)
	if err != nil{
		return "",err
	}
	return hex.EncodeToString(bytes), nil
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
    var originalURL string

    if a.cache != nil {
        cacheCtx, cacheCancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )
        cachedURL, err := a.cache.Get(cacheCtx, cacheKey)
        cacheCancel()
        if err == nil {
            log.Println("CACHE HIT:",code)
            http.Redirect(
                w,r,cachedURL,http.StatusFound,
            )
            return 
        }
        if errors.Is(err, cache.ErrNegativeCacheHit) {
            log.Println("NEGATIVE CACHE HIT:", code)
            writeError(w,http.StatusNotFound,"url_not_found","Short URL does not exist",)
            return
        }
        if errors.Is(err, cache.ErrCacheMiss){
            log.Println("CACHE MISS:", code)
        }else if err != nil {
            log.Printf("Redis error: %v", err)
        }
    }
    //Postgres fallback
    dbCtx, dbCancel := context.WithTimeout(
        r.Context(),
        3*time.Second,
    )
    defer dbCancel()
    record, err := a.urlRepo.GetByShortCode(dbCtx, code)
    if err != nil {
        log.Printf("Databse error retrieving URL: %v",  err)
        writeError(
            w,http.StatusInternalServerError,"database_error","could not rertrieve URL",
        )
        return
    }
    if record == nil {

    // Cache the nonexistent code.
    if a.cache != nil {
        cacheCtx, cacheCancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )

        cacheErr := a.cache.Set(
            cacheCtx,
            cacheKey,
            cache.NegativeCacheValue,
            30*time.Second,
        )

        cacheCancel()

        if cacheErr != nil {
            log.Printf("Negative cache SET failed: %v", cacheErr)
            }
        }
        writeError(
            w,
            http.StatusNotFound,
            "url_not_found",
            "Short URL does not exist",
        )
        return
    }
    originalURL  = record.OriginalURL
    // 3. Best-effort Redis population.
    if a.cache != nil {
        cacheCtx, cacheCancel := context.WithTimeout(
            r.Context(),
            200*time.Millisecond,
        )

        cacheErr := a.cache.Set(
            cacheCtx,
            cacheKey,
            originalURL,
            time.Hour,
        )

        cacheCancel()

        if cacheErr != nil {
            log.Printf("Redis SET failed: %v", cacheErr)
        }
    }


    http.Redirect(
        w,
        r,
        originalURL,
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

