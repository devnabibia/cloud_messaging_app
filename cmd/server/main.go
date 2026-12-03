package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type server struct { store *store; secret []byte; hub *hub }
type hub struct { mu sync.RWMutex; clients map[string]map[net.Conn]bool; writers map[net.Conn]*sync.Mutex }
func newHub() *hub { return &hub{clients:map[string]map[net.Conn]bool{},writers:map[net.Conn]*sync.Mutex{}} }
func (h *hub) add(conversation string, c net.Conn) { h.mu.Lock(); defer h.mu.Unlock(); if h.clients[conversation]==nil { h.clients[conversation]=map[net.Conn]bool{} }; h.clients[conversation][c]=true; h.writers[c]=&sync.Mutex{} }
func (h *hub) remove(c net.Conn) { h.mu.Lock(); defer h.mu.Unlock(); delete(h.writers,c); for id, clients := range h.clients { delete(clients,c); if len(clients)==0 { delete(h.clients,id) } } }
func (h *hub) broadcast(conversation string, message Message) {
	raw,_:=json.Marshal(map[string]any{"type":"message","message":message})
	type recipient struct { conn net.Conn; lock *sync.Mutex }
	h.mu.RLock(); clients:=make([]recipient,0,len(h.clients[conversation])); for c:=range h.clients[conversation] { clients=append(clients,recipient{conn:c,lock:h.writers[c]}) }; h.mu.RUnlock()
	for _,client:=range clients { if client.lock==nil { continue }; client.lock.Lock(); err:=writeWS(client.conn,raw); client.lock.Unlock(); if err!=nil { _=client.conn.Close(); h.remove(client.conn) } }
}

func main() {
	data,err:=openStore(os.Getenv("DATABASE_URL")); if err!=nil { log.Fatalf("open postgres store: %v",err) }; defer data.Close()
	secret:=os.Getenv("JWT_SECRET"); if len(secret)<32 { log.Fatal("JWT_SECRET must contain at least 32 characters") }
	s:=&server{store:data,secret:[]byte(secret),hub:newHub()}
	mux:=http.NewServeMux()
	mux.HandleFunc("/health",s.health)
	mux.HandleFunc("/api/auth/register",s.register)
	mux.HandleFunc("/api/auth/login",s.login)
	mux.HandleFunc("/api/auth/verification/resend",s.resendVerification)
	mux.HandleFunc("/api/auth/verification/confirm",s.confirmVerification)
	mux.HandleFunc("/api/auth/password/forgot",s.forgotPassword)
	mux.HandleFunc("/api/auth/password/reset",s.resetPassword)
	mux.HandleFunc("/api/me",s.me)
	mux.HandleFunc("/api/support/requests",s.supportRequest)
	mux.HandleFunc("/api/admin/support/requests",s.adminSupportRequests)
	mux.HandleFunc("/api/admin/support/requests/",s.adminSupportRequests)
	mux.HandleFunc("/api/users",s.users)
	mux.HandleFunc("/api/conversations",s.conversations)
	mux.HandleFunc("/api/conversations/",s.conversationRoutes)
	mux.HandleFunc("/ws",s.websocket)
	mux.Handle("/",http.FileServer(http.Dir("web")))
	addr:=":"+env("PORT","8080")
	srv:=&http.Server{Addr:addr,Handler:securityHeaders(rateLimit(mux)),ReadHeaderTimeout:5*time.Second,IdleTimeout:90*time.Second,MaxHeaderBytes:1<<20}
	log.Printf("Cloud Messaging chat server listening on %s",addr)
	log.Fatal(srv.ListenAndServe())
}
func env(k, fallback string) string { if v:=os.Getenv(k); v!="" { return v }; return fallback }
func randomID() string { b:=make([]byte,16); if _,err:=rand.Read(b); err!=nil { panic(err) }; return hex.EncodeToString(b) }
func jsonOut(w http.ResponseWriter,status int,v any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
func fail(w http.ResponseWriter,status int,msg string) { jsonOut(w,status,map[string]string{"error":msg}) }
func decode(r *http.Request,v any) error { defer r.Body.Close(); r.Body=http.MaxBytesReader(nil,r.Body,1<<20); return json.NewDecoder(r.Body).Decode(v) }
func (s *server) health(w http.ResponseWriter,r *http.Request) { ctx,cancel:=context.WithTimeout(r.Context(),2*time.Second); defer cancel(); if err:=s.store.db.PingContext(ctx); err!=nil { fail(w,503,"database unavailable"); return }; jsonOut(w,200,map[string]string{"status":"ok","service":"cloud-messaging-chat","database":"connected"}) }

// PBKDF2-HMAC-SHA256 keeps password verification self-contained without an external identity service.
func passwordHash(password string) string {
	salt:=make([]byte,16); if _,err:=rand.Read(salt); err!=nil { panic(err) }
	key:=pbkdf2([]byte(password),salt,120000,32)
	return base64.RawStdEncoding.EncodeToString(salt)+":"+base64.RawStdEncoding.EncodeToString(key)
}
func verifyPassword(password, encoded string) bool {
	parts:=strings.Split(encoded,":"); if len(parts)!=2 { return false }
	salt,e1:=base64.RawStdEncoding.DecodeString(parts[0]); expected,e2:=base64.RawStdEncoding.DecodeString(parts[1]); if e1!=nil||e2!=nil { return false }
	actual:=pbkdf2([]byte(password),salt,120000,len(expected))
	return subtle.ConstantTimeCompare(actual,expected)==1
}
func pbkdf2(password,salt []byte,iterations,keyLen int) []byte {
	out:=make([]byte,0,keyLen); for block:=uint32(1);len(out)<keyLen;block++ {
		mac:=hmac.New(sha256.New,password); mac.Write(salt); mac.Write([]byte{byte(block>>24),byte(block>>16),byte(block>>8),byte(block)})
		u:=mac.Sum(nil); t:=append([]byte(nil),u...)
		for i:=1;i<iterations;i++ { mac=hmac.New(sha256.New,password); mac.Write(u); u=mac.Sum(nil); for j:=range t { t[j]^=u[j] } }
		out=append(out,t...)
	}; return out[:keyLen]
}
func (s *server) token(id string) string {
	payload:=base64.RawURLEncoding.EncodeToString([]byte(id+"|"+strconv.FormatInt(time.Now().Add(7*24*time.Hour).Unix(),10)))
	m:=hmac.New(sha256.New,s.secret); m.Write([]byte(payload))
	return payload+"."+base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func (s *server) userFromRequest(r *http.Request) (User,bool) {
	raw:=strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "))
	if raw=="" { raw=r.URL.Query().Get("token") }
	parts:=strings.Split(raw,"."); if len(parts)!=2 { return User{},false }
	m:=hmac.New(sha256.New,s.secret); m.Write([]byte(parts[0])); sig,err:=base64.RawURLEncoding.DecodeString(parts[1]); if err!=nil||!hmac.Equal(sig,m.Sum(nil)) { return User{},false }
	payload,err:=base64.RawURLEncoding.DecodeString(parts[0]); if err!=nil { return User{},false }
	p:=strings.Split(string(payload),"|"); if len(p)!=2 { return User{},false }
	exp,err:=strconv.ParseInt(p[1],10,64); if err!=nil||time.Now().Unix()>exp { return User{},false }
	u,ok:=s.store.user(p[0]); return u,ok
}
func (s *server) register(w http.ResponseWriter,r *http.Request) {
	if r.Method!="POST" { fail(w,405,"method not allowed"); return }
	var in struct{Name string `json:"name"`;Email string `json:"email"`;Password string `json:"password"`}
	if decode(r,&in)!=nil { fail(w,400,"invalid JSON"); return }
	in.Name=strings.TrimSpace(in.Name); in.Email=strings.ToLower(strings.TrimSpace(in.Email))
	if len(in.Name)<2||len(in.Name)>80||!strings.Contains(in.Email,"@")||len(in.Email)>254||len(in.Password)<10||len(in.Password)>200 { fail(w,400,"provide a name, valid email, and password of at least 10 characters"); return }
	u:=User{ID:randomID(),Name:in.Name,Email:in.Email,PasswordHash:passwordHash(in.Password),CreatedAt:time.Now().UTC()}
	if err:=s.store.createUser(u); err!=nil { fail(w,409,err.Error()); return }
	ctx,cancel:=context.WithTimeout(r.Context(),12*time.Second)
	defer cancel()
	if err:=s.issueAuthEmail(ctx,u,"verify"); err!=nil {
		log.Printf("send verification email: %v",err)
		fail(w,http.StatusServiceUnavailable,"Your account was created, but the verification email could not be sent. Use Resend verification on the sign-in page.")
		return
	}
	jsonOut(w,http.StatusCreated,map[string]any{"verificationRequired":true,"message":"Account created. Check your email for a verification link."})
}
func (s *server) login(w http.ResponseWriter,r *http.Request) {
	if r.Method!="POST" { fail(w,405,"method not allowed"); return }
	var in struct{Email string `json:"email"`;Password string `json:"password"`}
	if decode(r,&in)!=nil { fail(w,400,"invalid JSON"); return }
	u,ok:=s.store.userByEmail(strings.ToLower(strings.TrimSpace(in.Email)))
	if !ok||!verifyPassword(in.Password,u.PasswordHash) { fail(w,401,"email or password is incorrect"); return }
	if !u.EmailVerified { fail(w,http.StatusForbidden,"Please verify your email before signing in. Use Resend verification if you cannot find the email."); return }
	jsonOut(w,200,map[string]any{"token":s.token(u.ID),"user":u})
}

func tokenDigest(raw string) (string, bool) {
	if len(raw) != 64 { return "", false }
	decoded, err := hex.DecodeString(raw)
	if err != nil || len(decoded) != 32 { return "", false }
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:]), true
}

func (s *server) resendVerification(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { fail(w,405,"method not allowed"); return }
	var in struct { Email string `json:"email"` }
	if decode(r,&in) != nil { fail(w,400,"invalid JSON"); return }
	email := strings.ToLower(strings.TrimSpace(in.Email))
	u, ok := s.store.userByEmail(email)
	// Return the same response whether or not the address belongs to an account.
	if ok && !u.EmailVerified {
		_ = s.store.deleteAuthTokens(r.Context(),u.ID,"verify")
		ctx,cancel := context.WithTimeout(r.Context(),12*time.Second); defer cancel()
		if err := s.issueAuthEmail(ctx,u,"verify"); err != nil { log.Printf("resend verification email: %v",err) }
	}
	jsonOut(w,200,map[string]string{"message":"If an unverified account exists for that address, a verification email has been sent."})
}

func (s *server) confirmVerification(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { fail(w,405,"method not allowed"); return }
	var in struct { Token string `json:"token"` }
	if decode(r,&in) != nil { fail(w,400,"invalid JSON"); return }
	hash,ok := tokenDigest(strings.TrimSpace(in.Token)); if !ok { fail(w,400,"verification link is invalid or expired"); return }
	userID,err := s.store.consumeAuthToken(r.Context(),hash,"verify")
	if err != nil { fail(w,400,"verification link is invalid or expired"); return }
	if err := s.store.markEmailVerified(r.Context(),userID); err != nil { fail(w,500,"could not verify email"); return }
	jsonOut(w,200,map[string]string{"message":"Your email is verified. You can now sign in."})
}

func (s *server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { fail(w,405,"method not allowed"); return }
	var in struct { Email string `json:"email"` }
	if decode(r,&in) != nil { fail(w,400,"invalid JSON"); return }
	u,ok := s.store.userByEmail(strings.ToLower(strings.TrimSpace(in.Email)))
	if ok {
		_ = s.store.deleteAuthTokens(r.Context(),u.ID,"reset")
		ctx,cancel := context.WithTimeout(r.Context(),12*time.Second); defer cancel()
		if err := s.issueAuthEmail(ctx,u,"reset"); err != nil { log.Printf("send password reset email: %v",err) }
	}
	jsonOut(w,200,map[string]string{"message":"If an account exists for that address, password reset instructions have been sent."})
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { fail(w,405,"method not allowed"); return }
	var in struct { Token string `json:"token"`; Password string `json:"password"` }
	if decode(r,&in) != nil { fail(w,400,"invalid JSON"); return }
	if len(in.Password)<10 || len(in.Password)>200 { fail(w,400,"password must contain 10 to 200 characters"); return }
	hash,ok := tokenDigest(strings.TrimSpace(in.Token)); if !ok { fail(w,400,"reset link is invalid or expired"); return }
	if err := s.store.updatePasswordWithToken(r.Context(),hash,passwordHash(in.Password)); err != nil { fail(w,400,"reset link is invalid or expired"); return }
	jsonOut(w,200,map[string]string{"message":"Password updated. You can now sign in."})
}

func (s *server) me(w http.ResponseWriter,r *http.Request) { u,ok:=s.userFromRequest(r); if !ok { fail(w,401,"authentication required"); return }; jsonOut(w,200,u) }

func (s *server) supportRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	u, ok := s.userFromRequest(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var in struct {
		Category string `json:"category"`
		Details  string `json:"details"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	in.Category = strings.ToLower(strings.TrimSpace(in.Category))
	in.Details = strings.TrimSpace(in.Details)
	switch in.Category {
	case "abuse", "account_deletion", "privacy", "support":
	default:
		fail(w, http.StatusBadRequest, "category must be abuse, account_deletion, privacy, or support")
		return
	}
	if len(in.Details) < 10 || len(in.Details) > 3000 {
		fail(w, http.StatusBadRequest, "details must contain 10 to 3000 characters")
		return
	}
	req := SupportRequest{ID: randomID(), UserID: u.ID, Category: in.Category, Details: in.Details, CreatedAt: time.Now().UTC()}
	if err := s.store.createSupportRequest(req); err != nil {
		log.Printf("save support request: %v", err)
		fail(w, http.StatusInternalServerError, "could not submit request")
		return
	}
	jsonOut(w, http.StatusCreated, map[string]string{"status": "received", "message": "Your request has been recorded. Support will follow up using your account email."})
}

func (s *server) users(w http.ResponseWriter,r *http.Request) {
	if _,ok:=s.userFromRequest(r); !ok { fail(w,401,"authentication required"); return }
	out:=s.store.allUsers()
	public:=make([]map[string]string,0,len(out))
	for _,u:=range out { public=append(public,map[string]string{"id":u.ID,"name":u.Name}) }
	jsonOut(w,200,public)
}
func (s *server) conversations(w http.ResponseWriter,r *http.Request) {
	u,ok:=s.userFromRequest(r); if !ok { fail(w,401,"authentication required"); return }
	switch r.Method {
	case "GET": jsonOut(w,200,s.store.conversationsFor(u.ID))
	case "POST":
		var in struct{Title string `json:"title"`;ParticipantIDs []string `json:"participantIds"`}
		if decode(r,&in)!=nil { fail(w,400,"invalid JSON"); return }
		ids:=[]string{u.ID}; seen:=map[string]bool{u.ID:true}
		for _,id:=range in.ParticipantIDs { if !seen[id] { ids=append(ids,id); seen[id]=true } }
		if len(ids)<2||len(ids)>50 { fail(w,400,"a conversation needs between 2 and 50 participants"); return }
		title:=strings.TrimSpace(in.Title); if title=="" { title="Conversation" }
		c:=Conversation{ID:randomID(),Title:title,Participants:ids,CreatedAt:time.Now().UTC(),UpdatedAt:time.Now().UTC()}
		if err:=s.store.createConversation(c); err!=nil { fail(w,400,err.Error()); return }
		jsonOut(w,201,c)
	default: fail(w,405,"method not allowed")
	}
}
func (s *server) conversationRoutes(w http.ResponseWriter,r *http.Request) {
	u,ok:=s.userFromRequest(r); if !ok { fail(w,401,"authentication required"); return }
	parts:=strings.Split(strings.Trim(r.URL.Path,"/"),"/")
	if len(parts)!=4||parts[0]!="api"||parts[1]!="conversations"||parts[3]!="messages" { http.NotFound(w,r); return }
	c,ok:=s.store.conversation(parts[2]); if !ok||!contains(c.Participants,u.ID) { fail(w,404,"conversation not found"); return }
	switch r.Method {
	case "GET": jsonOut(w,200,s.store.messages(c.ID,time.Time{}))
	case "POST":
		var in struct{Body string `json:"body"`}
		if decode(r,&in)!=nil { fail(w,400,"invalid JSON"); return }
		in.Body=strings.TrimSpace(in.Body); if in.Body==""||len(in.Body)>10000 { fail(w,400,"message must contain 1 to 10000 characters"); return }
		m:=Message{ID:randomID(),ConversationID:c.ID,SenderID:u.ID,SenderName:u.Name,Body:in.Body,CreatedAt:time.Now().UTC()}
		if err:=s.store.addMessage(m); err!=nil { fail(w,500,"could not save message"); return }
		s.hub.broadcast(c.ID,m); jsonOut(w,201,m)
	default: fail(w,405,"method not allowed")
	}
}
func contains(items []string, value string) bool { for _,v:=range items { if v==value { return true } }; return false }

// Minimal RFC 6455 server-side upgrade and text-frame writer, using only the Go standard library.
func (s *server) websocket(w http.ResponseWriter,r *http.Request) {
	u,ok:=s.userFromRequest(r); if !ok { fail(w,401,"valid websocket token required"); return }
	id:=r.URL.Query().Get("conversationId"); c,ok:=s.store.conversation(id)
	if !ok||!contains(c.Participants,u.ID) { fail(w,404,"conversation not found"); return }
	if !strings.EqualFold(r.Header.Get("Upgrade"),"websocket")||!strings.Contains(strings.ToLower(r.Header.Get("Connection")),"upgrade") { fail(w,400,"websocket upgrade required"); return }
	key:=r.Header.Get("Sec-WebSocket-Key"); if key=="" { fail(w,400,"missing websocket key"); return }
	hijacker,ok:=w.(http.Hijacker); if !ok { fail(w,500,"websocket unsupported"); return }
	conn,rw,err:=hijacker.Hijack(); if err!=nil { return }
	sum:=sha1.Sum([]byte(key+"258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept:=base64.StdEncoding.EncodeToString(sum[:])
	_,err=fmt.Fprintf(rw,"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",accept)
	if err==nil { err=rw.Flush() }; if err!=nil { _=conn.Close(); return }
	s.hub.add(id,conn); defer func(){s.hub.remove(conn); _=conn.Close()}()
	for { _,err=readWSFrame(rw.Reader); if err!=nil { return } }
}
func readWSFrame(r io.Reader) ([]byte,error) {
	var h [2]byte; if _,err:=io.ReadFull(r,h[:]); err!=nil { return nil,err }
	length:=uint64(h[1]&0x7f); if length==126 { var b [2]byte; if _,err:=io.ReadFull(r,b[:]); err!=nil{return nil,err}; length=uint64(b[0])<<8|uint64(b[1]) } else if length==127 { var b [8]byte; if _,err:=io.ReadFull(r,b[:]); err!=nil{return nil,err}; for _,v:=range b {length=length<<8|uint64(v)} }
	if length>1<<20 { return nil,errors.New("websocket frame too large") }
	var mask [4]byte; masked:=h[1]&0x80!=0; if masked {if _,err:=io.ReadFull(r,mask[:]);err!=nil{return nil,err}}
	data:=make([]byte,int(length)); if _,err:=io.ReadFull(r,data);err!=nil{return nil,err}; if masked {for i:=range data {data[i]^=mask[i%4]}}
	if h[0]&0x0f==8 {return nil,io.EOF}; return data,nil
}
func writeWS(c net.Conn,payload []byte) error {
	header:=[]byte{0x81}; n:=len(payload)
	switch {case n<126: header=append(header,byte(n)); case n<=65535: header=append(header,126,byte(n>>8),byte(n)); default: header=append(header,127,0,0,0,0,byte(n>>24),byte(n>>16),byte(n>>8),byte(n))}
	_ = c.SetWriteDeadline(time.Now().Add(5*time.Second)); if _,err:=c.Write(header);err!=nil{return err}; _,err:=c.Write(payload); return err
}
type rateBucket struct { count int; reset time.Time }
type rateLimiter struct { mu sync.Mutex; buckets map[string]rateBucket }
func rateLimit(next http.Handler) http.Handler {
	limiter:=&rateLimiter{buckets:make(map[string]rateBucket)}
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		path:=r.URL.Path
		var limit int
		var window time.Duration
		if strings.HasPrefix(path,"/api/auth/") { limit,window=10,5*time.Minute
		} else if path=="/ws" { limit,window=30,time.Minute
		} else if strings.HasPrefix(path,"/api/") { limit,window=180,time.Minute
		} else { next.ServeHTTP(w,r); return }
		ip:=r.RemoteAddr
		if host,_,err:=net.SplitHostPort(ip); err==nil { ip=host }
		key:=ip+"|"+path
		now:=time.Now()
		limiter.mu.Lock()
		bucket:=limiter.buckets[key]
		if now.After(bucket.reset) { bucket=rateBucket{reset:now.Add(window)} }
		bucket.count++
		allowed:=bucket.count<=limit
		limiter.buckets[key]=bucket
		if len(limiter.buckets)>10000 { for k,v:=range limiter.buckets { if now.After(v.reset) { delete(limiter.buckets,k) } } }
		limiter.mu.Unlock()
		if !allowed { w.Header().Set("Retry-After",strconv.Itoa(max(1,int(time.Until(bucket.reset).Seconds())))); fail(w,http.StatusTooManyRequests,"too many requests; try again later"); return }
		next.ServeHTTP(w,r)
	})
}
func securityHeaders(next http.Handler) http.Handler { return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("X-Content-Type-Options","nosniff")
	w.Header().Set("X-Frame-Options","DENY")
	w.Header().Set("Referrer-Policy","strict-origin-when-cross-origin")
	w.Header().Set("Permissions-Policy","camera=(), microphone=(), geolocation=()")
	w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	next.ServeHTTP(w,r)
}) }
