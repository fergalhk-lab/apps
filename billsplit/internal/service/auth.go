// billsplit/internal/service/auth.go
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

const usersKey = "users.json"

var (
	ErrInvalidInvite  = errors.New("invalid or already-used invite code")
	ErrUsernameTaken  = errors.New("username already taken")
	ErrBadCredentials = errors.New("invalid username or password")

	ErrInvalidToken       = errors.New("invalid google token")
	ErrNotRegistered      = errors.New("google account is not registered")
	ErrGoogleAccountTaken = errors.New("google account already registered")
	ErrInvalidUsername    = errors.New("invalid username")
	ErrUserNotFound       = errors.New("user not found")
	ErrAlreadyLinked      = errors.New("user is already linked to a google account")
	ErrEmailTaken         = errors.New("email already linked to another user")
)

type Claims struct {
	Username string
	IsAdmin  bool
}

// Session is a freshly issued token together with the lifetime stamped into
// it. Callers that set a session cookie should derive its MaxAge from
// ExpiresIn so the cookie and the token it carries expire together.
type Session struct {
	Token     string
	ExpiresIn time.Duration
	Claims    Claims
}

type AuthService struct {
	store     store.Store
	verifier  GoogleTokenVerifier
	jwtSecret string
	expiry    time.Duration
	logger    *zap.Logger
}

func NewAuthService(s store.Store, verifier GoogleTokenVerifier, jwtSecret string, expiry time.Duration, logger *zap.Logger) *AuthService {
	return &AuthService{
		store:     s,
		verifier:  verifier,
		jwtSecret: jwtSecret,
		expiry:    expiry,
		logger:    logger.Named("service.auth"),
	}
}

func (a *AuthService) Register(ctx context.Context, username, password, inviteCode string) error {
	return withRetry(ctx, a.store, usersKey, a.logger, func(data []byte) ([]byte, error) {
		ud, err := a.unmarshalOrEmpty(data)
		if err != nil {
			return nil, err
		}

		if !a.hasValidInvite(ud, inviteCode) {
			return nil, ErrInvalidInvite
		}
		for _, u := range ud.Users {
			if u.Username == username {
				return nil, ErrUsernameTaken
			}
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}

		isAdmin := a.inviteIsAdmin(ud, inviteCode)
		for i := range ud.Invites {
			if ud.Invites[i].Code == inviteCode {
				ud.Invites[i].Used = true
			}
		}
		ud.Users = append(ud.Users, domain.User{
			Username:     username,
			PasswordHash: string(hash),
			GroupIDs:     []string{},
			IsAdmin:      isAdmin,
		})
		return json.Marshal(ud)
	})
}

func (a *AuthService) Login(ctx context.Context, username, password string) (Session, error) {
	data, _, err := a.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrBadCredentials
	}
	if err != nil {
		return Session{}, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return Session{}, err
	}
	for _, u := range ud.Users {
		if u.Username == username {
			if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
				return Session{}, ErrBadCredentials
			}
			return a.issueToken(Claims{Username: u.Username, IsAdmin: u.IsAdmin})
		}
	}
	return Session{}, ErrBadCredentials
}

// ListUsers returns a summary of every registered user.
func (a *AuthService) ListUsers(ctx context.Context) ([]domain.UserSummary, error) {
	data, _, err := a.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return []domain.UserSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return nil, fmt.Errorf("corrupt users data: %w", err)
	}
	result := make([]domain.UserSummary, len(ud.Users))
	for i, u := range ud.Users {
		result[i] = domain.UserSummary{ID: u.Username, IsAdmin: u.IsAdmin}
	}
	return result, nil
}

func (a *AuthService) VerifyToken(tokenStr string) (Claims, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(a.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return Claims{}, errors.New("invalid token")
	}
	mc, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, errors.New("invalid claims")
	}
	username, ok := mc["username"].(string)
	if !ok || username == "" {
		return Claims{}, errors.New("invalid token claims")
	}
	isAdmin, _ := mc["isAdmin"].(bool)
	return Claims{Username: username, IsAdmin: isAdmin}, nil
}

// Store returns the underlying store for use by other services.
func (a *AuthService) Store() store.Store { return a.store }

// issueToken mints a signed JWT for c and reports the lifetime stamped into it.
func (a *AuthService) issueToken(c Claims) (Session, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"username": c.Username,
		"isAdmin":  c.IsAdmin,
		"exp":      time.Now().Add(a.expiry).Unix(),
	})
	signed, err := token.SignedString([]byte(a.jwtSecret))
	if err != nil {
		return Session{}, err
	}
	return Session{Token: signed, ExpiresIn: a.expiry, Claims: c}, nil
}

func (a *AuthService) unmarshalOrEmpty(data []byte) (domain.UsersData, error) {
	if data == nil {
		return domain.UsersData{}, nil
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return domain.UsersData{}, fmt.Errorf("corrupt users data: %w", err)
	}
	return ud, nil
}

func (a *AuthService) hasValidInvite(ud domain.UsersData, code string) bool {
	for _, inv := range ud.Invites {
		if inv.Code == code && !inv.Used {
			return true
		}
	}
	return false
}

func (a *AuthService) inviteIsAdmin(ud domain.UsersData, code string) bool {
	for _, inv := range ud.Invites {
		if inv.Code == code {
			return inv.IsAdmin
		}
	}
	return false
}

func (a *AuthService) verify(ctx context.Context, idToken string) (GoogleIdentity, error) {
	id, err := a.verifier.Verify(ctx, idToken)
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	if id.Sub == "" {
		return GoogleIdentity{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	}
	return id, nil
}

func userClaims(u domain.User) Claims {
	return Claims{Username: u.Username, IsAdmin: u.IsAdmin}
}

// LoginWithGoogle signs in the user whose stored Google subject matches the
// token. A user that has a linked email but no subject yet is matched by
// verified email on first sign-in, and the subject is stored.
func (a *AuthService) LoginWithGoogle(ctx context.Context, idToken string) (Session, error) {
	id, err := a.verify(ctx, idToken)
	if err != nil {
		return Session{}, err
	}

	data, _, err := a.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrNotRegistered
	}
	if err != nil {
		return Session{}, err
	}
	ud, err := a.unmarshalOrEmpty(data)
	if err != nil {
		return Session{}, err
	}
	for _, u := range ud.Users {
		if u.GoogleSub == id.Sub {
			return a.issueToken(userClaims(u))
		}
	}
	if !id.EmailVerified || id.Email == "" {
		return Session{}, ErrNotRegistered
	}

	var claims Claims
	err = withRetry(ctx, a.store, usersKey, a.logger, func(data []byte) ([]byte, error) {
		ud, err := a.unmarshalOrEmpty(data)
		if err != nil {
			return nil, err
		}
		match := -1
		for i, u := range ud.Users {
			if u.GoogleSub == id.Sub {
				// Another request stored this sub meanwhile.
				claims = userClaims(u)
				return nil, errAlreadyApplied
			}
			if u.GoogleSub == "" && u.GoogleEmail != "" && strings.EqualFold(u.GoogleEmail, id.Email) {
				match = i
			}
		}
		if match < 0 {
			return nil, ErrNotRegistered
		}
		ud.Users[match].GoogleSub = id.Sub
		claims = userClaims(ud.Users[match])
		return json.Marshal(ud)
	})
	if err != nil && !errors.Is(err, errAlreadyApplied) {
		return Session{}, err
	}
	return a.issueToken(claims)
}

// errAlreadyApplied aborts a withRetry mutation whose effect is already stored.
var errAlreadyApplied = errors.New("already applied")

// RegisterWithGoogle creates a user bound to the Google account in idToken,
// consuming inviteCode, and signs them in.
func (a *AuthService) RegisterWithGoogle(ctx context.Context, idToken, username, inviteCode string) (Session, error) {
	id, err := a.verify(ctx, idToken)
	if err != nil {
		return Session{}, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return Session{}, ErrInvalidUsername
	}

	var claims Claims
	err = withRetry(ctx, a.store, usersKey, a.logger, func(data []byte) ([]byte, error) {
		ud, err := a.unmarshalOrEmpty(data)
		if err != nil {
			return nil, err
		}
		if !a.hasValidInvite(ud, inviteCode) {
			return nil, ErrInvalidInvite
		}
		for _, u := range ud.Users {
			if u.Username == username {
				return nil, ErrUsernameTaken
			}
			if u.GoogleSub == id.Sub {
				return nil, ErrGoogleAccountTaken
			}
		}
		isAdmin := a.inviteIsAdmin(ud, inviteCode)
		for i := range ud.Invites {
			if ud.Invites[i].Code == inviteCode {
				ud.Invites[i].Used = true
			}
		}
		u := domain.User{
			Username:    username,
			GroupIDs:    []string{},
			IsAdmin:     isAdmin,
			GoogleSub:   id.Sub,
			GoogleEmail: id.Email,
		}
		ud.Users = append(ud.Users, u)
		claims = userClaims(u)
		return json.Marshal(ud)
	})
	if err != nil {
		return Session{}, err
	}
	return a.issueToken(claims)
}

// LinkGoogleEmail records the Google email an existing user will sign in with.
// The subject is stored on their first Google sign-in.
func (a *AuthService) LinkGoogleEmail(ctx context.Context, username, email string) error {
	return withRetry(ctx, a.store, usersKey, a.logger, func(data []byte) ([]byte, error) {
		ud, err := a.unmarshalOrEmpty(data)
		if err != nil {
			return nil, err
		}
		target := -1
		for i, u := range ud.Users {
			if u.Username == username {
				target = i
			} else if u.GoogleEmail != "" && strings.EqualFold(u.GoogleEmail, email) {
				return nil, ErrEmailTaken
			}
		}
		if target < 0 {
			return nil, ErrUserNotFound
		}
		if ud.Users[target].GoogleSub != "" {
			return nil, ErrAlreadyLinked
		}
		ud.Users[target].GoogleEmail = email
		return json.Marshal(ud)
	})
}
