package main

import (
	"log"
	"net/http"
	"os"

	"github.com/intamyuto/http-service/internal/handler"
	"github.com/intamyuto/http-service/internal/service"
)

const defaultPort = "8080"

func main() {
	port, ok := os.LookupEnv("HTTP_PORT")
	if !ok {
		port = defaultPort
	}

	server := http.Server{
		Addr:    ":" + port,
		Handler: handler.NewRouter(service.NewInMemoryUserService()),
	}

	log.Printf("server is listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
