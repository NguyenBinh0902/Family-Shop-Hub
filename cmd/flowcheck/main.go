// Command flowcheck checks that the business flows in docs/flows still match
// the code: every symbol exists where its file and line say, signatures,
// struct fields and error codes are unchanged, the JSON follows the schema
// and docs/flows/index.json is up to date. With -fix it updates lines that
// only moved, the formatting and the index; anything else needs a person
// (or /flow-viz sync).
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	root := flag.String("root", ".", "repository root")
	fix := flag.Bool("fix", false, "update moved lines, formatting and index.json")
	flag.Parse()

	rp, err := Run(*root, *fix)
	if err != nil {
		fmt.Fprintln(os.Stderr, "flowcheck:", err)
		os.Exit(2)
	}
	for _, w := range rp.Warnings {
		fmt.Fprintln(os.Stderr, "cảnh báo:", w)
	}
	for _, e := range rp.Errors {
		fmt.Fprintln(os.Stderr, "lỗi:", e)
	}
	if len(rp.Errors) > 0 {
		fmt.Fprintf(os.Stderr, "flowcheck: %d lỗi trong %d luồng\n", len(rp.Errors), rp.Flows)
		os.Exit(1)
	}
	fmt.Printf("flowcheck: %d luồng khớp với code\n", rp.Flows)
}
