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

package main
import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
)
var (
	mu sync.RWMutex
	urls = make(map[string]string)
)

type ShortenRequest struct {
	URL string `json:"url`
}
type ShortenResponse struct {
	Code string `json:"code"`
	ShortURL string `json:"short_url"`
}

func generateCode()(string, error){
	bytes := make([]byte,4)
	_, err := rand.Read(bytes)
	if err != nil{
		return "",err
	}
	return hex.EncodeToString(bytes), nil
}

func storeIfAbsent(code, originalURL string) bool{
	mu.Lock()
	defer mu.Unlock()
	if _, exists := urls[code]; exists{
		return false
	}
	urls[code] = originalURL
	return true
}

func getURL(code string)(string, bool){
	mu.RLock()
	defer mu.RUnlock()
	originalURL,exists := urls[code]
	return originalURL, exists
}
func healthHandler(w http.ResponseWriter,r * http.Request){
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
	})
}
func shortenHandler(w http.ResponseWriter,r * http.Request){
	var req ShortenRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil{
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	parsedURL, err := url.ParseRequestURI(req.URL)
	if err != nil || parsedURL.Scheme =="" || parsedURL.Host =="" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https"){
		http.Error(w, "Invalid URL",http.StatusBadRequest)
		return
	}
	var code string
	for {
		generated, err := generateCode()
		if err != nil {
			http.Error(w, "Code generation failed",
		http.StatusInternalServerError)
		return
		}
		if storeIfAbsent(generated, req.URL){
			code = generated
			break
		}
	}
	response := ShortenResponse{
		Code: code,
		ShortURL: "http://" + r.Host + "/" + code,
	}
	w.Header().Set("Content-Type","application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func redirectHandler(w http.ResponseWriter,r * http.Request){
	code := r.PathValue("code")
	originalURL, exists := getURL(code)
	if !exists {
		http.Error(w, "Short URL not found", http.StatusNotFound)
		return
	}
	http.Redirect(w,r,originalURL,http.StatusFound)

}

func main(){
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /api/shorten", shortenHandler)
	mux.HandleFunc("GET /{code}", redirectHandler)
	err := http.ListenAndServe(":8080",mux)
	if err != nil {
		panic(err)
	}
}