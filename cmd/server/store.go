package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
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
type database struct {
	Users map[string]User `json:"users"`
	EmailIndex map[string]string `json:"emailIndex"`
	Conversations map[string]Conversation `json:"conversations"`
	Messages map[string][]Message `json:"messages"`
}
type store struct { mu sync.RWMutex; path string; db database }

func openStore(path string) (*store, error) {
	s := &store{path:path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(raw, &s.db); err != nil { return nil, err }
	} else if !errors.Is(err, os.ErrNotExist) { return nil, err }
	if s.db.Users == nil { s.db.Users = map[string]User{} }
	if s.db.EmailIndex == nil { s.db.EmailIndex = map[string]string{} }
	if s.db.Conversations == nil { s.db.Conversations = map[string]Conversation{} }
	if s.db.Messages == nil { s.db.Messages = map[string][]Message{} }
	return s, nil
}
func (s *store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil { return err }
	raw, err := json.MarshalIndent(s.db, "", "  "); if err != nil { return err }
	tmp := s.path + ".tmp"
	if err = os.WriteFile(tmp, raw, 0600); err != nil { return err }
	return os.Rename(tmp, s.path)
}
func (s *store) createUser(u User) error {
	s.mu.Lock(); defer s.mu.Unlock()
	if _, exists := s.db.EmailIndex[u.Email]; exists { return errors.New("email already registered") }
	s.db.Users[u.ID] = u; s.db.EmailIndex[u.Email] = u.ID
	return s.persistLocked()
}
func (s *store) userByEmail(email string) (User, bool) {
	s.mu.RLock(); defer s.mu.RUnlock()
	id, ok := s.db.EmailIndex[email]; if !ok { return User{}, false }
	u, ok := s.db.Users[id]; return u, ok
}
func (s *store) user(id string) (User, bool) {
	s.mu.RLock(); defer s.mu.RUnlock(); u, ok := s.db.Users[id]; return u, ok
}
func (s *store) createConversation(c Conversation) error {
	s.mu.Lock(); defer s.mu.Unlock()
	for _, id := range c.Participants { if _, ok := s.db.Users[id]; !ok { return errors.New("participant not found") } }
	s.db.Conversations[c.ID] = c
	return s.persistLocked()
}
func (s *store) conversationsFor(userID string) []Conversation {
	s.mu.RLock(); defer s.mu.RUnlock()
	out := []Conversation{}
	for _, c := range s.db.Conversations {
		for _, id := range c.Participants { if id == userID { out = append(out, c); break } }
	}
	sort.Slice(out, func(i,j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}
func (s *store) conversation(id string) (Conversation, bool) {
	s.mu.RLock(); defer s.mu.RUnlock(); c, ok := s.db.Conversations[id]; return c, ok
}
func (s *store) addMessage(m Message) error {
	s.mu.Lock(); defer s.mu.Unlock()
	c, ok := s.db.Conversations[m.ConversationID]; if !ok { return errors.New("conversation not found") }
	member := false; for _, id := range c.Participants { if id == m.SenderID { member = true; break } }
	if !member { return errors.New("not a conversation member") }
	s.db.Messages[m.ConversationID] = append(s.db.Messages[m.ConversationID], m)
	c.UpdatedAt = m.CreatedAt; s.db.Conversations[c.ID] = c
	return s.persistLocked()
}
func (s *store) messages(conversationID string, before time.Time) []Message {
	s.mu.RLock(); defer s.mu.RUnlock()
	all := s.db.Messages[conversationID]; out := make([]Message,0,len(all))
	for _, m := range all { if before.IsZero() || m.CreatedAt.Before(before) { out = append(out,m) } }
	if len(out)>100 { out=out[len(out)-100:] }
	return out
}

 
// deleteUser removes the account, its authored messages, and its membership in conversations.
// Conversations with fewer than two remaining participants are removed entirely.
func (s *store) deleteUser(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u,ok:=s.db.Users[userID]
	if !ok { return errors.New("user not found") }
	// Keep a deep copy so a failed disk write cannot leave the in-memory store half-mutated.
	raw,err:=json.Marshal(s.db)
	if err!=nil { return err }
	var previous database
	if err=json.Unmarshal(raw,&previous); err!=nil { return err }

	delete(s.db.Users,userID)
	delete(s.db.EmailIndex,u.Email)
	for id,c:=range s.db.Conversations {
		participants:=make([]string,0,len(c.Participants))
		for _,pid:=range c.Participants { if pid!=userID { participants=append(participants,pid) } }
		if len(participants)<2 {
			delete(s.db.Conversations,id)
			delete(s.db.Messages,id)
			continue
		}
		c.Participants=participants
		s.db.Conversations[id]=c
	}
	for id,messages:=range s.db.Messages {
		kept:=make([]Message,0,len(messages))
		for _,m:=range messages { if m.SenderID!=userID { kept=append(kept,m) } }
		s.db.Messages[id]=kept
	}
	if err=s.persistLocked(); err!=nil {
		s.db=previous
		return err
	}
	return nil
}
