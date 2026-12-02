package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Device struct { Token string `json:"token"`; Platform string `json:"platform"`; UserID string `json:"userId,omitempty"`; CreatedAt time.Time `json:"createdAt"` }
type Notification struct { Title string `json:"title"`; Body string `json:"body"`; Target string `json:"target"`; Status string `json:"status"`; SuccessCount int `json:"successCount"`; Error string `json:"error,omitempty"`; CreatedAt time.Time `json:"createdAt"` }
type database struct { Devices []Device `json:"devices"`; History []Notification `json:"history"` }
type store struct { mu sync.RWMutex; path string; db database }
func openStore(path string) (*store,error) {
	s:=&store{path:path}; raw,err:=os.ReadFile(path)
	if err==nil { if err=json.Unmarshal(raw,&s.db); err!=nil { return nil,err } } else if !os.IsNotExist(err) { return nil,err }
	if s.db.Devices==nil { s.db.Devices=[]Device{} }; if s.db.History==nil { s.db.History=[]Notification{} }
	return s,nil
}
func (s *store) persist() error {
	if err:=os.MkdirAll(filepath.Dir(s.path),0755); err!=nil { return err }
	raw,err:=json.MarshalIndent(s.db,"","  "); if err!=nil { return err }
	tmp:=s.path+".tmp"; if err=os.WriteFile(tmp,raw,0600); err!=nil { return err }; return os.Rename(tmp,s.path)
}
func (s *store) register(d Device) { s.mu.Lock(); defer s.mu.Unlock(); for i:=range s.db.Devices { if s.db.Devices[i].Token==d.Token { s.db.Devices[i].Platform=d.Platform; s.db.Devices[i].UserID=d.UserID; _=s.persist(); return } }; s.db.Devices=append(s.db.Devices,d); _=s.persist() }
func (s *store) devices() []Device { s.mu.RLock(); defer s.mu.RUnlock(); out:=append([]Device(nil),s.db.Devices...); sort.Slice(out,func(i,j int)bool{return out[i].CreatedAt.After(out[j].CreatedAt)}); return out }
func (s *store) tokens() []string { s.mu.RLock(); defer s.mu.RUnlock(); out:=make([]string,0,len(s.db.Devices)); for _,d:=range s.db.Devices { out=append(out,d.Token) }; return out }
func (s *store) addHistory(n Notification) { s.mu.Lock(); defer s.mu.Unlock(); s.db.History=append(s.db.History,n); if len(s.db.History)>500 { s.db.History=s.db.History[len(s.db.History)-500:] }; _=s.persist() }
func (s *store) history() []Notification { s.mu.RLock(); defer s.mu.RUnlock(); out:=append([]Notification(nil),s.db.History...); for i,j:=0,len(out)-1;i<j;i,j=i+1,j-1 { out[i],out[j]=out[j],out[i] }; return out }
func (s *store) deviceCount() int { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.db.Devices) }
func (s *store) historyCount() int { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.db.History) }
