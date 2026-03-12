package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

// Client wraps the Gmail API service.
type Client struct {
	Service *gmail.Service
	UserID  string
}

// NewClient creates a new Gmail API client using OAuth2 credentials.
func NewClient(ctx context.Context, credentialFile, tokenFile string) (*Client, error) {
	credBytes, err := os.ReadFile(credentialFile)
	if err != nil {
		return nil, fmt.Errorf("reading credential file: %w", err)
	}

	config, err := google.ConfigFromJSON(credBytes,
		gmail.GmailReadonlyScope,
		gmail.GmailModifyScope,
	)
	if err != nil {
		return nil, fmt.Errorf("parsing credential file: %w", err)
	}

	tok, err := tokenFromFile(tokenFile)
	if err != nil {
		tok, err = getTokenFromWeb(config)
		if err != nil {
			return nil, fmt.Errorf("getting token from web: %w", err)
		}
		if err := saveToken(tokenFile, tok); err != nil {
			return nil, fmt.Errorf("saving token: %w", err)
		}
	}

	client := config.Client(ctx, tok)
	svc, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("creating gmail service: %w", err)
	}

	return &Client{
		Service: svc,
		UserID:  "me",
	}, nil
}

// NewClientWithServiceAccount creates a Gmail API client using a Service Account
// with domain-wide delegation. The userEmail is the Workspace user to impersonate.
// This does not require browser-based OAuth2 consent.
func NewClientWithServiceAccount(ctx context.Context, credentialFile, userEmail string) (*Client, error) {
	credBytes, err := os.ReadFile(credentialFile)
	if err != nil {
		return nil, fmt.Errorf("reading service account key file: %w", err)
	}

	jwtConfig, err := google.JWTConfigFromJSON(credBytes,
		gmail.GmailReadonlyScope,
		gmail.GmailModifyScope,
	)
	if err != nil {
		return nil, fmt.Errorf("parsing service account key: %w", err)
	}
	jwtConfig.Subject = userEmail

	client := jwtConfig.Client(ctx)
	svc, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("creating gmail service: %w", err)
	}

	return &Client{
		Service: svc,
		UserID:  userEmail,
	}, nil
}

func tokenFromFile(path string) (*oauth2.Token, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	tok := &oauth2.Token{}
	return tok, json.NewDecoder(f).Decode(tok)
}

func getTokenFromWeb(config *oauth2.Config) (*oauth2.Token, error) {
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	log.Printf("Go to the following link in your browser then type the authorization code:\n%v\n", authURL)

	var authCode string
	fmt.Print("Enter authorization code: ")
	if _, err := fmt.Scan(&authCode); err != nil {
		return nil, fmt.Errorf("reading authorization code: %w", err)
	}

	tok, err := config.Exchange(context.Background(), authCode)
	if err != nil {
		return nil, fmt.Errorf("exchanging token: %w", err)
	}
	return tok, nil
}

func saveToken(path string, token *oauth2.Token) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating token file: %w", err)
	}
	defer func() { _ = f.Close() }()
	return json.NewEncoder(f).Encode(token)
}

// GetMessage retrieves a single message by ID with full format.
func (c *Client) GetMessage(ctx context.Context, messageID string) (*gmail.Message, error) {
	msg, err := c.Service.Users.Messages.Get(c.UserID, messageID).
		Format("full").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("getting message %s: %w", messageID, err)
	}
	return msg, nil
}

// GetAttachment retrieves an attachment by message ID and attachment ID.
func (c *Client) GetAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	att, err := c.Service.Users.Messages.Attachments.Get(c.UserID, messageID, attachmentID).
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("getting attachment: %w", err)
	}
	return decodeBase64URL(att.Data)
}

// ListHistory retrieves message history since the given history ID.
func (c *Client) ListHistory(ctx context.Context, startHistoryID uint64) ([]*gmail.History, error) {
	var allHistory []*gmail.History
	pageToken := ""
	for {
		call := c.Service.Users.History.List(c.UserID).
			StartHistoryId(startHistoryID).
			HistoryTypes("messageAdded").
			Context(ctx)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		resp, err := call.Do()
		if err != nil {
			return nil, fmt.Errorf("listing history: %w", err)
		}
		allHistory = append(allHistory, resp.History...)
		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	return allHistory, nil
}

// decodeBase64URL decodes a base64url-encoded string (no padding).
func decodeBase64URL(s string) ([]byte, error) {
	return base64.URLEncoding.WithPadding(base64.NoPadding).DecodeString(s)
}
