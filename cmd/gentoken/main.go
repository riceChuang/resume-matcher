// gentoken is a standalone tool to generate Gmail OAuth2 token.json
// from credentials.json. Run this on a machine with a browser.
//
// Usage:
//
//	go run cmd/gentoken/main.go
//	go run cmd/gentoken/main.go -credentials path/to/credentials.json -token path/to/token.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
)

func main() {
	credFile := flag.String("credentials", "credentials/credentials.json", "path to OAuth2 credentials JSON")
	tokenFile := flag.String("token", "credentials/token.json", "path to write the token JSON")
	flag.Parse()

	if _, err := os.Stat(*tokenFile); err == nil {
		log.Fatalf("token file already exists: %s (delete it first if you want to regenerate)", *tokenFile)
	}

	credBytes, err := os.ReadFile(*credFile)
	if err != nil {
		log.Fatalf("reading credentials file: %v", err)
	}

	config, err := google.ConfigFromJSON(credBytes,
		gmail.GmailReadonlyScope,
		gmail.GmailModifyScope,
	)
	if err != nil {
		log.Fatalf("parsing credentials file: %v", err)
	}

	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Println("Open this URL in your browser and authorize:")
	fmt.Println()
	fmt.Println(authURL)
	fmt.Println()
	fmt.Print("Paste the authorization code here: ")

	var authCode string
	if _, err := fmt.Scan(&authCode); err != nil {
		log.Fatalf("reading authorization code: %v", err)
	}

	tok, err := config.Exchange(context.Background(), authCode)
	if err != nil {
		log.Fatalf("exchanging token: %v", err)
	}

	f, err := os.Create(*tokenFile)
	if err != nil {
		log.Fatalf("creating token file: %v", err)
	}
	defer func() { _ = f.Close() }()

	if err := json.NewEncoder(f).Encode(tok); err != nil {
		log.Fatalf("writing token file: %v", err)
	}

	fmt.Printf("\nToken saved to %s\n", *tokenFile)
}
