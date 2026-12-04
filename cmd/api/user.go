package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/chumaachike/social/internal/repository"
	"github.com/go-chi/chi/v5"
)

type userKey string

const (
	authUserCtx userKey = "authenticated_user"
	userCtx     userKey = "requested_user"
)

// ActivateUser godoc
//
//	@Summary		Activates/Register a user
//	@Description	Activates/Register a user by invitation token
//	@Tags			users
//	@Produce		json
//	@Param			token	path		string	true	"Invitation token"
//	@Success		204		{string}	string	"User activated"
//	@Failure		404		{object}	error
//	@Failure		500		{object}	error
//	@Security		ApiKeyAuth
//	@Router			/users/activate/{token} [put]
func (app *application) activateUserHandler(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")

	err := app.repository.User.Activate(r.Context(), token)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			app.notFoundResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetUser godoc
//
//	@Summary		Fetches a user profile
//	@Description	Fetches a user profile by ID
//	@Tags			users
//	@Produce		json
//	@Param			userID	path	int	true	"User ID"
//	@Security		ApiKeyAuth
//	@Success		200	{object}	repository.User
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		404	{string}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Security		ApiKeyAuth
//	@Router			/users/{userID} [get]
func (app *application) getUserProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := getUserFromContext(r)
	if !ok {
		app.internalServerError(w, r, errors.New("requested user missing from context"))
		return
	}

	if err := app.jsonResponse(
		w, http.StatusOK, user,
	); err != nil {
		app.internalServerError(w, r, err)
	}
}

// FollowUser godoc
//
//	@Summary		Follow a user
//	@Description	Allows an authenticated user to follow another user
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		204	"No Content"
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		409	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Security		ApiKeyAuth
//	@Router			/users/follow [put]
func (app *application) followUser(w http.ResponseWriter, r *http.Request) {
	user, ok := getAuthenticatedUserFromContext(r)
	if !ok {
		app.unauthorizedResponse(w, r, fmt.Errorf("authentication required"))
		return
	}

	followedUser, ok := getUserFromContext(r)
	if !ok {
		app.badRequestResponse(w, r, fmt.Errorf("user not found"))
		return
	}

	if user.ID == followedUser.ID {
		app.badRequestResponse(w, r, fmt.Errorf("you cannot follow yourself"))
		return
	}

	ctx := r.Context()

	if err := app.repository.Follower.Follow(ctx, user.ID, followedUser.ID); err != nil {
		switch {
		case errors.Is(err, repository.ErrConflict):
			app.conflictResponse(w, r, err)

		case errors.Is(err, repository.ErrNotFound):
			app.notFoundResponse(w, r, errors.New("user not found"))
		default:
			app.internalServerError(w, r, err)
		}

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// UnfollowUser godoc
//
//	@Summary		Unfollow a user
//	@Description	Allows an authenticated user to unfollow another user
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		204	"No Content"
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Security		ApiKeyAuth
//	@Router			/users/unfollow [delete]
func (app *application) unfollowUser(w http.ResponseWriter, r *http.Request) {
	user, ok := getAuthenticatedUserFromContext(r)
	if !ok {
		app.unauthorizedResponse(w, r, fmt.Errorf("authentication required"))
		return
	}
	followedUser, ok := getUserFromContext(r)
	if !ok {
		app.badRequestResponse(w, r, fmt.Errorf("user not found"))
		return
	}

	ctx := r.Context()

	if err := app.repository.Follower.Unfollow(
		ctx,
		user.ID,
		followedUser.ID,
	); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (app *application) userContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := chi.URLParam(r, "userID")

		id, err := strconv.ParseInt(userID, 10, 64)

		if err != nil || id <= 0 {
			app.badRequestResponse(w, r, errors.New("invalid user ID"))
			return
		}

		ctx := r.Context()

		user, err := app.getUser(ctx, id)
		if err != nil {
			switch {
			case errors.Is(err, repository.ErrNotFound):
				app.notFoundResponse(w, r, errors.New("user not found"))
			default:
				app.internalServerError(w, r, err)
			}
			return
		}

		ctx = context.WithValue(ctx, userCtx, user)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func getUserFromContext(r *http.Request) (*repository.User, bool) {
	user, ok := r.Context().Value(userCtx).(*repository.User)
	return user, ok && user != nil
}

func getAuthenticatedUserFromContext(r *http.Request) (*repository.User, bool) {
	user, ok := r.Context().Value(authUserCtx).(*repository.User)
	return user, ok && user != nil
}

func (app *application) getUser(ctx context.Context, userID int64) (*repository.User, error) {
	if !app.config.redisCfg.enabled {
		return app.repository.User.GetByID(ctx, userID)
	}
	// 1. Attempt to retrieve from cache.
	user, err := app.cacheStorage.User.Get(ctx, userID)

	if err == nil && user != nil {
		return user, nil
	}

	// 2. Fall back to PostgreSQL.
	user, err = app.repository.User.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if err := app.cacheStorage.User.Set(ctx, user); err != nil {
		app.logger.Warnw("could not store user in cache", "user_id", userID, "error", err)
	}

	return user, nil
}
