package main

import (
	"log"

	"polonium.me/devplatform/internal/server"
)

func main() {
	app, err := server.New("modules")
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Platform starting on http://localhost:8080")

	if err := app.Start(":8080"); err != nil {
		log.Fatal(err)
	}
}
