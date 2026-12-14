package main

import (
	"bytes"
	"log"
	"os"
)

func main() {
	var out bytes.Buffer
	for _, module := range []string{"auth", "ledger", "gateway"} {
		data, err := os.ReadFile(module + "/cover.out")
		if err != nil {
			log.Fatal(err)
		}
		if out.Len() > 0 {
			_, data, _ = bytes.Cut(data, []byte("\n"))
		}
		out.Write(data)
	}
	if err := os.WriteFile("cover.out", out.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
}
