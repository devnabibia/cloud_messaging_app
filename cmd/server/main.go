package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
)

type server struct {
	fcm *messaging.Client
	store *store
	adminKey string
}

func main() {
	ctx := context.Background()
	var opts []option.ClientOption
	if raw := os.Getenv("FIREBASE_CREDENTIALS_JSON"); raw != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(raw)))
	} else if path := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); path != "" {
		opts = append(opts, option.WithCredentialsFile(path))
	}
	app, err := firebase.NewApp(ctx, nil, opts...)
	if err != nil { log.Fatalf("initialize Firebase: %v", err) }
	client, err := app.Messaging(ctx)
	if err != nil { log.Fatalf("initialize Firebase Messaging: %v", err) }

	data, err := openStore(env("DATA_FILE", "data/messaging.json"))
	if err != nil { log.Fatalf("initialize data store: %v", err) }
	s := &server{fcm: client, store: data, adminKey: os.Getenv("ADMIN_API_KEY")}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.health)
	mux.HandleFunc("/api/status", s.status)
	mux.HandleFunc("/api/devices", s.devices)
	mux.HandleFunc("/api/send", s.send)
	mux.HandleFunc("/api/history", s.history)
	mux.HandleFunc("/api/topics/subscribe", s.topic(true))
	mux.HandleFunc("/api/topics/unsubscribe", s.topic(false))
	mux.Handle("/", http.FileServer(http.Dir("web")))
	addr := ":" + env("PORT", "8080")
	srv := &http.Server{Addr: addr, Handler: cors(mux), ReadHeaderTimeout: 5*time.Second}
	log.Printf("Messaging platform listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

func env(k, fallback string) string { if v:=os.Getenv(k); v!="" { return v }; return fallback }
func (s *server) authorized(r *http.Request) bool {
	return s.adminKey != "" && strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) == s.adminKey
}
func (s *server) health(w http.ResponseWriter, r *http.Request) { jsonResponse(w, 200, map[string]string{"status":"ok","service":"cloud-messaging"}) }
func (s *server) status(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, 200, map[string]any{"status":"ok","firebase":"connected","devices":s.store.deviceCount(),"notifications":s.store.historyCount()})
}
func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.authorized(r) { http.Error(w,"unauthorized",401); return }
		jsonResponse(w,200,s.store.devices())
	case http.MethodPost:
		var in struct { Token string `json:"token"`; Platform string `json:"platform"`; UserID string `json:"userId"` }
		if decode(w,r,&in)!=nil { return }
		in.Token=strings.TrimSpace(in.Token)
		if len(in.Token)<20 || len(in.Token)>4096 { http.Error(w,"valid device token required",400); return }
		if in.Platform=="" { in.Platform="unknown" }
		s.store.register(Device{Token:in.Token,Platform:in.Platform,UserID:in.UserID,CreatedAt:time.Now().UTC()})
		jsonResponse(w,201,map[string]string{"status":"registered"})
	default: http.Error(w,"method not allowed",405)
	}
}
func (s *server) send(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"method not allowed",405); return }
	if !s.authorized(r) { http.Error(w,"unauthorized",401); return }
	var in struct { Title string `json:"title"`; Body string `json:"body"`; Token string `json:"token"`; Tokens []string `json:"tokens"`; Topic string `json:"topic"`; Data map[string]string `json:"data"` }
	if decode(w,r,&in)!=nil { return }
	in.Title=strings.TrimSpace(in.Title); in.Body=strings.TrimSpace(in.Body)
	if in.Title=="" || in.Body=="" { http.Error(w,"title and body are required",400); return }
	targets:=0
	var err error
	if in.Topic!="" {
		_,err=s.fcm.Send(r.Context(),&messaging.Message{Topic:in.Topic,Notification:&messaging.Notification{Title:in.Title,Body:in.Body},Data:in.Data})
		targets=1
	} else {
		if in.Token!="" { in.Tokens=append(in.Tokens,in.Token) }
		if len(in.Tokens)==0 { in.Tokens=s.store.tokens() }
		if len(in.Tokens)==0 { http.Error(w,"no registered device tokens",400); return }
		// FCM multicast accepts at most 500 tokens per request.
		for start:=0; start<len(in.Tokens); start+=500 {
			end:=start+500; if end>len(in.Tokens) { end=len(in.Tokens) }
			result,e:=s.fcm.SendEachForMulticast(r.Context(),&messaging.MulticastMessage{Tokens:in.Tokens[start:end],Notification:&messaging.Notification{Title:in.Title,Body:in.Body},Data:in.Data})
			if e!=nil { err=e; break }; targets+=result.SuccessCount
		}
	}
	status:="sent"; message:=""
	if err!=nil { status="failed"; message=err.Error() }
	s.store.addHistory(Notification{Title:in.Title,Body:in.Body,Target:targetName(in),Status:status,SuccessCount:targets,Error:message,CreatedAt:time.Now().UTC()})
	if err!=nil { jsonResponse(w,502,map[string]any{"status":status,"error":message}); return }
	jsonResponse(w,200,map[string]any{"status":status,"successCount":targets})
}
func targetName(in struct { Title string `json:"title"`; Body string `json:"body"`; Token string `json:"token"`; Tokens []string `json:"tokens"`; Topic string `json:"topic"`; Data map[string]string `json:"data"` }) string {
	if in.Topic!="" { return "topic:"+in.Topic }; if in.Token!="" { return "single device" }; if len(in.Tokens)>0 { return "selected devices" }; return "all registered devices"
}
func (s *server) history(w http.ResponseWriter,r *http.Request) {
	if !s.authorized(r) { http.Error(w,"unauthorized",401); return }
	jsonResponse(w,200,s.store.history())
}
func (s *server) topic(subscribe bool) http.HandlerFunc {
	return func(w http.ResponseWriter,r *http.Request) {
		if r.Method!=http.MethodPost { http.Error(w,"method not allowed",405); return }
		if !s.authorized(r) { http.Error(w,"unauthorized",401); return }
		var in struct { Topic string `json:"topic"`; Tokens []string `json:"tokens"` }
		if decode(w,r,&in)!=nil { return }
		if in.Topic=="" || len(in.Tokens)==0 { http.Error(w,"topic and tokens are required",400); return }
		var result *messaging.TopicManagementResponse; var err error
		if subscribe { result,err=s.fcm.SubscribeToTopic(r.Context(),in.Tokens,in.Topic) } else { result,err=s.fcm.UnsubscribeFromTopic(r.Context(),in.Tokens,in.Topic) }
		if err!=nil { jsonResponse(w,502,map[string]string{"error":err.Error()}); return }
		jsonResponse(w,200,map[string]any{"successCount":result.SuccessCount,"failureCount":result.FailureCount})
	}
}
func decode(w http.ResponseWriter,r *http.Request,v any) error {
	r.Body=http.MaxBytesReader(w,r.Body,1<<20); defer r.Body.Close()
	if err:=json.NewDecoder(r.Body).Decode(v); err!=nil { http.Error(w,"invalid JSON request",400); return err }; return nil
}
func jsonResponse(w http.ResponseWriter,status int,v any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
func cors(next http.Handler) http.Handler { return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin",os.Getenv("CORS_ORIGIN"))
	w.Header().Set("Access-Control-Allow-Headers","Authorization, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods","GET, POST, OPTIONS")
	if r.Method==http.MethodOptions { w.WriteHeader(204); return }; next.ServeHTTP(w,r)
}) }

var _ = errors.New
