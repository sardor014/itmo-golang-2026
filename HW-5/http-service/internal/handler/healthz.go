package handler

import (
	"fmt"
	"net/http"
)

func Healthz(w http.ResponseWriter, _ *http.Request) {
	fmt.Fprint(w, "ok")
}
