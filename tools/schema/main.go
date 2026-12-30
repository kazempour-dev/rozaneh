// Command schema writes the OpenAPI description of the panel's API, and the
// error codes that the panel must be able to explain.
//
//	go run ./tools/schema web/src/api/openapi.json web/src/api/codes.json
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"os"

	"github.com/kazempour-dev/rozaneh/internal/api"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: schema OPENAPI CODES")
	}
	_, description := (&api.API{}).Handler()
	if err := errors.Join(write(os.Args[1], description), write(os.Args[2], api.Codes())); err != nil {
		log.Fatal(err)
	}
}

func write(path string, value any) error {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644) //nolint:gosec // Everybody may read the source code.
}
