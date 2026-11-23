// package main

// import (
// 	"fmt"
// 	"net"
// 	"time"
// )

// func main(){
// 	listener, err := net.Listen("tcp", ":8080")
// 	if err != nil {
// 		panic(err)
// 	}

// 	defer listener.Close()
// 	fmt.Println("Server Listening on port 8080")
// 	for {
// 		conn, err := listener.Accept()
// 		if err != nil{
// 			fmt.Println("Accept error:",err)
// 			continue
// 		}
// 		handleConnection(conn)

// 	}

// }

// func handleConnection(conn net.Conn){
// 	defer conn.Close()
// 	time.Sleep(100 * time.Second)
// 	buffer := make([]byte,1024);
// 	n, err := conn.Read(buffer)
// 	if err != nil{
// 		fmt.Println("Read error:",err);
// 		return
// 	}
// 	received := string(buffer[:n])
// 	fmt.Println("Received:",received)
// 	response := "HTTP/1.1 200 OK\r\n" +
//         "Content-Type: text/plain\r\n" +
//         "Content-Length: 13\r\n" +
//         "Connection: close\r\n" +
//         "\r\n" +
//         "Hello, World!"
// 	_, err = conn.Write([]byte(response))
// 	if err != nil{
// 		fmt.Println("Write error:",err)
// 	}
// }

// package main
// import (
// 	"fmt"
// 	"net/http"
// )
// type HealthHandler struct{}

// func (h HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request){
// 	fmt.Fprintln(w, "Server is healthy")
// }

// func main(){
// 	handler := HealthHandler{}
// 	http.ListenAndServe(":8080", handler)
// }

//

// package main

// import (
// 	"encoding/json"
// 	"net/http"
// )
// type HealthResponse struct{
// 	Status string `json:"status"`
// }
// type EchoRequest struct{
// 	Message string `json:"message`
// }
// type EchoResponse struct{
// 	Message string `json:"message"`
// }
// func healthHandler(w http.ResponseWriter, r *http.Request){
// 	w.Header().Set("Content-type", "application/json")
// 	response := HealthResponse{
// 		Status: "ok",
// 	}
// 	json.NewEncoder(w).Encode(response)

// }
// func echoHandler(w http.ResponseWriter,r *http.Request){
// 	if r.Method != http.MethodPost{
// 		http.Error(w,"Method not allowed", http.StatusMethodNotAllowed)
// 		return
// 	}
// 	var req EchoRequest
// 	err := json.NewDecoder(r.Body).Decode(&req)
// 	if err != nil {
// 		http.Error(w,"Invlid JSON", http.StatusBadRequest)
// 		return
// 	}
// 	w.Header().Set("Content-Type","application/json")
// 	w.WriteHeader(http.StatusOK)
// 	response := EchoResponse{
// 		Message: req.Message,
// 	}
// 	json.NewEncoder(w).Encode(response)

// }

// func main(){
// 	mux := http.NewServeMux()
// 	mux.HandleFunc("GET /health", healthHandler)
// 	mux.HandleFunc("POST /echo", echoHandler)
// 	err := http.ListenAndServe(":8080",mux)
// 	if err != nil {
// 		panic(err)
// 	}

// }

// package main

// import (
// 	"context"
// 	"crypto/rand"
// 	"encoding/hex"
// 	"encoding/json"
// 	"fmt"
// 	"log"
// 	"mime"
// 	"net/http"
// 	"net/url"
// 	"os"
// 	"os/signal"
// 	"sync"
// 	"syscall"
// 	"time"
// 	"io"
// 	"errors"
// )
// var (
// 	mu sync.RWMutex
// 	urls = make(map[string]string)
// )

// type ShortenRequest struct {
// 	URL string `json:"url`
// }
// type ShortenResponse struct {
// 	Code string `json:"code"`
// 	ShortURL string `json:"short_url"`
// }
// type ErrorResponse struct {
//     Error   string `json:"error"`
//     Message string `json:"message"`
// }

// func generateCode()(string, error){
// 	bytes := make([]byte,4)
// 	_, err := rand.Read(bytes)
// 	if err != nil{
// 		return "",err
// 	}
// 	return hex.EncodeToString(bytes), nil
// }

// func storeIfAbsent(code, originalURL string) bool{
// 	mu.Lock()
// 	defer mu.Unlock()
// 	if _, exists := urls[code]; exists{
// 		return false
// 	}
// 	urls[code] = originalURL
// 	return true
// }

// func getURL(code string)(string, bool){
// 	mu.RLock()
// 	defer mu.RUnlock()
// 	originalURL,exists := urls[code]
// 	return originalURL, exists
// }
// func healthHandler(w http.ResponseWriter,r * http.Request){
// 	w.Header().Set("Content-Type", "application/json")
// 	json.NewEncoder(w).Encode(map[string]string{
// 		"status": "ok",
// 	})
// }
// func writeJSON(w http.ResponseWriter,status int,data any,) {
//     w.Header().Set("Content-Type", "application/json")
//     w.WriteHeader(status)

//     json.NewEncoder(w).Encode(data)
// }
// func writeError(w http.ResponseWriter,status int,code string,message string,) {
//     writeJSON(w, status, ErrorResponse{
//         Error:   code,
//         Message: message,
//     })
// }
// func shortenHandler(w http.ResponseWriter,r * http.Request){
// 	mediaType, _, err := mime.ParseMediaType(
// 		r.Header.Get("Content-Type"),
// 	)
// 	if err != nil || mediaType != "application/json" {
// 		writeError(
// 			w,
// 			http.StatusUnsupportedMediaType,
// 			"unsupported_media_type",
// 			"Content-Type must be application/json",
// 		)
// 		return
// 	}
// 	r.Body = http.MaxBytesReader(w, r.Body, 1 << 20)
// 	defer r.Body.Close()
// 	var req ShortenRequest
// 	decoder := json.NewDecoder(r.Body)
// 	decoder.DisallowUnknownFields()
// 	if err := decoder.Decode(&req); err != nil {
// 		var maxBytesErr *http.MaxBytesError

// 		if errors.As(err, &maxBytesErr) {
// 			writeError(
// 				w,
// 				http.StatusRequestEntityTooLarge,
// 				"body_too_large",
// 				"Request body exceeds 1 MiB",
// 			)
// 			return
// 		}

// 		writeError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid_json",
// 			"Request contains invalid JSON",
// 		)
// 		return
// 	}
// 	if err := decoder.Decode(&struct{}{}); err != io.EOF {
// 		http.Error(w, "Request must contain exactly one JSON object",
// 		http.StatusAccepted)
// 	return 
// 	}
// 	if err != nil{
// 		http.Error(w, "Invalid JSON", http.StatusBadRequest)
// 		return
// 	}
// 	parsedURL, err := url.ParseRequestURI(req.URL)
// 	if err != nil || parsedURL.Scheme =="" || parsedURL.Host =="" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https"){
// 		http.Error(w, "Invalid URL",http.StatusBadRequest)
// 		return
// 	}
// 	var code string
// 	for {
// 		generated, err := generateCode()
// 		if err != nil {
// 			http.Error(w, "Code generation failed",
// 		http.StatusInternalServerError)
// 		return
// 		}
// 		if storeIfAbsent(generated, req.URL){
// 			code = generated
// 			break
// 		}
// 	}
// 	response := ShortenResponse{
// 		Code: code,
// 		ShortURL: "http://" + r.Host + "/" + code,
// 	}
// 	w.Header().Set("Content-Type","application/json")
// 	w.WriteHeader(http.StatusCreated)
// 	json.NewEncoder(w).Encode(response)
// }

// func redirectHandler(w http.ResponseWriter,r * http.Request){
// 	code := r.PathValue("code")
// 	originalURL, exists := getURL(code)
// 	if !exists {
// 		http.Error(w, "Short URL not found", http.StatusNotFound)
// 		return
// 	}
// 	http.Redirect(w,r,originalURL,http.StatusFound)

// }

// func main(){
// 	mux := http.NewServeMux();
// 	mux.HandleFunc("GET /hello", healthHandler);
// 	mux.HandleFunc("POST /api/shorten", shortenHandler)
// 	mux.HandleFunc("GET /{code}", redirectHandler)
// 	server := &http.Server{
// 		Addr: ":8080",
// 		Handler: mux,

// 		ReadHeaderTimeout: 5 * time.Second,
// 		ReadTimeout: 10 * time.Second,
// 		WriteTimeout: 10 * time.Second,
// 		IdleTimeout: 60 * time.Second,

// 		MaxHeaderBytes: 1 << 20,
// 	}
// 	ctx, stop := signal.NotifyContext(
// 		context.Background(),
// 		os.Interrupt,
// 		syscall.SIGTERM,
// 	)
// 	defer stop()
// 	go func(){
// 		fmt.Println("Server starting on :8080")
// 		err := server.ListenAndServe()
// 		if err != nil && err != http.ErrServerClosed {
// 			log.Fatal(err)
// 		}
// 	}()
// 	<-ctx.Done()
// 	fmt.Println("Shutting down servver...")
// 	shutdownCtx, cancel := context.WithTimeout(
// 		context.Background(),
// 		10*time.Second,
// 	)
// 	defer cancel()
// 	err := server.Shutdown(shutdownCtx)
// 	if err != nil {
// 		log.Panicln("Graceful shutdown failed:", err)
// 		server.Close()
// 	}
// 	fmt.Println("Server stopped")
// }




package main

import (
    "context"
    "log"
    "time"

    "url-shortener/internals/database"
)

func main() {
    ctx, cancel := context.WithTimeout(
        context.Background(),
        5*time.Second,
    )
    defer cancel()

    db, err := database.Connect(ctx)
    if err != nil {
        log.Fatal(err)
    }
    defer db.Close()

    log.Println("Successfully connected to PostgreSQL!")

    stats := db.Stats()

    log.Printf("Open connections: %d", stats.OpenConnections)
    log.Printf("In-use connections: %d", stats.InUse)
    log.Printf("Idle connections: %d", stats.Idle)
}
