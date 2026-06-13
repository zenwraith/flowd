package auth

import (
	"context"
	"fmt"

	firebase "firebase.google.com/go/v4"
	fauth "firebase.google.com/go/v4/auth"
)

// FirebaseVerifier verifies Firebase Auth ID tokens via the Firebase Admin SDK.
type FirebaseVerifier struct {
	cli *fauth.Client
}

// NewFirebase initialises the Firebase Admin SDK using Application Default
// Credentials. The same Firebase project hosts the dashboard's Auth users.
func NewFirebase(ctx context.Context) (*FirebaseVerifier, error) {
	app, err := firebase.NewApp(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("firebase: init app: %w", err)
	}
	cli, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase: init auth: %w", err)
	}
	return &FirebaseVerifier{cli: cli}, nil
}

// Verify validates an ID token and returns the caller's identity.
func (f *FirebaseVerifier) Verify(ctx context.Context, idToken string) (*Identity, error) {
	tok, err := f.cli.VerifyIDToken(ctx, idToken)
	if err != nil {
		return nil, err
	}
	email, _ := tok.Claims["email"].(string)
	return &Identity{UID: tok.UID, Email: email}, nil
}
