package main

import (
	"log"

	"example.com/admin/services/internal/app"
	"example.com/admin/services/internal/config"
)

func main() {
	if err := app.Run(config.Load()); err != nil {
		log.Fatal(err)
	}
}
