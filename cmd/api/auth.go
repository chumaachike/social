package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/chumaachike/social/internal/mailer"
	"github.com/chumaachike/social/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type RegisterUserPayload struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Username string `json:"username" validate:"required,alphanum,min=3,max=30"`
	Password string `json:"password" validate:"required,min=8,max=72"`
	RoleID   int64  `json:"role_id" validate:"required,gte=1,lte=3"`
}

type RegisterUserResponse struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Message  string `json:"message"`
}

type UserWelcomeEmailData struct {
	Username      string
	ActivationURL string
}

type CreateUserTokenPayload struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

// registerUserHandler godoc
//
//	@Summary		Register a user
//	@Description	Registers a new user and creates an activation invitation
//	@Tags			authentication
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		RegisterUserPayload	true	"User registration payload"
//	@Success		201		{object}	RegisterUserResponse
//	@Failure		400		{object}	error
//	@Failure		500		{object}	error
//	@Router			/authentication/user [post]
func (app *application) registerUserHandler(w http.ResponseWriter, r *http.Request) {
	var payload RegisterUserPayload

	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	user := &repository.User{
		Username: payload.Username,
		Email:    payload.Email,
		RoleID:   payload.RoleID,
	}

	if err := user.Password.Set(payload.Password); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	ctx := r.Context()

	// Generate activation token.
	token := uuid.NewString()

	hash := sha256.Sum256([]byte(token))
	hashedToken := hex.EncodeToString(hash[:])

	// Store the user and hashed invitation.
	if err := app.repository.User.CreateAndInvite(ctx, user, hashedToken, app.config.mail.exp); err != nil {
		switch {
		case errors.Is(err, repository.ErrDuplicateEmail):
			app.badRequestResponse(w, r, err)

		case errors.Is(err, repository.ErrDuplicateUsername):
			app.badRequestResponse(w, r, err)

		default:
			app.internalServerError(w, r, err)
		}

		return
	}

	// Construct activation URL.
	activationURL := fmt.Sprintf("%s/activate/%s", app.config.frontendURL, token)

	emailData := UserWelcomeEmailData{
		Username:      user.Username,
		ActivationURL: activationURL,
	}

	isSandbox := app.config.env != "production"

	// Send activation email.
	err := app.mailer.Send(
		mailer.UserWelcomeTemplate,
		user.Username,
		user.Email,
		emailData,
		isSandbox,
	)

	if err != nil {
		app.logger.Errorw("error sending welcome email", "error", err, "userID", user.ID)

		// Compensating transaction.
		if deleteErr := app.repository.User.DeleteUserAndInvite(ctx, user.ID); deleteErr != nil {
			app.logger.Errorw("error deleting user", "error", deleteErr, "userID", user.ID)
		}
		app.internalServerError(w, r, err)
		return
	}

	createdUser := RegisterUserResponse{
		ID:       user.ID,
		Username: user.Username,
		Email:    user.Email,
		Message:  "Please check your email to activate your account.",
	}

	if err := app.jsonResponse(w, http.StatusCreated, createdUser); err != nil {
		app.internalServerError(w, r, err)
	}
}

// createTokenHandler godoc
//
//	@Summary		Creates a token
//	@Description	Creates a token for a user
//	@Tags			authentication
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateUserTokenPayload	true	"User credentials"
//	@Success		200		{string}	string					"Token"
//	@Failure		400		{object}	error
//	@Failure		401		{object}	error
//	@Failure		500		{object}	error
//	@Router			/authentication/token [post]
func (app *application) createToken(w http.ResponseWriter, r *http.Request) {
	var payload CreateUserTokenPayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(&payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	// Get user by email
	user, err := app.repository.User.GetByEmail(r.Context(), payload.Email)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			app.unauthorizedResponse(w, r, fmt.Errorf("invalid username or password"))
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	// Check if password matches
	matches, err := user.Password.Matches(payload.Password)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	if !matches {
		app.unauthorizedResponse(w, r, fmt.Errorf("invalid username or password"))
		return
	}

	// Validate token
	claims := jwt.MapClaims{
		"sub": strconv.FormatInt(user.ID, 10),
		"exp": time.Now().Add(app.config.auth.token.exp).Unix(),
		"iat": time.Now().Unix(),
		"nbf": time.Now().Unix(),
		"iss": app.config.auth.token.iss,
		"aud": app.config.auth.token.iss,
	}

	token, err := app.authenticator.GenerateToken(claims)
	if err != nil {
		app.internalServerError(w, r, err)
	}

	if err := app.jsonResponse(w, http.StatusCreated, token); err != nil {
		app.internalServerError(w, r, err)
	}

}
