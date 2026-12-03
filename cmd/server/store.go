package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/lib/pq"
)

type User struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Email string `json:"email"`
	PasswordHash string `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	EmailVerified bool `json:"emailVerified"`
}
type Conversation struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Participants []string `json:"participants"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type Message struct {
	ID string `json:"id"`
	ConversationID string `json:"conversationId"`
	SenderID string `json:"senderId"`
	SenderName string `json:"senderName"`
	Body string `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type SupportRequest struct {
	ID string
	UserID string
	Category string
	Details string
	CreatedAt time.Time
}

type store struct { db *sql.DB }

func openStore(connectionString string) (*store, error) {
	if connectionString == "" { return nil, errors.New("DATABASE_URL is required") }
	db, err := sql.Open("postgres", connectionString)
	if err != nil { return nil, fmt.Errorf("open postgres: %w", err) }
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil { db.Close(); return nil, fmt.Errorf("connect to postgres: %w", err) }
	s := &store{db:db}
	if err = s.migrate(ctx); err != nil { db.Close(); return nil, err }
	return s,nil
}
func (s *store) Close() error { return s.db.Close() }
func (s *store) migrate(ctx context.Context) error {
	statements := []string{
		"CREATE SCHEMA IF NOT EXISTS cloud_messaging",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.users (id TEXT PRIMARY KEY, name TEXT NOT NULL, email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL, email_verified BOOLEAN NOT NULL DEFAULT TRUE)",
		"ALTER TABLE cloud_messaging.users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT TRUE",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.auth_tokens (token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES cloud_messaging.users(id) ON DELETE CASCADE, purpose TEXT NOT NULL, expires_at TIMESTAMPTZ NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW())",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_auth_tokens_user_purpose_idx ON cloud_messaging.auth_tokens(user_id, purpose)",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.conversations (id TEXT PRIMARY KEY, title TEXT NOT NULL, participants TEXT[] NOT NULL, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL)",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.messages (id TEXT PRIMARY KEY, conversation_id TEXT NOT NULL REFERENCES cloud_messaging.conversations(id) ON DELETE CASCADE, sender_id TEXT NOT NULL REFERENCES cloud_messaging.users(id), sender_name TEXT NOT NULL, body TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL)",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_conversations_participants_idx ON cloud_messaging.conversations USING GIN(participants)",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_messages_conversation_created_idx ON cloud_messaging.messages(conversation_id, created_at DESC)",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.support_requests (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES cloud_messaging.users(id) ON DELETE CASCADE, category TEXT NOT NULL, details TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', created_at TIMESTAMPTZ NOT NULL)",
		"ALTER TABLE cloud_messaging.support_requests ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'open'",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_support_requests_status_idx ON cloud_messaging.support_requests(status)",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_support_requests_created_idx ON cloud_messaging.support_requests(created_at DESC)",
	}
	for _, q := range statements { if _,err:=s.db.ExecContext(ctx,q); err!=nil { return fmt.Errorf("migrate messaging schema: %w",err) } }
	return nil
}
func (s *store) createUser(u User) error {
	_,err:=s.db.Exec("INSERT INTO cloud_messaging.users(id,name,email,password_hash,created_at,email_verified) VALUES($1,$2,$3,$4,$5,FALSE)",u.ID,u.Name,u.Email,u.PasswordHash,u.CreatedAt)
	if pqErr,ok:=err.(*pq.Error); ok && pqErr.Code=="23505" { return errors.New("email already registered") }
	return err
}
func scanUser(row *sql.Row) (User,bool) {
	var u User
	err:=row.Scan(&u.ID,&u.Name,&u.Email,&u.PasswordHash,&u.CreatedAt,&u.EmailVerified)
	if err!=nil { if err!=sql.ErrNoRows { log.Printf("read user: %v",err) }; return User{},false }
	return u,true
}
func (s *store) userByEmail(email string) (User,bool) {
	return scanUser(s.db.QueryRow("SELECT id,name,email,password_hash,created_at,email_verified FROM cloud_messaging.users WHERE email=$1",email))
}
func (s *store) user(id string) (User,bool) {
	return scanUser(s.db.QueryRow("SELECT id,name,email,password_hash,created_at,email_verified FROM cloud_messaging.users WHERE id=$1",id))
}
func (s *store) allUsers() []User {
	rows,err:=s.db.Query("SELECT id,name,email,password_hash,created_at,email_verified FROM cloud_messaging.users ORDER BY created_at DESC")
	if err!=nil { log.Printf("list users: %v",err); return []User{} }
	defer rows.Close()
	out:=[]User{}
	for rows.Next() { var u User; if err:=rows.Scan(&u.ID,&u.Name,&u.Email,&u.PasswordHash,&u.CreatedAt,&u.EmailVerified); err!=nil { log.Printf("scan user: %v",err); return []User{} }; out=append(out,u) }
	if err:=rows.Err(); err!=nil { log.Printf("iterate users: %v",err); return []User{} }
	return out
}
func (s *store) createConversation(c Conversation) error {
	var count int
	if err:=s.db.QueryRow("SELECT COUNT(*) FROM cloud_messaging.users WHERE id = ANY($1)",pq.Array(c.Participants)).Scan(&count); err!=nil { return err }
	if count!=len(c.Participants) { return errors.New("participant not found") }
	_,err:=s.db.Exec("INSERT INTO cloud_messaging.conversations(id,title,participants,created_at,updated_at) VALUES($1,$2,$3,$4,$5)",c.ID,c.Title,pq.Array(c.Participants),c.CreatedAt,c.UpdatedAt)
	return err
}
func (s *store) conversationsFor(userID string) []Conversation {
	rows,err:=s.db.Query("SELECT id,title,participants,created_at,updated_at FROM cloud_messaging.conversations WHERE $1=ANY(participants) ORDER BY updated_at DESC",userID)
	if err!=nil { log.Printf("list conversations: %v",err); return []Conversation{} }
	defer rows.Close()
	out:=[]Conversation{}
	for rows.Next() { var c Conversation; if err:=rows.Scan(&c.ID,&c.Title,pq.Array(&c.Participants),&c.CreatedAt,&c.UpdatedAt); err!=nil { log.Printf("scan conversation: %v",err); return []Conversation{} }; out=append(out,c) }
	if err:=rows.Err(); err!=nil { log.Printf("iterate conversations: %v",err); return []Conversation{} }
	return out
}
func (s *store) conversation(id string) (Conversation,bool) {
	var c Conversation
	err:=s.db.QueryRow("SELECT id,title,participants,created_at,updated_at FROM cloud_messaging.conversations WHERE id=$1",id).Scan(&c.ID,&c.Title,pq.Array(&c.Participants),&c.CreatedAt,&c.UpdatedAt)
	if err!=nil { if err!=sql.ErrNoRows { log.Printf("read conversation: %v",err) }; return Conversation{},false }
	return c,true
}
func (s *store) addMessage(m Message) error {
	tx,err:=s.db.Begin()
	if err!=nil { return err }
	defer func() { _ = tx.Rollback() }()
	var member bool
	err=tx.QueryRow("SELECT EXISTS(SELECT 1 FROM cloud_messaging.conversations WHERE id=$1 AND $2=ANY(participants))",m.ConversationID,m.SenderID).Scan(&member)
	if err!=nil { return err }
	if !member { return errors.New("not a conversation member") }
	_,err=tx.Exec("INSERT INTO cloud_messaging.messages(id,conversation_id,sender_id,sender_name,body,created_at) VALUES($1,$2,$3,$4,$5,$6)",m.ID,m.ConversationID,m.SenderID,m.SenderName,m.Body,m.CreatedAt)
	if err!=nil { return err }
	_,err=tx.Exec("UPDATE cloud_messaging.conversations SET updated_at=$1 WHERE id=$2",m.CreatedAt,m.ConversationID)
	if err!=nil { return err }
	return tx.Commit()
}
func (s *store) messages(conversationID string, before time.Time) []Message {
	var rows *sql.Rows
	var err error
	if before.IsZero() {
		rows,err=s.db.Query("SELECT id,conversation_id,sender_id,sender_name,body,created_at FROM (SELECT id,conversation_id,sender_id,sender_name,body,created_at FROM cloud_messaging.messages WHERE conversation_id=$1 ORDER BY created_at DESC LIMIT 100) recent ORDER BY created_at ASC",conversationID)
	} else {
		rows,err=s.db.Query("SELECT id,conversation_id,sender_id,sender_name,body,created_at FROM (SELECT id,conversation_id,sender_id,sender_name,body,created_at FROM cloud_messaging.messages WHERE conversation_id=$1 AND created_at<$2 ORDER BY created_at DESC LIMIT 100) recent ORDER BY created_at ASC",conversationID,before)
	}
	if err!=nil { log.Printf("list messages: %v",err); return []Message{} }
	defer rows.Close()
	out:=[]Message{}
	for rows.Next() { var m Message; if err:=rows.Scan(&m.ID,&m.ConversationID,&m.SenderID,&m.SenderName,&m.Body,&m.CreatedAt); err!=nil { log.Printf("scan message: %v",err); return []Message{} }; out=append(out,m) }
	if err:=rows.Err(); err!=nil { log.Printf("iterate messages: %v",err); return []Message{} }
	return out
}

func (s *store) saveAuthToken(ctx context.Context, userID, hash, purpose string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO cloud_messaging.auth_tokens(token_hash,user_id,purpose,expires_at)
		VALUES($1,$2,$3,$4)`, hash, userID, purpose, expires)
	return err
}

func (s *store) consumeAuthToken(ctx context.Context, hash, purpose string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(ctx, `DELETE FROM cloud_messaging.auth_tokens
		WHERE token_hash=$1 AND purpose=$2 AND expires_at > NOW() RETURNING user_id`, hash, purpose).Scan(&userID)
	return userID, err
}

func (s *store) markEmailVerified(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE cloud_messaging.users SET email_verified=TRUE WHERE id=$1", userID)
	return err
}

func (s *store) updatePasswordWithToken(ctx context.Context, hash, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer func() { _ = tx.Rollback() }()
	var userID string
	err = tx.QueryRowContext(ctx, `DELETE FROM cloud_messaging.auth_tokens
		WHERE token_hash=$1 AND purpose='reset' AND expires_at > NOW() RETURNING user_id`, hash).Scan(&userID)
	if err != nil { return err }
	if _, err = tx.ExecContext(ctx, "UPDATE cloud_messaging.users SET password_hash=$1 WHERE id=$2", passwordHash, userID); err != nil { return err }
	_, err = tx.ExecContext(ctx, "DELETE FROM cloud_messaging.auth_tokens WHERE user_id=$1 AND purpose='reset'", userID)
	if err != nil { return err }
	return tx.Commit()
}

func (s *store) deleteAuthTokens(ctx context.Context, userID, purpose string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM cloud_messaging.auth_tokens WHERE user_id=$1 AND purpose=$2", userID, purpose)
	return err
}

func (s *store) createSupportRequest(req SupportRequest) error {
	_, err := s.db.Exec(
		"INSERT INTO cloud_messaging.support_requests(id,user_id,category,details,created_at) VALUES($1,$2,$3,$4,$5)",
		req.ID, req.UserID, req.Category, req.Details, req.CreatedAt,
	)
	return err
}
