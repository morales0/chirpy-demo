package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/morales0/chirpy-demo/internal/auth"
	"github.com/morales0/chirpy-demo/internal/database"
)

// This file defined the api config and associated methods

type apiConfig struct {
	fileServerHits atomic.Int32
	db             *database.Queries
	platform       string
	secret         string
}

/*
 * Middleware to count file server hits
 */
func (cfg *apiConfig) middlewareIncrement(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cfg.fileServerHits.Add(1)
		next.ServeHTTP(w, req)
	})
}

/*
 * Handler that displays visited metrics
 */
func (cfg *apiConfig) metricsHandler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusOK)
	page := fmt.Sprintf(`
	<html>
	  <body>
	    <h1>Welcome, Chirpy Admin</h1>
	    <p>Chirpy has been visited %d times!</p>
	  </body>
	</html>`,
		cfg.fileServerHits.Load())

	w.Write([]byte(page))
}

/*
 * Handler that resets the system. Only accessible in dev environments.
 */
func (cfg *apiConfig) resetHandler(w http.ResponseWriter, req *http.Request) {
	if cfg.platform != "dev" {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	// Restore server hit count
	cfg.fileServerHits.Store(0)
	// Delete all users
	cfg.db.DeleteAllUsers(req.Context())

	w.WriteHeader(http.StatusOK)
}

/*
 * Handler for validating a user login.
 * If expires in seconds is provided, use it, unless it is longer than an hour,
 * in which case, use the default of 1 hour
 */
func (cfg *apiConfig) loginHandler(w http.ResponseWriter, req *http.Request) {
	// Read in the email and password
	type ReqPayload struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(req.Body)
	var payload ReqPayload
	if err := decoder.Decode(&payload); err != nil {
		respondWithError(w, "Error fetching user", err, http.StatusInternalServerError)
		return
	}
	email := payload.Email
	password := payload.Password

	// Look up user by email
	user, err := cfg.db.GetUserByEmail(req.Context(), email)
	if err != nil {
		respondWithError(w, "Error fetching user", err, http.StatusInternalServerError)
		return
	}
	hashedPassword := user.HashedPassword
	// Compare the password with the stored hash
	match, err := auth.CheckPasswordHash(password, hashedPassword)
	if err != nil {
		respondWithError(w, "Error checking hash", err, http.StatusInternalServerError)
		return
	}
	// Return a 401 if they don't
	if !match {
		respondWithError(w, "Incorrect password", nil, http.StatusUnauthorized)
		return
	}
	jwt, err := auth.MakeJWT(user.ID, cfg.secret, time.Hour)
	if err != nil {
		respondWithError(w, "Error creating JWT", err, http.StatusInternalServerError)
		return
	}

	refreshToken := auth.MakeRefreshToken()

	// Save refresh token in database
	params := database.SaveNewRefreshTokenParams{
		Token:     refreshToken,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(time.Hour * 24 * 60),
	}

	if _, err := cfg.db.SaveNewRefreshToken(req.Context(), params); err != nil {
		respondWithError(w, "Error creating refresh token", err, http.StatusInternalServerError)
		return
	}
	// Return a 200 with the user resource excluding the password
	type RespPayload struct {
		ID           uuid.UUID `json:"id"`
		CreatedAt    string    `json:"created_at"`
		UpdatedAt    string    `json:"updated_at"`
		Email        string    `json:"email"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
	}
	resp := RespPayload{
		ID:           user.ID,
		CreatedAt:    user.CreatedAt.String(),
		UpdatedAt:    user.UpdatedAt.String(),
		Email:        user.Email,
		Token:        jwt,
		RefreshToken: refreshToken,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		respondWithError(w, "Error creating response payload", err, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

/*
 * Handler for createing a user.
 */
func (cfg *apiConfig) createUserHandler(w http.ResponseWriter, req *http.Request) {
	// Load the email from the body of the request
	type ReqPayload struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	var reqPayload ReqPayload
	decoder := json.NewDecoder(req.Body)
	err := decoder.Decode(&reqPayload)
	if err != nil {
		respondWithError(w, "Unable to decode payload", err, http.StatusBadRequest)
		return
	}
	email := reqPayload.Email
	password := reqPayload.Password
	hashed, err := auth.HashPassword(password)
	if err != nil {
		respondWithError(w, "Error hashing password", err, http.StatusInternalServerError)
		return
	}

	// Call the CreateUser function
	userParams := database.CreateUserParams{
		Email:          email,
		HashedPassword: hashed,
	}
	newUser, err := cfg.db.CreateUser(req.Context(), userParams)
	if err != nil {
		respondWithError(w, "Error trying to create the user", err, http.StatusInternalServerError)
		return
	}

	// If successful, return the response payload
	type RespPayload struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt string    `json:"created_at"`
		UpdatedAt string    `json:"updated_at"`
		Email     string    `json:"email"`
	}
	resp := RespPayload{
		ID:        newUser.ID,
		CreatedAt: newUser.CreatedAt.String(),
		UpdatedAt: newUser.UpdatedAt.String(),
		Email:     newUser.Email,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		respondWithError(w, "Error creating response payload", err, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	w.Write(data)
}

/*
 * Handler for creating a chirp
 */
func (cfg *apiConfig) chirpHandler(w http.ResponseWriter, req *http.Request) {
	token, err := auth.GetBearerToken(req.Header)
	if err != nil {
		respondWithError(w, "No Bearer token found", err, http.StatusUnauthorized)
		return
	}

	userId, err := auth.ValidateJWT(token, cfg.secret)
	if err != nil {
		respondWithError(w, "Unable to validate token", err, http.StatusUnauthorized)
		return
	}

	// Read body and user_id from request
	type ReqPayload struct {
		Body string `json:"body"`
	}
	var reqPayload ReqPayload
	decoder := json.NewDecoder(req.Body)
	decodeErr := decoder.Decode(&reqPayload)
	if decodeErr != nil {
		respondWithError(w, "Unable to decode payload", err, http.StatusBadRequest)
		return
	}

	// Validate the chirp
	chirp := string(reqPayload.Body)
	if len(chirp) > 140 {
		respondWithError(w, "Chirp is too long", err, http.StatusBadRequest)
		return
	}
	chirp = censorProfanity(chirp)
	// If valid, save the chirp in the database
	params := database.CreateChirpParams{
		UserID: userId,
		Body:   chirp,
	}
	savedChirp, err := cfg.db.CreateChirp(req.Context(), params)
	if err != nil {
		respondWithError(w, "Error trying to save chirp", err, http.StatusInternalServerError)
		return
	}
	// Create response data
	type RespPayload struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt string    `json:"created_at"`
		UpdatedAt string    `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}
	response := RespPayload{
		ID:        savedChirp.ID,
		CreatedAt: savedChirp.CreatedAt.String(),
		UpdatedAt: savedChirp.UpdatedAt.String(),
		Body:      savedChirp.Body,
		UserID:    savedChirp.UserID,
	}
	data, err := json.Marshal(response)
	if err != nil {
		respondWithError(w, "Error creating response", err, http.StatusInternalServerError)
		return
	}
	// Return
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	w.Write(data)
}

func (cfg *apiConfig) getChirpsHandler(w http.ResponseWriter, req *http.Request) {
	// Fetch them from the database
	chirps, err := cfg.db.FetchAllChirpsOrderedByCreatedAsc(req.Context())
	if err != nil {
		respondWithError(w, "Error fetching chirps", err, http.StatusInternalServerError)
	}

	type RespPayload struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt string    `json:"created_at"`
		UpdatedAt string    `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}
	var jsonChirps []RespPayload
	for _, chirp := range chirps {
		jsonChirp := RespPayload{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt.String(),
			UpdatedAt: chirp.UpdatedAt.String(),
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		}

		jsonChirps = append(jsonChirps, jsonChirp)
	}
	data, err := json.Marshal(jsonChirps)

	// Return the array
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (cfg *apiConfig) getChirpHandler(w http.ResponseWriter, req *http.Request) {
	// Get the id from the path
	pathId := req.PathValue("chirpId")
	id, err := uuid.Parse(pathId)
	if err != nil {
		respondWithError(w, "Invalid chirp id", err, http.StatusBadRequest)
		return
	}

	// Fetch the chirp from the database
	chirp, err := cfg.db.GetChirp(req.Context(), id)
	if err != nil {
		respondWithError(w, "Failed to fetch chirp", err, http.StatusNotFound)
		return
	}

	// Return the data
	type RespPayload struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt string    `json:"created_at"`
		UpdatedAt string    `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}
	chirpData := RespPayload{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt.String(),
		UpdatedAt: chirp.UpdatedAt.String(),
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}
	data, err := json.Marshal(chirpData)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (cfg *apiConfig) refreshHandler(w http.ResponseWriter, req *http.Request) {
	// Get bearer header
	bearer, err := auth.GetBearerToken(req.Header)
	if err != nil {
		respondWithError(w, "Did not find authorization bearer token", nil, http.StatusBadRequest)
		return
	}
	// Search the refresh token in the db
	dbRefreshToken, err := cfg.db.FindRefreshToken(req.Context(), bearer)
	// Return 401 if it doesn't exist
	if err != nil {
		respondWithError(w, "An error occurred searching the token", err, http.StatusInternalServerError)
		return
	}
	// Return 401 if revoked
	if dbRefreshToken.RevokedAt.Valid {
		respondWithError(w, "This token was revoked", err, http.StatusUnauthorized)
		return
	}
	// Create a new access token for the user
	userId := dbRefreshToken.UserID
	newAccessToken, err := auth.MakeJWT(userId, cfg.secret, time.Hour)
	if err != nil {
		respondWithError(w, "An error occurred creating an access token", err, http.StatusInternalServerError)
		return
	}
	// Return the token
	type ResponsePayload struct {
		Token string `json:"token"`
	}
	payload := ResponsePayload{
		Token: newAccessToken,
	}
	response, err := json.Marshal(payload)
	if err != nil {
		respondWithError(w, "An error occurred preparing the access token", err, http.StatusInternalServerError)
		return
	}
	respondWithJson(w, response, http.StatusOK)
}
func (cfg *apiConfig) revokeHandler(w http.ResponseWriter, req *http.Request) {
	// Get bearer header
	bearer, err := auth.GetBearerToken(req.Header)
	if err != nil {
		respondWithError(w, "Did not find authorization bearer token", nil, http.StatusBadRequest)
		return
	}

	// Revoke the token
	if _, err := cfg.db.RevokeRefreshToken(req.Context(), bearer); err != nil {
		respondWithError(w, "Error revoking the token", err, http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
