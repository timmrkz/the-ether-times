package main

import (
	"context"
	"os"
	"time"

	"ethertimes/internal/sources/page"
	istore "ethertimes/internal/store"
)

// envReadPDF asks the program only to read one PDF and to end, see main.
const envReadPDF = "ETHERTIMES_READ_PDF"

// readPDF reads a PDF in a second process of the app, given nothing of
// what the app was started with. It takes well under a second, and 5 are
// for a Mac busy with the language model.
func readPDF(ctx context.Context, doc []byte) (istore.Linked, error) {
	exe, err := os.Executable()
	if err != nil {
		return istore.Linked{}, err
	}
	return page.Apart{Program: exe, Env: []string{envReadPDF + "=1"}, For: 5 * time.Second}.Read(ctx, doc)
}
