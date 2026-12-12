package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"text/template"

	"example.com/order-service/internal/order"
	"github.com/swaggo/files/v2"
	"go.yaml.in/yaml/v3"
)

func main() {
	tmpl, err := template.ParseFiles("docs/openapi.yaml.tmpl")
	if err != nil {
		log.Fatal(err)
	}

	var result bytes.Buffer
	if err := tmpl.Execute(&result, order.Statuses()); err != nil {
		log.Fatal(err)
	}

	var spec map[string]any
	if err := yaml.Unmarshal(result.Bytes(), &spec); err != nil {
		log.Fatal(err)
	}

	data, err := json.Marshal(spec)
	if err != nil {
		log.Fatal(err)
	}

	page, err := template.ParseFiles("docs/swagger.html.tmpl")
	if err != nil {
		log.Fatal(err)
	}

	var html bytes.Buffer
	err = page.Execute(&html, map[string]string{
		"CSS":  readAsset("swagger-ui.css"),
		"JS":   readAsset("swagger-ui-bundle.js"),
		"Spec": string(data),
	})
	if err != nil {
		log.Fatal(err)
	}

	if err := os.WriteFile("docs/openapi.yaml", result.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("docs/swagger.html", html.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
}

func readAsset(name string) string {
	data, err := fs.ReadFile(swaggerFiles.FS, name)
	if err != nil {
		log.Fatal(err)
	}
	return string(data)
}
