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
		"CREATE TABLE IF NOT EXISTS cloud_messaging.users (id TEXT PRIMARY KEY, name TEXT NOT NULL, email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL)",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.conversations (id TEXT PRIMARY KEY, title TEXT NOT NULL, participants TEXT[] NOT NULL, created_at TIMESTAMPTZ NOT NULL, updated_at TIMESTAMPTZ NOT NULL)",
		"CREATE TABLE IF NOT EXISTS cloud_messaging.messages (id TEXT PRIMARY KEY, conversation_id TEXT NOT NULL REFERENCES cloud_messaging.conversations(id) ON DELETE CASCADE, sender_id TEXT NOT NULL REFERENCES cloud_messaging.users(id), sender_name TEXT NOT NULL, body TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL)",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_conversations_participants_idx ON cloud_messaging.conversations USING GIN(participants)",
		"CREATE INDEX IF NOT EXISTS cloud_messaging_messages_conversation_created_idx ON cloud_messaging.messages(conversation_id, created_at DESC)",
        "CREATE TABLE IF NOT EXISTS cloud_messaging.reports (id TEXT PRIMARY KEY, reporter_id TEXT REFERENCES cloud_messaging.users(id) ON DELETE SET NULL, target_type TEXT NOT NULL, target_id TEXT NOT NULL, reason TEXT NOT NULL, details TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open', created_at TIMESTAMPTZ NOT NULL)",
        "CREATE INDEX IF NOT EXISTS cloud_messaging_reports_status_created_idx ON cloud_messaging.reports(status, created_at DESC)",
        "INSERT INTO cloud_messaging.users(id,name,email,password_hash,created_at) VALUES('deleted','Deleted account','deleted-account@invalid.local','!disabled!',NOW()) ON CONFLICT (id) DO NOTHING",
	}
	for _, q := range statements { if _,err:=s.db.ExecContext(ctx,q); err!=nil { return fmt.Errorf("migrate messaging schema: %w",err) } }
	return nil
}
func (s *store) createUser(u User) error {
	_,err:=s.db.Exec("INSERT INTO cloud_messaging.users(id,name,email,password_hash,created_at) VALUES($1,$2,$3,$4,$5)",u.ID,u.Name,u.Email,u.PasswordHash,u.CreatedAt)
	if pqErr,ok:=err.(*pq.Error); ok && pqErr.Code=="23505" { return errors.New("email already registered") }
	return err
}
func scanUser(row *sql.Row) (User,bool) {
	var u User
	err:=row.Scan(&u.ID,&u.Name,&u.Email,&u.PasswordHash,&u.CreatedAt)
	if err!=nil { if err!=sql.ErrNoRows { log.Printf("read user: %v",err) }; return User{},false }
	return u,true
}
func (s *store) userByEmail(email string) (User,bool) {
	return scanUser(s.db.QueryRow("SELECT id,name,email,password_hash,created_at FROM cloud_messaging.users WHERE email=$1",email))
}
func (s *store) user(id string) (User,bool) {
	return scanUser(s.db.QueryRow("SELECT id,name,email,password_hash,created_at FROM cloud_messaging.users WHERE id=$1",id))
}
func (s *store) allUsers() []User {
	rows,err:=s.db.Query("SELECT id,name,email,password_hash,created_at FROM cloud_messaging.users WHERE id <> 'deleted' ORDER BY created_at DESC")
	if err!=nil { log.Printf("list users: %v",err); return []User{} }
	defer rows.Close()
	out:=[]User{}
	for rows.Next() { var u User; if err:=rows.Scan(&u.ID,&u.Name,&u.Email,&u.PasswordHash,&u.CreatedAt); err!=nil { log.Printf("scan user: %v",err); return []User{} }; out=append(out,u) }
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


// Report is a user-submitted safety report. Reports are retained when the reporter deletes their account.
type Report struct {
    ID string `json:"id"`
    ReporterID string `json:"reporterId"`
    TargetType string `json:"targetType"`
    TargetID string `json:"targetId"`
    Reason string `json:"reason"`
    Details string `json:"details"`
    Status string `json:"status"`
    CreatedAt time.Time `json:"createdAt"`
}

func (s *store) createReport(r Report) error {
    _, err := s.db.Exec(`INSERT INTO cloud_messaging.reports(id,reporter_id,target_type,target_id,reason,details,status,created_at)
        VALUES($1,$2,$3,$4,$5,$6,'open',$7)`, r.ID, r.ReporterID, r.TargetType, r.TargetID, r.Reason, r.Details, r.CreatedAt)
    return err
}

// deleteAccount anonymizes historical message authors, removes the account from memberships,
// and deletes the user row. A reserved tombstone user preserves message foreign keys.
func (s *store) deleteAccount(userID string) error {
    tx, err := s.db.Begin()
    if err != nil { return err }
    defer func(){ _ = tx.Rollback() }()
    if _, err = tx.Exec(`UPDATE cloud_messaging.messages SET sender_id='deleted', sender_name='Deleted account' WHERE sender_id=$1`, userID); err != nil { return err }
    if _, err = tx.Exec(`UPDATE cloud_messaging.conversations SET participants=array_remove(participants,$1), updated_at=NOW() WHERE $1=ANY(participants)`, userID); err != nil { return err }
    if _, err = tx.Exec(`DELETE FROM cloud_messaging.conversations WHERE cardinality(participants)<2`); err != nil { return err }
    if _, err = tx.Exec(`DELETE FROM cloud_messaging.users WHERE id=$1`, userID); err != nil { return err }
    return tx.Commit()
}
