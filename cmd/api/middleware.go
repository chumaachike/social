package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/chumaachike/social/internal/repository"
)

func (app *application) AuthTokenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")

		if authHeader == "" {
			app.unauthorizedResponse(w, r, fmt.Errorf("authorization header is missing"))
			return
		}

		parts := strings.Fields(authHeader)

		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			app.unauthorizedResponse(w, r, fmt.Errorf("authorization header is malformed"))
			return
		}

		token := parts[1]

		jwtToken, err := app.authenticator.ValidateToken(token)
		if err != nil {
			app.unauthorizedResponse(w, r, err)
			return
		}

		if jwtToken == nil || !jwtToken.Valid {
			app.unauthorizedResponse(w, r,
				errors.New("invalid token"))
			return
		}

		subject, err := jwtToken.Claims.GetSubject()
		if err != nil {
			app.unauthorizedResponse(w, r, err)
			return
		}

		userID, err := strconv.ParseInt(subject, 10, 64)
		if err != nil || userID <= 0 {
			app.unauthorizedResponse(w, r, errors.New("invalid token subject"))
			return
		}

		ctx := r.Context()

		user, err := app.repository.User.GetByID(ctx, userID)
		if err != nil {
			switch {
			case errors.Is(err, repository.ErrNotFound):
				app.unauthorizedResponse(w, r,
					errors.New("invalid authentication"))
			default:
				app.internalServerError(w, r, err)
			}
			return
		}
		if user == nil {
			app.unauthorizedResponse(w, r,
				errors.New("invalid authentication"))
			return
		}

		ctx = context.WithValue(ctx, authUserCtx, user)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) BasicAuthMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			username, password, ok := r.BasicAuth()

			if !ok {
				app.unauthorizedBasicResponse(w, r,
					errors.New("invalid authorization header"))
				return
			}

			usernameMatch := subtle.ConstantTimeCompare(
				[]byte(username),
				[]byte(app.config.auth.basic.user),
			)

			passwordMatch := subtle.ConstantTimeCompare(
				[]byte(password),
				[]byte(app.config.auth.basic.password),
			)

			if usernameMatch&passwordMatch != 1 {
				app.unauthorizedBasicResponse(w, r,
					errors.New("invalid credentials"))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func (app *application) checkPostOwnership(role string, next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := getAuthenticatedUserFromContext(r)
		if !ok || user == nil {
			app.unauthorizedResponse(w, r,
				fmt.Errorf("invalid user authentication"))
			return
		}

		post, ok := getPostFromCtx(r)
		if !ok {
			app.badRequestResponse(w, r,
				fmt.Errorf("post not found"))
			return
		}

		// Post owners can access their own posts.
		if post.UserID == user.ID {
			next.ServeHTTP(w, r)
			return
		}

		// Check whether the user has sufficient privileges.
		allowed, err := app.checkRolePrecedence(r.Context(), user, role)
		if err != nil {
			app.internalServerError(w, r, err)
			return
		}

		if !allowed {
			app.forbiddenResponse(w, r, fmt.Errorf("insufficient permissions"))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (app *application) checkRolePrecedence(ctx context.Context, user *repository.User, roleName string) (bool, error) {
	role, err := app.repository.Role.GetByName(ctx, roleName)
	if err != nil {
		return false, err
	}
	return user.Role.Level >= role.Level, nil
}

func (app *application) RateLimiterMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("Rate limiter middleware executed")
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if allow, retryAfter := app.rateLimiter.Allow(ip); !allow {
			app.ratelimitexceededresponse(w, r, retryAfter.String())
			return
		}

		next.ServeHTTP(w, r)
	})
}
