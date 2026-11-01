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


package main
import (
	"fmt"
	"net/http"
)
type HealthHandler struct{}

func (h HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request){
	fmt.Fprintln(w, "Server is healthy")
}

func main(){
	handler := HealthHandler{}
	http.ListenAndServe(":8080", handler)
}