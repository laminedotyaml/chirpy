package auth

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestCheckPasswordHash(t *testing.T) {
	password1 := "correctPassword123!"
	password2 := "anotherPassword456!"
	hash1, _ := HashPassword(password1)
	hash2, _ := HashPassword(password2)

	tests := []struct {
		name          string
		password      string
		hash          string
		wantErr       bool
		matchPassword bool
	}{
		{
			name:          "Correct password",
			password:      password1,
			hash:          hash1,
			wantErr:       false,
			matchPassword: true,
		},
		{
			name:          "Incorrect password",
			password:      "wrongPassword",
			hash:          hash1,
			wantErr:       false,
			matchPassword: false,
		},
		{
			name:          "Password doesn't match different hash",
			password:      password1,
			hash:          hash2,
			wantErr:       false,
			matchPassword: false,
		},
		{
			name:          "Empty password",
			password:      "",
			hash:          hash1,
			wantErr:       false,
			matchPassword: false,
		},
		{
			name:          "Invalid hash",
			password:      password1,
			hash:          "invalidhash",
			wantErr:       true,
			matchPassword: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match, err := CheckPasswordHash(tt.password, tt.hash)
			if (err != nil) != tt.wantErr {
				t.Errorf("CheckPasswordHash() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && match != tt.matchPassword {
				t.Errorf("CheckPasswordHash() expects %v, got %v", tt.matchPassword, match)
			}
		})
	}
}
func TestHashPassword(t *testing.T) {
	password := "correctPassword123!"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() erro inesperado: %v", err)
	}
	if hash == "" {
		t.Fatal("HashPassword() retornou hash vazio")
	}
	if hash == password {
		t.Error("HashPassword() não pode retornar a senha em texto puro")
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("hash = %q; esperado prefixo $argon2id$", hash)
	}

	// o hash gerado precisa ser aceito por CheckPasswordHash
	match, err := CheckPasswordHash(password, hash)
	if err != nil {
		t.Fatalf("CheckPasswordHash() erro inesperado: %v", err)
	}
	if !match {
		t.Error("CheckPasswordHash() deveria aceitar a senha original")
	}
}

func TestHashPassword_SaltDiferente(t *testing.T) {
	password := "samePassword!"

	hash1, err := HashPassword(password)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	hash2, err := HashPassword(password)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	if hash1 == hash2 {
		t.Error("a mesma senha deveria gerar hashes diferentes (salt aleatório)")
	}
}

func TestMakeJWT(t *testing.T) {
	userID := uuid.New()

	token, err := MakeJWT(userID, "secret", time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() erro inesperado: %v", err)
	}
	if token == "" {
		t.Fatal("MakeJWT() retornou token vazio")
	}
	if parts := strings.Split(token, "."); len(parts) != 3 {
		t.Errorf("token tem %d partes; esperado 3 (header.payload.assinatura)", len(parts))
	}
}

func TestValidateJWT(t *testing.T) {
	userID := uuid.New()
	secret := "correct-secret"

	validToken, err := MakeJWT(userID, secret, time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() erro inesperado: %v", err)
	}
	expiredToken, err := MakeJWT(userID, secret, -time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT() erro inesperado: %v", err)
	}

	// token assinado com HS512: ValidateJWT só aceita HS256
	wrongMethod, err := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		Subject:   userID.String(),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("erro ao criar token HS512: %v", err)
	}

	// token válido na assinatura, mas com subject que não é UUID
	badSubject, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		Subject:   "isso-nao-e-um-uuid",
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("erro ao criar token com subject inválido: %v", err)
	}

	tests := []struct {
		name        string
		tokenString string
		secret      string
		wantUserID  uuid.UUID
		wantErr     bool
	}{
		{
			name:        "Valid token",
			tokenString: validToken,
			secret:      secret,
			wantUserID:  userID,
			wantErr:     false,
		},
		{
			name:        "Wrong secret",
			tokenString: validToken,
			secret:      "wrong-secret",
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Expired token",
			tokenString: expiredToken,
			secret:      secret,
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Invalid token string",
			tokenString: "isso.nao.eumtoken",
			secret:      secret,
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Empty token string",
			tokenString: "",
			secret:      secret,
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Wrong signing method",
			tokenString: wrongMethod,
			secret:      secret,
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
		{
			name:        "Subject is not a UUID",
			tokenString: badSubject,
			secret:      secret,
			wantUserID:  uuid.Nil,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotUserID, err := ValidateJWT(tt.tokenString, tt.secret)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateJWT() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if gotUserID != tt.wantUserID {
				t.Errorf("ValidateJWT() = %v, want %v", gotUserID, tt.wantUserID)
			}
		})
	}
}
func TestGetBearerToken(t *testing.T) {
	tests := []struct {
		name      string
		headers   http.Header
		wantToken string
		wantErr   bool
	}{
		{
			name:      "Valid bearer token",
			headers:   http.Header{"Authorization": []string{"Bearer abc123"}},
			wantToken: "abc123",
			wantErr:   false,
		},
		{
			name:      "Valid token with extra spaces",
			headers:   http.Header{"Authorization": []string{"Bearer    abc123"}},
			wantToken: "abc123",
			wantErr:   false,
		},
		{
			name:      "Missing Authorization header",
			headers:   http.Header{},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Empty Authorization header",
			headers:   http.Header{"Authorization": []string{""}},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Only the Bearer word, no token",
			headers:   http.Header{"Authorization": []string{"Bearer"}},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Bearer with trailing space, no token",
			headers:   http.Header{"Authorization": []string{"Bearer "}},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Only a token, no scheme",
			headers:   http.Header{"Authorization": []string{"abc123"}},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Wrong scheme (Basic)",
			headers:   http.Header{"Authorization": []string{"Basic abc123"}},
			wantToken: "",
			wantErr:   true,
		},
		{
			name:      "Lowercase bearer is rejected",
			headers:   http.Header{"Authorization": []string{"bearer abc123"}},
			wantToken: "",
			wantErr:   false,
		},
		{
			name:      "Too many pieces",
			headers:   http.Header{"Authorization": []string{"Bearer abc 123"}},
			wantToken: "",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GetBearerToken(tt.headers)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetBearerToken() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.wantToken {
				t.Errorf("GetBearerToken() = %q, want %q", got, tt.wantToken)
			}
		})
	}
}
