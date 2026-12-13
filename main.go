package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"sync/atomic"
	"time"

	"github.com/Moeniee/chirpy/internal/auth"
	"github.com/Moeniee/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	platform       string
	secret         string
	polkaKey       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func respondWithJSON(w http.ResponseWriter, code int, payload any) error {
	response, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	w.Write(response)
	return nil
}

func respondWithError(w http.ResponseWriter, code int, msg string) error {
	return respondWithJSON(w, code, map[string]string{"error": msg})
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	platform := os.Getenv("PLATFORM")
	secret := os.Getenv("SECRET")
	polkaKey := os.Getenv("POLKA_KEY")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return
	}
	dbQueries := database.New(db)
	const filepathRoot = "."
	const port = "8080"

	apiCfg := &apiConfig{
		fileserverHits: atomic.Int32{},
		db:             dbQueries,
		platform:       platform,
		secret:         secret,
	}

	fsHandler := http.StripPrefix("/app", http.FileServer(http.Dir(filepathRoot)))

	mux := http.NewServeMux()
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(fsHandler))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(http.StatusText(http.StatusOK)))
	})
	mux.HandleFunc("GET /admin/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(fmt.Sprintf(`<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
		</html>`, int(apiCfg.fileserverHits.Load()))))
	})
	mux.HandleFunc("GET /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		type responseBody struct {
			ID         uuid.UUID `json:"id"`
			Created_at time.Time `json:"created_at"`
			Updated_at time.Time `json:"updated_at"`
			Body       string    `json:"body"`
			User_id    uuid.UUID `json:"user_id"`
		}

		authorIDString := r.URL.Query().Get("author_id")
		sortParam := r.URL.Query().Get("sort")

		var dbChirps []database.Chirp
		var err error

		if authorIDString == "" {
			dbChirps, err = apiCfg.db.SelectAllChirps(r.Context())
		} else {
			authorID, parseErr := uuid.Parse(authorIDString)
			if parseErr != nil {
				respondWithError(w, 400, "Something went wrong")
				return
			}
			dbChirps, err = apiCfg.db.SelectChirpsByAuthor(r.Context(), authorID)
		}
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		if sortParam == "desc" {
			sort.Slice(dbChirps, func(i, j int) bool {
				return dbChirps[i].CreatedAt.After(dbChirps[j].CreatedAt)
			})
		}

		chirps := make([]responseBody, 0, len(dbChirps))
		for _, dbChirp := range dbChirps {
			chirps = append(chirps, responseBody{
				ID:         dbChirp.ID,
				Created_at: dbChirp.CreatedAt,
				Updated_at: dbChirp.UpdatedAt,
				Body:       dbChirp.Body,
				User_id:    dbChirp.UserID,
			})
		}

		respondWithJSON(w, 200, chirps)
	})
	mux.HandleFunc("GET /api/chirps/{chirpID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		chirpIDString := r.PathValue("chirpID")
		chirpID, err := uuid.Parse(chirpIDString)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
		}
		type responseBody struct {
			ID         uuid.UUID `json:"id"`
			Create_at  time.Time `json:"created_at"`
			Updated_at time.Time `json:"updated_at"`
			Body       string    `json:"body"`
			User_id    uuid.UUID `json:"user_id"`
		}

		chirp, err := apiCfg.db.SelectChirp(r.Context(), chirpID)
		if err != nil {
			respondWithError(w, 404, "Something went wrong")
			return
		}
		respondWithJSON(w, 200, responseBody{
			ID:         chirp.ID,
			Create_at:  chirp.CreatedAt,
			Updated_at: chirp.UpdatedAt,
			Body:       chirp.Body,
			User_id:    chirp.UserID,
		})

	})
	mux.HandleFunc("POST /admin/reset", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if apiCfg.platform != "dev" {
			w.WriteHeader(403)
			return
		}
		err := apiCfg.db.DeleteAllUsers(r.Context())
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		apiCfg.fileserverHits.Store(0)
		w.WriteHeader(http.StatusOK)

	})
	mux.HandleFunc("POST /api/chirps", func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		type requestBody struct {
			Body    string    `json:"body"`
			User_id uuid.UUID `json:"user_id"`
		}
		type responseBody struct {
			ID         uuid.UUID `json:"id"`
			Created_at time.Time `json:"created_at"`
			Updated_at time.Time `json:"updated_at"`
			Body       string    `json:"body"`
			User_id    uuid.UUID `json:"user_id"`
		}

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}
		userID, err := auth.ValidateJWT(token, apiCfg.secret)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}
		dat, err := io.ReadAll(r.Body)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		params := requestBody{}
		err = json.Unmarshal(dat, &params)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		if len(params.Body) > 140 {
			respondWithError(w, 400, "Chirp is too long")
			return
		}
		words := regexp.MustCompile(`(?i)(kerfuffle|sharbert|fornax)`)
		text_cleaned := words.ReplaceAllString(params.Body, "****")

		chirp, err := apiCfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   text_cleaned,
			UserID: userID,
		})
		if err != nil {
			respondWithError(w, 422, "Something went wrong")
			return
		}
		respondWithJSON(w, 201, responseBody{
			ID:         chirp.ID,
			Created_at: chirp.CreatedAt,
			Updated_at: chirp.UpdatedAt,
			Body:       chirp.Body,
			User_id:    chirp.UserID,
		})
	})
	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		type requestBody struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type User struct {
			ID          uuid.UUID `json:"id"`
			CreatedAt   time.Time `json:"created_at"`
			UpdatedAt   time.Time `json:"updated_at"`
			Email       string    `json:"email"`
			IsChirpyRed bool      `json:"is_chirpy_red"`
		}

		decoder := json.NewDecoder(r.Body)
		params := requestBody{}
		err := decoder.Decode(&params)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		hash, err := auth.HashPassword(params.Password)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}

		user, err := apiCfg.db.CreateUser(r.Context(), database.CreateUserParams{
			Email:          params.Email,
			HashedPassword: hash,
		})
		if err != nil {
			log.Printf("%s", err)
			respondWithError(w, 500, "Something went wrong")
			return
		}
		respondWithJSON(w, 201, User{
			ID:          uuid.UUID(user.ID),
			CreatedAt:   user.CreatedAt,
			UpdatedAt:   user.UpdatedAt,
			Email:       user.Email,
			IsChirpyRed: user.IsChirpyRed,
		})

	})
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		type requestBody struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type User struct {
			ID           uuid.UUID `json:"id"`
			CreatedAt    time.Time `json:"created_at"`
			UpdatedAt    time.Time `json:"updated_at"`
			Email        string    `json:"email"`
			Token        string    `json:"token"`
			RefreshToken string    `json:"refresh_token"`
			IsChirpyRed  bool      `json:"is_chirpy_red"`
		}

		decoder := json.NewDecoder(r.Body)
		params := requestBody{}
		err := decoder.Decode(&params)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		user, err := apiCfg.db.GetUserByEmail(r.Context(), params.Email)
		if err != nil {
			respondWithError(w, 401, "Incorrect email or password")
			return
		}
		match, err := auth.CheckPasswordHash(params.Password, user.HashedPassword)
		if err != nil {
			respondWithError(w, 401, "incorrect email or password")
			return
		}
		token, err := auth.MakeJWT(user.ID, apiCfg.secret, time.Hour)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}
		refreshToken, err := auth.MakeRefreshToken()
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
		}
		apiCfg.db.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
			Token:     refreshToken,
			UserID:    user.ID,
			ExpiresAt: time.Now().UTC().Add(60 * 24 * time.Hour),
		})
		if match {
			respondWithJSON(w, 200, User{
				ID:           user.ID,
				CreatedAt:    user.CreatedAt,
				UpdatedAt:    user.UpdatedAt,
				Email:        user.Email,
				Token:        token,
				RefreshToken: refreshToken,
				IsChirpyRed:  user.IsChirpyRed,
			})
		} else {
			respondWithError(w, 401, "Incorrect email or password")
			return
		}

	})
	mux.HandleFunc("POST /api/refresh/", func(w http.ResponseWriter, r *http.Request) {
		type responseBody struct {
			Token string `json:"token"`
		}
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		user, err := apiCfg.db.GetUserFromRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		accessToken, err := auth.MakeJWT(user.ID, apiCfg.secret, time.Hour)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}

		respondWithJSON(w, 200, responseBody{
			Token: accessToken,
		})
	})
	mux.HandleFunc("POST /api/revoke/", func(w http.ResponseWriter, r *http.Request) {
		refreshToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		err = apiCfg.db.RevokeRefreshToken(r.Context(), refreshToken)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}

		w.WriteHeader(204)
	})
	mux.HandleFunc("PUT /api/users", func(w http.ResponseWriter, r *http.Request) {
		type requestBody struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type User struct {
			ID          uuid.UUID `json:"id"`
			CreatedAt   time.Time `json:"created_at"`
			UpdatedAt   time.Time `json:"updated_at"`
			Email       string    `json:"email"`
			IsChirpyRed bool      `json:"is_chirpy_red"`
		}

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		userID, err := auth.ValidateJWT(token, apiCfg.secret)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		decoder := json.NewDecoder(r.Body)
		params := requestBody{}
		err = decoder.Decode(&params)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}

		hash, err := auth.HashPassword(params.Password)
		if err != nil {
			respondWithError(w, 500, "Something went wrong")
			return
		}

		dbUser, err := apiCfg.db.UpdateUser(r.Context(), database.UpdateUserParams{
			ID:             userID,
			Email:          params.Email,
			HashedPassword: hash,
		})
		if err != nil {
			respondWithError(w, 500, "Somewthing went wrong")
			return
		}

		respondWithJSON(w, 200, User{
			ID:          dbUser.ID,
			CreatedAt:   dbUser.CreatedAt,
			UpdatedAt:   dbUser.UpdatedAt,
			Email:       dbUser.Email,
			IsChirpyRed: dbUser.IsChirpyRed,
		})

	})
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", func(w http.ResponseWriter, r *http.Request) {
		chirpIDString := r.PathValue("chirpID")
		chirpID, err := uuid.Parse(chirpIDString)
		if err != nil {
			respondWithError(w, 400, "Something went wrong")
			return
		}

		token, err := auth.GetBearerToken(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		userID, err := auth.ValidateJWT(token, apiCfg.secret)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		chirp, err := apiCfg.db.SelectChirp(r.Context(), chirpID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				respondWithError(w, 404, "Chirp not found")
				return
			}
			respondWithError(w, 500, "Something went wrong")
			return
		}

		if chirp.UserID != userID {
			respondWithError(w, 403, "You can't delete this chirp")
			return
		}

		err = apiCfg.db.DeleteChirp(r.Context(), database.DeleteChirpParams{
			ID:     chirpID,
			UserID: userID,
		})
		if err != nil {
			respondWithError(w, 500, "Not found")
			return
		}

		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/polka/webhooks", func(w http.ResponseWriter, r *http.Request) {
		type requestBody struct {
			Event string `json:"event"`
			Data  struct {
				UserID uuid.UUID `json:"user_id"`
			} `json:"data"`
		}

		apiKey, err := auth.GetAPIKey(r.Header)
		if err != nil {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		if apiKey != polkaKey {
			respondWithError(w, 401, "Something went wrong")
			return
		}

		params := requestBody{}
		err = json.NewDecoder(r.Body).Decode(&params)
		if err != nil {
			respondWithError(w, 400, "Something went wrong")
			return
		}

		if params.Event != "user.upgraded" {
			w.WriteHeader(204)
			return
		}

		_, err = apiCfg.db.UpgradeUserToChirpyRed(r.Context(), params.Data.UserID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				respondWithError(w, 404, "Something went wrong")
				return
			}
			respondWithError(w, 500, "Something went wrong")
			return
		}
		w.WriteHeader(204)
	})

	s := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	log.Printf("Serving files from %s on port: %s\n", filepathRoot, port)
	log.Fatal(s.ListenAndServe())
}
