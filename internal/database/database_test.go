package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
)

// Ordem das colunas assumida (padrão do curso):
//   users:  id, created_at, updated_at, email, hashed_password
//   chirps: id, created_at, updated_at, body, user_id
// Se o seu schema tiver outra ordem, ajuste os NewRows abaixo.

func newTestQueries(t *testing.T) (*Queries, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("erro ao criar sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return New(db), mock
}

func TestCreateUser(t *testing.T) {
	q, mock := newTestQueries(t)

	id := uuid.New()
	now := time.Now()

	mock.ExpectQuery("INSERT INTO users").
		WithArgs("lamine@example.com", "hash123").
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "created_at", "updated_at", "email", "hashed_password"},
		).AddRow(id, now, now, "lamine@example.com", "hash123"))

	user, err := q.CreateUser(context.Background(), CreateUserParams{
		Email:          "lamine@example.com",
		HashedPassword: "hash123",
	})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if user.ID != id {
		t.Errorf("ID = %v; esperado %v", user.ID, id)
	}
	if user.Email != "lamine@example.com" {
		t.Errorf("Email = %q; esperado lamine@example.com", user.Email)
	}
	if user.HashedPassword != "hash123" {
		t.Errorf("HashedPassword = %q; esperado hash123", user.HashedPassword)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetUserByEmail(t *testing.T) {
	q, mock := newTestQueries(t)

	id := uuid.New()
	now := time.Now()

	mock.ExpectQuery("SELECT .* FROM users").
		WithArgs("lamine@example.com").
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "created_at", "updated_at", "email", "hashed_password"},
		).AddRow(id, now, now, "lamine@example.com", "hash123"))

	user, err := q.GetUserByEmail(context.Background(), "lamine@example.com")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if user.ID != id || user.Email != "lamine@example.com" {
		t.Errorf("usuário inesperado: %+v", user)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGetUserByEmail_NaoEncontrado(t *testing.T) {
	q, mock := newTestQueries(t)

	mock.ExpectQuery("SELECT .* FROM users").
		WithArgs("ninguem@example.com").
		WillReturnError(sql.ErrNoRows)

	_, err := q.GetUserByEmail(context.Background(), "ninguem@example.com")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("erro = %v; esperado sql.ErrNoRows", err)
	}
}

func TestCreateChirp(t *testing.T) {
	q, mock := newTestQueries(t)

	chirpID := uuid.New()
	userID := uuid.New()
	now := time.Now()

	mock.ExpectQuery("INSERT INTO chirps").
		WithArgs("hello chirpy", userID).
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "created_at", "updated_at", "body", "user_id"},
		).AddRow(chirpID, now, now, "hello chirpy", userID))

	chirp, err := q.CreateChirp(context.Background(), CreateChirpParams{
		Body:   "hello chirpy",
		UserID: userID,
	})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if chirp.ID != chirpID {
		t.Errorf("ID = %v; esperado %v", chirp.ID, chirpID)
	}
	if chirp.Body != "hello chirpy" {
		t.Errorf("Body = %q; esperado %q", chirp.Body, "hello chirpy")
	}
	if chirp.UserID != userID {
		t.Errorf("UserID = %v; esperado %v", chirp.UserID, userID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSelectAllChirps(t *testing.T) {
	q, mock := newTestQueries(t)

	userID := uuid.New()
	now := time.Now()

	rows := sqlmock.NewRows(
		[]string{"id", "created_at", "updated_at", "body", "user_id"},
	).
		AddRow(uuid.New(), now, now, "primeiro", userID).
		AddRow(uuid.New(), now, now, "segundo", userID)

	mock.ExpectQuery("SELECT .* FROM chirps").WillReturnRows(rows)

	chirps, err := q.SelectAllChirps(context.Background())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(chirps) != 2 {
		t.Fatalf("len(chirps) = %d; esperado 2", len(chirps))
	}
	if chirps[0].Body != "primeiro" || chirps[1].Body != "segundo" {
		t.Errorf("bodies inesperados: %q, %q", chirps[0].Body, chirps[1].Body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestSelectAllChirps_Vazio(t *testing.T) {
	q, mock := newTestQueries(t)

	mock.ExpectQuery("SELECT .* FROM chirps").WillReturnRows(sqlmock.NewRows(
		[]string{"id", "created_at", "updated_at", "body", "user_id"},
	))

	chirps, err := q.SelectAllChirps(context.Background())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(chirps) != 0 {
		t.Errorf("len(chirps) = %d; esperado 0", len(chirps))
	}
}

func TestSelectChirp(t *testing.T) {
	q, mock := newTestQueries(t)

	chirpID := uuid.New()
	userID := uuid.New()
	now := time.Now()

	mock.ExpectQuery("SELECT .* FROM chirps").
		WithArgs(chirpID).
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "created_at", "updated_at", "body", "user_id"},
		).AddRow(chirpID, now, now, "meu chirp", userID))

	chirp, err := q.SelectChirp(context.Background(), chirpID)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if chirp.ID != chirpID || chirp.Body != "meu chirp" {
		t.Errorf("chirp inesperado: %+v", chirp)
	}
}

func TestSelectChirp_NaoEncontrado(t *testing.T) {
	q, mock := newTestQueries(t)
	id := uuid.New()

	mock.ExpectQuery("SELECT .* FROM chirps").
		WithArgs(id).
		WillReturnError(sql.ErrNoRows)

	_, err := q.SelectChirp(context.Background(), id)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("erro = %v; esperado sql.ErrNoRows", err)
	}
}

func TestDeleteAllUsers(t *testing.T) {
	q, mock := newTestQueries(t)

	mock.ExpectExec("DELETE FROM users").
		WillReturnResult(sqlmock.NewResult(0, 3))

	if err := q.DeleteAllUsers(context.Background()); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestDeleteAllUsers_Erro(t *testing.T) {
	q, mock := newTestQueries(t)

	mock.ExpectExec("DELETE FROM users").WillReturnError(errors.New("falha no banco"))

	if err := q.DeleteAllUsers(context.Background()); err == nil {
		t.Fatal("esperava erro, veio nil")
	}
}
